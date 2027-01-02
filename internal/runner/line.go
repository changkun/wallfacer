// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
)

// line gives accepted work its turn to land. A landing has its turn when no
// earlier one shares a repository with it, so the work for one repository lands
// in the order in which it was accepted, and work for others does not wait. An
// earlier one that an agent looks at first is passed by those that are ready.
//
// The line is not stored: it is the tasks that are TaskStatusCommitting, by the
// time that they were accepted, and after a restart it is as it was.
type line struct {
	mu       sync.Mutex
	landings []*landing
	stopped  map[string]*Question // the repositories in which nothing lands for now
	taken    map[string]int       // those that something else than a landing uses or waits for
	inUse    map[string]bool      // those that something else uses
	changed  chan struct{}        // closed when a repository may have become free
}

// Question is why the line of a repository stands still. No task is at fault, so
// all of them keep their places until it is settled.
type Question struct {
	Folder string
	Branch string
	// Here and Remote count the commits that only the branch of this computer and
	// only that of the remote have. A person decides what becomes of theirs.
	Here, Remote int
	// NoAnswer is what git said when the remote did not answer. It is asked again
	// from time to time.
	NoAnswer string

	at place.Target
}

// standstill is the error of work in a repository that has a question.
type standstill struct{ *Question }

func (s *standstill) Error() string {
	if s.NoAnswer != "" {
		return fmt.Sprintf("the remote of %s does not answer: %s", s.Folder, s.NoAnswer)
	}
	return fmt.Sprintf("%s has %s of its own in %s, and the remote has %s", s.Branch, commits(s.Here), s.Folder, commits(s.Remote))
}

// Land puts the accepted work of a task in the line and returns at once. The task
// is TaskStatusCommitting. When the server stops before the work is on its
// target, the task stays so, and [Runner.KeepLine] of the next one goes on.
func (r *Runner) Land(taskID uuid.UUID) {
	if task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID); err == nil {
		r.enterLine(r.homeOf(taskID), *task)
	}
}

// KeepLine lands what was accepted before the server started, and merges the parts that had
// passed, in every workspace that is open or opened later. It asks again where a repository
// stands still, and returns when ctx ends.
func (r *Runner) KeepLine(ctx context.Context) {
	r.backgroundWg.Go("line", func() { r.every(ctx, "line-questions", constants.LineQuestionInterval, r.askAgain) })
	r.atEveryOpening(ctx, func(h home) {
		r.enterLine(h, h.store.ListTasksByStatus(ctx, store.TaskStatusCommitting)...)
		r.mergeWhatPassed(ctx, h)
	})
}

// enterLine starts the landings of the tasks. All of them are in the line before
// the first has its turn.
func (r *Runner) enterLine(h home, tasks ...store.Task) {
	n := &r.line
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, task := range tasks {
		if task.Landing == nil || r.shutdownCtx.Err() != nil {
			continue
		}
		if i := slices.IndexFunc(n.landings, func(l *landing) bool { return l.id == task.ID }); i >= 0 {
			n.landings[i].again = true
			continue
		}
		l := newLanding(r, h, task)
		n.landings = append(n.landings, l)
		r.taskBackground("land", task.ID, l.run)
	}
	n.look()
}

// leave takes a landing that is over out of the line.
func (n *line) leave(l *landing) (again bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.landings = slices.DeleteFunc(n.landings, func(other *landing) bool { return other == l })
	n.look()
	return l.again
}

// look gives a turn to every landing that can have one, and tells the tasks their
// places. The caller holds mu.
func (n *line) look() {
	slices.SortStableFunc(n.landings, func(a, b *landing) int {
		if a.running != b.running { // one that came back to its old place waits for those that run
			if a.running {
				return -1
			}
			return 1
		}
		if a.syncs != b.syncs { // the others have to be put on what it brings
			if a.syncs {
				return -1
			}
			return 1
		}
		return cmp.Or(a.accepted.Compare(b.accepted), cmp.Compare(a.id.String(), b.id.String()))
	})
	ahead := map[string]int{}
	for _, l := range n.landings {
		places, free := map[string]store.LandingIn{}, l.ready
		if l.yields {
			for folder, repo := range l.repos {
				places[folder] = store.LandingIn{Place: ahead[repo] + 1, Held: n.holds(repo, l)}
			}
			l.tellPlaces(places)
			continue
		}
		for _, repo := range slices.Compact(slices.Sorted(maps.Values(l.repos))) {
			ahead[repo]++
			if ahead[repo] > 1 || n.holds(repo, l) || n.taken[repo] > 0 {
				free = false
			}
		}
		for folder, repo := range l.repos {
			places[folder] = store.LandingIn{Place: ahead[repo], Held: n.holds(repo, l)}
		}
		l.tellPlaces(places)
		if free && !l.running {
			l.running = true
			close(l.turn)
		}
	}
	if n.changed != nil {
		close(n.changed)
		n.changed = nil
	}
}

// holds reports whether the question of a repository keeps a landing from its turn. One that
// brings the two sides of a branch together is the answer to it. The caller holds mu.
func (n *line) holds(repo string, l *landing) bool {
	q := n.stopped[repo]
	return q != nil && (!l.syncs || q.NoAnswer != "")
}

// yield has others land before a landing that needs time, or ends that. It keeps its place.
func (n *line) yield(l *landing, does bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l.yields = does
	n.look()
}

// waitTurn returns when it is the turn of a landing whose work is committed.
func (n *line) waitTurn(l *landing) error {
	n.mu.Lock()
	l.ready = true
	n.look()
	turn := l.turn
	n.mu.Unlock()
	select {
	case <-turn:
		return nil
	case <-l.ctx.Done():
		return context.Cause(l.ctx)
	}
}

