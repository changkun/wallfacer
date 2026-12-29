// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// TaskMaker makes a task in a workspace, and has it start.
type TaskMaker func(ctx context.Context, workspace string, task store.TaskCreateOptions) error

// afterwards is what the server knows of the hooks that come after work has landed or was
// released. They run one after the other in each repository, so that of two deployments the
// one of the later commit is the later one.
type afterwards struct {
	mu   sync.Mutex
	last map[string]chan struct{} // by repository, closed when what came last has run
	make TaskMaker
}

// queue takes the next turn in a repository. ready is closed once the turn is there, and leave
// lets the one after it have its turn.
func (a *afterwards) queue(repo string) (ready <-chan struct{}, leave func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	before, mine := a.last[repo], make(chan struct{})
	if before == nil {
		before = make(chan struct{})
		close(before)
	}
	if a.last == nil {
		a.last = map[string]chan struct{}{}
	}
	a.last[repo] = mine
	return before, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		close(mine)
		if a.last[repo] == mine {
			delete(a.last, repo)
		}
	}
}

// SetTaskMaker registers what makes the tasks of the instructions for after a landing.
func (r *Runner) SetTaskMaker(fn TaskMaker) {
	r.after.mu.Lock()
	defer r.after.mu.Unlock()
	r.after.make = fn
}

// published is work that is with others now, in one folder of a person.
type published struct {
	at      hooks.Moment
	folder  string
	base    string // the commit before the work, or empty
	commit  string // empty for a folder that is in no repository
	version string // of a release
}

// afterHooks returns what comes in a folder once work is with others: commands, and
// instructions, which are tasks of their own. The file of the repository counts as it is in the
// commit of the work. The error can be a [*hookfile.Held].
func (r *Runner) afterHooks(ctx context.Context, h home, on published) (commands, instructions []hooks.Hook, err error) {
	file, err := hookfile.Read(ctx, on.folder, on.commit)
	if err != nil {
		return nil, nil, err
	}
	all, err := r.hookFiles.At(r.choicesOf(h), on.folder, file, on.at)
	for _, hook := range all {
		if hook.Kind() == hooks.Instruction {
			instructions = append(instructions, hook)
		} else {
			commands = append(commands, hook)
		}
	}
	return commands, instructions, err
}

// runs returns the runs of commands that are about to begin.
func (p published) runs(commands []hooks.Hook) []store.HookRun {
	runs := make([]store.HookRun, 0, len(commands))
	for _, hook := range commands {
		run := hookRunOf(hook, p.at, p.folder, nil)
		run.ID, run.Started, run.Queued, run.Commit, run.Version = uuid.NewString(), time.Now().UTC(), true, p.commit, p.version
		runs = append(runs, run)
	}
	return runs
}

// followed is what comes in one folder after the work of a task has landed there.
type followed struct {
	published
	commands, instructions []hooks.Hook
	runs                   []store.HookRun // of the commands
}

// following is what comes after the work of a task has landed.
type following struct {
	each []followed
	held *hookfile.Held // nothing of it comes before the person has answered to this
}

func (f following) stored() store.Following {
	var next store.Following
	for _, one := range f.each {
		next.Runs = append(next.Runs, one.runs...)
	}
	if f.held != nil {
		next.Held = &store.HeldHooks{Moment: hooks.Landed, Folder: f.held.File.Folder}
	}
	return next
}

// follows finds what comes after the last time that work of a task has landed.
func (r *Runner) follows(ctx context.Context, h home, task *store.Task) (following, error) {
	var next following
	for _, on := range landedLast(task) {
		commands, instructions, err := r.afterHooks(ctx, h, on)
		if held, is := errors.AsType[*hookfile.Held](err); is {
			return following{held: held}, nil
		}
		if err != nil {
			return following{}, err
		}
		if task.FromHook != "" { // two could go on for ever
			instructions = nil
		}
		next.each = append(next.each, followed{on, commands, instructions, on.runs(commands)})
	}
	return next, nil
}

// landedLast returns the work of a task that has landed last, by folder.
func landedLast(task *store.Task) (all []published) {
	landings := task.Landings()
	if len(landings) == 0 {
		return nil
	}
	last := landings[len(landings)-1]
	for _, folder := range slices.Sorted(maps.Keys(last.Commits)) {
		on := published{at: hooks.Landed, folder: folder, base: last.Bases[folder], commit: last.Commits[folder]}
		if !isRepository(folder) { // its commits are those of the working copy
			on.base, on.commit = "", ""
		}
		all = append(all, on)
	}
	return all
}

