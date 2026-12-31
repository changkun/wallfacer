// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/store"
)

// A Page shows where accepted work is, for all repositories of a workspace.
//
//ts:export ShippingPage
type Page struct {
	Repositories []Repository `json:"repositories"`
	// Coming is the work of tasks that is not on its branch yet, the closest to
	// it first.
	Coming []Coming `json:"coming"`
	// Others are the open pull requests that no task made, and OthersTotal says
	// how many there are.
	Others      []Coming `json:"others"`
	OthersTotal int      `json:"others_total"`
}

// A TaskName is enough of a task to show it and to open it.
//
//ts:export ShippingTask
type TaskName struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	// Project is the one it belongs to, and is empty for the first.
	Project string `json:"project,omitempty"`
}

// Coming is one piece of work on its way to a branch.
//
//ts:export ShippingComing
type Coming struct {
	Repository string    `json:"repository"` // the name of the repository
	Task       *TaskName `json:"task"`       // null for the pull request of somebody else
	// Place is the place in the line of this wallfacer, from 1, or 0 when the work
	// is not in it. Step is what is done with the first one.
	Place int               `json:"place"`
	Step  store.LandingStep `json:"step,omitempty"`
	// Pull is the pull request, or null.
	Pull *Pull `json:"pull"`
	// Waits is true when it goes no further without the person who asks.
	Waits bool `json:"waits"`
}

// Pull is a pull request as the console shows it.
//
//ts:export ShippingPull
type Pull struct {
	Number     int                `json:"number"`
	Title      string             `json:"title"`
	URL        string             `json:"url"`
	Author     string             `json:"author"`
	Draft      bool               `json:"draft"`
	Head       string             `json:"head"`
	Checks     github.Checks      `json:"checks"`
	Review     github.ReviewState `json:"review,omitempty"`
	AskedBy    []string           `json:"asked_by"`
	WaitsForMe bool               `json:"waits_for_me"`
	Conflict   bool               `json:"conflict"`
	Behind     bool               `json:"behind"`
	Ready      bool               `json:"ready"`
	Auto       bool               `json:"auto"`
	Queue      *github.Place      `json:"queue"`
	// Merge is what a press on "Merge" does, or empty when there is nothing to
	// press.
	Merge github.MergeWay `json:"merge,omitempty"`
	// Reviews is how many say something, for the pull request of a task. Those of
	// others are read on the host.
	Reviews int `json:"reviews"`
	// Comments is how many were written below it, for the pull request of a task.
	Comments int `json:"comments"`
	// Tell is true when there is something to send to the agent of its task.
	Tell bool `json:"tell"`
	// Update is true when it is behind and a sync of its task changes that.
	Update bool `json:"update"`
	// Continue is true for one without a task when there is something to do in it that
	// a new task could do.
	Continue bool `json:"continue"`
}

// Repository is one repository of the workspace, with its branch.
//
//ts:export ShippingRepository
type Repository struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
	Branch string `json:"branch"`
	URL    string `json:"url"` // its page on the host, or empty
	// KnownAt is from when the state of the host is, and null when it is not
	// known. Problem says why it is not known, or not newer.
	KnownAt *time.Time  `json:"known_at"`
	Problem HostProblem `json:"problem,omitempty"`
	// Checks is the state of the newest commit that is on the host.
	Checks  github.CheckState `json:"checks,omitempty"`
	Failure *FailureNote      `json:"failure"`
	// Waiting is what came onto the branch after the newest release, newest first. When there is
	// more, WaitingNext is the commit that the rest begins with.
	Waiting      []Change `json:"waiting"`
	WaitingNext  string   `json:"waiting_next"`
	WaitingTotal int      `json:"waiting_total"` // in commits
	// ByTag is true when a tag makes a release here. Next are the versions that can
	// follow, and none before the first release. Releasable is the commit to
	// release, or empty when none has passed its checks.
	ByTag      bool     `json:"by_tag"`
	Next       []string `json:"next"`
	Releasable string   `json:"releasable"`
	// Releases are the newest ones, and ReleasesTotal is how many there are.
	Releases      []Released `json:"releases"`
	ReleasesTotal int        `json:"releases_total"`
	// Deployed has the last deployment to each environment.
	Deployed []Deployed `json:"deployed"`
	// Command makes the release in place of wallfacer, and is empty when it only
	// makes the tag.
	Command string `json:"command"`
	// Releasing is true while a release is being made.
	Releasing bool `json:"releasing"`
	// FailedRelease is the last one that was to be made without a person and was not, or null. As
	// long as it is there, it waits for the person.
	FailedRelease *FailedRelease `json:"failed_release"`
	// ByOwners is set when a rule leaves releases to the owners of the organization and the
	// person is none.
	ByOwners OwnersOnly `json:"by_owners,omitzero"`
}

