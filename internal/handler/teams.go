// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	// failNoTeam is a workspace whose organization this computer has not joined.
	failNoTeam = newFailure(http.StatusConflict, "server_not_joined",
		"This workspace has no organization that this computer has joined. Choose its owner in the workspace settings, under Team.")
	failOrganizationUnknown = newFailure(http.StatusUnprocessableEntity, "organization_not_joined",
		"This organization is not available on this computer. Choose another one.")
	failOrganizationNeeded = newFailure(http.StatusConflict, "workspace_organization_needed",
		"Choose the owner of the new workspace: one of your organizations, or only you.")
	failOrganizationFixed = newFailure(http.StatusConflict, "workspace_organization_fixed",
		"The owner cannot be changed while the workspace has a team board. Leave the board first.")
)

// Teams are the organizations that this computer has joined. They come and go while it runs.
type Teams interface {
	// Of returns the one that a workspace belongs to which names it, see
	// [workspace.Workspace.Organization], and nil when it belongs to none.
	Of(organization string) *Team
	// Joined returns all of them, the one joined first at the beginning.
	Joined() []*Team
	// Has reports whether a workspace can be given to an organization: to one of these, or to one
	// at latere.ai that the person is in. Of the latter nothing else is known here.
	Has(organization string) bool
}

// A Team is an organization that this computer has joined, until it leaves. While it has
// joined none, a server can still have the comments on specs: that is a Team without an ID,
// of which only what is about comments counts.
type Team struct {
	ID     string // names it in the workspaces, always in the same way
	Name   string // what people call it
	Member string // the ID of the person there

	// Server returns where to ask, with the token of this computer, and false while its person
	// has switched off that anything goes there.
	Server func() (server joining.Server, token string, on bool)
	// Shipping returns how the organization ships, and false when it proposes nothing.
	Shipping func(ctx context.Context) (shipchoice.Suggested, bool, error)

	// Show sends what the others see of a workspace. It fails while there is no connection,
	// and Connected tells that a new one has begun, over which nothing is known yet of what was
	// shown before.
	Show      func(coordinator.SharedWork) error
	Connected <-chan struct{}

	// News tells that there may be something new on the boards that the team shares, and Proven
	// returns when the server has seen last which of them the person can see.
	News   <-chan struct{}
	Proven func() time.Time

	// Comments has what people say about specs, for as long as SharesComments. CannotRead
	// reports whether the host of a repository did not let the person read it, whose name is
	// that of coordinator.RepoKey: nothing that others say about it comes here then.
	Comments       *CommentRelay
	SharesComments func() bool
	CannotRead     func(repository string) bool
}

// noTeams are those of a computer that shares nothing.
type noTeams struct{}

func (noTeams) Of(string) *Team { return nil }
func (noTeams) Joined() []*Team { return nil }
func (noTeams) Has(string) bool { return false }

// SetTeams names what knows the organizations. Call it before the server answers requests.
func (h *Handler) SetTeams(teams Teams) { h.teams = teams }

// FollowTeam shows an organization the workspaces that its members see, and has those that
// show a board of it hear of news, until ctx ends.
func (h *Handler) FollowTeam(ctx context.Context, team *Team) {
	h.background.Go("show-work", func() { h.showWork(ctx, team) })
	h.background.Go("team-news", func() { h.hearOfTeam(ctx, team) })
}

// TeamsChanged tells the boards and the pages that this computer has joined an organization or
// left one, or that a workspace belongs to another one.
func (h *Handler) TeamsChanged() {
	h.teamSaid.Ring()
	h.boards.news.Ring()
	h.workspaceChanged()
}

// watchTeam returns what is told until stop is called when what an organization says about specs
// is not as it was.
func (h *Handler) watchTeam() (said <-chan struct{}, stop func()) { return h.teamSaid.Watch() }

// team returns the organization that the workspace belongs to, and nil without one.
func (b *Board) team() *Team { return b.teams.Of(b.record().Organization) }

// joined returns the organization with this ID, and nil when this computer is not in it.
func (h *Handler) joined(organization string) *Team {
	if t := h.teams.Of(organization); t != nil && t.ID != "" {
		return t
	}
	return nil
}

// boardsOf returns what asks an organization about its boards, for as long as this computer
// is in it.
func (h *Handler) boardsOf(organization string) *teamboards.Client {
	return teamboards.New(func() (joining.Server, string, bool) {
		if t := h.joined(organization); t != nil {
			return t.Server()
		}
		return "", "", false
	})
}

// Why a workspace cannot belong to an organization.
var (
	errNotJoined = errors.New("this computer is not in the organization")
	errWhose     = errors.New("nobody has said to which organization the workspace belongs")
	errFixed     = errors.New("the workspace shows a board of its organization")
)

// give has a workspace belong to an organization, or to its person alone when that is empty.
// Its new members see nothing of it before the person says so once more.
func (h *Handler) give(ws *workspace.Workspace, organization string) error {
	switch {
	case organization == "":
		organization = workspace.Personal
	case organization != ws.Organization && !h.teams.Has(organization):
		return errNotJoined
	}
	if ws.Organization != organization {
		ws.Organization, ws.Shown = organization, false
	}
	return nil
}

// asNew returns what gives a workspace that is made to the organization that a request names.
// Without a name there has to be only one that it can be.
func (h *Handler) asNew(organization *string) func(*workspace.Workspace) error {
	return func(ws *workspace.Workspace) error {
		switch {
		case organization != nil:
			return h.give(ws, *organization)
		case len(h.teams.Joined()) > 1:
			return errWhose
		}
		return nil // the list of workspaces knows
	}
}
