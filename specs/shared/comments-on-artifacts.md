---
title: Comments on Any Artifact, Sent to an Agent
status: drafted
depends_on: []
affects:
  - internal/speccomment/
  - internal/coordinator/
  - internal/spec/anchor.go
  - internal/handler/speccomments.go
  - internal/handler/commentrelay.go
  - internal/handler/artifacts.go
  - internal/apicontract/routes.go
  - frontend/src/plan/
  - frontend/src/task/open/
  - frontend/src/artifacts/
  - docs/
effort: xlarge
created: 2026-12-25
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Comments on Any Artifact, Sent to an Agent

A person points at a place in something an agent made, says what is wrong with
it, and sends that to the agent, which makes the next version. This works in the
same way for a spec, the changes of a task, a page, a drawing, and the console
itself: whoever develops wallfacer with wallfacer points at a button and says what
it should do. It replaces three separate systems.

**On hold since 2026-12-25.** The other three specs of that day are built first.

## Problem

There are three ways to comment today, and none of them does the whole job.

| On | Kept in | Seen by others | Reaches an agent |
|---|---|---|---|
| A spec | The coordinator (`internal/coordinator`), so only with a sign-in, a git remote and a comment server | Yes | **Never** |
| The changes of a task | The browser (`frontend/src/task/open/reply.ts`) | No | Once, as text; then **deleted** |
| A pull request | GitHub | On GitHub | Never |

A page that an agent wrote (`artifacts/`), the whiteboard and the docs take no
comments. In particular:

- **The loop is open.** Comments on a spec collect and nothing happens to them.
  Comments on changes are gone when they are sent, so nobody can see which of
  them the agent dealt with.
- **Comments on a spec need a server.** A person who works alone cannot write
  one, although nothing in a comment needs a second person.
- **A refused comment is lost.** The route answers 202 before the coordinator
  has seen the comment. When it is refused, that is logged at debug level on the
  other machine and nobody is told (`internal/coordinator/accept.go`).
- **Everything exists twice or more:** the input form four times, and the store,
  the anchor, the marker beside a line and the card twice.
- **The console cannot be pointed at.** To change a screen of wallfacer, a person
  takes a picture, describes where to look, and leaves it to the agent to find the
  component.

## Terms

| Term | Meaning |
|---|---|
| **Artifact** | Something with an address and versions that a person can point into: a spec, the changes of a task, a page, a drawing, a screen of the console |
| **Version** | One state of an artifact, named by the hash of its content |
| **Anchor** | The place a comment is about: a quote and what surrounds it, or the id of a shape |
| **Thread** | An anchor and the comments on it. It is open or resolved |
| **Round** | One sending of threads to an agent, and the version that came back |

## Design

### One thread for all kinds

```go
// A Thread is a conversation about one place of an artifact.
type Thread struct {
	ID       string
	Artifact Ref    // kind and id: spec, changes, page, drawing, screen
	Version  string // the version the comment was written on
	Anchor   Anchor
	Comments []Comment
	Resolved *Resolution // who and when; nil while it is open
	Rounds   []string    // the rounds it was sent in
}

// An Anchor finds its place by what is written there, not by a number.
type Anchor struct {
	Part   string // the file of a change and its side, or the component of a screen
	Quote  string // the text itself, or the name of a control; empty for a shape
	Before string
	After  string
	Line   int    // a hint that decides between equal quotes
	Shape  string // the id of a shape of a drawing
}
```

