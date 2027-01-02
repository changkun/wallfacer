// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// Work can get to others through a pull request. Its landing is over when the pull
// request is open, so that no work behind it waits for a review or a check. The
// host has the last word then: when it has merged or closed the pull request, the
// task enters the line again, and that landing brings the result here.

// Host is where repositories have pull requests. [shipping.GitHub] is one.
type Host interface {
	// RepoOf returns the repository that a folder comes from. It is false for one
	// from somewhere else.
	RepoOf(folder string) (github.Repo, bool)
	Propose(ctx context.Context, repo github.Repo, p github.Proposal) (github.Pull, error)
	// PullOf returns the open pull request of a branch, or nil.
	PullOf(ctx context.Context, repo github.Repo, branch string) (*github.Pull, error)
	// Pull returns what became of a pull request.
	Pull(ctx context.Context, id string) (github.Pull, error)
}

// errOnHost ends a landing whose work is in a pull request now.
var errOnHost = errors.New("the work waits for the host")

func (r *Runner) repoOnHost(folder string) (github.Repo, bool) {
	if r.host == nil {
		return github.Repo{}, false
	}
	return r.host.RepoOf(folder)
}

// askHost finds out what became of the pull request of a share, and stores it. One
// that has ended is news for the person, unless it was merged with all of the
// work: they accept the work again when they want another one.
func (l *landing) askHost(ctx context.Context, p *share, way shipchoice.Land) error {
	repo, known := l.r.repoOnHost(p.folder)
	// What brought the work here is an answer of the host, or it has to go there.
	needed := way.ByPull() || l.onHost
	switch {
	case way.ByPull() && !known:
		return l.notOnHost(p)
	case !known, !needed && !p.pull.IsOpen():
		return nil
	}
	pull, err := l.pullOf(ctx, repo, p)
	if err == nil && pull != nil && pull.State == github.PullMerged {
		err = l.r.fetchMerged(ctx, p.folder, *pull)
	}
	switch {
	case err != nil && needed:
		return l.hostRefuses(ctx, p, err)
	case err != nil: // it is only good to know
		logger.Runner.Warn("what became of a pull request is not known", "task", l.id, "folder", p.folder, "error", err)
		return nil
	case pull == nil:
		return nil
	}
	return l.hear(ctx, p, *pull, way)
}

// notOnHost says that there can be no pull request, and who can change that: whoever wants one.
func (l *landing) notOnHost(p *share) error {
	if !l.r.choicesOf(l.home).ShippingFor(p.folder).Land.ByPull() {
		return forPerson(store.ProblemHost, nil, "%s requires pull requests, but %s is not on GitHub. An owner of %[1]s can exclude it from the rules.",
			l.r.rules.From(p.folder).Organization, p.name())
	}
	return forPerson(store.ProblemHost, nil, "%s is not on GitHub, so it cannot have pull requests. Choose another way to merge in the workspace settings.", p.name())
}

// pullOf returns the pull request that a share is in, or nil. A closed one can be
// opened again on the host. When it was not, somebody may have opened another.
func (l *landing) pullOf(ctx context.Context, repo github.Repo, p *share) (*github.Pull, error) {
	if p.pull.ID != "" && p.pull.Merged == "" {
		pull, err := l.r.host.Pull(ctx, p.pull.ID)
		if err != nil || !p.pull.Closed || pull.State != github.PullClosed {
			return &pull, err
		}
	}
	return l.r.host.PullOf(ctx, repo, p.branchThere())
}

// hear stores what the host says about the pull request of a share.
func (l *landing) hear(ctx context.Context, p *share, pull github.Pull, way shipchoice.Land) error {
	ref := p.pull
	if ref.ID != pull.ID {
		ref = p.refTo(pull)
	}
	switch pull.State {
	case github.PullMerged:
		ref.Merged, ref.Head = pull.Merged, pull.Head
	case github.PullClosed:
		ref.Closed = true
	default:
		ref.Closed = false // it was opened again
		// Nothing has changed since it was pushed. Unless a person asks for it, what
		// is new on the target is no reason to push again: that takes approvals back.
		p.away = way.ByPull() && l.onHost && ref.Head == p.tip
		p.published = p.away
	}
	if err := l.keepPull(p, ref); err != nil {
		return err
	}
	if all, err := l.isMerged(ctx, p); all || err != nil || !way.ByPull() && !l.onHost {
		return err
	}
	switch pull.State {
	case github.PullMerged:
		return forPerson(store.ProblemMerged, nil, "The pull request #%d of %s was merged without the latest changes. To merge them, %s.", ref.Number, p.name(), l.mergeAgain())
	case github.PullClosed:
		return forPerson(store.ProblemClosed, nil, "The pull request #%d of %s was closed without merging. To merge the work anyway, %s.", ref.Number, p.name(), l.mergeAgain())
	}
	return nil
}

