// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/server/directory"
)

func (s *Server) createOrganization(w http.ResponseWriter, r *http.Request, who directory.Person) {
	body, ok := failure.Decode[NamePatch](w, r)
	if !ok {
		return
	}
	o, err := s.dir.CreateOrganization(r.Context(), who.ID, body.Name)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	httpjson.Write(w, http.StatusCreated, OrganizationPlace{Slug: o.Slug, Name: o.Name, Role: directory.Owner})
}

func (s *Server) renameOrganization(w http.ResponseWriter, r *http.Request, who directory.Person) {
	body, ok := failure.Decode[NamePatch](w, r)
	if !ok {
		return
	}
	done(w, r, s.dir.RenameOrganization(r.Context(), who.ID, r.PathValue("org"), body.Name))
}

// An OrganizationMember is a person as the others in an organization see them.
//
//ts:export
type OrganizationMember struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Email   string         `json:"email,omitempty"`
	Picture string         `json:"picture,omitempty"`
	Role    directory.Role `json:"role"`
	Since   time.Time      `json:"since"`
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, who directory.Person) {
	all, err := s.dir.Members(r.Context(), who.ID, r.PathValue("org"))
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	list := []OrganizationMember{}
	for _, m := range all {
		list = append(list, OrganizationMember{
			ID: m.ID, Name: m.Name, Email: m.Email, Picture: m.Picture, Role: m.Role, Since: m.Since,
		})
	}
	httpjson.Write(w, http.StatusOK, list)
}

// A RolePatch gives a member another role.
//
//ts:export
type RolePatch struct {
	Role directory.Role `json:"role"`
}

func (s *Server) changeRole(w http.ResponseWriter, r *http.Request, who directory.Person) {
	patch, ok := failure.Decode[RolePatch](w, r)
	if !ok {
		return
	}
	if patch.Role != directory.Owner && patch.Role != directory.Plain {
		failRole.Answer(w, r, nil)
		return
	}
	org := r.PathValue("org")
	err := s.dir.SetRole(r.Context(), who.ID, org, r.PathValue("person"), patch.Role)
	if err == nil {
		s.haveRulesAsked(r.Context(), who.ID, org) // some of them are for owners
	}
	done(w, r, err)
}

// removeMember takes somebody out of an organization, or lets the person who
// asks leave it.
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, who directory.Person) {
	done(w, r, s.dir.RemoveMember(r.Context(), who.ID, r.PathValue("org"), r.PathValue("person")))
}

// An Invitation is a link that lets one person join an organization.
//
//ts:export
type Invitation struct {
	ID string `json:"id"`
	// Link is there once, in the answer to the request that made it.
	Link string `json:"link,omitempty"`
	// Organization is its name.
	Organization string    `json:"organization"`
	By           string    `json:"by"`
	Created      time.Time `json:"created"`
	Ends         time.Time `json:"ends"`
}

func invitationOf(i directory.Invitation) Invitation {
	return Invitation{ID: i.ID, Organization: i.To.Name, By: i.By, Created: i.Created, Ends: i.Ends}
}

func (s *Server) listInvitations(w http.ResponseWriter, r *http.Request, who directory.Person) {
	all, err := s.dir.Invitations(r.Context(), who.ID, r.PathValue("org"))
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	list := []Invitation{}
	for _, i := range all {
		list = append(list, invitationOf(i))
	}
	httpjson.Write(w, http.StatusOK, list)
}

func (s *Server) invite(w http.ResponseWriter, r *http.Request, who directory.Person) {
	made, secret, err := s.dir.Invite(r.Context(), who.ID, r.PathValue("org"))
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	answer := invitationOf(made)
	answer.Link = s.base + "/invite/" + secret
	httpjson.Write(w, http.StatusCreated, answer)
}

func (s *Server) withdrawInvitation(w http.ResponseWriter, r *http.Request, who directory.Person) {
	done(w, r, s.dir.Withdraw(r.Context(), who.ID, r.PathValue("org"), r.PathValue("id")))
}

func (s *Server) showInvitation(w http.ResponseWriter, r *http.Request, _ directory.Person) {
	found, err := s.dir.Invitation(r.Context(), r.PathValue("secret"))
	if err != nil {
		refuse(w, r, err, failInvitationOver)
		return
	}
	httpjson.Write(w, http.StatusOK, invitationOf(found))
}

func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request, who directory.Person) {
	o, err := s.dir.Accept(r.Context(), who.ID, r.PathValue("secret"))
	if err != nil {
		refuse(w, r, err, failInvitationOver)
		return
	}
	httpjson.Write(w, http.StatusOK, OrganizationChoice{Organization: o.Slug})
}