// stop has the line of a repository stand still. The landing that found out
// gives its turn back and keeps its place.
func (n *line) stop(l *landing, q *Question) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stopped == nil {
		n.stopped = map[string]*Question{}
	}
	n.stopped[l.repos[q.Folder]] = q
	l.running, l.turn = false, make(chan struct{})
	l.syncs = l.syncs && q.NoAnswer != "" // it has met the question itself, so it does not answer it
	n.look()
}

// settle has the line of a repository go on after a question.
func (n *line) settle(repo string, q *Question) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stopped[repo] == q {
		delete(n.stopped, repo)
		n.look()
	}
}

// Question returns why nothing lands in the repository of a folder at present, or
// nil. One that the person has answered by hand is settled by it.
func (r *Runner) Question(ctx context.Context, folder string) *Question {
	repo := repositoryOf(ctx, folder)
	r.line.mu.Lock()
	q := r.line.stopped[repo]
	r.line.mu.Unlock()
	if q == nil || !q.isAnswered(ctx) {
		return q
	}
	r.line.settle(repo, q)
	return nil
}

// isAnswered reports whether the branches are not as they were when the question
// came up.
func (q *Question) isAnswered(ctx context.Context) bool {
	if q.NoAnswer != "" {
		return false
	}
	now, err := computer.TipsOf(ctx, q.Folder, q.Branch)
	if err != nil {
		logger.Runner.Warn("look at a branch whose line stands still", "folder", q.Folder, "error", err)
		return false
	}
	return now != q.at
}

// Settle ends the [Question] of a repository on behalf of its person, so that work lands there
// again. A branch and that of the remote are brought together, see [Runner.SyncBranch]; what only
// this computer has goes to the remote with the work that waits. A remote that did not answer is
// asked again. s names the folder.
func (r *Runner) Settle(ctx context.Context, s BranchSync) (Synced, error) {
	repo, q := repositoryOf(ctx, s.Folder), r.Question(ctx, s.Folder)
	switch {
	case q == nil:
		return Synced{}, nil // settled by hand
	case q.NoAnswer == "":
		s.Branch = q.Branch
		return r.SyncBranch(ctx, s)
	}
	r.line.settle(repo, q)
	return Synced{}, nil
}

// askAgain settles the questions that need no answer any more: a person has
// brought the two sides together by hand, or some time has passed since the
// remote did not answer.
func (r *Runner) askAgain(ctx context.Context) {
	r.line.mu.Lock()
	questions := maps.Clone(r.line.stopped)
	r.line.mu.Unlock()
	for repo, q := range questions {
		if q.NoAnswer != "" || q.isAnswered(ctx) {
			r.line.settle(repo, q)
		}
	}
}

// HoldRepository keeps work from landing in the repository of a folder until
// release is called, and returns when what lands there now is done. It is for a
// command that must not run while the branch moves, such as a release.
func (r *Runner) HoldRepository(ctx context.Context, folder string) (release func(), err error) {
	n, repo := &r.line, repositoryOf(ctx, folder)
	if ctx.Err() != nil {
		return nil, context.Cause(ctx) // git may not have said which repository it is
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.taken == nil {
		n.taken, n.inUse = map[string]int{}, map[string]bool{}
	}
	n.taken[repo]++ // the next landing waits, also while this one does
	giveBack := func() {
		if n.taken[repo]--; n.taken[repo] == 0 {
			delete(n.taken, repo)
		}
		n.look()
	}
	for n.inUse[repo] || n.lands(repo) {
		if n.changed == nil {
			n.changed = make(chan struct{})
		}
		changed := n.changed
		n.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
		}
		n.mu.Lock()
		if ctx.Err() != nil {
			giveBack()
			return nil, context.Cause(ctx)
		}
	}
	n.inUse[repo] = true
	return sync.OnceFunc(func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.inUse, repo)
		giveBack()
	}), nil
}

// lands reports whether a landing has its turn in a repository. The caller holds
// mu.
func (n *line) lands(repo string) bool {
	return slices.ContainsFunc(n.landings, func(l *landing) bool {
		return l.running && slices.Contains(slices.Collect(maps.Values(l.repos)), repo)
	})
}

// errTakenOut ends a landing on behalf of its person.
var errTakenOut = errors.New("the task was taken out of the line")

// TakeOut takes a task out of the line, and returns when nothing works on it any
// more. The task waits for its person then. It returns [store.ErrPublished] when
// others may have the work by now, and [store.ErrNotLanding] when the task has
// left the line by itself.
func (r *Runner) TakeOut(ctx context.Context, taskID uuid.UUID) error {
	n := &r.line
	n.mu.Lock()
	i := slices.IndexFunc(n.landings, func(l *landing) bool { return l.id == taskID })
	if i < 0 {
		n.mu.Unlock()
		return r.taskStore(taskID).TakeOut(ctx, taskID)
	}
	l := n.landings[i]
	if l.late {
		n.mu.Unlock()
		return store.ErrPublished
	}
	l.cancel(errTakenOut)
	n.mu.Unlock()
	select {
	case <-l.done:
		if l.taken {
			return nil
		}
		return store.ErrNotLanding
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// tooLate says whether a landing can still be taken out. It returns the reason
// when it has been.
func (n *line) tooLate(l *landing, late bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if l.ctx.Err() != nil {
		return context.Cause(l.ctx)
	}
	l.late = late
	return nil
}

// repositoryOf names the repository of a folder. Several working copies of one
// have the same name. A folder that is no repository is one by itself.
func repositoryOf(ctx context.Context, folder string) string {
	dir := folder
	if at, err := gitfolder.Of(ctx, folder); err == nil {
		dir = at.Common
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return filepath.Clean(dir)
}
