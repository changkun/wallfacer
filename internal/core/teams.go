// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/workspace"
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
func (a *App) SetTeams(teams Teams) { a.teams = teams }

// FollowTeam shows an organization the workspaces that its members see, and has those that
// show a board of it hear of news, until ctx ends.
func (a *App) FollowTeam(ctx context.Context, team *Team) {
	a.background.Go("show-work", func() { a.showWork(ctx, team) })
	a.background.Go("team-news", func() { a.hearOfTeam(ctx, team) })
}

// TeamsChanged tells the boards and the pages that this computer has joined an organization or
// left one, or that a workspace belongs to another one.
func (a *App) TeamsChanged() {
	a.teamSaid.Ring()
	a.boards.news.Ring()
	a.WorkspaceChanged()
}

// WatchTeam returns what is told until stop is called when what an organization says about specs
// is not as it was.
func (a *App) WatchTeam() (said <-chan struct{}, stop func()) { return a.teamSaid.Watch() }

// team returns the organization that the workspace belongs to, and nil without one.
func (b *Board) team() *Team { return b.teams.Of(b.Record().Organization) }

// TeamByID returns the organization with this ID, and nil when this computer is not in it.
func (a *App) TeamByID(organization string) *Team {
	if t := a.teams.Of(organization); t != nil && t.ID != "" {
		return t
	}
	return nil
}

// BoardsOfTeam returns what asks an organization about its boards, for as long as this computer
// is in it.
func (a *App) BoardsOfTeam(organization string) *teamboards.Client {
	return teamboards.New(func() (joining.Server, string, bool) {
		if t := a.TeamByID(organization); t != nil {
			return t.Server()
		}
		return "", "", false
	}, a.place)
}

// Why a workspace cannot belong to an organization.
var (
	ErrNotJoined = errors.New("this computer is not in the organization")
	ErrWhose     = errors.New("nobody has said to which organization the workspace belongs")
)

// GiveWorkspace has a workspace belong to an organization, or to its person alone when that is empty.
// Its new members see nothing of it before the person says so once more.
func (a *App) GiveWorkspace(ws *workspace.Workspace, organization string) error {
	switch {
	case organization == "":
		organization = workspace.Personal
	case organization != ws.Organization && !a.teams.Has(organization):
		return ErrNotJoined
	}
	if ws.Organization != organization {
		ws.Organization, ws.Shown = organization, false
	}
	return nil
}

// BelongingTo returns what gives a workspace that is made to the organization that a request names.
// Without a name there has to be only one that it can be.
func (a *App) BelongingTo(organization *string) func(*workspace.Workspace) error {
	return func(ws *workspace.Workspace) error {
		switch {
		case organization != nil:
			return a.GiveWorkspace(ws, *organization)
		case len(a.teams.Joined()) > 1:
			return ErrWhose
		}
		return nil // the list of workspaces knows
	}
}

// BoardOfTeam is a board of an organization.
type BoardOfTeam struct {
	teamboard.Board
	Organization string
}

// SharedBoards asks all organizations for the boards that the person sees. One that does not
// answer keeps those of the others from nobody, so there is an error only when none does.
func (a *App) SharedBoards(ctx context.Context) ([]BoardOfTeam, error) {
	teams := a.teams.Joined()
	said, failed := make([][]teamboard.Board, len(teams)), make([]error, len(teams))
	var asked sync.WaitGroup
	for i, t := range teams {
		asked.Go(func() { said[i], failed[i] = a.BoardsOfTeam(t.ID).List(ctx) })
	}
	asked.Wait()
	var all []BoardOfTeam
	var refused error
	answered := false
	for i, t := range teams {
		switch err := failed[i]; {
		case err == nil, errors.Is(err, teamboards.ErrNoServer), errors.Is(err, teamboards.ErrOld):
			answered = true
		default:
			logger.Core.InfoContext(ctx, "the boards of an organization are not known", "organization", t.Name, "error", err)
			refused = cmp.Or(refused, err)
		}
		for _, board := range said[i] {
			all = append(all, BoardOfTeam{board, t.ID})
		}
	}
	if answered {
		refused = nil
	}
	return all, refused
}

// leaving is how long the server may take when a workspace is deleted. What it does not hear
// of by then stays the person's on the board, where its owner can take it from them.
const leaving = 10 * time.Second

// giveTeamItsTasks gives the tasks back that the person has on the board of the team, before
// their workspace is deleted.
func (a *App) giveTeamItsTasks(ctx context.Context, ws workspace.Workspace) {
	if ws.TeamBoard == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, leaving)
	defer cancel()
	if err := a.AtWorkspace(ws.ID, func(b *Board) error {
		if d := b.Desk(); d != nil {
			return d.Leave(ctx)
		}
		return nil
	}); err != nil {
		logger.Core.WarnContext(ctx, "the board of the team still names the person as the owner of tasks that are deleted here", "workspace", ws.ID, "error", err)
	}
}

// FailNoTeam is a workspace whose organization this computer has not joined.
var FailNoTeam = failure.New(failure.Conflict, "server_not_joined",
	"This workspace has no organization that this computer has joined. Choose its owner in the workspace settings, under Team.")