// OwnersOnly says whether somebody who is no owner can release all the same.
//
//ts:export
type OwnersOnly string

// The values of OwnersOnly.
const (
	WithReason OwnersOnly = "reason"
	Never      OwnersOnly = "never"
)

// HostProblem is why the state of a host is missing or old.
//
//ts:export ShippingProblem
type HostProblem string

// The problems with a host. It is empty when there is none, and when a
// repository is on no host that is known.
const (
	ProblemNotConnected HostProblem = "not_connected"
	ProblemEnded        HostProblem = "connection_ended"
	ProblemNoAccess     HostProblem = "no_access"
	ProblemLimited      HostProblem = "limited"
	ProblemNoAnswer     HostProblem = "no_answer"
	// ProblemNotRead is not about the host: git here did not say what is on the
	// branch.
	ProblemNotRead HostProblem = "not_read"
)

func problemOf(err error) HostProblem {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, github.ErrNotConnected), errors.Is(err, github.ErrNoApp):
		return ProblemNotConnected
	case errors.Is(err, github.ErrUnauthorized):
		return ProblemEnded
	case errors.Is(err, github.ErrNotFound), errors.Is(err, github.ErrForbidden):
		return ProblemNoAccess
	case errors.Is(err, github.ErrRateLimited):
		return ProblemLimited
	}
	return ProblemNoAnswer
}

// FailureNote says since when the branch fails, and whose work can be the
// reason.
//
//ts:export ShippingFailure
type FailureNote struct {
	Commit  string    `json:"commit"` // the first that failed
	Subject string    `json:"subject"`
	Since   time.Time `json:"since"`
	// Tasks are those with a commit that can be the reason. When others have one
	// too, Others is true.
	Tasks  []TaskName `json:"tasks"`
	Others bool       `json:"others"`
	// Repair is the task whose agent was told to repair it, or null.
	Repair *TaskName `json:"repair"`
	Waits  bool      `json:"waits"` // for the person, because no agent repairs it
}

// Change is what came onto the branch as one thing. Its title is that of its task, where one
// made it.
//
//ts:export ShippingChange
type Change struct {
	record.Change
	Task   *TaskName         `json:"task"`
	Checks github.CheckState `json:"checks,omitempty"` // of the commit that it came with
}

// Released is one release.
//
//ts:export ShippingRelease
type Released struct {
	Tag   string    `json:"tag"`
	At    time.Time `json:"at"`
	Tasks int       `json:"tasks"`
	URL   string    `json:"url"` // its page on the host, or empty
	// Commits is how many came with it, and Kinds what the newest of them were.
	Commits int                 `json:"commits"`
	Kinds   []release.KindCount `json:"kinds"`
	// Automatic is true when it was made without a person.
	Automatic bool `json:"automatic,omitzero"`
	// Live is true when a deployment that runs now is of its commit.
	Live bool `json:"live,omitzero"`
}

// FailedRelease is a release that was not made, with the reason in a sentence.
//
//ts:export
type FailedRelease struct {
	Commit  string    `json:"commit"`
	Version string    `json:"version"`
	At      time.Time `json:"at"`
	Reason  string    `json:"reason"`
}

// Deployed is the last deployment to an environment. State is passed for one that
// runs there now.
//
//ts:export ShippingDeployment
type Deployed struct {
	Environment string            `json:"environment"`
	Commit      string            `json:"commit"`
	At          time.Time         `json:"at"`
	URL         string            `json:"url"`
	State       github.CheckState `json:"state"`
	Waits       bool              `json:"waits"` // for an approval on the host
}

// A Source is what git and the host know about one repository.
type Source struct {
	Folder  string
	Name    string
	Branch  string
	URL     string // of the page on the host
	OnHost  bool   // the remote is on a host that can be asked
	History release.History
	// Sent is the newest commit of the branch that the remote has, as far as is
	// known here. Without a remote it is the newest one.
	Sent  string
	Known Known
	// Unread is true when git could not be read, and all else is empty.
	Unread bool
	// Tags is true when releases are made by a tag here, and Command is the one
	// that makes them, or empty.
	Tags      bool
	Command   string
	Releasing bool
	ByOwners  OwnersOnly // see [Repository]
	// Automatic has the versions that were made without a person, and Failed is the last such
	// release when it was not made.
	Automatic []string
	Failed    *FailedRelease
}