// hasLanded stores that the work of a task has landed, and has begin what follows. Whatever is
// wrong with that stops nothing any more, because the work is with others.
func (l *landing) hasLanded() {
	var next following
	task, err := l.read()
	if err == nil && len(task.Landings()) > len(task.Merges) { // else nothing new is there
		next, err = l.r.follows(l.taskRecord.ctx, l.home, task)
	}
	if err != nil {
		l.event(store.EventTypeError, map[string]string{"error": "The hooks for after merging did not run: " + err.Error()})
	}
	if err := l.store.Landed(l.taskRecord.ctx, l.id, next.stored()); err != nil {
		l.check("that the work has landed", err)
		return
	}
	if next.held != nil {
		l.note(next.held.Error())
	}
	l.r.begin(l.home, l.taskRecord, task, next)
}

// GoOnAfterLanding has begin what follows the work of a task that has landed, once the person
// has answered to the hooks of its repositories.
func (r *Runner) GoOnAfterLanding(taskID uuid.UUID) error {
	h, t := r.homeOf(taskID), r.record(taskID)
	task, err := t.read()
	if err != nil || task.Status != store.TaskStatusDone || task.HeldHooks == nil {
		return err
	}
	next, err := r.follows(t.ctx, h, task)
	if err != nil {
		return err
	}
	stored := next.stored()
	if stored.Held != nil && *stored.Held == *task.HeldHooks {
		return nil
	}
	if err := t.store.GoOnAfterLanding(t.ctx, t.id, stored); err != nil {
		return err
	}
	r.begin(h, t, task, next)
	return nil
}

// begin has run what follows the work of a task, once that is stored.
func (r *Runner) begin(h home, t taskRecord, task *store.Task, next following) {
	about, order := map[string][]string{}, []hooks.Hook(nil)
	for _, one := range next.each {
		r.runAfter(h, t.id.String(), one.published, one.commands, one.runs, taskShelf{t})
		for _, hook := range one.instructions { // the same one is one task for all folders
			if about[hook.Of()] == nil {
				order = append(order, hook)
			}
			about[hook.Of()] = append(about[hook.Of()], one.about(task))
		}
	}
	for _, hook := range order {
		made := store.TaskCreateOptions{FromHook: hooks.Landed, CreatedBy: task.CreatedBy, OrgID: task.OrgID}
		if err := r.taskAfter(t.ctx, h, hook, made, about[hook.Of()]); err != nil {
			t.event(store.EventTypeError, map[string]string{"error": fmt.Sprintf("The hook “%s” could not start a task: %v", hook.Label(), err)})
			continue
		}
		t.note(fmt.Sprintf("The hook “%s” started a task.", hook.Label()))
	}
}

// about says what an instruction follows, for the agent of the new task.
func (p published) about(task *store.Task) string {
	in := filepath.Base(p.folder)
	switch {
	case p.version != "":
		return fmt.Sprintf("This task follows the release %s of %s, which is the commit %s.", p.version, in, p.commit)
	case p.commit == "":
		return fmt.Sprintf("This task follows the changes of the task “%s” in %s.", task.Label(), in)
	}
	return fmt.Sprintf("This task follows the task “%s”, whose work was merged in %s. `git diff %s %s` shows it.", task.Label(), in, p.base, p.commit)
}

// taskAfter has an instruction become a task of its own. made has what is not of the hook.
func (r *Runner) taskAfter(ctx context.Context, h home, hook hooks.Hook, made store.TaskCreateOptions, about []string) error {
	r.after.mu.Lock()
	begin := r.after.make
	r.after.mu.Unlock()
	if begin == nil {
		return errors.New("nothing here makes tasks")
	}
	made.Title, made.Prompt, made.ModelOverride = hook.Label(), hook.Ask+"\n\n"+strings.Join(about, "\n"), hook.Model
	return begin(ctx, h.id, made)
}

// shelf is where runs are kept that are known before they begin: with a task, or for a release
// with the workspace.
type shelf interface {
	StartHook(ctx context.Context, run string) error
	EndHook(ctx context.Context, run string, end store.HookEnd) error
	// DropHooks forgets runs that never came to run.
	DropHooks(ctx context.Context, runs []string) error
}

// taskShelf keeps the runs with a task.
type taskShelf struct{ taskRecord }

func (t taskShelf) StartHook(ctx context.Context, run string) error {
	return t.store.StartHook(ctx, t.id, run)
}

func (t taskShelf) EndHook(ctx context.Context, run string, end store.HookEnd) error {
	return t.store.EndHook(ctx, t.id, run, end)
}

