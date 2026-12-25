// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package signintest has a sign-in service for tests. It speaks as much of
// OpenID Connect as the standard asks of every service and nothing beyond: the
// access token says nothing, there is no list of organizations, and the ID
// token has no name in it.
package signintest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Somebody is a person as the service knows them.
type Somebody struct {
	Subject string
	Name    string
	Email   string
}

// A Service signs in whoever is named by Next, without a page of its own. It
// holds the server to the standard: a code works once, for the client and the
// callback it was given for, and with the verifier of the one who began.
type Service struct {
	*httptest.Server
	ClientID, Secret string

	key *rsa.PrivateKey

	mu     sync.Mutex
	down   bool
	next   Somebody
	change func(claims map[string]any)
	codes  map[string]grant
	tokens map[string]Somebody
}

type grant struct {
	who                        Somebody
	callback, nonce, challenge string
}

// New starts a service that ends with the test.
func New(t testing.TB) *Service {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{
		ClientID: "wallfacer-test", Secret: "a secret", key: key,
		codes: map[string]grant{}, tokens: map[string]Somebody{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", s.describe)
	mux.HandleFunc("GET /keys", s.keys)
	mux.HandleFunc("GET /authorize", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("GET /userinfo", s.userinfo)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		down := s.down
		s.mu.Unlock()
		if down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

// Next names who signs in from now on.
func (s *Service) Next(who Somebody) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = who
}

// Down has the service answer nothing but that it is not there, until it is
// called with false.
func (s *Service) Down(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// Forge changes the claims of each ID token from now on, before it is signed.
func (s *Service) Forge(change func(claims map[string]any)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.change = change
}

func (s *Service) describe(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, map[string]any{
		"issuer":                                s.URL,
		"authorization_endpoint":                s.URL + "/authorize",
		"token_endpoint":                        s.URL + "/token",
		"userinfo_endpoint":                     s.URL + "/userinfo",
		"jwks_uri":                              s.URL + "/keys",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{oidc.RS256},
	})
}

func (s *Service) keys(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "alg": oidc.RS256, "use": "sig", "kid": "test",
		"n": base64.RawURLEncoding.EncodeToString(s.key.N.Bytes()), "e": "AQAB",
	}}})
}

func (s *Service) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") != s.ClientID || q.Get("response_type") != "code" ||
		q.Get("code_challenge_method") != "S256" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	code := rand.Text()
	s.codes[code] = grant{who: s.next, callback: q.Get("redirect_uri"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}
	s.mu.Unlock()
	back.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	id, secret, _ := r.BasicAuth()
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.codes[r.PostFormValue("code")]
	delete(s.codes, r.PostFormValue("code"))
	proof := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || id != s.ClientID || secret != url.QueryEscape(s.Secret) || r.PostFormValue("redirect_uri") != g.callback ||
		base64.RawURLEncoding.EncodeToString(proof[:]) != g.challenge {
		httpjson.Write(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	claims := map[string]any{
		"iss": s.URL, "aud": s.ClientID, "sub": g.who.Subject, "nonce": g.nonce,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}
	if s.change != nil {
		s.change(claims)
	}
	text, err := json.Marshal(claims, jsonopt.Write)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	access := rand.Text()
	s.tokens[access] = g.who
	httpjson.Write(w, http.StatusOK, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": 60,
		"id_token": oidctest.SignIDToken(s.key, "test", oidc.RS256, string(text)),
	})
}

func (s *Service) userinfo(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	who, ok := s.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"sub": who.Subject, "name": who.Name, "email": who.Email})
}
