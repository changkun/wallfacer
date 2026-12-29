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
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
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

// askHost finds out what became of the pull request of a part, and stores it. One
// that has ended is news for the person, unless it was merged with all of the
// work: they accept the work again when they want another one.
func (l *landing) askHost(ctx context.Context, p *part, way shipchoice.Land) error {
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
		err = fetchMerged(ctx, p.folder, *pull)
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
func (l *landing) notOnHost(p *part) error {
	if !l.r.choicesOf(l.home).ShippingFor(p.folder).Land.ByPull() {
		return forPerson(store.ProblemHost, nil, "In %s work lands by a pull request, and %s is not on GitHub, so there can be none. An owner of %[1]s can leave it out of the rules.",
			l.r.rules.From(p.folder).Organization, p.name())
	}
	return forPerson(store.ProblemHost, nil, "%s is not on GitHub, so there can be no pull request. Choose another way for it in the settings of the workspace.", p.name())
}

// pullOf returns the pull request that a part is in, or nil. A closed one can be
// opened again on the host. When it was not, somebody may have opened another.
func (l *landing) pullOf(ctx context.Context, repo github.Repo, p *part) (*github.Pull, error) {
	if p.pull.ID != "" && p.pull.Merged == "" {
		pull, err := l.r.host.Pull(ctx, p.pull.ID)
		if err != nil || !p.pull.Closed || pull.State != github.PullClosed {
			return &pull, err
		}
	}
	return l.r.host.PullOf(ctx, repo, p.branchThere())
}

// hear stores what the host says about the pull request of a part.
func (l *landing) hear(ctx context.Context, p *part, pull github.Pull, way shipchoice.Land) error {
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
		return forPerson(store.ProblemMerged, nil, "The pull request #%d of %s was merged without the last changes. Accept the work again to land them as well.", ref.Number, p.name())
	case github.PullClosed:
		return forPerson(store.ProblemClosed, nil, "The pull request #%d of %s was closed without a merge. Accept the work again if it should land all the same.", ref.Number, p.name())
	}
	return nil
}

// nothingElse finds out whether the parts of a landing that nobody has accepted
// have more than what was merged.
func nothingElse(parts []*part) error {
	for _, p := range parts {
		more := !p.empty && !p.merged
		if p.plain {
			changes, err := foldercopy.Compare(p.worktree, p.folder)
			if err != nil {
				return err
			}
			more = !changes.Empty()
		}
		if more {
			return forPerson(store.ProblemMerged, nil, "A pull request of this work was merged. The changes in %s are not in it: accept the work to land them as well.", p.name())
		}
	}
	return nil
}

// branchThere returns the name that the branch of the work has on the host. It is
// another one for a task that goes on with the pull request of somebody else.
func (p *part) branchThere() string { return cmp.Or(p.pull.Branch, p.branch) }

// refTo returns what a task stores of a pull request for the same branch.
func (p *part) refTo(pull github.Pull) store.PullRef {
	return store.PullRef{ID: pull.ID, Number: pull.Number, URL: pull.URL, Branch: p.pull.Branch, Wanted: p.wanted}
}

func (l *landing) keepPull(p *part, ref store.PullRef) error {
	if p.pull == ref {
		return nil
	}
	p.pull = ref
	return l.store.SetPull(l.taskRecord.ctx, l.id, p.folder, ref)
}

// fetchMerged gets the commit as which a pull request was merged, and its last one
// before that: others may have pushed it, and its branch may be gone.
func fetchMerged(ctx context.Context, folder string, pull github.Pull) error {
	return cmp.Or(fetchMissing(ctx, folder, pull.Merged), fetchMissing(ctx, folder, pull.Head, pull.Ref()))
}

// fetchMissing brings the branches of the remote, or the refs, unless the commit is
// here already.
func fetchMissing(ctx context.Context, folder, commit string, refs ...string) error {
	if here, err := gitbranch.Tip(ctx, folder, commit); err != nil || here != "" {
		return err
	}
	return gitremote.Fetch(ctx, folder, refs...)
}

// isMerged reports whether the pull request of a part was merged with all of its
// work. The part is published then, as the commit that the host has made of it.
func (l *landing) isMerged(ctx context.Context, p *part) (bool, error) {
	if p.pull.Merged == "" {
		return false, nil
	}
	all, err := gitbranch.Has(ctx, p.folder, p.pull.Head, p.tip)
	if err != nil || !all {
		return false, err
	}
	if p.base, err = gitbranch.Before(ctx, p.folder, p.pull.Merged, p.pull.Head); err != nil {
		return false, err
	}
	p.tip, p.merged, p.published = p.pull.Merged, true, true
	return true, nil
}

