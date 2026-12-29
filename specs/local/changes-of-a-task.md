---
title: "Changes of a Task"
status: complete
depends_on:
  - specs/local/typed-answers.md
affects:
  - internal/work/
  - internal/handler/
  - docs/internals/architecture.md
  - docs/internals/automation.md
  - docs/internals/task-lifecycle.md
effort: large
created: 2026-12-28
updated: 2026-12-29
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
type Work struct { /* the server, and what the workspace is */ }

func (w *Work) Create(ctx, by, then, opts...) ([]store.Task, error) // then: Wait, Start, Run or Accept
func (w *Work) Start(ctx, id, by, when) error
func (w *Work) Tell(ctx, id, word) (goesOn bool, err error)         // or its agent reads this later
func (w *Work) GoOn(ctx, id, says, when) error
func (w *Work) GoOnWithRoom(ctx, id, when) error
func (w *Work) Test(ctx, seen, by, prompt, says) error
func (w *Work) Sync(ctx, seen, by, ended) error
func (w *Work) Accept(ctx, seen, acceptance, says) error
func (w *Work) HostHasDecided(ctx, id, news) error
func (w *Work) BeginAgain(ctx, id, prompt, fresh) error
func (w *Work) BeginAgainByItself(ctx, id) error
func (w *Work) Cancel(ctx, id) (before *store.Task, err error)
func (w *Work) Discard(ctx, id, reason) error
```

- **The lock is a field that nobody else sees**, in a `Server` that all workspaces of the process
  share. Every method takes it itself and holds it for the look at the store and the change, never
  for git or an agent. No function of the package says in a comment that its caller holds it: those
  that need it are methods of the value that the lock gives.
- **`seen` is the task as the caller has read it.** The method refuses with `ErrChanged` when the task
  is another one by now. So whoever asks git first cannot forget to look again. `Sync` says first
  that a task is at work already, because that is what the second of two presses is told.
- **`when` is a condition** that is asked under the lock, for a watcher that found the task a while
  ago. It is `ErrChanged` as well when it does not hold.
- **Room is asked for in one place.** `Start` says `NoRoomError` with the limit. A person decides about
  their own workspace, so only its limit counts for them. What starts by itself also leaves the
  server its room, and gets `ErrNoAgents` while no agent can be started. A task that has stopped keeps
  its place, so `Tell` and `GoOn` do not ask. `GoOnWithRoom` is for messages that no person has
  written, which wait for room like a new task.
- **Errors have names**: `ErrChanged`, `ErrNoAgents`, `NoRoomError` with the limit, `StatusError` with the
  status that the task has, and those of the store, such as `ErrTaskNotFound`, which would only be
  given a second name here. One function in `handler` makes a failure of them for a person.
  `IsRefusal` tells a watcher what is no fault, and it writes the rest to its log and to its breaker.
- **`Moved` is told of every change** with the task as it was, the new status, and by whom. The
  handler puts chats away and drops cached diffs there, so no change can forget it. A new task
  comes from `Nowhere`, and a deleted one goes there. The events in the history of the task are
  written by `work` itself, with a sentence for a person where `handler` hands one in (`says`).
- `Agents` is what `work` needs of the runner, eight methods. The interface is declared where it is
  used.

What the code of the callers asked for beyond the first draft of this design:

- **`Create` makes several tasks at once**, because those of a batch or of a folder of specs exist
  together or not at all, and it takes who wants them, for the history. `Run` is for the tasks of a
  routine, which begin whether or not there is room and never were in the backlog. A task that finds
  no room is no error: it is in the backlog, and its status says so. How a task is named stays in
  `handler`, since it changes no status.
- **`Tell` takes a `Word`**: the message, the comments that go with it, files, and a condition. The
  comments get their numbers under the lock, or two messages at once would give the same ones.
- **`Sync` is told whom to call when it has ended**, because the cached diffs are wrong once more then.
- **`Cancel` returns the task as it was**, for the routine that it belongs to. `Discard` does not,
  as nobody asks.
- **`BeginAgain` was missing.** A retry changes the status too, and tells the chats.
- **A task is reserved while its working copies are removed**, by `Cancel`, by `Discard` and by
  `BeginAgain` for a fresh start. That can wait for an agent, so it is done without the lock, and every
  other method answers `ErrChanged` until it is done. Otherwise an agent begins in a working copy that
  goes away.
- **`HostHasDecided` was missing.** What a pull request has come to puts work into the line without
  anybody who has seen the task.

What stays in `handler`: when automation wants a change (`readyToSubmit`, `needsTest`, `canStart`), what a
rule asks for before a person may accept, the prompt of a test, and reviews, which change no
status.

## Not part of this

- Dividing the rest of `internal/handler`: the automation, files and git, chats, shipping. The
  automation becomes possible to move after this, since it needs no lock of the package any more.
- A lock for each task. The one lock is held for a few writes of the store and never for git, so
  it should be enough. Measured on a local disk (ext4), a start, a message, a test and an acceptance
  hold it for 0.15 to 0.25 ms each. Of 20 that come at once in two workspaces, the last one waits
  4 to 7 ms, and 12 ms in the worst of 20 rounds.

## Steps

1. `internal/work` with `Server`, `Start`, `Tell`, `GoOn` and `Cancel`, and the callers move to them.
2. `Test`, `Sync`, `Accept`, and what is accepted for a pull request.
3. `Create`, `Discard` and `BeginAgain`. `promoteMu` goes.
4. The tests that take the lock themselves are written as what they mean: two requests at once, or a
   request while the watcher decides. The internals say who changes a task.

Each step moves code in a commit of its own, with the tests of the requests unchanged.

## How it is checked

- The tests of the requests and of the automation pass without a change, apart from those that take
  the lock.
- New tests in `internal/work` on a real store with agents that only remember what they were asked:
  one place left and twenty starts at once in two workspaces, a task that changes between the look
  and the act for each method with `seen`, and every change reaches `Moved`.
- `grep promoteMu` finds nothing in `internal` and `docs`, and no comment says that a caller holds a lock of `work`.
