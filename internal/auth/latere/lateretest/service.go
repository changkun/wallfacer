// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package lateretest

import (
	"crypto/rsa"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// An Organization is one that the person of a [Service] is in.
type Organization struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner bool   `json:"owner"`
}

// A Service is a stand-in for the sign-in service. It confirms each code and each page at once,
// takes a refresh token once, and ends the sign-in when one comes a second time.
type Service struct {
	URL string

	t   testing.TB
	key *rsa.PrivateKey

	mu            sync.Mutex
	person        string
	organization  string // see SignInFor
	organizations []Organization
	noCodes       bool          // no program gets a code
	codesAre      string        // see AnswerCodes
	traced        bool          // see Traced
	lasts         time.Duration // an access token
	audiences     []string      // that a program gets a token for
	away          bool
	grants        map[string]*grant // by refresh token
	tokens        map[string]*grant // by access token
	given         int
	calls         map[string][]url.Values // by path
	meanwhile     func()                  // see Meanwhile
	codeFor       string                  // the organization for which the last code was given
}

// grant is one sign-in at the service, with all tokens that came of it.
type grant struct {
	client string
	ended  bool
	spent  bool   // its refresh token
	of     *grant // the sign-in that this one goes on with
	nonce  string
	org    string // the organization that it is for
}

func (g *grant) root() *grant {
	for g.of != nil {
		g = g.of
	}
	return g
}

// NewService returns a service at which u-1 signs in, until the test ends.
func NewService(t testing.TB) *Service {
	t.Helper()
	key, jwks := Keys(t)
	s := &Service{
		t: t, key: key, person: "u-1", lasts: 15 * time.Minute, audiences: []string{"wallfacer"},
		grants: map[string]*grant{}, tokens: map[string]*grant{}, calls: map[string][]url.Values{},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/jwks.json" {
			jwks.Config.Handler.ServeHTTP(w, r)
			return
		}
		s.happens(r.URL.Path)
		s.serve(w, r)
	}))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

func (s *Service) with(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

// SignInAs has the next sign-in be of another person.
func (s *Service) SignInAs(person string) { s.with(func() { s.person = person }) }

// SignInFor has the next sign-in that nobody asks an organization for be for this one.
func (s *Service) SignInFor(organization string) { s.with(func() { s.organization = organization }) }

// PutIn says which organizations the person is in.
func (s *Service) PutIn(organizations ...Organization) {
	s.with(func() { s.organizations = organizations })
}

// RefuseCodes has the service give no codes, as to a program that is not registered for them.
func (s *Service) RefuseCodes() { s.with(func() { s.noCodes = true }) }

// AnswerCodes has the person not confirm the next codes: "authorization_pending" while they have
// not said anything, "access_denied" after they said no, and "" to confirm them again.
func (s *Service) AnswerCodes(with string) { s.with(func() { s.codesAre = with }) }

// Traced reports whether each request so far has said to which trace it belongs.
func (s *Service) Traced() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.traced
}

// LetTokensLast says how long the access tokens from now on hold.
func (s *Service) LetTokensLast(d time.Duration) { s.with(func() { s.lasts = d }) }

// ActFor says for which services a program gets a token of its person.
func (s *Service) ActFor(audiences ...string) { s.with(func() { s.audiences = audiences }) }

// GoAway has the service answer nothing, or answer again.
func (s *Service) GoAway(away bool) { s.with(func() { s.away = away }) }

// Meanwhile has something happen while the service has the next request for a token.
func (s *Service) Meanwhile(do func()) { s.with(func() { s.meanwhile = do }) }

func (s *Service) happens(path string) {
	if path != "/token" {
		return
	}
	s.mu.Lock()
	do := s.meanwhile
	s.meanwhile = nil
	s.mu.Unlock()
	if do != nil {
		do()
	}
}

// Asked returns what was sent to a path so far. A request without a form is an empty one.
func (s *Service) Asked(path string) []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls[path])
}

// Holds reports whether a refresh token would be taken.
func (s *Service) Holds(refresh string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.grants[refresh]
	return g != nil && !g.spent && !g.root().ended
}

// SignIn returns the tokens of a new sign-in with a program, as if somebody had signed in there.
func (s *Service) SignIn(client string) (access, refresh string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.give(&grant{client: client, org: s.organization})
}

// SaveSignIn has this computer be signed in with a program, as the latere command saves it. The
// test process must have a home of its own.
func (s *Service) SaveSignIn(file, client string) (refresh string) {
	s.t.Helper()
	access, refresh := s.SignIn(client)
	s.mu.Lock()
	lasts := s.lasts
	s.mu.Unlock()
	content := fmt.Sprintf(`{
  "access_token": %q,
  "refresh_token": %q,
  "client_id": %q,
  "token_type": "Bearer",
  "expires_at": %q,
  "issued_at": %q
}`, access, refresh, client, time.Now().Add(lasts).Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		s.t.Fatal(err)
	}
	return refresh
}

