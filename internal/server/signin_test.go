// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/signin/signintest"
)

func TestSignIn(t *testing.T) {
	w := newWorld(t)
	b := w.browser(t)
	b.ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")

	w.company.Next(signintest.Somebody{Subject: "17", Name: "Ada", Email: "ada@example.com"})
	if at := b.goTo("/signin/company?return=/invite/x%3Fa=b"); at.RequestURI() != "/invite/x?a=b" {
		t.Errorf("the browser ends up at %s", at)
	}
	me := b.me()
	if me.Name != "Ada" || me.Email != "ada@example.com" || len(me.Organizations) != 1 || me.Open != me.Organizations[0].Slug {
		t.Errorf("got %+v", me)
	}

	b.ask("POST", "/api/signout", nil).ok()
	b.ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")
}

func TestServices_AreListedInTheirOrder(t *testing.T) {
	services := []signin.Service{{ID: "google", Name: "Google"}, {ID: "company", Name: "Example Inc."}}
	for name, test := range map[string]struct {
		services []signin.Service
		want     string
	}{
		"two":  {services, `[{"id":"google","name":"Google"},{"id":"company","name":"Example Inc."}]`},
		"none": {nil, `[]`},
	} {
		t.Run(name, func(t *testing.T) {
			s, err := New(t.Context(), directory.New(tables.NewMemory()), test.services, "http://localhost:8080")
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			s.Mount(mux)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8080/api/signin", nil))
			if got := strings.TrimSpace(w.Body.String()); got != test.want {
				t.Errorf("got  %s\nwant %s", got, test.want)
			}
		})
	}
}

// A new sign-in ends the session that the browser had, so that none is left
// behind that nobody can end.
func TestSignIn_EndsTheSessionBefore(t *testing.T) {
	w := newWorld(t)
	b := w.arrive(t, "ada")
	before := b.Jar.Cookies(must(url.Parse(w.url)))
	w.company.Next(signintest.Somebody{Subject: "bob", Name: "bob"})
	b.goTo("/signin/company")
	if me := b.me(); me.Name != "bob" {
		t.Fatalf("signed in as %+v", me)
	}
	old := w.browser(t)
	old.Jar.SetCookies(must(url.Parse(w.url)), before)
	old.ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestSignIn_AnAnswerThatDoesNotBelong(t *testing.T) {
	callback := func(w *world) string { return w.url + "/signin/company/callback" }
	over := func(t *testing.T, b *browser, at *url.URL) {
		t.Helper()
		if at.Path != "/signin" || at.Query().Get("failed") != "over" {
			t.Errorf("the browser ends up at %s", at)
		}
		b.ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")
	}

	t.Run("a second time", func(t *testing.T) {
		w := newWorld(t)
		w.company.Next(signintest.Somebody{Subject: "ada", Name: "ada"})
		b := w.browser(t)
		back := b.stopAt(w.url+"/signin/company", callback(w))
		b.goTo(back)
		b.ask("POST", "/api/signout", nil).ok()
		over(t, b, b.goTo(back))
	})
	// Somebody who gets another person to open the end of a sign-in of their own
	// would have that person work in their account.
	t.Run("in another browser", func(t *testing.T) {
		w := newWorld(t)
		w.company.Next(signintest.Somebody{Subject: "mallory", Name: "mallory"})
		back := w.browser(t).stopAt(w.url+"/signin/company", callback(w))
		b := w.browser(t)
		over(t, b, b.goTo(back))
		b.stopAt(w.url+"/signin/company", callback(w)) // also while it signs in itself
		over(t, b, b.goTo(back))
	})
	t.Run("of another service", func(t *testing.T) {
		w := newWorld(t)
		w.company.Next(signintest.Somebody{Subject: "ada", Name: "ada"})
		b := w.browser(t)
		back := b.stopAt(w.url+"/signin/company", callback(w))
		over(t, b, b.goTo(strings.Replace(back, "/company/", "/other/", 1)))
	})
}

func TestSignIn_WhenItFails(t *testing.T) {
	for name, test := range map[string]struct {
		arrange func(*signintest.Service)
		change  func(back string) string
		reason  string
	}{
		"the person called it off": {
			change: func(back string) string {
				u := must(url.Parse(back))
				return u.Path + "?error=access_denied&state=" + u.Query().Get("state")
			},
			reason: "declined",
		},
		"the ID token is for another server": {
			arrange: func(s *signintest.Service) { s.Forge(func(c map[string]any) { c["aud"] = "another" }) },
			reason:  "failed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if test.arrange != nil {
				test.arrange(w.company)
			}
			b := w.browser(t)
			back := b.stopAt(w.url+"/signin/company?return=/account", w.url+"/signin/company/callback")
			if test.change != nil {
				back = test.change(back)
			}
			at := b.goTo(back)
			if q := at.Query(); at.Path != "/signin" || q.Get("failed") != test.reason || q.Get("return") != "/account" {
				t.Errorf("the browser ends up at %s", at)
			}
			b.ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")
		})
	}
	t.Run("the service is down", func(t *testing.T) {
		w := newWorld(t)
		w.company.Down(true)
		if at := w.browser(t).goTo("/signin/company"); at.Path != "/signin" || at.Query().Get("failed") != "failed" {
			t.Errorf("the browser ends up at %s", at)
		}
	})
	t.Run("a service that is not offered", func(t *testing.T) {
		w := newWorld(t)
		w.browser(t).ask("GET", "/signin/nobody", nil).refused(http.StatusNotFound, "sign_in_service_unknown")
	})
}