// Work is what a task did, or does, in one repository.
type Work struct {
	Task TaskName
	// Folder is empty for a task that has not begun, which can be about any of them.
	Folder string
	// Base and Tip are the commits before and at the end of its work on the
	// branch, once it is there.
	Base, Tip string
	// Branch is its own branch, by which an open pull request is found, and PullID
	// the pull request that it lands with. Both can be empty.
	Branch, PullID string
	// Place and Step are where it is in the line of this wallfacer.
	Place int
	Step  store.LandingStep
	// Told names what its agent was told, and Dropped is true when the task was
	// cancelled.
	Told    []string
	Dropped bool
	// Waits is true when the task only waits for the host.
	Waits bool
	// Open is true until the task is done or cancelled, Made is when it was created, and
	// About what it is for, or nil.
	Open  bool
	Made  time.Time
	About *store.About
}

// Build makes the page from what is known.
func Build(sources []Source, work []Work) Page {
	page := Page{Repositories: []Repository{}, Coming: []Coming{}, Others: []Coming{}}
	for _, s := range sources {
		mine := inFolder(work, s.Folder)
		page.Repositories = append(page.Repositories, repository(s, mine))
		page.coming(s, mine)
	}
	slices.SortStableFunc(page.Coming, func(a, b Coming) int { return cmp.Compare(a.distance(), b.distance()) })
	return page
}

// inFolder keeps the work in one repository, and that which can be about any.
func inFolder(work []Work, folder string) []Work {
	return slices.DeleteFunc(slices.Clone(work), func(w Work) bool { return w.Folder != "" && w.Folder != folder })
}

func repository(s Source, work []Work) Repository {
	r := Repository{
		Folder: s.Folder, Name: s.Name, Branch: s.Branch, URL: s.URL,
		Next: []string{}, WaitingTotal: s.History.WaitingTotal, Releases: []Released{}, ReleasesTotal: s.History.ReleasesTotal, Command: s.Command, Releasing: s.Releasing, ByOwners: s.ByOwners,
		Deployed: deployed(s.Known.State.Deployments),
	}
	if s.Tags {
		r.ByTag, r.Next = true, append(r.Next, s.History.Next...)
	}
	switch {
	case s.Unread:
		r.Problem = ProblemNotRead
	case s.OnHost:
		r.Problem = problemOf(s.Known.Err)
	}
	commits := s.Known.State.Commits
	if !s.Known.At.IsZero() {
		r.KnownAt = &s.Known.At
	}
	if len(commits) > 0 {
		r.Checks = commits[0].Checks.State
	}
	r.Waiting, r.WaitingNext = s.changes(work)
	r.Failure = failureNote(s, work)
	r.Releasable, r.FailedRelease = releasable(s, r.Waiting), s.failedRelease()
	for _, rel := range s.History.Releases {
		out := released(rel, work, s.Automatic)
		out.Live = slices.ContainsFunc(r.Deployed, func(d Deployed) bool { return d.State == github.CheckPassed && d.Commit == rel.Commit })
		r.Releases = append(r.Releases, out)
	}
	if page := s.Known.State.Release; page != nil && len(r.Releases) > 0 {
		r.Releases[0].URL = page.URL
	}
	return r
}

func released(rel release.Release, work []Work, automatic []string) Released {
	came, _ := record.Changes(rel.Commits, true, landings(work))
	return Released{Tag: rel.Tag, At: rel.At, Tasks: tasksIn(named(came, work, nil)), Commits: rel.Total, Kinds: release.Kinds(rel.Commits), Automatic: slices.Contains(automatic, rel.Tag)}
}

// deployed keeps the newest deployment to each environment, of all with the newest
// first.
func deployed(all []github.Deployment) []Deployed {
	list := []Deployed{}
	for _, d := range all {
		if slices.ContainsFunc(list, func(known Deployed) bool { return known.Environment == d.Environment }) {
			continue
		}
		last := Deployed{Environment: d.Environment, Commit: d.Commit, At: d.At, URL: d.URL, State: github.CheckRunning, Waits: d.Waits}
		switch {
		case d.Active:
			last.State = github.CheckPassed
		case d.Failed:
			last.State = github.CheckFailed
		}
		list = append(list, last)
	}
	return list
}

