// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signin_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/signin/signintest"
)

func gitHub(g *signintest.GitHub) signin.Provider {
	return signin.NewGitHub(g.URL+"/", signin.Client{ID: g.ClientID, Secret: g.Secret, Callback: callback})
}

func TestGitHub(t *testing.T) {
	g := signintest.NewGitHub(t)
	p := gitHub(g)
	for name, test := range map[string]struct {
		user signintest.GitHubUser
		want signin.Identity
	}{
		"with a profile": {
			signintest.GitHubUser{ID: 583231, Login: "ada", Name: "Ada L.", Email: "ada@example.com"},
			signin.Identity{Issuer: g.URL, Subject: "583231", Name: "Ada L.", Email: "ada@example.com", Picture: g.URL + "/avatars/583231"},
		},
		"with a login alone": {
			signintest.GitHubUser{ID: 7, Login: "bob"},
			signin.Identity{Issuer: g.URL, Subject: "7", Name: "bob", Picture: g.URL + "/avatars/7"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			g.Next(test.user)
			a := signin.NewAttempt()
			got, err := p.Finish(t.Context(), a, visit(t, p, a))
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("got  %+v\nwant %+v", got, test.want)
			}
		})
	}
}

func TestGitHub_Refuses(t *testing.T) {
	for name, change := range map[string]func(url.Values){
		"the answer to another attempt":   func(q url.Values) { q.Set("state", signin.NewAttempt().State) },
		"a code of somebody's making":     func(q url.Values) { q.Set("code", "guessed") },
		"a person who changed their mind": func(q url.Values) { q.Del("code"); q.Set("error", "access_denied") },
	} {
		t.Run(name, func(t *testing.T) {
			g := signintest.NewGitHub(t)
			g.Next(signintest.GitHubUser{ID: 7, Login: "bob"})
			p, a := gitHub(g), signin.NewAttempt()
			answer := visit(t, p, a)
			change(answer)
			if id, err := p.Finish(t.Context(), a, answer); err == nil {
				t.Errorf("signed in as %+v", id)
			}
		})
	}
}

// An answer without a number names nobody, and must not become the person with
// the number 0.
func TestGitHub_NamesNobody(t *testing.T) {
	g := signintest.NewGitHub(t)
	p, a := gitHub(g), signin.NewAttempt()
	if id, err := p.Finish(t.Context(), a, visit(t, p, a)); err == nil {
		t.Errorf("signed in as %+v", id)
	}
}

// Google and GitHub need an id and a secret and nothing else.
func TestServices_Known(t *testing.T) {
	got, err := signin.Services(settings(
		"WALLFACER_SIGNIN", "google,github",
		"WALLFACER_SIGNIN_GOOGLE_CLIENT_ID", "g", "WALLFACER_SIGNIN_GOOGLE_CLIENT_SECRET", "s",
		"WALLFACER_SIGNIN_GITHUB_CLIENT_ID", "h", "WALLFACER_SIGNIN_GITHUB_CLIENT_SECRET", "s",
	), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Google" || got[1].Name != "GitHub" {
		t.Fatalf("got %+v", got)
	}
	address, err := got[1].Address(t.Context(), signin.NewAttempt())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "github.com" || q.Get("redirect_uri") != base+"/signin/github/callback" || q.Has("scope") {
		t.Errorf("the browser is sent to %s", address)
	}

	for _, id := range []string{"GOOGLE", "GITHUB"} {
		_, err := signin.Services(settings("WALLFACER_SIGNIN", id, "WALLFACER_SIGNIN_"+id+"_CLIENT_ID", "x"), base)
		if want := "WALLFACER_SIGNIN_" + id + "_CLIENT_SECRET"; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want one that names %s", err, want)
		}
	}
}

func TestGitHub_WhenItDoesNotSayWho(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"it is out of order":   says(http.StatusServiceUnavailable, `{"id": 7, "login": "bob"}`),
		"the token is refused": says(http.StatusUnauthorized, `{"message": "Bad credentials"}`),
		"it answers a page":    says(http.StatusOK, `<html>`),
		"it breaks off":        func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	} {
		t.Run(name, func(t *testing.T) {
			g := signintest.NewGitHub(t)
			g.Next(signintest.GitHubUser{ID: 7, Login: "bob"})
			instead(g.Server, "/api/v3/user", answer)
			p, a := gitHub(g), signin.NewAttempt()
			if id, err := p.Finish(t.Context(), a, visit(t, p, a)); err == nil {
				t.Errorf("signed in as %+v", id)
			}
		})
	}
}