// hostRefuses decides who has to do something about an answer of the host.
func (l *landing) hostRefuses(ctx context.Context, p *part, err error) error {
	switch {
	case ctx.Err() != nil:
		return err
	case errors.Is(err, github.ErrNotConnected), errors.Is(err, github.ErrNoApp), errors.Is(err, github.ErrUnauthorized), errors.Is(err, github.ErrNotRead):
		return forPerson(store.ProblemHost, err, "There is no connection to GitHub, which the pull request for %s needs. Connect it in the settings, then accept the work again.", p.name())
	case errors.Is(err, github.ErrForbidden), errors.Is(err, github.ErrNotFound):
		return forPerson(store.ProblemHost, err, "GitHub does not let wallfacer work with the pull requests of %s. Add the repository to the connection in the settings, then accept the work again.", p.name())
	case errors.Is(err, github.ErrRefused):
		return forPerson(store.ProblemRefused, err, "GitHub does not take the pull request for %s.", p.name())
	default:
		return &standstill{&Question{Folder: p.folder, Branch: p.target, NoAnswer: err.Error()}}
	}
}

// grow puts the work of a part on its base when others can have its branch
// already. The branch keeps its commits then, so that no push overwrites one and
// a review keeps its place. A conflict is told with the name of the other side.
func (r *Runner) grow(ctx context.Context, p *part, published string) error {
	if p.pull.Head != "" {
		// An agent that has rewritten its commits means what it has now.
		if err := gitbranch.Supersede(ctx, p.worktree, p.pull.Head, "Replace the earlier commits"); err != nil {
			return err
		}
	}
	fork, err := gitbranch.Fork(ctx, p.worktree, "HEAD", published)
	if err != nil {
		return err
	}
	common, err := gitbranch.Has(ctx, p.worktree, p.base, fork)
	if err != nil {
		return err
	}
	if common { // nothing of this work: it is left from an earlier attempt at the task
		if err := gitbranch.Supersede(ctx, p.worktree, published, "Replace the earlier attempt"); err != nil {
			return err
		}
	} else if err := r.merge(ctx, p, p.branchThere(), published); err != nil {
		return err
	}
	return r.merge(ctx, p, p.target, p.base)
}

// merge brings a commit of the branch with this name into the work of a part.
func (r *Runner) merge(ctx context.Context, p *part, branch, commit string) error {
	err := gitbranch.Merge(ctx, p.worktree, commit, "Merge "+branch)
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		return r.conflictMessage(ctx, p, incoming{branch: branch, commit: commit, merges: true}, conflict.Files)
	}
	return err
}

// goOn puts what was not merged with the pull request of a part on its base. It
// does nothing for a part whose pull request was not merged.
func (r *Runner) goOn(ctx context.Context, p *part) error {
	if p.pull.Merged == "" {
		return nil
	}
	for _, q := range []struct{ in, commit string }{{p.base, p.pull.Merged}, {"HEAD", p.pull.Head}} {
		if has, err := gitbranch.Has(ctx, p.worktree, q.in, q.commit); err != nil || !has {
			return err // it was merged into another branch, or the agent has begun anew
		}
	}
	if has, err := gitbranch.Has(ctx, p.worktree, "HEAD", p.pull.Merged); err != nil || has {
		return err // done by an earlier try
	}
	err := gitbranch.Continue(ctx, p.worktree, p.pull.Head, p.base)
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		return r.conflictMessage(ctx, p, incoming{branch: p.target, commit: p.base, merges: true}, conflict.Files)
	}
	return err
}

// propose pushes the branch of a part and opens a pull request for it, unless it
// has one.
func (l *landing) propose(ctx context.Context, p *part) error {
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
		onto := gitbranch.Upstream(ctx, p.folder, p.target)
		var kept string
		if e := l.keeps(ctx, task, p); e != nil {
			kept = e.String()
		}
		title, text := shipping.PullText(task, l.shipping(p).Check, shipping.Closing(task, repo, p.folder, onto), kept)
		pull, err := l.r.host.Propose(ctx, repo, github.Proposal{
			Branch: p.branchThere(), Onto: onto, Title: title, Text: text,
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
