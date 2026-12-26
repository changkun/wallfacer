// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// rollout is how long after a release the version before it can still be in use, so that
	// an error of that time says nothing about the release.
	rollout = time.Hour
	// goneFor is how long the page says that an error is gone.
	goneFor = 7 * 24 * time.Hour
	// shortly is how long before an error the work landed that can be the reason, where each
	// landing is a release.
	shortly = 24 * time.Hour
)

// A Production is how the released app does, and what its errors have to do with releases
// and tasks.
//
//ts:export Production
type Production struct {
	Sources []SourceState `json:"sources"`
	// Errors are those to look at: what needs a repair first, then what is in work, then
	// what is gone.
	Errors []ErrorNote `json:"errors"`
	// Older began before their source was connected, or were put aside.
	Older []ErrorNote `json:"older"`
}

// SourceState is a source with whether it answers.
//
//ts:export ProductionSourceState
type SourceState struct {
	Source production.Source `json:"source"`
	// KnownAt is from when its last answer is, and null without one. Problem says why there
	// is none, or no newer one.
	KnownAt *time.Time         `json:"known_at"`
	Problem production.Problem `json:"problem,omitempty"`
	Said    string             `json:"said"` // the end of what its command printed when it failed
}

// ErrorNote is an error with where it comes from and what becomes of it.
//
//ts:export ProductionError
type ErrorNote struct {
	Source string           `json:"source"` // the ID of it
	Fault  production.Fault `json:"fault"`
	// Since is the release that it came with, or null when that is not known.
	Since *Since `json:"since"`
	// Tasks are those whose work can be the reason. It is one when Likely is true, because
	// it wrote the line of code that the error names.
	Tasks  []TaskName `json:"tasks"`
	Likely bool       `json:"likely"`
	Repair *Repair    `json:"repair"` // null when no task is for it
	Aside  bool       `json:"aside"`
}

// Since is a release: a version, or the work that landed where each landing is one.
//
//ts:export ProductionSince
type Since struct {
	Repository string `json:"repository"` // the name of it, or empty when no repository has this version
	Tag        string `json:"tag"`
	Landing    string `json:"landing"` // the title of the work, or empty with a tag
}

// Repair says how far the work of a task is that is for an error.
//
//ts:export ProductionRepair
type Repair struct {
	Task  TaskName    `json:"task"`
	Stage RepairStage `json:"stage"`
	// Tag is the version that the work came with, and At when that was. Both are empty
	// before the release, and Tag where each landing is one.
	Tag string     `json:"tag"`
	At  *time.Time `json:"at"`
}

// RepairStage is how far the repair of an error is.
//
//ts:export ProductionStage
type RepairStage string

// The stages of a repair.
const (
	RepairInWork   RepairStage = "in_work"
	RepairLanded   RepairStage = "landed"   // not released yet
	RepairReleased RepairStage = "released" // it is too early to say more
	RepairGone     RepairStage = "gone"     // the error did not happen since
	RepairBack     RepairStage = "back"     // it did
)

// A version is what the users of a repository got at one time.
type version struct {
	Since
	at      time.Time
	commits []string // that came with it, the newest first
}

// versionsOf returns the versions of a repository, the newest first. When a tag makes a
// release they are the tags, and else each piece of work that landed.
func versionsOf(s Source, work []Work) []version {
	var all []version
	if s.Tags {
		for _, r := range s.History.Releases {
			all = append(all, version{Since: Since{Repository: s.Name, Tag: r.Tag}, at: r.At, commits: hashes(r.Commits)})
		}
		return all
	}
	commits := s.commits()
	landed := changes(commits, work, nil)
	for i, c := range landed {
		from := slices.IndexFunc(commits, func(k release.Commit) bool { return k.Hash == c.Commit })
		to := len(commits)
		if i+1 < len(landed) {
			to = slices.IndexFunc(commits, func(k release.Commit) bool { return k.Hash == landed[i+1].Commit })
		}
		all = append(all, version{Since: Since{Repository: s.Name, Landing: c.Title}, at: c.At, commits: hashes(commits[from:to])})
	}
	return all
}

func hashes(commits []release.Commit) []string {
	all := make([]string, 0, len(commits))
	for _, c := range commits {
		all = append(all, c.Hash)
	}
	return all
}

// lastBefore returns the newest version that is not newer than at.
func lastBefore(versions []version, at time.Time) (version, bool) {
	i := slices.IndexFunc(versions, func(v version) bool { return !v.at.After(at) })
	if i < 0 {
		return version{}, false
	}
	return versions[i], true
}

var hexadecimal = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// isCalled reports whether a source means v by name. It is a tag, with or without its "v",
// a commit, or one of them behind the name of the app and "@".
func (v version) isCalled(name string) bool {
	if _, after, named := strings.Cut(name, "@"); named && after != "" {
		name = after
	}
	if v.Tag != "" && strings.TrimPrefix(v.Tag, "v") == strings.TrimPrefix(name, "v") {
		return true
	}
	return hexadecimal.MatchString(name) && slices.ContainsFunc(v.commits, func(c string) bool { return strings.HasPrefix(c, name) })
}

