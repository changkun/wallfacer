// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/signin/signintest"
)

// A world is the server of `wallfacer web` with two services to sign in with.
type world struct {
	url            string
	company, other *signintest.Service
	kept           storage
}

// console is a build of the frontend with nothing but its page.
var console = fstest.MapFS{"frontend/dist/index.html": {Data: []byte("<!doctype html><head></head><body>a page</body>")}}

func newWorld(t *testing.T) *world {
	t.Helper()
	front := httptest.NewUnstartedServer(nil)
	w := worldAt(t, front.Listener.Addr().String(), inMemory())
	var err error
	if front.Config.Handler, err = w.routes(t.Context()); err != nil {
		t.Fatal(err)
	}
	front.Start()
	t.Cleanup(front.Close)
	return w
}

// worldAt returns a world with no server at its address yet.
func worldAt(t *testing.T, addr string, kept storage) *world {
	t.Helper()
	return &world{url: "http://" + addr, company: signintest.New(t), other: signintest.New(t), kept: kept}
}

func (w *world) routes(ctx context.Context) (http.Handler, error) {
	var services []signin.Service
	for id, service := range map[string]*signintest.Service{"company": w.company, "other": w.other} {
		services = append(services, signin.Service{ID: id, Name: strings.ToUpper(id), Provider: signin.NewOpenID(service.URL, signin.Client{
			ID: service.ClientID, Secret: service.Secret, Callback: signin.CallbackAddress(w.url, id),
		})})
	}
	return newMux(ctx, slog.New(slog.DiscardHandler), signIn{services, w.url}, w.kept, "v1.2.3", console)
}

// A browser keeps cookies, follows redirects, and says where a request comes
// from.
type browser struct {
	http.Client
	t    *testing.T
	base string
}

func (w *world) browser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{Jar: jar, t: t, base: w.url}
}

// goTo opens an address and returns the one that the browser ends up at.
func (b *browser) goTo(address string) *url.URL {
	b.t.Helper()
	if strings.HasPrefix(address, "/") {
		address = b.base + address
	}
	resp, err := b.Get(address)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.Request.URL
}

// stopAt follows redirects until an address begins with prefix, and returns it
// without opening it.
func (b *browser) stopAt(address, prefix string) string {
	b.t.Helper()
	b.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if strings.HasPrefix(r.URL.String(), prefix) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	defer func() { b.CheckRedirect = nil }()
	resp, err := b.Get(address)
	if err != nil {
		b.t.Fatal(err)
	}
	_ = resp.Body.Close()
	next, err := resp.Location()
	if err != nil {
		b.t.Fatalf("no redirect to %s, but %s from %s", prefix, resp.Status, resp.Request.URL)
	}
	return next.String()
}

// An answer is that of the server to one request.
type answer struct {
	t      *testing.T
	what   string
	status int
	header http.Header
	body   []byte
}

func (b *browser) ask(method, path string, body any) answer {
	b.t.Helper()
	return b.askFrom(b.base, method, path, body)
}

// askFrom sends a request as a page of another website would.
func (b *browser) askFrom(origin, method, path string, body any) answer {
	b.t.Helper()
	req := request(b.t, method, b.base+path, body)
	req.Header.Set("Origin", origin)
	return send(b.t, &b.Client, req)
}

func request(t *testing.T, method, address string, body any) *http.Request {
	t.Helper()
	var text []byte
	if body != nil {
		var err error
		if text, err = json.Marshal(body, jsonopt.Write); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), method, address, bytes.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func send(t *testing.T, client *http.Client, req *http.Request) answer {
	t.Helper()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return answer{t: t, what: req.Method + " " + req.URL.Path, status: resp.StatusCode, header: resp.Header, body: got}
}

// ok expects the request to go through.
func (a answer) ok() answer {
	a.t.Helper()
	if a.status >= 300 {
		a.t.Fatalf("%s: %d %s", a.what, a.status, a.body)
	}
	return a
}

// refused expects a failure by its status and code, with a sentence.
func (a answer) refused(status int, code string) {
	a.t.Helper()
	var e struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal(a.body, &e, jsonopt.Read); err != nil {
		a.t.Fatalf("%s: %d %s: %v", a.what, a.status, a.body, err)
	}
	if a.status != status || e.Error.Code != code || e.Error.Message == "" {
		a.t.Errorf("%s: %d %s, want %d %s", a.what, a.status, a.body, status, code)
	}
}

func read[T any](a answer) (v T) {
	a.t.Helper()
	if err := json.Unmarshal(a.ok().body, &v, jsonopt.Read); err != nil {
		a.t.Fatalf("%s: %s: %v", a.what, a.body, err)
	}
	return v
}

// arrive returns a browser in which somebody has signed in.
func (w *world) arrive(t *testing.T, name string) *browser {
	t.Helper()
	b := w.browser(t)
	w.company.Next(signintest.Somebody{Subject: name, Name: name, Email: name + "@example.com"})
	if at := b.goTo("/signin/company"); at.Path != "/" {
		t.Fatalf("%s ends up at %s", name, at)
	}
	return b
}

func (b *browser) me() Profile {
	b.t.Helper()
	return read[Profile](b.ask("GET", "/api/me/profile", nil))
}