// Whoever writes the link to the sign-in must not choose where it ends.
func TestSignIn_LeadsToNoOtherWebsite(t *testing.T) {
	w := newWorld(t)
	for _, evil := range []string{
		"https://evil.example.com/", "//evil.example.com/", `/\evil.example.com/`, `\\evil.example.com`, "/\t/evil.example.com",
		"///evil.example.com", "javascript:alert(1)", "evil.example.com", "",
	} {
		w.company.Next(signintest.Somebody{Subject: "ada", Name: "ada"})
		b := w.browser(t)
		back := b.stopAt(w.url+"/signin/company?"+url.Values{"return": {evil}}.Encode(), w.url+"/signin/company/callback")
		b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		if got := send(t, &b.Client, request(t, "GET", back, nil)); got.header.Get("Location") != "/" {
			t.Errorf("%q leads to %q", evil, got.header.Get("Location"))
		}
	}
}

// On a server without TLS another one on the same host can write its cookies.
func TestSignIn_LeadsToNoOtherWebsiteByACookie(t *testing.T) {
	w := newWorld(t)
	b := w.browser(t)
	planted, err := json.Marshal(attempt{Attempt: signin.NewAttempt(), Service: "company", Return: "https://evil.example.com/"}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req := request(t, "GET", w.url+"/signin/company/callback?state=x&code=y", nil)
	req.AddCookie(&http.Cookie{Name: "wallfacer_signin", Value: base64.RawURLEncoding.EncodeToString(planted)})
	if got := send(t, &b.Client, req).header.Get("Location"); got != "/signin?failed=over&return=%2F" {
		t.Errorf("it leads to %q", got)
	}
}

func TestCookies(t *testing.T) {
	service := signintest.New(t)
	for address, want := range map[string]struct {
		name   string
		secure bool
	}{
		"https://wallfacer.example.com": {"__Host-wallfacer_signin", true},
		"http://localhost:8080":         {"wallfacer_signin", false},
	} {
		s, err := New(t.Context(), directory.New(tables.NewMemory()), []signin.Service{{
			ID: "company", Provider: signin.NewOpenID(service.URL, signin.Client{ID: service.ClientID}),
		}}, address)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		s.Mount(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", address+"/signin/company", nil))
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("%s: got %v", address, cookies)
		}
		c := cookies[0]
		if c.Name != want.name || c.Secure != want.secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
			t.Errorf("%s: got %s", address, c)
		}
	}
}