// releasable is the newest commit that brought something that waits, and whose checks passed.
// Where nothing is checked, it is enough that the remote has it.
func releasable(s Source, waiting []Change) string {
	checked := slices.ContainsFunc(s.Known.State.Commits, func(c github.Commit) bool { return c.Checks.State != "" })
	i := slices.IndexFunc(waiting, func(c Change) bool {
		if checked {
			return c.Checks == github.CheckPassed
		}
		return c.CameWith == s.Sent
	})
	if i < 0 {
		return ""
	}
	return waiting[i].CameWith
}

// landings are the commits of the work that is on the branch.
func landings(work []Work) []record.Landing {
	var list []record.Landing
	for _, w := range work {
		if w.Tip != "" {
			list = append(list, record.Landing{Base: w.Base, Tip: w.Tip})
		}
	}
	return list
}

// ChangeTitle is what a change is called on every page: as the task that made it, which is nil
// where none is known, or as its record names it. What no task has made says what it does without
// the word for its kind.
func ChangeTitle(c record.Change, task *TaskName) string {
	if task != nil {
		return task.Title
	}
	// A task of another computer is known by the record in its commit only.
	if len(c.Entries) == 1 && c.Entries[0].Title != "" {
		return release.Sentence(c.Entries[0].Title)
	}
	return release.Sentence(c.Title)
}

// named gives changes the task that made each, and its title.
func named(came []record.Change, work []Work, checked []github.Commit) []Change {
	list := make([]Change, 0, len(came))
	for _, c := range came {
		change := Change{Change: c, Checks: checksOf(checked, c.CameWith)}
		if i := slices.IndexFunc(work, func(w Work) bool { return w.Tip == c.Commit }); i >= 0 {
			change.Task = &work[i].Task
		}
		change.Title = ChangeTitle(c, change.Task)
		list = append(list, change)
	}
	return list
}

// tasksIn counts the tasks that made the changes. One that landed twice is one.
func tasksIn(changes []Change) int {
	tasks := map[string]bool{}
	for _, c := range changes {
		if c.Task != nil {
			tasks[record.For(c.Task.ID, "").Task] = true
		}
		for _, e := range c.Entries {
			tasks[e.Task] = true
		}
	}
	return len(tasks)
}

func checksOf(commits []github.Commit, hash string) github.CheckState {
	for _, c := range commits {
		if c.Hash == hash {
			return c.Checks.State
		}
	}
	return ""
}

func failureNote(s Source, work []Work) *FailureNote {
	failure, fails := Failing(s.Known.State.Commits)
	if !fails {
		return nil
	}
	all := s.commits()
	note := &FailureNote{Commit: failure.First, Tasks: []TaskName{}, Repair: s.repairOf(failure, work)}
	note.Waits = note.Repair == nil
	// A commit belongs to the change that it is in or below.
	for i, c := range all {
		if c.Hash == failure.First {
			note.Subject, note.Since = c.Subject, c.At
		}
		if !slices.Contains(failure.Suspects, c.Hash) {
			continue
		}
		owner := ownerOf(all, i, work)
		switch {
		case owner == nil:
			note.Others = true
		case !slices.Contains(note.Tasks, owner.Task):
			note.Tasks = append(note.Tasks, owner.Task)
		}
	}
	return note
}

// repairOf returns the task that repairs the branch. It does no longer when its
// work is on the branch and the checks failed again.
func (s Source) repairOf(f Failure, work []Work) *TaskName {
	at := func(hash string) int {
		return slices.IndexFunc(s.Known.State.Commits, func(c github.Commit) bool { return c.Hash == hash })
	}
	for _, w := range work {
		landed := at(w.Tip)
		if !w.Dropped && slices.Contains(w.Told, NewsOfFailure(f)) && (landed < 0 || landed < at(f.Newest)) {
			return &w.Task
		}
	}
	return nil
}

// ownerOf returns the work that the commit at i, of all with the newest first, is
// part of: from its tip down to its base, which is not part of it.
func ownerOf(all []release.Commit, i int, work []Work) *Work {
	for at := i; at >= 0; at-- {
		for w := range work {
			if work[w].Tip != all[at].Hash {
				continue
			}
			base := slices.IndexFunc(all, func(c release.Commit) bool { return c.Hash == work[w].Base })
			if at == i || base > i {
				return &work[w]
			}
			return nil
		}
	}
	return nil
}

