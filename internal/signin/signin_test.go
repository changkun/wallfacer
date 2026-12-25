// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signin_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/signin/signintest"
)

const callback = "https://wallfacer.example.com/signin/company/callback"

var ada = signintest.Somebody{Subject: "17", Name: "Ada", Email: "ada@example.com"}

func provider(s *signintest.Service) signin.Provider {
	return signin.NewOpenID(s.URL, signin.Client{ID: s.ClientID, Secret: s.Secret, Callback: callback})
}

// visit goes where a browser is sent, and returns what it brings back.
func visit(t *testing.T, p signin.Provider, a signin.Attempt) url.Values {
	t.Helper()
	address, err := p.Address(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	browser := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := browser.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	back, err := resp.Location()
	if err != nil {
		t.Fatalf("the service answered %s and sends the browser nowhere", resp.Status)
	}
	if !strings.HasPrefix(back.String(), callback+"?") {
		t.Fatalf("the browser is sent to %s", back)
	}
	return back.Query()
}

func TestOpenID_AServiceThatHasOnlyWhatTheStandardAsks(t *testing.T) {
	s := signintest.New(t)
	s.Next(ada)
	p, a := provider(s), signin.NewAttempt()
	got, err := p.Finish(t.Context(), a, visit(t, p, a))
	if err != nil {
		t.Fatal(err)
	}
	want := signin.Identity{Issuer: s.URL, Subject: "17", Name: "Ada", Email: "ada@example.com"}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// Nothing of a person is asked for beyond who they are.
func TestOpenID_AsksForNothingElse(t *testing.T) {
	address, err := provider(signintest.New(t)).Address(t.Context(), signin.NewAttempt())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("scope"); got != "openid profile email" {
		t.Errorf("scope = %q", got)
	}
}

func TestOpenID_Refuses(t *testing.T) {
	tests := map[string]struct {
		forge  func(claims map[string]any)
		answer func(url.Values)
		is     error
	}{
		"the answer to another attempt":   {answer: func(q url.Values) { q.Set("state", signin.NewAttempt().State) }, is: signin.ErrForeign},
		"an answer without a state":       {answer: func(q url.Values) { q.Del("state") }, is: signin.ErrForeign},
		"a person who changed their mind": {answer: func(q url.Values) { q.Del("code"); q.Set("error", "access_denied") }, is: signin.ErrDeclined},
		"a service with a fault":          {answer: func(q url.Values) { q.Del("code"); q.Set("error", "server_error") }},
		"a code of somebody's making":     {answer: func(q url.Values) { q.Set("code", "guessed") }},
		"no code":                         {answer: func(q url.Values) { q.Del("code") }},
		"an ID token for another attempt": {forge: func(c map[string]any) { c["nonce"] = "another" }, is: signin.ErrForeign},
		"an ID token without a nonce":     {forge: func(c map[string]any) { delete(c, "nonce") }, is: signin.ErrForeign},
		"an ID token for another server":  {forge: func(c map[string]any) { c["aud"] = "somebody-else" }},
		"an ID token of another service":  {forge: func(c map[string]any) { c["iss"] = "https://evil.example.com" }},
		"an ID token that has run out":    {forge: func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			s := signintest.New(t)
			s.Next(ada)
			if test.forge != nil {
				s.Forge(test.forge)
			}
			p, a := provider(s), signin.NewAttempt()
			answer := visit(t, p, a)
			if test.answer != nil {
				test.answer(answer)
			}
			id, err := p.Finish(t.Context(), a, answer)
			if err == nil {
				t.Fatalf("signed in as %+v", id)
			}
			if test.is != nil && !errors.Is(err, test.is) {
				t.Errorf("err = %v, want %v", err, test.is)
			}
		})
	}
}

func TestOpenID_AnAnswerWorksOnce(t *testing.T) {
	s := signintest.New(t)
	s.Next(ada)
	p, a := provider(s), signin.NewAttempt()
	answer := visit(t, p, a)
	if _, err := p.Finish(t.Context(), a, answer); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Finish(t.Context(), a, answer); err == nil {
		t.Error("the same answer signed in twice")
	}
}

// Who read the address that a browser was sent back to has the code. It is of no
// use without what only that browser holds.
func TestOpenID_AStolenCode(t *testing.T) {
	s := signintest.New(t)
	s.Next(ada)
	p, a := provider(s), signin.NewAttempt()
	stolen := visit(t, p, a).Get("code")
	thief := signin.NewAttempt()
	if _, err := p.Finish(t.Context(), thief, url.Values{"code": {stolen}, "state": {thief.State}}); err == nil {
		t.Error("the code worked in another browser")
	}
}

func TestOpenID_AnAddressThatNobodyChecked(t *testing.T) {
	s := signintest.New(t)
	s.Next(ada)
	s.Forge(func(c map[string]any) {
		c["name"], c["email"], c["email_verified"] = "Ada", "boss@example.com", false
	})
	p, a := provider(s), signin.NewAttempt()
	got, err := p.Finish(t.Context(), a, visit(t, p, a))
	if err != nil {
		t.Fatal(err)
	}
	if got.Email != "" || got.Name != "Ada" {
		t.Errorf("got %+v, want Ada without an address", got)
	}
}

// A service that is down is asked again at the next sign-in.
func TestOpenID_AServiceThatComesBack(t *testing.T) {
	s := signintest.New(t)
	p := provider(s)
	s.Down(true)
	if _, err := p.Address(t.Context(), signin.NewAttempt()); err == nil {
		t.Fatal("no error while the service is down")
	}
	s.Down(false)
	if _, err := p.Address(t.Context(), signin.NewAttempt()); err != nil {
		t.Errorf("the service is back, but: %v", err)
	}
}

func settings(pairs ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return func(name string) string { return m[name] }
}

const base = "https://wallfacer.example.com"

func TestServices(t *testing.T) {
	got, err := signin.Services(settings(
		"WALLFACER_SIGNIN", "partner, Company",
		"WALLFACER_SIGNIN_PARTNER_ISSUER", "http://localhost:9000", "WALLFACER_SIGNIN_PARTNER_CLIENT_ID", "x",
		"WALLFACER_SIGNIN_COMPANY_ISSUER", "https://login.example.com", "WALLFACER_SIGNIN_COMPANY_CLIENT_ID", "y",
		"WALLFACER_SIGNIN_COMPANY_NAME", "Example Inc.",
	), base)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range got {
		names = append(names, s.ID+"="+s.Name)
	}
	if got := strings.Join(names, " "); got != "partner=partner company=Example Inc." {
		t.Errorf("got %s", got)
	}
	if got, err := signin.Services(settings(), base); err != nil || len(got) != 0 {
		t.Errorf("without settings: %v, %v", got, err)
	}
}

func TestServices_NameTheMistake(t *testing.T) {
	for name, test := range map[string]struct {
		settings func(string) string
		names    string // what the error has to name
	}{
		"no issuer": {settings("WALLFACER_SIGNIN", "company"), "WALLFACER_SIGNIN_COMPANY_ISSUER"},
		"an issuer without TLS": {settings("WALLFACER_SIGNIN", "company",
			"WALLFACER_SIGNIN_COMPANY_ISSUER", "http://login.example.com", "WALLFACER_SIGNIN_COMPANY_CLIENT_ID", "x"), "WALLFACER_SIGNIN_COMPANY_ISSUER"},
		"no client id": {settings("WALLFACER_SIGNIN", "company", "WALLFACER_SIGNIN_COMPANY_ISSUER", "https://login.example.com"), "WALLFACER_SIGNIN_COMPANY_CLIENT_ID"},
		"a name twice": {settings("WALLFACER_SIGNIN", "company,company",
			"WALLFACER_SIGNIN_COMPANY_ISSUER", "https://login.example.com", "WALLFACER_SIGNIN_COMPANY_CLIENT_ID", "x"), "company twice"},
		"a name with a slash": {settings("WALLFACER_SIGNIN", "a/b"), "a/b"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := signin.Services(test.settings, base)
			if err == nil || !strings.Contains(err.Error(), test.names) {
				t.Errorf("err = %v, want one that names %s", err, test.names)
			}
		})
	}
}

