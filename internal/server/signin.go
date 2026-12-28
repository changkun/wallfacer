// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/signin"
)

// A SignInService is a way to sign in to this server.
//
//ts:export
type SignInService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// A SignInFailure is why the browser came back from a service without being
// signed in. The page it comes back to has it as ?failed=.
//
//ts:export
type SignInFailure string

// The reasons that a person can do something about.
const (
	signInDeclined SignInFailure = "declined" // they called it off
	signInOver     SignInFailure = "over"     // too late, a second time, or in another browser
	signInFailed   SignInFailure = "failed"   // the service or this server had a fault
	signInTaken    SignInFailure = "taken"    // somebody else signs in with it
)

func (s *Server) listServices(w http.ResponseWriter, _ *http.Request) {
	list := []SignInService{}
	for _, v := range s.services {
		list = append(list, SignInService{ID: v.ID, Name: v.Name})
	}
	reply.JSON(w, http.StatusOK, list)
}

// attempt is a sign-in while the browser is at a service.
type attempt struct {
	signin.Attempt
	Service string
	Return  string // address of the page to come back to
	Person  string // who adds a way to sign in, or empty for a sign-in
}

// attemptLife is how long somebody can take at a service.
const attemptLife = 10 * time.Minute

// leaveForService sends the browser to a service to sign in.
func (s *Server) leaveForService(w http.ResponseWriter, r *http.Request) {
	service, ok := s.service(r.PathValue("service"))
	if !ok {
		failServiceUnknown.Answer(w, r, nil)
		return
	}
	back := localPage(r.URL.Query().Get("return"))
	address, err := s.begin(w, r, service, attempt{Return: back})
	if err != nil {
		slog.WarnContext(r.Context(), "sign-in: a service cannot be reached", "service", service.ID, "error", err)
		http.Redirect(w, r, withFailure(signInPage(back), signInFailed), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, address, http.StatusSeeOther)
}

// begin keeps an attempt in the browser and returns the address of the service
// that it goes to.
func (s *Server) begin(w http.ResponseWriter, r *http.Request, service signin.Service, a attempt) (string, error) {
	a.Attempt, a.Service = signin.NewAttempt(), service.ID
	address, err := service.Address(r.Context(), a.Attempt)
	if err != nil {
		return "", err
	}
	text, err := json.Marshal(a, jsonopt.Write)
	if err != nil {
		return "", err
	}
	s.setCookie(w, attemptCookie, base64.RawURLEncoding.EncodeToString(text), attemptLife)
	return address, nil
}

// comeBack ends a sign-in when the browser returns from a service.
func (s *Server) comeBack(w http.ResponseWriter, r *http.Request) {
	a, ok := s.takeAttempt(w, r)
	service, known := s.service(a.Service)
	if !ok || !known || a.Service != r.PathValue("service") {
		http.Redirect(w, r, withFailure(signInPage("/"), signInOver), http.StatusSeeOther)
		return
	}
	who, err := service.Finish(r.Context(), a.Attempt, r.URL.Query())
	if err == nil {
		err = s.admit(w, r, a, who)
	}
	if err == nil {
		http.Redirect(w, r, a.Return, http.StatusSeeOther)
		return
	}
	reason := reasonOf(err)
	if reason == signInFailed {
		slog.ErrorContext(r.Context(), "sign-in: it did not go through", "service", service.ID, "error", err)
	}
	page := signInPage(a.Return)
	if a.Person != "" {
		page = a.Return
	}
	http.Redirect(w, r, withFailure(page, reason), http.StatusSeeOther)
}

func reasonOf(err error) SignInFailure {
	switch {
	case errors.Is(err, signin.ErrDeclined):
		return signInDeclined
	case errors.Is(err, signin.ErrForeign), errors.Is(err, directory.ErrNotFound):
		return signInOver
	case errors.Is(err, directory.ErrIdentityTaken):
		return signInTaken
	}
	return signInFailed
}

// admit signs in who a service named, or gives a person who is signed in
// another way to do so.
func (s *Server) admit(w http.ResponseWriter, r *http.Request, a attempt, who signin.Identity) error {
	if a.Person != "" {
		// Somebody else can have signed in here meanwhile.
		person, err := s.signedIn(r)
		if err != nil {
			return err
		}
		if person.ID != a.Person {
			return signin.ErrForeign
		}
		return s.dir.AddIdentity(r.Context(), person.ID, a.Service, who)
	}
	secret, err := s.dir.SignIn(r.Context(), a.Service, who)
	if err != nil {
		return err
	}
	if before := s.cookie(r, sessionCookie); before != "" {
		if err := s.dir.SignOut(r.Context(), before); err != nil {
			return err
		}
	}
	s.setCookie(w, sessionCookie, secret, directory.SessionLife)
	return nil
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if err := s.dir.SignOut(r.Context(), s.cookie(r, sessionCookie)); err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// signedIn returns who asks, or directory.ErrNotFound.
func (s *Server) signedIn(r *http.Request) (directory.Person, error) {
	secret := s.cookie(r, sessionCookie)
	if secret == "" {
		return directory.Person{}, directory.ErrNotFound
	}
	return s.dir.Session(r.Context(), secret)
}

// takeAttempt returns the attempt that the browser holds, and removes it there.
// The same answer of a service, sent a second time, then finds none. Without TLS
// another server on the same host can write the cookie, so where it leads is
// checked again.
func (s *Server) takeAttempt(w http.ResponseWriter, r *http.Request) (a attempt, ok bool) {
	text, err := base64.RawURLEncoding.DecodeString(s.cookie(r, attemptCookie))
	if err != nil || len(text) == 0 {
		return attempt{}, false
	}
	s.setCookie(w, attemptCookie, "", -1)
	if err := json.Unmarshal(text, &a, jsonopt.Read); err != nil {
		return attempt{}, false
	}
	a.Return = localPage(a.Return)
	return a, true
}

const (
	sessionCookie = "wallfacer_session"
	attemptCookie = "wallfacer_signin"
)

// cookieName returns the name of a cookie as the browser has it. Over TLS the
// prefix keeps another server under the same domain from setting it.
func (s *Server) cookieName(name string) string {
	if s.secure {
		return "__Host-" + name
	}
	return name
}

func (s *Server) cookie(r *http.Request, name string) string {
	c, err := r.Cookie(s.cookieName(name))
	if err != nil {
		return ""
	}
	return c.Value
}

// setCookie gives the browser a cookie for some time, or takes it away when life
// is negative. Lax lets it come along when a service sends the browser back, and
// when somebody follows a link.
func (s *Server) setCookie(w http.ResponseWriter, name, value string, life time.Duration) {
	age := -1
	if life > 0 {
		age = int(life.Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(name), Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

// signInPage is the address of the page to sign in, which leads on to back.
func signInPage(back string) string {
	return "/signin?" + url.Values{"return": {back}}.Encode()
}

// withFailure adds to the address of a page why the browser is there.
func withFailure(page string, why SignInFailure) string {
	path, query, _ := strings.Cut(page, "?")
	q, err := url.ParseQuery(query)
	if err != nil {
		q = url.Values{}
	}
	q.Set("failed", string(why))
	return path + "?" + q.Encode()
}

// localPage returns the address of a page of this server, or that of the first
// one for any other. The address comes from a link that anybody can write, and
// must not lead a person who has just signed in to a website that asks for more.
func localPage(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(address, "/") ||
		strings.HasPrefix(address, "//") || strings.Contains(address, `\`) {
		return "/"
	}
	return address
}
