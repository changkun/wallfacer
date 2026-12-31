// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// waiting returns what goes no further in the workspace without somebody, by an ID of each. It is
// the only place that decides that: the Inbox, the numbers of the console, the notices and the
// summary of the morning have it from here.
//
// It asks no host, no source of errors and, but for what [Board.lastRead] says, not git, so it
// can be called at any time. What cannot be read is missing, and part of the error.
func (b *Board) waiting(ctx context.Context, who *store.Principal) (map[string]*need, error) {
	tasks := b.store.TasksForPrincipal(ctx, who, true)
	needs := b.needsOfTasks(ctx, tasks)
	maps.Copy(needs, b.failedAfterwards(tasks))
	maps.Copy(needs, b.asksOfTeam())
	maps.Copy(needs, b.pausedFolders(ctx, tasks))
	toShip, notShipped := b.needsOfShipping(ctx, tasks)
	for id, n := range toShip {
		// A task that waits as well is the same step for the person.
		if n.Change == nil || n.Change.Task == nil || needs[n.Change.Task.ID.String()] == nil {
			needs[id] = n
		}
	}
	issues, noIssues := b.needsOfIssues(tasks)
	maps.Copy(needs, issues)
	proposals, notRead := b.needsOfNotes()
	maps.Copy(needs, proposals)

	projects, noProjects := b.store.Projects().List()
	for id, n := range needs {
		n.ID, n.Workspace = id, b.id
		if n.Why == "" {
			n.Why = n.why
		}
		if n.project != nil {
			if i := slices.IndexFunc(projects, func(p project.Project) bool { return p.ID == *n.project }); i >= 0 {
				n.Project = &InboxProject{ID: projects[i].ID, Name: projects[i].Name}
			}
		}
	}
	return needs, errors.Join(notShipped, noIssues, notRead, noProjects)
}

// needsOfTasks returns the tasks that wait, what somebody has written about one, and the hooks
// for which tasks wait.
func (b *Board) needsOfTasks(ctx context.Context, tasks []store.Task) map[string]*need {
	needs := map[string]*need{}
	var held []store.Task
	for _, t := range tasks {
		// Others see landed work also when it is archived, and can write about it.
		if r := t.UnreadRemark(); r != nil {
			needs[r.ID.String()] = &need{
				Kind: InboxMessage, Title: t.Label(), project: &t.Project, about: t.ID, why: r.Name + ": " + sanitize.Truncate(strings.Join(strings.Fields(r.Text), " "), longestSaid),
				At: r.Sent, Path: pathOfTask(&t) + "&tab=overview",
			}
		}
		if t.HeldHooks != nil {
			held = append(held, t) // several are one question
		} else if parts := b.heldParts(ctx, t); len(parts) > 0 {
			held = append(held, parts...)
		} else if stands := b.whyItNeedsPerson(ctx, &t); stands.why != "" {
			needs[t.ID.String()] = &need{Kind: InboxTask, Title: t.Label(), project: &t.Project, about: t.ID, Task: &t, stop: stands, At: t.UpdatedAt, Path: pathOfTask(&t)}
		}
	}
	maps.Copy(needs, b.hooksToAllow(held))
	return needs
}

// pausedFolders returns the folders into which accepted work cannot land, since the first of it
// was accepted.
func (b *Board) pausedFolders(ctx context.Context, tasks []store.Task) map[string]*need {
	needs := map[string]*need{}
	var since time.Time
	for _, t := range tasks {
		if t.Status == store.TaskStatusCommitting && t.Landing != nil && (since.IsZero() || t.Landing.AcceptedAt.Before(since)) {
			since = t.Landing.AcceptedAt
		}
	}
	if since.IsZero() {
		return needs
	}
	for _, folder := range b.Folders() {
		if q := b.runner.Question(ctx, folder); q != nil {
			needs[q.Folder] = needOfLine(q, since)
			needs[q.Folder].Repository = &InboxRepository{Folder: q.Folder, Name: filepath.Base(q.Folder), Branch: q.Branch}
		}
	}
	return needs
}

// heard returns who has said by now what waits: "" for the workspace itself, which knows it from
// the beginning, and the hosts and the board of a team once they have answered. What one of them
// says first is no news for the person, because it was there before anybody asked.
func (b *Board) heard() map[string]bool {
	_, _, answers := b.onTeamBoard()
	heard := map[string]bool{"": true, saidByTeam: answers}
	for _, folder := range b.Folders() {
		source, ok := b.shipped.Last(folder)
		heard[saidByHost(folder)] = ok && !source.Known.At.IsZero()
	}
	return heard
}

const saidByTeam = "the team"

func saidByHost(folder string) string { return "the host of " + folder }

