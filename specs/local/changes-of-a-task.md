---
title: "Changes of a Task"
status: validated
depends_on:
  - specs/local/typed-answers.md
affects:
  - internal/work/
  - internal/handler/
  - docs/internals/architecture.md
  - docs/internals/automation.md
effort: large
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Changes of a Task

A person and the automation do the same things to a task: they start it, tell its agent something,
test its work, bring it up to date, accept it. Each of these is written in `internal/handler` beside
the request or the watcher that needs it, and they agree through a lock of the package,
`promoteMu`, which 20 functions take and 9 others expect to be held. That is written in comments
only. The audit found four faults of this kind: a lock held while git runs, a stale task that was
acted on, a review of work that had changed. Each was right where it was written and wrong for
another caller.

## Assumptions and limits

- **Two questions hide in one lock.** Whether there is room for one more agent is a question to the
  server, because all workspaces share the limit. Whether a task is still as somebody saw it is a
  question to that task.
- **Git is slow and the lock is one for all workspaces.** What needs git is found out before. What
  was found out counts only for a task that has not changed since.
- **The store changes one task at a time**, with conditions in some places (`Wake`, `Accept`) and
  without in others (`UpdateTaskStatus`). The runner changes tasks too, when an agent ends. It
  goes by the store and does not take the lock.
- **What a change means for others differs.** A chat about the task is put away or comes back, a
  cached diff is dropped, automation counts what it did. The task does not know these.
- The answers of the HTTP API stay as they are, with their codes and sentences.

## Design

A package `internal/work` has the changes. `handler` answers requests and runs the watchers, and
asks it. It knows no HTTP and no sentence for a person.

```go
// Work changes the tasks of one workspace.
type Work struct { /* server, store, agents, moved */ }

func (w *Work) Create(ctx, opts, Then) (*store.Task, error)      // Then: Wait, Start or Accept
func (w *Work) Start(ctx, id, by, when) error
func (w *Work) Tell(ctx, id, message, files...) (Went, error)    // it goes on, or it reads this later
func (w *Work) GoOn(ctx, id, when) (bool, error)
func (w *Work) Test(ctx, seen, prompt, by) error
func (w *Work) Sync(ctx, seen, by) error
func (w *Work) Accept(ctx, seen, acceptance) error
func (w *Work) Cancel(ctx, id) error
func (w *Work) Discard(ctx, id, reason) (*store.Task, error)
```

- **The lock is a field that nobody else sees**, in a `Server` that all workspaces of the process
  share. Every method takes it itself and holds it for the look at the store and the change, never
  for git or an agent. No function of the package says in a comment that its caller holds it: those
  that need it are methods of the value that the lock gives.
- **`seen` is the task as the caller has read it.** The method refuses with `ErrChanged` when the task
  is another one by now. So whoever asks git first cannot forget to look again.
- **`when` is a condition** that is asked under the lock, for a watcher that found the task a while
  ago.
- **Room is asked for in one place.** `Start` says `ErrNoRoom` with the limit, for the workspace and
  for the server. A task that has stopped keeps its place, so `Tell` does not ask, as today.
- **Errors have names**: `ErrNotFound`, `ErrChanged`, `ErrNoRoom`, `ErrStatus` with the status that the
  task has. One function in `handler` makes a failure of them for a person. A watcher writes them to its log
  and to its breaker.
- **`moved` is told of every change** with the task as it was, the new status, and by whom. The
  handler puts chats away and drops cached diffs there, so no change can forget it. The events in
  the history of the task are written by `work` itself.
- `agents` is what `work` needs of the runner, eight methods. The interface is declared where it is
  used.

What stays in `handler`: when automation wants a change (`readyToSubmit`, `needsTest`, `canStart`), what a
rule asks for before a person may accept, the prompt of a test, and reviews, which change no
status.

## Not part of this

- Dividing the rest of `internal/handler`: the automation, files and git, chats, shipping. The
  automation becomes possible to move after this, since it needs no lock of the package any more.
- A lock for each task. The one lock is held for a few writes of the store and never for git, so
  it should be enough. The wait for it is measured when this is built.

## Steps

1. `internal/work` with `Server`, `Start`, `Tell`, `GoOn` and `Cancel`, and the callers move to them.
2. `Test`, `Sync`, `Accept`, and what is accepted for a pull request.
3. `Create` and `Discard`. `promoteMu` goes.
4. The tests that take the lock themselves are written as what they mean: two requests at once, or a
   request while the watcher decides. The internals say who changes a task.

Each step moves code in a commit of its own, with the tests of the requests unchanged.

## How it is checked

- The tests of the requests and of the automation pass without a change, apart from those that take
  the lock.
- New tests in `internal/work` on a real store with agents that only remember what they were asked:
  one place left and twenty starts at once in two workspaces, a task that changes between the look
  and the act for each method with `seen`, and every change reaches `moved`.
- `grep promoteMu` finds nothing, and no comment says that a caller holds a lock of `work`.
