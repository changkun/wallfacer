// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package login

import (
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/logger"
)

// Begin sends the browser to the page where the person signs in, from which it comes back to
// [Keeper.Finish]. The parameter return_to is the page of this server to go on to. For whom the
// sign-in is, see [Keeper.Code].
func (k *Keeper) Begin(w http.ResponseWriter, r *http.Request, organization string) {
	asked := r.Clone(r.Context())
	parameters := signInFor(organization)
	parameters.Set("return_to", r.URL.Query().Get("return_to"))
	asked.URL.RawQuery = parameters.Encode()
	k.client.HandleLogin(w, asked)
}

// Finish receives the browser with what the service gave it, signs this computer in and sends
// the browser on. The page it goes to has the reason in auth_error when that did not work.
func (k *Keeper) Finish(w http.ResponseWriter, r *http.Request) {
	// The library checks what the service answers, and leaves a session in a cookie. Such a
	// session would be a second copy of the sign-in, and it goes into the file instead.
	answer := held{header: http.Header{}, status: http.StatusOK}
	k.client.HandleCallback(&answer, r)
	session := k.session((&http.Response{Header: answer.header}).Cookies())
	if session != nil {
		err := k.save(r.Context(), &oauth2.Token{AccessToken: session.AccessToken, RefreshToken: session.RefreshToken, Expiry: session.Expiry})
		if err != nil {
			logger.Main.WarnContext(r.Context(), "somebody has signed in at Latere, and the sign-in could not be saved", "error", err)
			answer.header.Set("Location", "/?auth_error="+url.QueryEscape("not_saved"))
		}
	}
	answer.header["Set-Cookie"] = k.withoutSession(answer.header["Set-Cookie"])
	for name, values := range answer.header {
		w.Header()[name] = append(w.Header()[name], values...)
	}
	k.ForgetSession(w)
	w.WriteHeader(answer.status)
	_, _ = w.Write(answer.body) // a browser that is gone needs none
}

// session returns what the library has left for the browser, or nil when nobody has signed in.
func (k *Keeper) session(cookies []*http.Cookie) *oidc.Session {
	r := &http.Request{Header: http.Header{}}
	for _, c := range cookies {
		if c.MaxAge >= 0 {
			r.AddCookie(c)
		}
	}
	session, err := k.client.GetSession(r)
	if err != nil { // there is none
		return nil
	}
	return session
}

func (k *Keeper) withoutSession(cookies []string) []string {
	var others []string
	for _, line := range cookies {
		name, _, _ := strings.Cut(line, "=")
		if !strings.HasSuffix(name, strings.TrimPrefix(k.sessionCookie(), "__Host-")) {
			others = append(others, line)
		}
	}
	return others
}

func (k *Keeper) sessionCookie() string {
	if k.config.CookieName != "" {
		return k.config.CookieName
	}
	return oidc.SessionCookieName
}

// ForgetSession deletes the cookie in which an earlier Wallfacer had the sign-in of a browser.
func (k *Keeper) ForgetSession(w http.ResponseWriter) { k.client.ClearSession(w) }

// EndIn is the page of the service where a browser signs out there as well. From it the browser
// comes back to the address to which it returns from a sign-in.
func (k *Keeper) EndIn(r *http.Request) string {
	answer := held{header: http.Header{}}
	k.client.HandleLogout(&answer, r)
	return answer.header.Get("Location")
}

// held is an answer that is not sent yet.
type held struct {
	header http.Header
	status int
	body   []byte
}

func (h *held) Header() http.Header         { return h.header }
func (h *held) WriteHeader(status int)      { h.status = status }
func (h *held) Write(b []byte) (int, error) { h.body = append(h.body, b...); return len(b), nil }