// Has reports whether an open pull request brings the work to the branch.
func (w Work) Has(p github.Pull) bool {
	return p.State == github.PullOpen && (w.PullID != "" && p.ID == w.PullID || w.Branch != "" && p.Branch == w.Branch && !p.Fork)
}

func (p *Page) coming(s Source, work []Work) {
	inTask := map[string]bool{}
	for _, w := range work {
		c := Coming{Repository: s.Name, Task: &w.Task, Place: w.Place, Step: w.Step}
		if pull, open := s.openPullOf(w); open {
			inTask[pull.ID] = true
			c.Pull = s.pullOf(w, pull)
			c.Waits = c.Pull.waitsForMerge() || c.Pull.WaitsForMe
		}
		if c.Place > 0 || c.Pull != nil {
			p.Coming = append(p.Coming, c)
		}
	}
	mine := 0
	for _, pull := range s.Known.State.Pulls {
		switch {
		case pull.State != github.PullOpen:
		case inTask[pull.ID]:
			mine++
		default:
			shown := s.pull(pull)
			// Its reviews are only known when it was asked for.
			shown.Continue = !pull.Fork && (len(NewsOf(pull, nil)) > 0 || len(pull.AskedBy) > 0)
			// Its author sees to the rest.
			p.Others = append(p.Others, Coming{Repository: s.Name, Pull: shown, Waits: shown.WaitsForMe})
		}
	}
	p.OthersTotal += max(s.Known.State.PullsTotal-mine, 0)
}

func (s Source) openPullOf(w Work) (github.Pull, bool) {
	i := slices.IndexFunc(s.Known.State.Pulls, w.Has)
	if i < 0 {
		return github.Pull{}, false
	}
	return s.Known.State.Pulls[i], true
}

// pullOf is pull for one that brings work to the branch.
func (s Source) pullOf(w Work, p github.Pull) *Pull {
	shown := s.pull(p)
	shown.Tell, shown.Update = !w.Dropped && len(NewsOf(p, w.Told)) > 0, p.Behind && w.Waits
	return shown
}

func (s Source) pull(p github.Pull) *Pull {
	return &Pull{
		Number: p.Number, Title: p.Title, URL: p.URL, Author: p.Author, Draft: p.Draft, Head: p.Head, Checks: p.Checks,
		Review: p.Review, AskedBy: append([]string{}, p.AskedBy...), WaitsForMe: p.WaitsForMe, Conflict: p.Conflict, Behind: p.Behind, Ready: p.Ready, Auto: p.Auto, Queue: p.Queue,
		Merge: s.Known.State.Rules.WayToMerge(p), Reviews: len(p.Reviews), Comments: p.Comments,
	}
}

// waitsForMerge reports whether the pull request of a task goes no further before the person
// tells its agent something, merges it, or brings it up to date. An update can take approvals
// back, so it is only the next step when nothing else is missing.
func (p *Pull) waitsForMerge() bool {
	wrong := p.Checks.Failed > 0 || p.Review == github.ReviewChanges
	switch {
	case p.Tell:
		return true
	case p.Merge == github.MergeNow:
		return !wrong
	case p.Update:
		return !wrong && p.Queue == nil && !p.Conflict && !p.Draft && p.Checks.Running == 0 && p.Review != github.ReviewNeeded
	}
	return false
}

// distance orders the work by how close it is to the branch: in the merge queue
// by its place, then what can be merged, then what is in review, then the line of
// this wallfacer.
func (c Coming) distance() int {
	const step = 1000
	switch {
	case c.Pull == nil:
		return 4*step + c.Place
	case c.Pull.Queue != nil:
		return c.Pull.Queue.Position
	case c.Pull.Ready:
		return step
	case c.Place > 0: // its last changes are on the way to the pull request
		return 3*step + c.Place
	default:
		return 2 * step
	}
}

// A ReleaseRequest is what a person chose in the dialog.
type ReleaseRequest struct {
	Folder  string `json:"folder"`
	Commit  string `json:"commit"`
	Version string `json:"version"`
	// Notes is the message of the tag. A command writes its own.
	Notes string `json:"notes"`
	// Reason says why somebody releases who is no owner, when a rule leaves it to them. The
	// tag has it.
	Reason string `json:"reason"`
}

// A ReleaseResult is a release that was made.
//
//ts:export
type ReleaseResult struct {
	Tag string `json:"tag"`
	// Output is what the command said, or empty.
	Output string `json:"output"`
	// Problem is what went wrong after it, in a sentence. The release is made all the same.
	Problem string `json:"problem,omitempty"`
}