// needsOfShipping returns what of the repositories and of the released app waits.
func (b *Board) needsOfShipping(ctx context.Context, tasks []store.Task) (map[string]*need, error) {
	needs, work := map[string]*need{}, workOf(tasks)
	states, err := b.production.Last()
	if err != nil {
		err = fmt.Errorf("read what is wrong in production: %w", err)
	}
	events, notKnown := b.book.Events()
	err = errors.Join(err, notKnown)
	sources := b.lastRead(ctx, hasRepaired(states, tasks))
	for _, s := range sources {
		in := &InboxRepository{Folder: s.Folder, Name: s.Name, Branch: s.Branch}
		waits := shipping.WaitingIn(s, work)
		if f := waits.Failure; f != nil {
			needs["branch "+s.Folder] = &need{
				Kind: InboxBranch, Title: s.Branch + " fails in " + s.Name, why: "Since “" + f.Subject + "”",
				At: f.Since, Path: pathOfRepository(s.Name, ""), Repository: in, Failure: f, by: saidByHost(s.Folder),
			}
		}
		if f := waits.Release; f != nil {
			// The same reason at the next commit is no news.
			needs["release "+s.Folder+" "+f.Reason] = &need{
				Kind: InboxRelease, Title: f.Version + " of " + s.Name + " was not released", why: strings.TrimSuffix(f.Reason, "."),
				At: f.At, Path: pathOfRepository(s.Name, ""), Repository: in, Release: f,
			}
		}
		for _, d := range waits.Deployments {
			needs["deployment "+s.Folder+" "+d.Environment+" "+d.Commit] = &need{
				Kind: InboxDeployment, Title: "Deployment to " + d.Environment, why: "Waiting for approval",
				At: d.At, Path: pathOfRepository(s.Name, ""), Repository: in, Deployment: &d, by: saidByHost(s.Folder),
			}
		}
		for _, c := range waits.Changes {
			needs[fmt.Sprintf("change %s %d", s.Folder, c.Pull.Number)] = b.needOfChange(ctx, c, in, tasks)
		}
	}
	for _, e := range shipping.WaitingErrors(states, sources, work, time.Now()) {
		title, why := e.Fault.Title, e.Why()
		if i := slices.IndexFunc(states, func(s production.State) bool { return s.Source.ID == e.Source }); states[i].Source.Kind == production.Address {
			title, why = states[i].Source.Address+" is down", e.Fault.Title
		}
		n := &need{
			Kind: InboxError, Title: sanitize.Truncate(title, longestSaid), why: sanitize.Truncate(why, longestSaid),
			At: e.WaitsSince(), Path: pathOfShipping, Error: &e,
		}
		name := automation.NameOf(store.About{Kind: store.AboutError, Source: e.Source, ID: e.Fault.ID})
		if event, is := events[name]; is && event.IsRead() {
			n.Event = shownEvent(name, event, tasks)
		}
		needs["error "+e.Source+" "+e.Fault.ID] = n
	}
	return needs, err
}

func (b *Board) needOfChange(ctx context.Context, c shipping.WaitingChange, in *InboxRepository, tasks []store.Task) *need {
	n := &need{
		Kind: InboxChange, Title: c.Pull.Title, why: c.Why, At: c.At,
		Path: fmt.Sprintf("/shipping/review?folder=%s&number=%d", url.QueryEscape(in.Folder), c.Pull.Number), Repository: in, Change: &c.Coming, by: saidByHost(in.Folder),
	}
	if c.Task != nil {
		n.Title, n.about = c.Task.Title, c.Task.ID
		if i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == c.Task.ID }); i >= 0 {
			n.project, n.Path = &tasks[i].Project, pathOfTask(&tasks[i])
			itself := b.lands(ctx, &tasks[i], in.Folder) == shipchoice.LandPullAuto
			if c.Pull.Tell {
				itself = b.repairsItself()
			}
			if itself && !c.Pull.WaitsForMe {
				n.after = endsByItself // the next look at the host does it, see lookAtRepository
			}
		}
	}
	return n
}

// pathOfRepository is the page about shipping with one repository, and one of its tabs.
func pathOfRepository(name, tab string) string {
	query := url.Values{"repository": {name}}
	if tab != "" {
		query.Set("tab", tab)
	}
	return pathOfShipping + "?" + query.Encode()
}

// hasRepaired reports whether a task for an error in production has ended. Then only git knows
// whether its work is on the branch, and with which release.
func hasRepaired(states []production.State, tasks []store.Task) bool {
	return slices.ContainsFunc(states, func(s production.State) bool {
		return slices.ContainsFunc(s.Faults, func(f production.Found) bool {
			return slices.ContainsFunc(tasks, func(t store.Task) bool {
				return t.About != nil && t.About.Kind == store.AboutError && t.About.Source == s.Source.ID && t.About.ID == f.ID && t.Status == store.TaskStatusDone
			})
		})
	})
}

// lastRead returns the repositories of the workspace as they were read last. One that was not
// read since the server has started is missing, unless there is a release that failed or, with
// all, something else to judge by its history: then it is read from git, once and without its
// host.
func (b *Board) lastRead(ctx context.Context, all bool) []shipping.Source {
	var sources []shipping.Source
	ws, folders := b.record(), b.Folders()
	for i, name := range repositoryNames(folders) {
		folder := folders[i]
		source, known := b.shipped.Last(folder)
		if !known {
			if _, failed, err := b.releasedAlone(folder); !all && (err != nil || failed == nil) {
				continue
			}
			var err error
			if source, err = b.shipped.Read(ctx, folder, nil, nil, 0); err != nil {
				continue // it has no commit yet, so nothing of it was released
			}
		}
		source = b.asChosen(ctx, source, ws.ShippingFor(folder))
		source.Name = name
		sources = append(sources, source)
	}
	return sources
}

// needsOfNotes returns the notes with proposals that nobody has decided about.
func (b *Board) needsOfNotes() (map[string]*need, error) {
	needs := map[string]*need{}
	list, err := b.Notes().Undecided()
	if err != nil {
		return needs, fmt.Errorf("list the notes: %w", err)
	}
	for _, n := range list {
		needs["note "+n.ID] = &need{Kind: InboxNote, Title: n.Name, project: &n.Project, why: proposals(n.Open), Path: "/notes/" + n.ID, At: n.At}
	}
	return needs, nil
}

func proposals(n int) string {
	if n == 1 {
		return "1 proposal"
	}
	return fmt.Sprintf("%d proposals", n)
}
