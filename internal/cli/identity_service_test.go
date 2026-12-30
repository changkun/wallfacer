// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"crypto/rsa"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// identityService stands in for the sign-in service: device and browser
// sign-in, refresh, actor tokens, profile and signing keys. It records what it was asked.
type identityService struct {
	URL string
	key *rsa.PrivateKey

	mu      sync.Mutex
	refuse  map[string]bool         // paths answered with 400
	forms   map[string][]url.Values // form bodies by path
	bearers map[string][]string     // bearer tokens by path
}

func newIdentityService(t *testing.T) *identityService {
	t.Helper()
	key, jwks := lateretest.Keys(t)
	s := &identityService{key: key, refuse: map[string]bool{}, forms: map[string][]url.Values{}, bearers: map[string][]string{}}
	reply := func(w http.ResponseWriter, v map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, v, jsonopt.Write)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
			form, _ := url.ParseQuery(string(body))
			s.forms[r.URL.Path] = append(s.forms[r.URL.Path], form)
		}
		s.bearers[r.URL.Path] = append(s.bearers[r.URL.Path], strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if s.refuse[r.URL.Path] {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"access_denied"}`))
			return
		}
		switch r.URL.Path {
		case "/device/code":
			reply(w, map[string]any{
				"device_code": "device-1", "user_code": "ABCD-EFGH", "verification_uri": "https://sign.in/device",
				"expires_in": 60, "interval": 1,
			})
		case "/token":
			answer := map[string]any{"access_token": "login-new", "refresh_token": "refresh-new", "token_type": "Bearer", "expires_in": 3600}
			if form, err := url.ParseQuery(string(body)); err == nil && form.Get("grant_type") == "authorization_code" {
				answer["access_token"] = s.token(t, "issuer") // a browser session is read from the token
				// A test sends the nonce of the sign-in as its code, so nothing has to be kept here.
				answer["id_token"] = lateretest.IDToken(t, s.key, s.URL, "u-1", form.Get("client_id"), form.Get("code"))
			}
			reply(w, answer)
		case "/actor-tokens":
			var ask struct {
				Audience string `json:"audience"`
			}
			_ = json.Unmarshal(body, &ask, jsonopt.Read)
			reply(w, map[string]any{"actor_token": s.token(t, ask.Audience), "expires_in": 300})
		case "/userinfo":
			reply(w, map[string]any{"sub": "u-1", "name": "Ada", "email": "ada@example.com"})
		case "/.well-known/jwks.json":
			jwks.Config.Handler.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// token returns a token for the user u-1 that audience accepts.
func (s *identityService) token(t *testing.T, audience string) string {
	return lateretest.Token(t, s.key, "u-1", audience, time.Now().Add(time.Hour))
}

// refuses makes the service refuse every request to path.
func (s *identityService) refuses(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse[path] = true
}

// asked returns the forms and the bearer tokens sent to path so far.
func (s *identityService) asked(path string) ([]url.Values, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.forms[path]), slices.Clone(s.bearers[path])
}