func TestCallbackAddress(t *testing.T) {
	if got := signin.CallbackAddress(base+"/", "company"); got != callback {
		t.Errorf("got %s", got)
	}
}

// instead has a service answer one path in another way than it does.
func instead(service *httptest.Server, path string, answer http.HandlerFunc) {
	asIs := service.Config.Handler
	service.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path {
			answer(w, r)
			return
		}
		asIs.ServeHTTP(w, r)
	})
}

func says(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// The name of a person can stand outside the ID token. What is said there is no
// proof of anything, so a wrong answer changes nothing and stops nobody.
func TestOpenID_WhatElseIsKnownDoesNotMatter(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"nothing":               says(http.StatusInternalServerError, "{}"),
		"about somebody else":   says(http.StatusOK, `{"sub": "18", "name": "Eve", "email": "eve@example.com"}`),
		"in a form of its own":  says(http.StatusOK, `{"sub": "17", "name": ["Ada"]}`),
		"in no form whatsoever": says(http.StatusOK, `Ada`),
	} {
		t.Run(name, func(t *testing.T) {
			s := signintest.New(t)
			s.Next(ada)
			s.Forge(func(claims map[string]any) { claims["preferred_username"] = "ada" })
			instead(s.Server, "/userinfo", answer)
			p, a := provider(s), signin.NewAttempt()
			got, err := p.Finish(t.Context(), a, visit(t, p, a))
			if err != nil {
				t.Fatal(err)
			}
			if want := (signin.Identity{Issuer: s.URL, Subject: "17", Name: "ada"}); got != want {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// An OAuth service without an ID token says what a token may do, and not who
// signed in.
func TestOpenID_WithoutAnIDToken(t *testing.T) {
	s := signintest.New(t)
	instead(s.Server, "/token", says(http.StatusOK, `{"access_token": "opaque", "token_type": "Bearer"}`))
	p, a := provider(s), signin.NewAttempt()
	if id, err := p.Finish(t.Context(), a, visit(t, p, a)); err == nil {
		t.Errorf("signed in as %+v", id)
	}
}

// A client without a secret says who it is in the body: a header for a secret
// that does not exist is refused by some services.
func TestOpenID_AClientWithoutASecret(t *testing.T) {
	s := signintest.New(t)
	var asked *http.Request
	instead(s.Server, "/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		asked = r
		w.WriteHeader(http.StatusBadRequest)
	})
	p, a := signin.NewOpenID(s.URL, signin.Client{ID: s.ClientID, Callback: callback}), signin.NewAttempt()
	if _, err := p.Finish(t.Context(), a, visit(t, p, a)); err == nil {
		t.Fatal("a refused code signed somebody in")
	}
	if asked.PostForm.Get("client_id") != s.ClientID || asked.PostForm.Has("client_secret") || asked.Header.Get("Authorization") != "" {
		t.Errorf("the client went by %v and %q", asked.PostForm, asked.Header.Get("Authorization"))
	}
}