func (t taskShelf) DropHooks(ctx context.Context, runs []string) error {
	return t.store.DropHooks(ctx, t.id, runs)
}

// runAfter runs commands in a new copy of a commit, when those before have run in the same
// repository. Their runs are on the shelf already. The first that does not pass is the last
// one. It returns at once, with the turn taken, and holds the workspace open until they have
// ended, because the task is done and nobody may look at its board.
func (r *Runner) runAfter(h home, task string, on published, commands []hooks.Hook, runs []store.HookRun, keep shelf) {
	if len(commands) == 0 {
		return
	}
	ready, leave := r.after.queue(repositoryOf(r.shutdownCtx, on.folder))
	label := "after-" + runs[0].ID
	if !r.backgroundWg.Add(label) {
		leave()
		return // the server stops, and the next start finds the runs without an end
	}
	release := func() {}
	if r.workspaceManager != nil {
		release = r.workspaceManager.Hold(h.key)
	}
	go func() {
		defer r.backgroundWg.Done(label)
		defer release()
		defer leave()
		select {
		case <-ready:
		case <-r.shutdownCtx.Done():
			return
		}
		err := r.doAfter(r.shutdownCtx, h, task, on, commands, runs, keep)
		if errors.Is(err, store.ErrHookRunNotFound) || errors.Is(err, store.ErrTaskNotFound) {
			return // the next landing of the task has taken their place, or the task is deleted
		}
		if err != nil {
			logger.Runner.Error("how the hooks after a landing have ended is not stored", "folder", on.folder, "moment", on.at, "error", err)
		}
	}()
}

// doAfter is runAfter once it is their turn. Its error is about the shelf.
func (r *Runner) doAfter(ctx context.Context, h home, task string, on published, commands []hooks.Hook, runs []store.HookRun, keep shelf) error {
	giveBack, err := r.hooking.place(ctx, func() int { return r.mostHooks(h) })
	if err != nil {
		return nil // the server stops
	}
	defer giveBack()
	stored := context.WithoutCancel(ctx) // what has happened is on record also when the server stops
	dir, remove, noCopy := "", func() {}, error(nil)
	defer func() { remove() }()
	for i, hook := range commands {
		if err := keep.StartHook(stored, runs[i].ID); err != nil {
			return err
		}
		if i == 0 {
			dir, remove, noCopy = r.copyForAfter(ctx, on)
		}
		end := hookEnd{store.HookEnd{Outcome: hooks.Impossible}, noCopy}
		if noCopy == nil {
			end = r.execAfter(ctx, hook, runs[i].ID, hooks.Work{
				Task: task, Moment: on.at, Folder: on.folder, Copy: dir, Base: on.base, Commit: on.commit, Version: on.version,
			})
		}
		end.Outputs = []string{end.whole()}
		if err := keep.EndHook(stored, runs[i].ID, end.HookEnd); err != nil {
			return err
		}
		if end.Outcome != hooks.Passed {
			var left []string
			for _, run := range runs[i+1:] {
				left = append(left, run.ID)
			}
			return keep.DropHooks(stored, left)
		}
	}
	return nil
}

// execAfter runs a command with its limit. What it prints can be read meanwhile.
func (r *Runner) execAfter(ctx context.Context, hook hooks.Hook, run string, on hooks.Work) hookEnd {
	limit := hook.Limit(on.Moment)
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("this took longer than %s", limit))
	defer cancel()
	live, leave := r.hooking.begin(run)
	defer leave()
	end := execHook(ctx, hook, on, live)
	if end.err != nil && ctx.Err() != nil {
		end.err = context.Cause(ctx)
	}
	return end
}

// whole is what a command has printed, and below it why it could not run. No message has that
// for the person, as before the merge.
func (e hookEnd) whole() string {
	if e.err == nil || e.Outcome == hooks.Failed && e.output() != "" {
		return e.output()
	}
	return strings.TrimSpace(e.output() + "\n\n" + e.err.Error())
}

// afterPrefix is what the folders with the copies for these hooks begin with. There is one for
// each repository, since only one is needed at a time.
const afterPrefix = "after-"

