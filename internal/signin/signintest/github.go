// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signintest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/pkg/httpjson"
)

// A GitHubUser is what GitHub tells everybody about a person. Name and Email
// are empty for somebody who shows none.
type GitHubUser struct {
	ID                 int64
	Login, Name, Email string
}

// GitHub is a GitHub Enterprise Server that signs in whoever is named by Next.
// It answers in the forms that GitHub has: a refused code comes with the status
// of a success.
type GitHub struct {
	*httptest.Server
	ClientID, Secret string

	mu     sync.Mutex
	next   GitHubUser
	codes  map[string]gitHubGrant
	tokens map[string]GitHubUser
}

type gitHubGrant struct {
	who                 GitHubUser
	callback, challenge string
}

// NewGitHub starts a GitHub that ends with the test.
func NewGitHub(t testing.TB) *GitHub {
	t.Helper()
	g := &GitHub{ClientID: "Iv1.test", Secret: "a secret", codes: map[string]gitHubGrant{}, tokens: map[string]GitHubUser{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login/oauth/authorize", g.authorize)
	mux.HandleFunc("POST /login/oauth/access_token", g.token)
	mux.HandleFunc("GET /api/v3/user", g.user)
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)
	return g
}

// Next names who signs in from now on.
func (g *GitHub) Next(who GitHubUser) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.next = who
}

func (g *GitHub) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") != g.ClientID || q.Has("scope") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	g.mu.Lock()
	code := rand.Text()
	g.codes[code] = gitHubGrant{who: g.next, callback: q.Get("redirect_uri"), challenge: q.Get("code_challenge")}
	g.mu.Unlock()
	back.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (g *GitHub) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
	grant, ok := g.codes[r.PostFormValue("code")]
	delete(g.codes, r.PostFormValue("code"))
	proof := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || r.PostFormValue("client_id") != g.ClientID || r.PostFormValue("client_secret") != g.Secret ||
		r.PostFormValue("redirect_uri") != grant.callback || base64.RawURLEncoding.EncodeToString(proof[:]) != grant.challenge {
		_, _ = w.Write([]byte("error=bad_verification_code&error_description=The+code+passed+is+incorrect+or+expired."))
		return
	}
	token := "ghu_" + rand.Text()
	g.tokens[token] = grant.who
	_, _ = w.Write([]byte("access_token=" + token + "&scope=&token_type=bearer"))
}

func (g *GitHub) user(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	who, ok := g.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	said := map[string]any{
		"id": who.ID, "login": who.Login, "name": who.Name, "email": who.Email,
		"avatar_url": g.URL + "/avatars/" + strconv.FormatInt(who.ID, 10),
	}
	for _, field := range []string{"name", "email"} {
		if said[field] == "" {
			said[field] = nil
		}
	}
	httpjson.Write(w, http.StatusOK, said)
}