// A repositoryNow is a repository with the versions of it and the work in it.
type repositoryNow struct {
	Source
	versions []version
	work     []Work
}

// Production makes the part of the page about production from what the sources say. The
// lines of code that new errors name are looked up in the repositories.
func (o *Origins) Production(ctx context.Context, states []production.State, sources []Source, work []Work, now time.Time) Production {
	p := Production{Sources: []SourceState{}, Errors: []ErrorNote{}, Older: []ErrorNote{}}
	repositories := repositoriesNow(sources, work)
	repairs := repairsIn(repositories, work)
	for _, state := range states {
		p.Sources = append(p.Sources, sourceState(state))
		for _, f := range state.Faults {
			note := noteOf(state.Source, f, repositories, repairs, now)
			delete(repairs, aboutKey{state.Source.ID, f.ID})
			if note.Aside || !f.New && note.Repair == nil {
				p.Older = append(p.Older, note)
				continue
			}
			if note.Repair.isOver(now) {
				continue
			}
			o.explain(ctx, &note, repositories)
			p.Errors = append(p.Errors, note)
		}
		p.Errors = append(p.Errors, gone(state, repairs, now)...)
	}
	latestFirst := func(a, b ErrorNote) int { return b.Fault.Last.Compare(a.Fault.Last) }
	slices.SortStableFunc(p.Errors, func(a, b ErrorNote) int {
		return cmp.Or(cmp.Compare(a.Repair.rank(), b.Repair.rank()), latestFirst(a, b))
	})
	slices.SortStableFunc(p.Older, latestFirst)
	return p
}

// Explain returns one error with all that is known of it, also when it is an older one.
func (o *Origins) Explain(ctx context.Context, of production.Source, f production.Found, sources []Source, work []Work, now time.Time) ErrorNote {
	repositories := repositoriesNow(sources, work)
	note := noteOf(of, f, repositories, repairsIn(repositories, work), now)
	o.explain(ctx, &note, repositories)
	return note
}

func repositoriesNow(sources []Source, work []Work) []repositoryNow {
	repositories := make([]repositoryNow, 0, len(sources))
	for _, s := range sources {
		mine := slices.DeleteFunc(slices.Clone(work), func(w Work) bool { return w.Folder != s.Folder })
		repositories = append(repositories, repositoryNow{Source: s, versions: versionsOf(s, mine), work: mine})
	}
	return repositories
}

func noteOf(of production.Source, f production.Found, repositories []repositoryNow, repairs map[aboutKey]*repair, now time.Time) ErrorNote {
	note := ErrorNote{Source: of.ID, Fault: f.Fault, Tasks: []TaskName{}, Aside: isAside(f, repositories)}
	if note.Fault.At == nil {
		note.Fault.At = []string{}
	}
	if r, ok := repairs[aboutKey{of.ID, f.ID}]; ok {
		note.Repair = r.after(f.Last, now)
	}
	return note
}

func sourceState(s production.State) SourceState {
	state := SourceState{Source: s.Source, Problem: production.ProblemOf(s.Err), Said: production.SaidIn(s.Err)}
	if !s.At.IsZero() {
		state.KnownAt = &s.At
	}
	return state
}

// isAside reports whether the person does not want to see an error. It is shown again when
// it happens in a version that came after they said so.
func isAside(f production.Found, repositories []repositoryNow) bool {
	return !f.AsideAt.IsZero() && !slices.ContainsFunc(repositories, func(r repositoryNow) bool {
		return len(r.versions) > 0 && r.versions[0].at.After(f.AsideAt) && f.Last.After(r.versions[0].at)
	})
}

// explain says with which version an error came, and whose work can be the reason.
func (o *Origins) explain(ctx context.Context, note *ErrorNote, repositories []repositoryNow) {
	in, came, ok := cameWith(note.Fault, repositories)
	if !ok {
		if note.Fault.Release != "" {
			note.Since = &Since{Tag: note.Fault.Release}
		}
		return
	}
	note.Since = &came.Since
	suspects := came.commits
	if came.Tag == "" {
		suspects = nil
		for _, v := range in.versions {
			if !v.at.After(came.at) && came.at.Sub(v.at) < shortly {
				suspects = append(suspects, v.commits...)
			}
		}
	}
	all := in.commits()
	taskOf := func(commit string) *Work {
		if i := slices.IndexFunc(all, func(c release.Commit) bool { return c.Hash == commit }); i >= 0 && slices.Contains(suspects, commit) {
			return ownerOf(all, i, in.work)
		}
		return nil
	}
	// The error is of the version that was in use when it happened last, and so are the
	// numbers of its lines.
	if used, ok := lastBefore(in.versions, note.Fault.Last); ok && len(used.commits) > 0 {
		for _, place := range note.Fault.At {
			if w := taskOf(o.commitOf(ctx, in.Folder, used.commits[0], place)); w != nil {
				note.Tasks, note.Likely = []TaskName{w.Task}, true
				return
			}
		}
	}
	for _, commit := range suspects {
		if w := taskOf(commit); w != nil && !slices.Contains(note.Tasks, w.Task) {
			note.Tasks = append(note.Tasks, w.Task)
		}
	}
}