// TokenFor returns a token that shows the person to another service.
func (s *Service) TokenFor(audience string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Token(s.t, s.key, s.person, audience, time.Now().Add(time.Hour))
}

func (s *Service) give(g *grant) (access, refresh string) {
	s.given++
	access = signed(s.t, s.key, map[string]any{
		"sub": s.person, "iss": s.URL, "aud": s.URL, "client_id": g.client, "email": s.person + "@example.com",
		"org_id": g.org,
		"iat":    time.Now().Unix(), "exp": time.Now().Add(s.lasts).Unix(), "jti": s.given, "principal_type": "user",
	})
	refresh = fmt.Sprintf("refresh-%d", s.given)
	s.grants[refresh], s.tokens[access] = g, g
	return access, refresh
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	form := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		_ = r.ParseForm()
		form = r.PostForm
	}
	s.traced = (s.traced || len(s.calls) == 0) && r.Header.Get("traceparent") != ""
	s.calls[r.URL.Path] = append(s.calls[r.URL.Path], form)
	if s.away {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	switch r.URL.Path {
	case "/device/code":
		if s.noCodes {
			refuse(w, "unauthorized_client")
			return
		}
		s.codeFor = form.Get("org_id")
		tell(w, map[string]any{
			"device_code": "device", "user_code": "ABCD-EFGH", "verification_uri": "https://sign.in/device",
			"verification_uri_complete": "https://sign.in/device?user_code=ABCD-EFGH", "expires_in": 60, "interval": 1,
		})
	case "/authorize":
		q := r.URL.Query()
		// What the exchange needs later is in the code, so that nothing has to be kept.
		back := q.Get("redirect_uri") + "?" + url.Values{"state": {q.Get("state")}, "code": {q.Get("nonce") + " " + q.Get("org_id")}}.Encode()
		http.Redirect(w, r, back, http.StatusFound)
	case "/token":
		s.token(w, form)
	case "/revoke":
		if g := s.grants[form.Get("token")]; g != nil && g.client == form.Get("client_id") {
			g.root().ended = true
		} else if g != nil {
			refuse(w, "unauthorized_client")
		}
	default:
		s.tellPerson(w, r)
	}
}

func (s *Service) token(w http.ResponseWriter, form url.Values) {
	g := &grant{client: form.Get("client_id"), org: s.codeFor}
	switch form.Get("grant_type") {
	case "authorization_code":
		g.nonce, g.org, _ = strings.Cut(form.Get("code"), " ")
	case "refresh_token":
		was := s.grants[form.Get("refresh_token")]
		if was == nil || was.client != g.client || was.root().ended {
			refuse(w, "invalid_grant")
			return
		}
		if was.spent {
			was.root().ended = true
			refuse(w, "invalid_grant")
			return
		}
		was.spent = true
		g.of, g.org = was, was.org
	default:
		if s.codesAre != "" {
			refuse(w, s.codesAre)
			return
		}
	}
	access, refresh := s.give(g)
	answer := map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": int(s.lasts.Seconds())}
	if g.nonce != "" {
		answer["id_token"] = IDToken(s.t, s.key, s.URL, s.person, g.client, g.nonce)
	}
	tell(w, answer)
}

// tellPerson answers what only somebody who is signed in may ask.
func (s *Service) tellPerson(w http.ResponseWriter, r *http.Request) {
	g := s.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	if g == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/userinfo":
		tell(w, map[string]any{"sub": s.person, "name": "Ada", "email": "ada@example.com"})
	case "/me/orgs":
		tell(w, append([]Organization{}, s.organizations...))
	case "/actor-tokens":
		var ask struct {
			Audience string `json:"audience"`
		}
		_ = json.UnmarshalRead(r.Body, &ask, jsonopt.Read)
		if !slices.Contains(s.audiences, ask.Audience) {
			refuse(w, "invalid_target")
			return
		}
		tell(w, map[string]any{"actor_token": Token(s.t, s.key, s.person, ask.Audience, time.Now().Add(time.Hour)), "expires_in": 300})
	default:
		http.NotFound(w, r)
	}
}

func tell(w http.ResponseWriter, what any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, what, jsonopt.Write) // a caller that is gone needs no answer
}

func refuse(w http.ResponseWriter, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = fmt.Fprintf(w, `{"error":%q}`, why)
}
