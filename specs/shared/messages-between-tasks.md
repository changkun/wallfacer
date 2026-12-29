---
title: Messages Between Tasks, for Every Harness
status: complete
depends_on: []
affects:
  - internal/runner/
  - internal/store/
  - internal/handler/execute.go
  - internal/prompts/
  - internal/harness/
  - frontend/src/board/
  - frontend/src/task/
  - frontend/src/settings/workspace/WorkspaceLimits.vue
  - internal/workspace/
  - docs/
effort: large
created: 2026-12-25
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Messages Between Tasks, for Every Harness

Tasks that run at the same time can see what the others do and write to each
other. A person writes to a task in the same way, also while its agent works. The
server carries the messages, so it does not matter which harness (Claude, Codex,
Cursor, OpenCode, Pi, Topos) runs on either side.

## Problem

This was the state before:

- **A task could be spoken to in one state only.** Feedback was accepted while the
  task was `waiting`; in any other state the answer was 409.
- **Tasks did not know of each other.** The server wrote `board.json` before each
  turn and put its path into `WALLFACER_BOARD_JSON`, but no prompt mentioned it, so
  agents were never told. A dependency only delayed the start and handed over nothing.
- **The conversation ended with the merge.** A finished task could not be asked
  anything, although its session was still recorded.
- **Every sender had its own way.** Feedback, the automatic answer to a failed
  test, the request to resolve a conflict and the queue of the chat (kept in the
  browser) were four ways to do one thing: give an agent its next prompt.

## What every harness can do

This decides the design. Read from the code of the six harnesses:

| | Claude | Codex | Cursor | OpenCode | Pi | Topos |
|---|---|---|---|---|---|---|
| Takes a prompt when a turn starts | Yes | Yes | Yes | Yes | Yes | Yes |
| Takes input during a turn | No | No | No | No | No | No |
| Gives a final text | Yes | Yes | Yes | Yes | Yes | Yes |
| Leaves its changes in a worktree | Yes | Yes | Yes | Yes | Yes | Yes |
| Reads and writes files | Yes | Yes | Yes | Yes | Yes | Yes |
| Continues its session | Yes | No | Yes | Yes | Yes | No |
| Can be given one more folder to write into | Not needed | Yes, `--add-dir` | Not by an option, only by a settings file | Not needed | Not needed | Not needed |
| Can reach the server | Yes | Probably not: its sandbox has no network | Not tried | Not tried | Not tried | Not tried |

So the common ground is **a prompt, a final text, files, and a worktree**. The
design uses these and nothing else.

Two ways are ruled out by this table and by a rule that exists:

- **Calls to the server** (HTTP, a command that uses it, or MCP) fail in a sandbox
  without a network. They also need the server's key, which must not reach agents
  (`internal/edge/serverkey.go`), because it opens the whole server.
- **Reading each other's sessions.** Every harness writes its log in its own form.
  Claude's text and tools do not even reach our own events today. An agent would
  also read thousands of lines to learn one thing.

## Design

### One mailbox for each task

```go
// A Message is something said to a task.
type Message struct {
	ID      uuid.UUID
	From    Sender       // a person, a task, or wallfacer itself
	Text    string
	About   MessageTopic // the test, the conflict, …, when wallfacer says it
	Asks    bool         // the sender wants an answer
	Answers uuid.UUID    // the message this one answers
	Aside   bool         // it is not about the work, and leaves the test result
	Sent    time.Time
	Turn    int          // the turn it was given to the agent in; 0 while it waits
}
```

A message is stored on the task that it is for. Wallfacer has one message about each
topic: a second failed test takes the place of the first one, unless the agent has
read that.

Everything that is said to an agent is a message: feedback, the result of a test, a
conflict ([landing queue](../intent/landing-queue.md)), a round of comments
([comments](comments-to-agents.md)), and what another task writes. The runner
gets one way to start a turn: *take what waits in the mailbox, make a prompt of it,
run*.

When a message arrives depends on the receiver:

| The task is | What happens |
|---|---|
| In the backlog | The message is added to its first prompt |
| In progress | It waits. When the turn ends, the next one starts with it |
| Waiting | From a person: a turn starts. A question or an answer of a task: a turn starts when there is room. Otherwise it waits |
| Landing | It waits until the work has landed or was refused |
| Done | From a person: the task continues, see below. From a task: the sender is told that it is merged, and as which commit |
| Failed | From a person: a turn starts. From a task: the sender is told |
| Cancelled | The sender is told |

A harness that cannot continue a session gets the task, its last answer and the
messages. That is what Codex gets already.

### What an agent sees and does

Each task has a folder outside its worktree, named in `WALLFACER_TASK_DIR`:

```
board.json    the tasks of the workspace, kept up to date during the turn
inbox/        messages to this task, one file each
outbox/       messages from this task; the agent writes a file, the server takes it
```

The prompt says so in a few lines. To write to another task, an agent writes
`outbox/<anything>.md`:

```
to: a1b2c3d4
asks: yes

Do you still rename Store.Get? I am about to call it in internal/runner.
```

The server takes files when they appear and at the end of the turn. The folder says
who the sender is. A file it cannot read, or one with an unknown receiver, comes
back as a message that says what was wrong. The folder is added to what the sandbox
of Codex lets the agent write. An agent that cannot write there puts the same lines
at the end of its last answer, after a line `--- message`; the prompt says so to every
harness.