// cameWith returns the version that an error came with: the one that its source names, or
// else the last one before it began.
func cameWith(f production.Fault, repositories []repositoryNow) (in repositoryNow, came version, ok bool) {
	for _, r := range repositories {
		if f.Release != "" {
			if i := slices.IndexFunc(r.versions, func(v version) bool { return v.isCalled(f.Release) }); i >= 0 {
				return r, r.versions[i], true
			}
			continue
		}
		if v, before := lastBefore(r.versions, f.First); before && (!ok || v.at.After(came.at)) {
			in, came, ok = r, v, true
		}
	}
	return in, came, ok
}

type aboutKey struct{ source, fault string }

// repairsIn returns how far the tasks are that are for an error. The task that was made
// last counts.
func repairsIn(repositories []repositoryNow, work []Work) map[aboutKey]*repair {
	last := map[aboutKey]Work{}
	for _, w := range work {
		if w.About == nil || w.About.Kind != store.AboutError || w.Dropped {
			continue
		}
		key := aboutKey{w.About.Source, w.About.ID}
		if before, ok := last[key]; !ok || w.Made.After(before.Made) {
			last[key] = w
		}
	}
	repairs := map[aboutKey]*repair{}
	for key, w := range last {
		if r := repairOf(w, repositories); r != nil {
			repairs[key] = r
		}
	}
	return repairs
}

// repair is a [Repair] before it is known whether the error happened again.
type repair struct {
	Repair
	about store.About
}

// repairOf returns how far the task of w is, or nil when it has ended without work that is
// known here.
func repairOf(w Work, repositories []repositoryNow) *repair {
	r := &repair{Repair: Repair{Task: w.Task, Stage: RepairInWork}, about: *w.About}
	if w.Open {
		return r
	}
	var released version
	landed := false
	for _, in := range repositories {
		tip := ""
		if i := slices.IndexFunc(in.work, func(k Work) bool { return k.Task.ID == w.Task.ID && k.Tip != "" }); i >= 0 {
			tip = in.work[i].Tip
		}
		if tip == "" || !slices.ContainsFunc(in.commits(), func(c release.Commit) bool { return c.Hash == tip }) {
			continue
		}
		landed = true
		i := slices.IndexFunc(in.versions, func(v version) bool { return slices.Contains(v.commits, tip) })
		if i < 0 {
			r.Stage = RepairLanded // and it is as long as one repository is not released
			return r
		}
		if in.versions[i].at.After(released.at) {
			released = in.versions[i]
		}
	}
	if !landed {
		return nil
	}
	r.Stage, r.Tag, r.At = RepairReleased, released.Tag, &released.at
	return r
}

// after returns how far the repair is when the error happened last at a time.
func (r *repair) after(last, now time.Time) *Repair {
	is := r.Repair
	if is.At == nil {
		return &is
	}
	switch in := is.At.Add(rollout); {
	case last.After(in):
		is.Stage = RepairBack
	case now.After(in):
		is.Stage = RepairGone
	}
	return &is
}

// isOver reports whether nobody has to know of the repair any more.
func (r *Repair) isOver(now time.Time) bool {
	return r != nil && r.Stage == RepairGone && now.Sub(*r.At) > goneFor
}

// rank orders errors by what they need from the person.
func (r *Repair) rank() int {
	if r == nil {
		return 0
	}
	return slices.Index([]RepairStage{RepairBack, RepairInWork, RepairLanded, RepairReleased, RepairGone}, r.Stage)
}

// gone returns the errors of a source that it does not have any more since their repair was
// released.
func gone(s production.State, repairs map[aboutKey]*repair, now time.Time) []ErrorNote {
	var notes []ErrorNote
	for key, r := range repairs {
		if key.source != s.Source.ID || r.At == nil || s.Err != nil {
			continue
		}
		if is := r.after(time.Time{}, now); !is.isOver(now) {
			fault := production.Fault{ID: r.about.ID, Title: r.about.Title, URL: r.about.URL, At: []string{}}
			notes = append(notes, ErrorNote{Source: key.source, Fault: fault, Tasks: []TaskName{}, Repair: is})
		}
	}
	return notes
}

// Unanswered returns the new errors that wait for the person: no task is for them, and they
// were not put aside.
func Unanswered(states []production.State, tasks []store.Task) []production.News {
	news := production.NewIn(states)
	return slices.DeleteFunc(news, func(n production.News) bool {
		return slices.ContainsFunc(tasks, func(t store.Task) bool {
			return t.About != nil && t.About.Kind == store.AboutError && t.About.Source == n.Source.ID && t.About.ID == n.ID && t.Status != store.TaskStatusCancelled
		})
	})
}
