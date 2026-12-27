// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"net/http"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// OrganizationRules are what an organization requires, and the computers that have to know
// it.
//
//ts:export
type OrganizationRules struct {
	// Number is that of the rules that the page shows. A change says which ones it is of.
	Number int64       `json:"number"`
	Rules  rules.Rules `json:"rules"`
	// Computers are all of the organization for an owner, and their own for others.
	Computers []RuledComputer `json:"computers"`
}

// A RuledComputer is one on which the rules hold.
//
//ts:export
type RuledComputer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Person string `json:"person"` // the name
	// Version is that of its Wallfacer. It is empty for one that has never asked for the
	// rules, because it is too old or has not connected since.
	Version string    `json:"version"`
	Current bool      `json:"current"` // it has the rules as they are
	Seen    time.Time `json:"seen"`    // to the hour
}

func (s *Server) showRules(w http.ResponseWriter, r *http.Request, who directory.Person) {
	org := r.PathValue("org")
	given, err := s.dir.Rules(r.Context(), who.ID, org)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	computers, err := s.dir.Computers(r.Context(), who.ID, org)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	answer := OrganizationRules{Number: given.Number, Rules: given.Rules, Computers: []RuledComputer{}}
	for _, e := range computers {
		answer.Computers = append(answer.Computers, RuledComputer{
			ID: e.ID, Name: e.Name, Person: e.Person.Name, Version: e.Version,
			Current: e.Version != "" && e.Holds == given.Number, Seen: e.Seen,
		})
	}
	httpjson.Write(w, http.StatusOK, answer)
}

// RulesChange is what an owner has made of the rules with a number.
//
//ts:export
type RulesChange struct {
	Number int64       `json:"number"`
	Rules  rules.Rules `json:"rules"`
}

func (s *Server) changeRules(w http.ResponseWriter, r *http.Request, who directory.Person) {
	body, ok := failure.Decode[RulesChange](w, r)
	if !ok {
		return
	}
	org := r.PathValue("org")
	err := s.dir.SetRules(r.Context(), who.ID, org, body.Number, body.Rules)
	if f, wrong := rules.Failure(err); wrong {
		f.Answer(w, r, err)
		return
	}
	if err == nil {
		s.haveRulesAsked(r.Context(), who.ID, org)
	}
	done(w, r, err)
}

// haveRulesAsked tells the computers of an organization that there can be other rules, or
// another owner. Those that it does not reach ask by themselves.
func (s *Server) haveRulesAsked(ctx context.Context, member, org string) {
	place, err := s.dir.Enter(ctx, member, org)
	if err != nil {
		return // whoever changed something has left at the same moment
	}
	s.board.each(func(seat *seat) {
		if seat.org == place.ID {
			seat.rules.call()
		}
	})
}

// giveRules answers a computer that says which rules it has with those that hold.
func (s *Server) giveRules(w http.ResponseWriter, r *http.Request) {
	e, err := s.edge(r)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	says, ok := failure.Decode[rules.Report](w, r)
	if !ok {
		return
	}
	if err := s.dir.Report(r.Context(), e, *says); err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	elsewhere, err := s.dir.Spend(r.Context(), e, *says)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	given, err := s.dir.Rules(r.Context(), e.Person.ID, e.Org.Slug)
	if err != nil {
		refuse(w, r, err, failTokenInvalid)
		return
	}
	given.Elsewhere = elsewhere
	httpjson.Write(w, http.StatusOK, given)
}

// OrganizationSpending is what the members of an organization have spent on work in its
// repositories, as far as their computers say it.
//
//ts:export
type OrganizationSpending struct {
	Month   string           `json:"month"`   // which it is now, in UTC
	Members []MemberSpending `json:"members"` // all for an owner, and only themselves for others
}

// MemberSpending is one amount for each month, and nothing of what it was spent on: an owner
// may be without access to the code.
//
//ts:export
type MemberSpending struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Months []rules.Spending `json:"months"` // the newest first
}

func (s *Server) showSpending(w http.ResponseWriter, r *http.Request, who directory.Person) {
	spenders, err := s.dir.Spenders(r.Context(), who.ID, r.PathValue("org"))
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	answer := OrganizationSpending{Month: rules.Month(time.Now()), Members: []MemberSpending{}}
	for _, m := range spenders {
		answer.Members = append(answer.Members, MemberSpending{ID: m.Person.ID, Name: m.Person.Name, Months: m.Months})
	}
	httpjson.Write(w, http.StatusOK, answer)
}