// nothingElse finds out whether the shares of a landing that nobody has accepted
// have more than what was merged.
func (l *landing) nothingElse(shares []*share) error {
	for _, p := range shares {
		more := !p.empty && !p.merged
		if p.plain {
			back, err := l.r.place.Copy(p.folder, p.worktree).IsBack(l.ctx)
			if err != nil {
				return err
			}
			more = !back
		}
		if more {
			return forPerson(store.ProblemMerged, nil, "A pull request of this work was merged without the changes in %s. Select Merge to merge them.", p.name())
		}
	}
	return nil
}

// branchThere returns the name that the branch of the work has on the host. It is
// another one for a task that goes on with the pull request of somebody else.
func (p *share) branchThere() string { return cmp.Or(p.pull.Branch, p.branch) }

// refTo returns what a task stores of a pull request for the same branch.
func (p *share) refTo(pull github.Pull) store.PullRef {
	return store.PullRef{ID: pull.ID, Number: pull.Number, URL: pull.URL, Branch: p.pull.Branch, Wanted: p.wanted}
}

func (l *landing) keepPull(p *share, ref store.PullRef) error {
	if p.pull == ref {
		return nil
	}
	p.pull = ref
	return l.store.SetPull(l.taskRecord.ctx, l.id, p.folder, ref)
}

// fetchMerged gets the commit as which a pull request was merged, and its last one
// before that: others may have pushed it, and its branch may be gone.
func (r *Runner) fetchMerged(ctx context.Context, folder string, pull github.Pull) error {
	repo := r.place.Repository(folder)
	_, err := repo.Bring(ctx, pull.Merged, place.Source{})
	_, before := repo.Bring(ctx, pull.Head, place.Source{Pull: pull.Number})
	return cmp.Or(err, before)
}

// isMerged reports whether the pull request of a share was merged with all of its
// work. The share is published then, as the commit that the host has made of it.
func (l *landing) isMerged(ctx context.Context, p *share) (bool, error) {
	if p.pull.Merged == "" {
		return false, nil
	}
	before, all, err := l.r.place.Repository(p.folder).BeforeMerge(ctx, p.pull.Merged, p.pull.Head, p.tip)
	if err != nil || !all {
		return false, err
	}
	p.base, p.tip, p.merged, p.published = before, p.pull.Merged, true, true
	return true, nil
}

// hostRefuses decides who has to do something about an answer of the host.
func (l *landing) hostRefuses(ctx context.Context, p *share, err error) error {
	switch {
	case ctx.Err() != nil:
		return err
	case errors.Is(err, github.ErrNotConnected), errors.Is(err, github.ErrNoApp), errors.Is(err, github.ErrUnauthorized), errors.Is(err, github.ErrNotRead):
		return forPerson(store.ProblemHost, err, "GitHub is not connected, so no pull request could be opened for %s. Connect it in Settings › Connections, then %s.", p.name(), l.mergeAgain())
	case errors.Is(err, github.ErrForbidden), errors.Is(err, github.ErrNotFound):
		return forPerson(store.ProblemHost, err, "Wallfacer has no access to the pull requests of %s. Add the repository in Settings › Connections, then %s.", p.name(), l.mergeAgain())
	case errors.Is(err, github.ErrRefused):
		return forPerson(store.ProblemRefused, err, "GitHub rejected the pull request for %s.", p.name())
	default:
		return &standstill{&Question{Folder: p.folder, Branch: p.target, NoAnswer: err.Error()}}
	}
}

// propose pushes the branch of a share and opens a pull request for it, unless it
// has one.
func (l *landing) propose(ctx context.Context, p *share) error {
	if err := l.send(ctx, p, p.branchThere()); err != nil {
		return err
	}
	ref, said := p.pull, "Pushed to the pull request #%d of %s: %s"
	if !ref.IsOpen() {
		task, err := l.read()
		if err != nil {
			return err
		}
		repo, _ := l.r.repoOnHost(p.folder)
		var kept string
		if e := l.keeps(ctx, task, p); e != nil {
			kept = e.String()
		}
		title, text := shipping.PullText(task, p.commands(), shipping.Closing(ctx, l.r.place, task, repo, p.folder, p.onto), kept)
		pull, err := l.r.host.Propose(ctx, repo, github.Proposal{
			Branch: p.branchThere(), Onto: p.onto, Title: title, Text: text,
		})
		if err != nil {
			return l.hostRefuses(ctx, p, err)
		}
		ref, said = p.refTo(pull), "Opened the pull request #%d of %s: %s"
	}
	ref.Head = p.tip
	if err := l.keepPull(p, ref); err != nil {
		return err
	}
	p.away = true
	l.note(fmt.Sprintf(said, ref.Number, p.name(), ref.URL))
	return nil
}
