// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	// /login answers with this when a browser would not come back from the service.
	failRedirectSignInOff = failure.New(http.StatusServiceUnavailable, "redirect_sign_in_unavailable",
		"Sign-in cannot return to this page, because Wallfacer is not running on its usual port. Run “wallfacer auth login” in a terminal, or restart Wallfacer on that port.")
	failNoSignIn = failure.New(http.StatusServiceUnavailable, "sign_in_unavailable",
		"Sign-in is not available, because this server has no home folder.")
	failNotSignedOut = failure.New(http.StatusInternalServerError, "sign_out_failed",
		"You were not signed out.")
)

// accountRoutes answers the routes about the person who is signed in at Latere on this computer.
// The sign-in is of the computer and not of a browser: every page of this server has it, and so
// have the other programs of the person.
//
// Its zero value is a server without a sign-in.
type accountRoutes struct {
	keeper *login.Keeper   // nil where a sign-in has no place
	ctx    context.Context // ends with the server
	learn  func(*login.Person)
	code   codeSignIn
	// strayRedirect is set when the sign-in behind /login cannot end on this
	// server, and says why for a developer: the service returns the browser, with
	// the authorization code, to the configured address, and when that names a
	// port of another process the code reaches that one.
	strayRedirect map[string]any
}

// Login sends the browser to the page of the service, from which it comes back to Callback.
func (a *accountRoutes) Login(w http.ResponseWriter, r *http.Request) {
	switch {
	case a.keeper == nil:
		failNoSignIn.Answer(w, r, nil)
	case a.keeper.Who() != "": // meanwhile, by another page or another program
		http.Redirect(w, r, "/", http.StatusFound)
	case a.strayRedirect != nil:
		failRedirectSignInOff.AnswerWith(w, r, nil, a.strayRedirect)
	default:
		a.keeper.Begin(w, r, "")
	}
}

// Callback receives the browser from the page of the service.
func (a *accountRoutes) Callback(w http.ResponseWriter, r *http.Request) {
	if a.keeper == nil {
		failNoSignIn.Answer(w, r, nil)
		return
	}
	a.keeper.Finish(w, r)
}

// signedOut answers a sign-out. The console sends the browser to Redirect.
//
//ts:export SignedOut
type signedOut struct {
	Redirect string `json:"redirect"`
}

// Logout signs this computer out (POST /logout), and answers with the page that signs the
// browser out at the service as well.
//
// It is no address to open, because a link on any website would then sign the whole
// computer out. A page of another site cannot send this request (see refuseForeignOrigin).
func (a *accountRoutes) Logout(w http.ResponseWriter, r *http.Request) {
	if a.keeper == nil {
		reply.JSON(w, http.StatusOK, signedOut{Redirect: "/"})
		return
	}
	switch err := a.keeper.End(r.Context()); {
	case errors.Is(err, login.ErrElsewhere):
		failSignInElsewhere.Answer(w, r, err)
		return
	case err != nil:
		failNotSignedOut.Answer(w, r, err)
		return
	}
	next := signedOut{Redirect: "/"}
	if a.strayRedirect == nil { // else the browser would come back to another program
		next.Redirect = a.keeper.EndIn(r)
	}
	reply.JSON(w, http.StatusOK, next)
}

// signedInAccount is who is signed in, as the console shows them.
//
//ts:export Account
type signedInAccount struct {
	Sub       string `json:"sub"`
	Email     string `json:"email"`
	Name      string `json:"name"`       // empty when the sign-in service did not say it
	AvatarURL string `json:"avatar_url"` // empty when there is no picture
	Initials  string `json:"initials"`
}

// AuthMe returns the person who is signed in, and 204 No Content when nobody is.
func (a *accountRoutes) AuthMe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if a.keeper == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	a.keeper.ForgetSession(w)
	person, err := a.keeper.Person(r.Context())
	if err != nil && !errors.Is(err, login.ErrNone) {
		// What is not known is left out of the answer, and the service is asked again soon.
		logger.Main.DebugContext(r.Context(), "who is signed in at Latere is not known in full", "error", err)
	}
	if person == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	a.learn(person) // so that the page that asks for the organizations next has theirs
	reply.JSON(w, http.StatusOK, signedInAccount{
		Sub: person.Sub, Email: person.Email, Name: person.Name, AvatarURL: person.AvatarURL, Initials: person.Initials,
	})
}
