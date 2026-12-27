---
title: Comments on Pages, Drawings and the Console
status: drafted
depends_on:
  - specs/shared/comments-to-agents.md
affects:
  - internal/comments/
  - internal/handler/artifacts.go
  - frontend/src/comments/
  - frontend/src/artifacts/
  - docs/
effort: large
created: 2026-12-25
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Comments on Pages, Drawings and the Console

[Comments that reach an agent](comments-to-agents.md) are on lines of a file. This adds what is not lines: a page
that an agent wrote, a drawing, and the console itself. Whoever develops wallfacer with wallfacer points at a button
and says what it should do.

**On hold since 2026-12-25.**

## Problem

- A page that an agent wrote (`artifacts/`) and the whiteboard take no comments.
- **The console cannot be pointed at.** To change a screen of wallfacer, a person takes a picture, describes where to
  look, and leaves it to the agent to find the component.

## Design

Threads, their states, sending and answers are those of comments on files. What is added is a second way to say where:

```go
// A Spot is a place that is not a line.
type Spot struct {
	Part   string // the component of a screen, or the page
	Quote  string // the text that was pointed at, or role and name of a control; empty for a shape
	Before string // what stands around it
	After  string
	Shape  string // the id of a shape of a drawing
}
```

A quote with what surrounds it is the selector of the
[W3C Web Annotation](https://www.w3.org/TR/annotation-model/#text-quote-selector) model.

| Comment on | Goes to |
|---|---|
| A page | The task or chat that wrote it |
| A drawing | A chat about the workspace |
| A screen of the console | The task that has the last comments on it, or a new one, in the workspace with the source of wallfacer |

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
right file at once. What is sent adds the size of the window, the theme and the HTML of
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

**The next version** is a build. The thread says
"Not in this console yet" until the running one is built from a commit that has them.
Seeing it earlier needs a preview of the task's worktree, which is the subject of
[live serve](../local/live-serve.md).

## Assumptions

- Quotes are enough to find a place again. They fail for text that repeats and has the same surroundings. Then the
  thread has no place, which is shown.

## Constraints

- Comments on a page or a screen are never shared: a page can have source code in it, and names of controls can be
  titles of tasks.

## Steps

1. **The console itself.**
2. **Pages**, with the script and the kept versions.
3. **Drawings.**

## Tests

- A page that sends made-up messages adds no comment and runs nothing in the console.
- On a screen, a press while pointing opens the form and does not press the control, also in a dialog and in an open menu.
- A thread on a button finds it after the button moved, and has no place after it was renamed or a second one of that
  name appeared beside it.
- Every component with a template carries its file in a production build.

## Open questions

1. **Does a page of a task show before its merge?** The loop needs it, because the agent works in its working copy.
   Suggested: yes, from there.
2. **Other apps than the console?** An app that is developed in a workspace could load
   the same layer as one script, and comments on it would go to that workspace.
   Suggested: yes, after live serve, because that is where such an app is shown. The
   build step that names the component would then be a small plugin of its own.
