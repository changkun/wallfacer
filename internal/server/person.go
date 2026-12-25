// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"log/slog"
	"net/http"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// A Profile is who is signed in, and where they belong.
//
//ts:export
type Profile struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Email         string              `json:"email,omitempty"`
	Picture       string              `json:"picture,omitempty"`
	Organizations []OrganizationPlace `json:"organizations"`
	// Open is the slug of the organization they had open last. It is empty when
	// they belong to none.
	Open string `json:"open"`
}

// An OrganizationPlace is an organization as one of its members sees it.
//
//ts:export
type OrganizationPlace struct {
	// Slug names it in addresses and never changes.
	Slug string         `json:"slug"`
	Name string         `json:"name"`
	Role directory.Role `json:"role"`
}

func (s *Server) showProfile(w http.ResponseWriter, r *http.Request, who directory.Person) {
	places, err := s.dir.Organizations(r.Context(), who.ID)
	if err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	p := Profile{ID: who.ID, Name: who.Name, Email: who.Email, Picture: who.Picture, Organizations: []OrganizationPlace{}}
	for _, place := range places {
		// They can have been removed from the one they had open.
		if place.ID == who.Org || p.Open == "" {
			p.Open = place.Slug
		}
		p.Organizations = append(p.Organizations, OrganizationPlace{Slug: place.Slug, Name: place.Name, Role: place.Role})
	}
	// The session was used, so the browser keeps its cookie as long again.
	s.setCookie(w, sessionCookie, s.cookie(r, sessionCookie), directory.SessionLife)
	httpjson.Write(w, http.StatusOK, p)
}

// A NamePatch gives a person or an organization another name.
//
//ts:export
type NamePatch struct {
	Name string `json:"name"`
}

func (s *Server) rename(w http.ResponseWriter, r *http.Request, who directory.Person) {
	patch, ok := failure.Decode[NamePatch](w, r)
	if !ok {
		return
	}
	done(w, r, s.dir.Rename(r.Context(), who.ID, patch.Name))
}

// An OrganizationChoice names an organization by its slug.
//
//ts:export
type OrganizationChoice struct {
	Organization string `json:"organization"`
}

func (s *Server) openOrganization(w http.ResponseWriter, r *http.Request, who directory.Person) {
	choice, ok := failure.Decode[OrganizationChoice](w, r)
	if !ok {
		return
	}
	done(w, r, s.dir.Open(r.Context(), who.ID, choice.Organization))
}

func (s *Server) signOutEverywhere(w http.ResponseWriter, r *http.Request, who directory.Person) {
	if err := s.dir.SignOutEverywhere(r.Context(), who.ID); err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// A SignInIdentity is one way in which a person signs in.
//
//ts:export
type SignInIdentity struct {
	ID string `json:"id"`
	// Service is the name of the service, as its button has it.
	Service string    `json:"service"`
	Name    string    `json:"name,omitempty"`
	Email   string    `json:"email,omitempty"`
	Added   time.Time `json:"added"`
}

func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request, who directory.Person) {
	all, err := s.dir.Identities(r.Context(), who.ID)
	if err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	list := []SignInIdentity{}
	for _, i := range all {
		name := i.Service // of one that was turned off since
		if service, ok := s.service(i.Service); ok {
			name = service.Name
		}
		list = append(list, SignInIdentity{ID: i.ID, Service: name, Name: i.Name, Email: i.Email, Added: i.Added})
	}
	httpjson.Write(w, http.StatusOK, list)
}

// A SignInChoice names a sign-in service by its id, and the page to come back
// to.
//
//ts:export
type SignInChoice struct {
	Service string `json:"service"`
	Return  string `json:"return"`
}

// A SignInAddress is where the browser goes to sign in.
//
//ts:export
type SignInAddress struct {
	Address string `json:"address"`
}

// addIdentity begins to add a way to sign in. It is a request of its own and not
// a link, so that no other website can begin it.
func (s *Server) addIdentity(w http.ResponseWriter, r *http.Request, who directory.Person) {
	choice, ok := failure.Decode[SignInChoice](w, r)
	if !ok {
		return
	}
	service, ok := s.service(choice.Service)
	if !ok {
		failServiceUnknown.Answer(w, r, nil)
		return
	}
	address, err := s.begin(w, r, service, attempt{Return: localPage(choice.Return), Person: who.ID})
	if err != nil {
		slog.WarnContext(r.Context(), "sign-in: a service cannot be reached", "service", service.ID, "error", err)
		failServiceUnavailable.AnswerStranger(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, SignInAddress{Address: address})
}

func (s *Server) removeIdentity(w http.ResponseWriter, r *http.Request, who directory.Person) {
	done(w, r, s.dir.RemoveIdentity(r.Context(), who.ID, r.PathValue("id")))
}

// done answers a request that changed something and has nothing to show.
func done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
