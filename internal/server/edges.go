// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// askToJoin lets a computer ask to join. Nobody knows it yet, and it gets
// nothing before a person confirms its code.
func (s *Server) askToJoin(w http.ResponseWriter, r *http.Request) {
	body, ok := failure.Decode[joining.Request](w, r)
	if !ok {
		return
	}
	code, secret, err := s.dir.AskToJoin(r.Context(), body.Name)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	httpjson.Write(w, http.StatusCreated, joining.Offer{
		Code: code, Address: s.base + "/connect?" + url.Values{"code": {code}}.Encode(), Secret: secret,
		Seconds: int(directory.JoinLife / time.Second),
	})
}

func (s *Server) fetchToken(w http.ResponseWriter, r *http.Request) {
	body, ok := failure.Decode[joining.Claim](w, r)
	if !ok {
		return
	}
	token, joined, err := s.dir.FetchToken(r.Context(), body.Secret)
	if errors.Is(err, directory.ErrNotConfirmed) {
		httpjson.Write(w, http.StatusOK, joining.Grant{})
		return
	}
	if err != nil {
		refuse(w, r, err, failJoinOver)
		return
	}
	httpjson.Write(w, http.StatusOK, joining.Grant{Token: token, Account: accountOf(joined)})
}

func accountOf(e directory.Edge) joining.Account {
	return joining.Account{ID: e.ID, Computer: e.Name, PersonID: e.Person.ID, Person: e.Person.Name, Organization: e.Org.Name, OrganizationID: e.Org.ID}
}

// edge returns the computer that sent a request, by the token in its header. The
// error is directory.ErrNotFound when it is none, or no longer one.
func (s *Server) edge(r *http.Request) (directory.Edge, error) {
	token, ok := auth.BearerToken(r.Header.Get("Authorization"))
	if !ok {
		return directory.Edge{}, directory.ErrNotFound
	}
	return s.dir.Edge(r.Context(), token)
}

func (s *Server) showEdge(w http.ResponseWriter, r *http.Request) {
	e, err := s.edge(r)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	httpjson.Write(w, http.StatusOK, accountOf(e))
}

// leaveAsEdge takes the computer that asks away, for a sign-out there.
func (s *Server) leaveAsEdge(w http.ResponseWriter, r *http.Request) {
	e, err := s.edge(r)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	done(w, r, s.dir.RemoveEdge(r.Context(), e.Person.ID, e.ID))
}

// A Computer is one on which a person runs Wallfacer.
//
//ts:export
type Computer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Organization is the name of the one it was joined to.
	Organization string    `json:"organization"`
	Created      time.Time `json:"created"`
	// Seen is when it last connected, to the hour.
	Seen time.Time `json:"seen"`
}

func (s *Server) listComputers(w http.ResponseWriter, r *http.Request, who directory.Person) {
	all, err := s.dir.Edges(r.Context(), who.ID)
	if err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	list := []Computer{}
	for _, e := range all {
		list = append(list, Computer{ID: e.ID, Name: e.Name, Organization: e.Org.Name, Created: e.Created, Seen: e.Seen})
	}
	httpjson.Write(w, http.StatusOK, list)
}

func (s *Server) removeComputer(w http.ResponseWriter, r *http.Request, who directory.Person) {
	done(w, r, s.dir.RemoveEdge(r.Context(), who.ID, r.PathValue("id")))
}

// A WaitingComputer is one whose code nobody has confirmed yet.
//
//ts:export
type WaitingComputer struct {
	Name string `json:"name"`
}

func (s *Server) showWaitingComputer(w http.ResponseWriter, r *http.Request, who directory.Person) {
	name, err := s.dir.Waiting(r.Context(), r.PathValue("code"))
	if err != nil {
		refuse(w, r, err, failCodeOver)
		return
	}
	s.codes.right(who.ID)
	httpjson.Write(w, http.StatusOK, WaitingComputer{Name: name})
}

func (s *Server) confirmComputer(w http.ResponseWriter, r *http.Request, who directory.Person) {
	choice, ok := failure.Decode[OrganizationChoice](w, r)
	if !ok {
		return
	}
	if err := s.dir.Confirm(r.Context(), who.ID, choice.Organization, r.PathValue("code")); err != nil {
		refuse(w, r, err, failCodeOver)
		return
	}
	s.codes.right(who.ID)
	w.WriteHeader(http.StatusNoContent)
}