This is the quote selector of the
[W3C Web Annotation](https://www.w3.org/TR/annotation-model/#text-quote-selector)
model with a hint. `spec.Reposition` already finds a spec comment by its text and
context; it moves to the new package and serves every kind that is text. What it
does with a tie or a miss stays: **no place is better than a wrong one**.

What is *not* stored: whether a thread is outdated or has lost its place. Both
follow from the thread and the present version, and today's field `outdated`
means one thing in the status and another in the answer of the route.

### A kind answers two questions

```go
// A Kind is a sort of artifact that takes comments.
type Kind interface {
	// Text returns the parts of an artifact as they are now, by name, and the
	// version they make up.
	Text(ctx context.Context, id string) (parts map[string]string, version string, err error)
	// Reviser returns who makes the next version: the agent of a task, or a chat.
	Reviser(ctx context.Context, id string) (Reviser, error)
}
```

Everything else is written once and knows no kind: storing, finding a place,
sharing, sending, the routes and the screen.

| Kind | Id | Text | Next version made by |
|---|---|---|---|
| `spec` | Repository and path | The body after the header | The chat about the spec |
| `changes` | Task | Each file, old and new side | The task's agent, by feedback |
| `page` | Workspace and path under `artifacts/` | What the page shows, see below | The task or chat that wrote it |
| `drawing` | Workspace | The labels, by id of the shape | A chat about the workspace |
| `screen` | Workspace with the source, and the address of the page without its ids | Known to the browser only, see below | A new task in that workspace, or the one that has the last round |

A pull request on GitHub is not a kind. Its comments are GitHub's.

### The round

"Send to the agent" takes the open threads that the person chose, and a note.

1. The server writes one prompt. For each thread it gives a number, the place,
   the quote as it reads *now*, and the conversation. A thread that lost its
   place is sent with its old quote and says so.
2. It gives the prompt to the `Reviser`. For a task this is `SubmitFeedback`,
   for a chat a message, so waiting, limits and errors stay as they are.
3. It stores the round: the threads, the version before, who sent it.
4. When the agent's turn ends, the server stores the version after. If the
   content changed, the threads show "Changed in round 2" with the difference at
   their place.

The agent can answer single threads. It is asked to end with one line for each
number, such as `[2] Renamed it everywhere.` The server turns such a line into a
comment by the agent. **A missing or broken line is no error:** the thread stays
open and shows the round. Only a person resolves a thread, because an agent that
says it did something is not yet proof of it.

This needs nothing but a prompt and a text that comes back, which every harness
has. A round is a [message](messages-between-tasks.md) to the task, and its folder
for answers can replace the lines later without a change to anything else.

### Where threads are kept

```go
// A Store keeps threads. Watch sends each one that changed.
type Store interface {
	Threads(ctx context.Context, artifact Ref) ([]Thread, error)
	Put(ctx context.Context, t Thread) error
	Watch(ctx context.Context) (<-chan Thread, error)
}
```

- **On this computer:** a file per artifact in the workspace's data folder. This
  is the default and needs no sign-in.
- **Shared:** the coordinator, for people of one organization. Its tables are
  widened by a migration, and the spec threads in them are kept.

An artifact has one store at a time. Turning sharing on for an artifact moves its
threads. A write answers when the store has taken it (201 with the thread, or the
reason it was refused), which ends the lost comments.

### A page

A page runs in a sandbox with an origin of its own, so the console cannot look
inside, and that has to stay: the page is written by an agent and is not trusted.
The server therefore adds one script of its own when it serves a page to the
console. The script does three things over `postMessage`:

- it tells which text is selected, with its surroundings and its rectangle;
- it draws a mark at a quote it is given;
- it tells when a mark is pressed.

The console treats all of it as text from a stranger. It accepts messages only
from that frame, bounds their length, never renders them as HTML, and **never
writes a comment because of a message**: writing takes a press in the console,
outside the frame.

Pages are overwritten in place today. The server keeps a copy of each version
that a thread or a round names, by hash, in the workspace's data folder, so that
"before" and "after" can be shown side by side.

### The console itself

The person switches to pointing with a command of the search and a key. From then
on the control under the pointer has a frame with its name. A press opens the form
beside it **instead of** pressing the control, and Escape ends it. It lies on top of
everything, so a dialog or an open menu can be pointed at as well: pointing is the
topmost layer, and a menu below it stays open.

**How a control is named.** The console is a page of our own, so no script has to be
put into it, unlike a page of an agent. A thread on a screen stores:

| Field of the anchor | On a screen | Example |
|---|---|---|
| `Part` | The component's file | `frontend/src/board/TaskCard.vue` |
| `Quote` | Role and name of the control, or the text pointed at | `button "Start"` |
| `Before` | The named places around it, from outside | `main, Waiting, Rename the store` |

The file comes from the build: it writes the path of a component into the first
element of its template, as an attribute. Vue knows the component of an element in
its development build only, and its field for that is not public. The attribute costs
a few kilobytes and is what makes the comment useful, because the agent opens the
right file at once. The round adds the size of the window, the theme and the HTML of
the control without its children's data, at most 2 KB.

**Where it is found again.** Only the browser can look, so the server returns these
threads without a place, and the console searches each time a page is shown: the
component, then role and name, then the places around. The rule for a tie or a miss
is the same as for text.

**Who can use it.** It is offered while one of the person's workspaces holds the
source of wallfacer, which is known by the module name in its `go.mod`. For everybody
else there is nothing to see. The comments belong to that workspace, whichever one
is on the screen, and the version is the commit that the running console was built
from.

**The next version** is a build. The thread shows the changes of the round and says
"Not in this console yet" until the running one is built from a commit that has them.
Seeing it earlier needs a preview of the task's worktree, which is the subject of
[live serve](../local/live-serve.md).

### Screens for comments

One folder `frontend/src/comments/` holds the store, the form, the card, the
margin, the list of threads without a place, and the bar "3 open, send to the
agent". A screen that shows an artifact gives it the element and tells where a
line is. This goes away:

- `plan/`: `comments.ts`, `threads.ts`, `CommentForm.vue`, `ThreadCard.vue`,
  `CommentMargin.vue`, `LostComments.vue`;
- `task/open/`: the part of `reply.ts` that keeps comments, and the form inside
  `DiffFileView.vue`.

### Routes

| Route | Does |
|---|---|
| `GET /api/comments?kind=…&id=…` | The threads, each with its present place or none |
| `POST /api/comments` | A new thread |
| `POST /api/comments/{id}/replies` | A reply |
| `PATCH /api/comments/{id}` | Resolve or open again |
| `POST /api/comments/rounds` | Send threads to the agent |
| `GET /api/comments/stream` | Threads that changed, for the visible workspaces only |

`/api/spec-comments*` is removed in the step that moves specs over.

## Assumptions

- A round is about tens of threads, not thousands. Finding their places on each
  load is cheap, once the file is read once for all threads and not once for
  each, as now.
- One artifact is revised by one agent at a time. That holds today for a task and
  for a chat.
- Quotes are enough to find a place again. They fail for text that repeats and
  has the same surroundings; then the thread has no place, which is shown.

## Constraints

- **What leaves the computer.** The
  [data boundary](../cloud/data-boundary-enforcement.md) says that source code,
  changes and the output of agents never cross the connection. A quote from a
  change or a page is exactly that. So **only spec threads can be shared** until
  the owner decides otherwise (question 1).
- Comments on a screen are never shared: names of controls can be titles of tasks.
- A comment never changes a file of the repository.
- Old instances send frames named `spec-comment`. The coordinator has to accept
  them until no old instance is left, or refuse them with a sentence that says to
  update (question 3).

## Steps

Each step ships by itself and leaves nothing in two forms.

1. **Threads without a server.** The new package with the local store; specs move
   to it, on this computer and shared. A refused comment is told to its writer.
2. **Rounds for specs.** Threads go to the chat of the spec, and come back with
   the version.
3. **Changes of a task.** The comments of the browser become threads, and
   feedback becomes a round. Comments that are still in a browser are sent to the
   server once.
4. **Pages**, with the script and the kept versions.
5. **The console itself.** It needs steps 1 and 2 only, so it can come before 3 and 4.
6. **Drawings.**

## Tests

- A thread finds its place after lines were added above it, moves with a text
  that was moved, and has no place after its text was removed or doubled.
- A round to an agent that answers for one of three threads leaves two open.
- A comment that the coordinator refuses is answered with the reason, and is
  still in the form.
- A page that sends made-up messages adds no comment and runs nothing in the
  console.
- On a screen, a press while pointing opens the form and does not press the control,
  also in a dialog and in an open menu.
- A thread on a button finds it after the button moved, and has no place after it was
  renamed or a second one of that name appeared beside it.
- Every component with a template carries its file in a production build.
- With sharing on, no frame carries a quote of a change or a page. This is the
  regression test that the data boundary asks for.

## Not included

- Editing one document together at the same time.
- Comments on GitHub, in either direction.
- Mentions and notifications. They need people with names, which is part of
  [local edge and server](../cloud/local-edge-and-server.md).

## Open questions

1. **May quotes of changes and pages be shared within an organization?** If yes,
   the data boundary gets a second list, for things a person shares on purpose,
   artifact by artifact. Suggested: yes, off by default, chosen for each artifact.
2. **Who may resolve?** Suggested: everybody who can see the thread, as today,
   with the name recorded.
3. **Are old instances supported?** Suggested: no. There is no public coordinator
   since October 2026, and a team updates its own.
4. **Does a page of a task show before its merge?** The loop needs it, because
   the agent works in its worktree. Suggested: yes, from the worktree, as part of
   step 4.
5. **Other apps than the console?** An app that is developed in a workspace could load
   the same layer as one script, and comments on it would go to that workspace.
   Suggested: yes, after live serve, because that is where such an app is shown. The
   build step that names the component would then be a small plugin of its own.
