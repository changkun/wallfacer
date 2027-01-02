// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/core"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/workspace"
)

// organizations has those that this computer has joined. A workspace belongs to one of them
// at most, and each is told of its own workspaces only.
//
// The zero value has none and never gets any.
type organizations struct {
	kept    joining.Kept
	rules   *rules.Book
	on      optIn
	attempt attempt
	latere  *latereOrganizations

	mu    sync.Mutex // makes one look at a time
	fault string     // what was last wrong with the file, which is said once
	links *links     // nil until start

	// members and joined are the same organizations in the same order: members as they are
	// kept, which the rules need before anything is connected, and joined with what goes on for
	// each. Both are replaced as a whole.
	members atomic.Pointer[[]joining.Membership]
	joined  atomic.Pointer[[]*organization]
	// commented is the server that whoever runs Wallfacer has named for the comments on specs.
	// It is there while no organization is joined.
	commented atomic.Pointer[organization]
}

// openOrganizations reads which ones there are, and the rules that they have given. keeper has the
// sign-in at Latere, and is nil where that has no place. code is where the folders are that the rules
// are about.
func openOrganizations(configDir, envFile string, keeper *login.Keeper, code place.Place) *organizations {
	o := &organizations{kept: joining.In(envFile), latere: openLatereOrganizations(configDir, keeper)}
	o.read()
	repositoryOf := func(folder string) string { return coordinator.RepoKey(code.Repository(folder)) }
	var err error
	if o.rules, err = rules.Open(configDir, o.computers, repositoryOf); err != nil {
		logger.Main.Warn("what this computer has kept of its organizations is lost until their servers say it again", "error", err)
	}
	return o
}

// read takes what is kept. While that cannot be read, those that are here stay.
func (o *organizations) read() {
	kept, err := o.kept.Memberships()
	if err == nil {
		o.fault = ""
		o.members.Store(&kept)
	} else if o.fault != err.Error() {
		o.fault = err.Error()
		logger.Main.Warn("the organizations of this computer are unknown; 'wallfacer auth logout --server' begins anew", "error", err)
	}
}

func all[E any](of *atomic.Pointer[[]E]) []E {
	if list := of.Load(); list != nil {
		return *list
	}
	return nil
}

// computers returns the IDs that this computer has at the servers.
func (o *organizations) computers() []string {
	var ids []string
	for _, m := range all(&o.members) {
		ids = append(ids, m.ID)
	}
	return ids
}

// Of returns the organization that a workspace names, and nil when this computer is not in it.
func (o *organizations) Of(id string) *core.Team {
	for _, one := range all(&o.joined) {
		if one.Key() == id {
			return one.team
		}
	}
	if c := o.commented.Load(); c != nil && o.commentsOn(id) {
		return c.team
	}
	return nil
}

// Has reports whether the person is in an organization: one that this computer has joined, or one at
// Latere.
func (o *organizations) Has(id string) bool {
	return o.latere.has(id) || slices.ContainsFunc(all(&o.joined), func(one *organization) bool { return one.Key() == id })
}

// commentsOn reports whether the server for comments has those of a workspace with this
// organization. With a sign-in for an organization the server shows what it gets to all members, so
// it gets what belongs to that one and nothing else. With a sign-in for the person alone it shows
// that to them only, and gets what is theirs.
func (o *organizations) commentsOn(id string) bool {
	if id == workspace.Personal {
		id = ""
	}
	return id == o.latere.signedInFor()
}

// Joined returns all organizations.
func (o *organizations) Joined() []*core.Team {
	var teams []*core.Team
	for _, one := range all(&o.joined) {
		teams = append(teams, one.team)
	}
	return teams
}

// lookEvery is how often the file is read again: `wallfacer auth` changes it while this
// program runs.
const lookEvery = 2 * time.Second

// start connects this computer to its organizations, and to those that it joins until ctx
// ends.
func (o *organizations) start(ctx context.Context, l *links) {
	o.links = l
	o.look(ctx)
	l.loop(func() { o.latere.follow(ctx, l.app.TeamsChanged) })
	l.loop(func() {
		for wait.Sleep(ctx, lookEvery) == nil {
			o.look(ctx)
		}
	})
}

// look begins what goes on for an organization that was joined, and ends it for one that was
// left.
//
//nolint:contextcheck // an organization outlives the request that joins it
func (o *organizations) look(ctx context.Context) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.links == nil || o.links.ctx.Err() != nil {
		return
	}
	o.read()
	members, had := all(&o.members), all(&o.joined)
	var now, begun []*organization
	for _, m := range members {
		i := slices.IndexFunc(had, func(one *organization) bool { return one.Secret == m.Secret })
		if i >= 0 {
			now = append(now, had[i])
			continue
		}
		one := o.links.join(o.kept, m)
		now, begun = append(now, one), append(begun, one)
	}
	left := slices.DeleteFunc(slices.Clone(had), func(one *organization) bool { return slices.Contains(now, one) })
	o.comment(len(now) == 0)
	if len(begun) == 0 && len(left) == 0 {
		return
	}
	// First, so that no workspace of the one joined first is taken for one of the next.
	if err := o.settle(members); err != nil {
		logger.Main.WarnContext(ctx, "some workspaces belong to no organization for now", "error", err)
	}
	o.joined.Store(&now)
	for _, one := range left {
		one.end()
	}
	gone, err := o.rules.Leave()
	if err != nil {
		logger.Main.WarnContext(ctx, "the rules of an organization that this computer has left are still in its file", "error", err)
	}
	if gone {
		o.links.app.RulesChanged()
	}
	for _, one := range begun {
		o.links.follow(one)
	}
	o.links.app.TeamsChanged()
}

// settle says to whom the workspaces belong of which nobody has said it: to the organization
// that was joined first. A new one belongs to the only one that there is, and with several to
// none before its person says so.
func (o *organizations) settle(members []joining.Membership) error {
	switch len(members) {
	case 0:
		return o.links.workspaces.Settle("", "")
	case 1:
		return o.links.workspaces.Settle(members[0].Key(), members[0].Key())
	}
	return o.links.workspaces.Settle(members[0].Key(), workspace.Personal)
}

// comment connects this computer to the server that was named for comments, or leaves it.
func (o *organizations) comment(on bool) {
	switch c := o.commented.Load(); {
	case on && c == nil && o.links.configured != "" && o.links.latere != nil:
		if c = o.links.comments(func(ws workspace.Workspace) bool { return o.commentsOn(ws.Organization) }); c != nil {
			o.commented.Store(c)
			o.links.follow(c)
		}
	case !on && c != nil:
		o.commented.Store(nil)
		c.end()
	}
}