// copyForAfter makes the copy in which commands run after work is with others. It is of that
// commit, whatever the person has in their folder. remove can be called in any case.
func (r *Runner) copyForAfter(ctx context.Context, on published) (dir string, remove func(), err error) {
	sum := sha256.Sum256([]byte(repositoryOf(ctx, on.folder)))
	place := filepath.Join(r.worktreesDir, afterPrefix+hex.EncodeToString(sum[:8]))
	dir = filepath.Join(place, filepath.Base(on.folder))
	const branch = "wallfacer/after"
	remove = func() {
		forget(ctx, map[string]string{on.folder: dir}, branch)
		r.removeFolder(place)
	}
	remove() // what is left of a server that was killed
	if on.commit == "" {
		if err := os.MkdirAll(place, 0o755); err != nil {
			return "", remove, err
		}
		return dir, remove, foldercopy.Make(on.folder, dir)
	}
	return dir, remove, workcopy.Copy{Folder: on.folder, Dir: dir}.Make(ctx, branch, on.commit)
}

// ErrOtherHook is returned for a run that cannot be done again, because its hook is not set any
// more as it was.
var ErrOtherHook = errors.New("the hook of this run is not set any more")

// again finds the hook of a run after work is with others.
func (r *Runner) again(ctx context.Context, h home, on published, run store.HookRun) (hooks.Hook, error) {
	commands, _, err := r.afterHooks(ctx, h, on)
	if err != nil {
		return hooks.Hook{}, err
	}
	at := slices.IndexFunc(commands, func(hook hooks.Hook) bool { return hook.Of() == run.Of })
	if at < 0 {
		return hooks.Hook{}, ErrOtherHook
	}
	return commands[at], nil
}

// RunAgainAfterLanding runs a command again that ran after the work of a task had landed, on
// the same commit. The error can be a [*hookfile.Held], or ErrOtherHook.
func (r *Runner) RunAgainAfterLanding(ctx context.Context, taskID uuid.UUID, run store.HookRun) error {
	h, t := r.homeOf(taskID), r.record(taskID)
	task, err := t.read()
	if err != nil {
		return err
	}
	on := published{at: hooks.Landed, folder: run.Folder, commit: run.Commit}
	for _, m := range task.Merges {
		if m.Commits[run.Folder] == run.Commit {
			on.base = m.Bases[run.Folder]
		}
	}
	hook, err := r.again(ctx, h, on, run)
	if err != nil {
		return err
	}
	runs := on.runs([]hooks.Hook{hook})
	if runs[0].ID, err = t.store.BeginHook(t.ctx, taskID, runs[0]); err != nil {
		return err
	}
	r.runAfter(h, taskID.String(), on, []hooks.Hook{hook}, runs, taskShelf{t})
	return nil
}

// Released has run what comes after a release of a repository, in the workspace with a key. It
// is about the commit of the tag, because the command of a release can make one of its own. Its
// error means that not all of that begins.
func (r *Runner) Released(ctx context.Context, key, folder, version string) error {
	commit, err := gitref.Tip(ctx, folder, "refs/tags/"+version)
	if err != nil {
		return err
	}
	if commit == "" {
		return fmt.Errorf("%s has no tag %s", folder, version)
	}
	h, on := r.homeAt(key), published{at: hooks.Released, folder: folder, commit: commit, version: version}
	commands, instructions, err := r.afterHooks(ctx, h, on)
	if err != nil {
		return err
	}
	if err := r.runReleased(h, on, commands); err != nil {
		return err
	}
	var failed []error
	for _, hook := range instructions {
		if err := r.taskAfter(ctx, h, hook, store.TaskCreateOptions{FromHook: hooks.Released}, []string{on.about(nil)}); err != nil {
			failed = append(failed, fmt.Errorf("start a task for %q: %w", hook.Label(), err))
		}
	}
	return errors.Join(failed...)
}

func (r *Runner) runReleased(h home, on published, commands []hooks.Hook) error {
	runs := on.runs(commands)
	if len(runs) == 0 {
		return nil
	}
	if err := h.store.Released().Begin(runs); err != nil {
		return err
	}
	r.runAfter(h, "", on, commands, runs, h.store.Released())
	return nil
}

// MayRelease returns a [*hookfile.Held] while the person has to answer to the hooks that would
// run after a release of a commit.
func (r *Runner) MayRelease(ctx context.Context, key, folder, commit string) error {
	_, _, err := r.afterHooks(ctx, r.homeAt(key), published{at: hooks.Released, folder: folder, commit: commit})
	return err
}

// RunAgainAfterRelease runs a command again that ran after a release, on the same commit. The
// error can be a [*hookfile.Held], or ErrOtherHook.
func (r *Runner) RunAgainAfterRelease(ctx context.Context, key string, run store.HookRun) error {
	h, on := r.homeAt(key), published{at: hooks.Released, folder: run.Folder, commit: run.Commit, version: run.Version}
	hook, err := r.again(ctx, h, on, run)
	if err != nil {
		return err
	}
	return r.runReleased(h, on, []hooks.Hook{hook})
}