An agent that asked something **ends its turn**. Nothing waits inside a turn, so two
tasks that ask each other cannot block each other. The answer starts its next turn.
Until then the task is `waiting` and shows "Waits for an answer from *Rename the
store*", and it is not tested, reviewed or merged automatically.

An agent that was asked need not write a file: the text that it ends the turn with is
the answer, unless it has written one. So a question is always answered, also by an
agent that forgets it. This text does not replace the result of the task.

### Seeing each other

`board.json` is **one record for each task, written by the server in one form**:

| Field | From |
|---|---|
| Id, title, status, what it waits for | The task |
| What it was asked to do | The prompt, shortened |
| Its last answer | The final text of its last turn |
| Files it changed | `git diff` in its worktree, so correct whatever the agent says |
| Whether it is merged, and as which commit | The landing queue |

Session ids and logs stay out, as decided before. The server also compares the lists
of files. When two running tasks change the same file, both get a message without a
question: "*Rename the store* also changes `internal/store/store.go`." That is the
cheapest way to learn of a conflict before the merge, and no agent has to think of
it.

### After the merge

A message from a person to a finished task continues it: a new worktree at the same
path from the present target branch, a new branch, the same session, and a second merge
at its end. The task lists both, and tasks that depend on it do not wait again. So "done" says that the work is merged, and not that the
conversation is over.

### Limits

- After **5 turns** in a row that no person started (a setting of the workspace), messages wait and the task shows
  "Paused after 5 turns without you". This stops two agents that thank each other.
- A message has at most 16 KB, and an agent sends at most 20 in a turn.
- Tasks write only within their workspace.
- Turns started by a message count against the limit for tasks at the same time.

### On screen

The conversation of a task shows messages in their order, with the sender's name and
a link to the other task. The message box is always there. While the agent works it
says "Is read when the present turn ends", and "Stop and read now" ends the turn
early. A card shows how many messages wait.

## Faster, where a harness can

The files are there while a turn runs, so an agent that looks into `inbox/` finds
new ones. A harness can have an adapter that makes it look: hooks of Claude Code,
messages to a running thread of the rebuilt Topos. Such an adapter only brings
messages *sooner*. A message is not delivered twice, and all tests pass without one.

## Assumptions

- A turn takes minutes, so an answer after some minutes is useful. Work that needs
  answers within seconds belongs into one task.
- Codex can be given one more folder to write into; this was tried. Its version 0.180
  takes `--add-dir`. For Cursor the documentation names only a settings file, and Cursor
  itself was not tried. There, the server reads the messages from the end of the final
  text, in the same form. The path is the same for every harness and tested with a
  stand-in.
- A few tasks to about 30 run in a workspace, so one `board.json` for all is small
  enough to be read whole.
- Agents of one workspace trust each other. They run as the same user and could read
  each other's folders. A message is still text from another agent: it is shown to
  the receiver as such, and it cannot change settings, limits or a merge.

## Constraints

- No key and no address of the server in an agent's environment.
- A message that was accepted is not lost by a restart. It is stored before it is
  confirmed, and marked with its turn when that turn starts.
- Nothing in the core asks which harness runs.

## What this changes in earlier decisions

- [Sessions that spawn and fork](sessions-that-spawn-and-fork.md)
  waited for the move to Topos before tasks can talk. This spec does not wait. It
  answers its question 1 with "the task stays the unit" and the message part of
  question 4. Spawning is in [workflows that agents make](workflows-by-agents.md) since then,
  and forking stays there.
- [Topos as the only harness](../ideas.md#not-one-harness-for-everything) was not needed for this. It
  was dropped later, and Topos is a harness that could have a fast adapter.
- An archived design left messages out because nobody needed them. Now somebody does.

## Steps

1. **The mailbox** (built): feedback in every state, and the server's own messages
   through it. The queue of the chat moved from the browser to the server.
2. **Seeing** (built): the folder, the wider `board.json`, the lines in the prompt, and the
   message about the same file.
3. **Writing** (built): `outbox/`, questions and answers, the limits.
4. **After the merge** (built): finished tasks continue, on top of the
   [landing queue](../intent/landing-queue.md).

[Adapters](#faster-where-a-harness-can) are none of the steps. Nothing depends on them, and
each is worth a decision of its own.

## Tests

- Each row of the table of states, through the HTTP API with a stand-in harness.
- The same test of a question and its answer with a harness that continues sessions
  and with one that does not.
- Two tasks that always ask each other stop after 5 turns.
- A restart between accepting and delivering a message delivers it once.
- Two tasks that change one file both hear of it.

## Decided

1. **An agent cannot create a task.** Writing to `to: new` would be a small step from
   here, and leads to spawning, which is a [spec of its own](workflows-by-agents.md). There an
   agent can add parts to its task, and still no task.
2. **The limit belongs to the workspace**: `max_turns_alone` in `workspaces.json`, with 5
   as the default and 0 for no limit. The settings show it as "Unattended turns" once it is
   another than the default.
3. **A question may wake a task that a person is about to accept.** The answer may matter
   for the task that asked. The result of the test stays unless the turn changed files.
4. **A message of a person needs no free place**, as before. Only turns that other tasks
   cause wait for one, and they come before new tasks of the backlog.

## Known limits

- A task that asks another one while it resolves a conflict of its landing loses that it
  was accepted. Its person accepts it again.
- An agent that began while it was the only one is told of the folder when it starts a
  new session, or by the first message that reaches it.