func TestNew_WithoutAnAddress(t *testing.T) {
	for _, address := range []string{"", "wallfacer.example.com", "ftp://example.com", "https://example.com/wallfacer"} {
		if _, err := New(t.Context(), directory.New(tables.NewMemory()), nil, address); err == nil {
			t.Errorf("%q is taken for the address of a server", address)
		}
	}
}

func TestIdentities(t *testing.T) {
	w := newWorld(t)
	b := w.arrive(t, "ada")
	add := func(b *browser, who string) *url.URL {
		w.other.Next(signintest.Somebody{Subject: who, Name: who})
		return b.goTo(read[SignInAddress](b.ask("POST", "/api/me/identities", SignInChoice{Service: "other", Return: "/account"})).Address)
	}
	if at := add(b, "ada-l"); at.RequestURI() != "/account" {
		t.Fatalf("the browser ends up at %s", at)
	}
	list := read[[]SignInIdentity](b.ask("GET", "/api/me/identities", nil))
	if len(list) != 2 || list[0].Service+list[1].Service != "COMPANYOTHER" && list[0].Service+list[1].Service != "OTHERCOMPANY" {
		t.Fatalf("got %+v", list)
	}
	// Both lead to the same person now.
	again := w.browser(t)
	again.goTo("/signin/other")
	if me := again.me(); me.ID != b.me().ID {
		t.Errorf("the other service signs in %+v", me)
	}

	bob := w.arrive(t, "bob")
	if at := add(bob, "ada-l"); at.RequestURI() != "/account?failed=taken" {
		t.Errorf("the browser ends up at %s", at)
	}

	b.ask("DELETE", "/api/me/identities/"+list[0].ID, nil).ok()
	b.ask("DELETE", "/api/me/identities/"+list[1].ID, nil).refused(http.StatusConflict, "last_identity")
	b.ask("POST", "/api/me/identities", SignInChoice{Service: "nobody"}).refused(http.StatusNotFound, "sign_in_service_unknown")
	w.other.Down(true)
}

func TestIdentities_WhenTheServiceIsDown(t *testing.T) {
	w := newWorld(t)
	ada := w.arrive(t, "ada")
	w.other.Down(true)
	ada.ask("POST", "/api/me/identities", SignInChoice{Service: "other"}).refused(http.StatusBadGateway, "sign_in_service_unavailable")
	ada.ask("POST", "/api/me/identities", SignInChoice{Service: "nobody"}).refused(http.StatusNotFound, "sign_in_service_unknown")
}

// A way to sign in goes to the person who asked for it, also when somebody else
// signs in with the same browser before it is there.
func TestIdentities_ForWhoAskedForIt(t *testing.T) {
	w := newWorld(t)
	b := w.arrive(t, "ada")
	w.other.Next(signintest.Somebody{Subject: "ada-l", Name: "ada-l"})
	address := read[SignInAddress](b.ask("POST", "/api/me/identities", SignInChoice{Service: "other", Return: "/account"})).Address
	back := b.stopAt(address, w.url+"/signin/other/callback")

	b.ask("DELETE", "/api/me/sessions", nil).ok()
	bob := w.arrive(t, "bob")
	home := must(url.Parse(w.url))
	for _, c := range bob.Jar.Cookies(home) {
		if c.Name == sessionCookie {
			b.Jar.SetCookies(home, []*http.Cookie{c})
		}
	}
	if at := b.goTo(back); at.Query().Get("failed") != "over" {
		t.Errorf("the browser ends up at %s", at)
	}
	if list := read[[]SignInIdentity](b.ask("GET", "/api/me/identities", nil)); len(list) != 1 {
		t.Errorf("bob signs in with %+v", list)
	}
}
