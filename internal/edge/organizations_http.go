// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failServerAddress = failure.New(http.StatusUnprocessableEntity, "server_address_invalid",
		"Enter a server address such as https://wallfacer.example.com.")
	failServerNoSignIn = failure.New(http.StatusConflict, "server_without_sign_in",
		"This server has no sign-in, so the computer cannot be confirmed there. Check the address, or ask its administrator to set up a sign-in.")
	failServerAway = failure.New(http.StatusBadGateway, "server_unreachable",
		"The server is not responding. Check the address and your connection.")
	failOrganizationKept = failure.New(http.StatusInternalServerError, "organization_not_left",
		"Leaving the organization failed.")
	failSwitchKept = failure.New(http.StatusInternalServerError, "servers_not_switched",
		"The setting was not saved.")
)

// connectionState is what a person has to know about the connection to a server.
//
//ts:export ConnectionState
type connectionState string

const (
	connectionOff       connectionState = "off"        // the person has switched all of them off
	connectionSignedOut connectionState = "signed-out" // there is nothing to show the server
	connectionRefused   connectionState = "refused"    // the server does not take what it is shown
	connectionBegins    connectionState = "connecting"
	connectionStands    connectionState = "connected"
)

func (o *organization) state(on bool) connectionState {
	switch {
	case !on:
		return connectionOff
	case o.connector.Connected():
		return connectionStands
	case !o.signedIn():
		return connectionSignedOut
	case o.refused(), o.connector.AuthRejected():
		return connectionRefused
	}
	return connectionBegins
}

// organizationHere is an organization that this computer has joined.
//
//ts:export OrganizationHere
type organizationHere struct {
	ID       string          `json:"id"` // names it in the workspaces
	Name     string          `json:"name"`
	Server   string          `json:"server"` // its address
	PersonID string          `json:"person_id"`
	Person   string          `json:"person"`
	Computer string          `json:"computer"` // what the server calls this one
	State    connectionState `json:"state"`
}

// organizationsHere is what this computer shares work with.
//
//ts:export OrganizationsHere
type organizationsHere struct {
	On            bool               `json:"on"` // it may connect to them
	Organizations []organizationHere `json:"organizations"`
	// Latere are those at latere.ai. They need no connection.
	Latere []organizationAtLatere `json:"latere"`
	// Comments is the state of the server that whoever runs Wallfacer has named for the
	// comments on specs. It is empty without one, and while an organization is joined.
	Comments connectionState `json:"comments,omitzero"`
	// CommentsIn are the IDs of the workspaces whose comments that server has.
	CommentsIn []string `json:"comments_in"`
	// Computer is the name that a server is told.
	Computer string      `json:"computer"`
	Joining  *joiningNow `json:"joining,omitzero"`
}

func (o *organizations) here() organizationsHere {
	on := o.on.is()
	here := organizationsHere{On: on, Organizations: []organizationHere{}, CommentsIn: []string{}, Computer: client.ComputerName(), Joining: o.attempt.state()}
	var workspaces []workspace.Workspace
	if o.links != nil {
		var err error
		if workspaces, err = o.links.workspaces.ListWorkspaces(); err != nil {
			logger.Main.Warn("to which organizations the workspaces belong is not known", "error", err)
		}
	}
	here.Latere = o.latere.list(workspaces)
	for _, one := range all(&o.joined) {
		here.Organizations = append(here.Organizations, organizationHere{
			ID: one.Key(), Name: cmp.Or(one.Organization, string(one.Server)), Server: string(one.Server),
			PersonID: one.PersonID, Person: one.Person, Computer: one.Computer, State: one.state(on),
		})
	}
	if c := o.commented.Load(); c != nil {
		here.Comments = c.state(on)
		for _, ws := range workspaces {
			if o.commentsOn(ws.Organization) {
				here.CommentsIn = append(here.CommentsIn, ws.ID)
			}
		}
	}
	return here
}

// ListOrganizations returns the organizations that this computer has joined, with how each is
// connected and how far it is in joining another one.
func (e *Edge) ListOrganizations(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	reply.JSON(w, http.StatusOK, e.organizations.here())
}

// JoinOrganization asks a server for a code, which a person confirms on a page there. This
// computer joins then, and ListOrganizations tells how far that is.
func (e *Edge) JoinOrganization(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Server string `json:"server"`
	}](w, r)
	if !ok {
		return
	}
	address, err := joining.ServerAddress(req.Server)
	if err != nil {
		failServerAddress.Answer(w, r, err)
		return
	}
	err = e.organizations.ask(r.Context(), client.Server(address))
	refusal, isRefusal := errors.AsType[*client.Refusal](err)
	switch {
	case errors.Is(err, client.ErrNoSignIn):
		failServerNoSignIn.Answer(w, r, err)
	case isRefusal && refusal.Status < http.StatusInternalServerError:
		httpjson.WriteError(w, refusal.Status, httpjson.Error{Code: refusal.Code, Message: refusal.Message})
	case err != nil:
		failServerAway.Answer(w, r, err)
	default:
		reply.JSON(w, http.StatusAccepted, e.organizations.here())
	}
}

// StopJoining gives up joining, or forgets why it has failed.
func (e *Edge) StopJoining(w http.ResponseWriter, _ *http.Request) {
	e.organizations.attempt.giveUp()
	reply.JSON(w, http.StatusOK, e.organizations.here())
}

//ts:export OrganizationLeft
type organizationLeft struct {
	Told bool `json:"told"` // the server knows it
}

// LeaveOrganization has this computer leave an organization. Its workspaces stay here.
func (e *Edge) LeaveOrganization(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("organization")
	joined := all(&e.organizations.joined)
	i := slices.IndexFunc(joined, func(one *organization) bool { return one.Key() == id })
	if i < 0 {
		reply.JSON(w, http.StatusOK, organizationLeft{Told: true}) // in another window or a terminal
		return
	}
	told, err := e.organizations.leave(r.Context(), joined[i].Membership)
	if err != nil {
		failOrganizationKept.Answer(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, organizationLeft{Told: told})
}

// SwitchOrganizations says whether this computer may connect to the servers of its
// organizations and to one for comments.
func (e *Edge) SwitchOrganizations(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		On bool `json:"on"`
	}](w, r)
	if !ok {
		return
	}
	if err := e.organizations.on.set(req.On); err != nil {
		failSwitchKept.Answer(w, r, err)
		return
	}
	e.core.TeamsChanged()
	reply.JSON(w, http.StatusOK, e.organizations.here())
}
