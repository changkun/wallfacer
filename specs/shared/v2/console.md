---
title: "v2 Console: Navigation, Layout Grammar, and Seven Screens"
status: drafted
depends_on:
  - specs/shared/v2/object-model.md
affects:
  - frontend/src/router.ts
  - frontend/src/layouts/
  - frontend/src/views/
  - frontend/src/components/
  - frontend/src/styles/
  - docs/guide/
effort: xlarge
created: 2026-12-06
updated: 2026-12-06
author: changkun
dispatched_task_id: null
---

# v2 Console: Navigation, Layout Grammar, and Seven Screens

## Overview

The console drawn over the [v2 object model](object-model.md): where each kind
is seen, how the screens are laid out, which components they share, which
values a person changes and how, and seven screens drawn as a mockup at
[console/mockup.html](console/mockup.html) that acts in the page. It is design
only. Its purpose is to prove, before any code changes, that every surface can
be drawn from the model's fields and nothing else, that every value a person
owns has one place where it is changed, and to fix the grammar the surface
specs write against.

Drawing the screens found five places where a screen needed a fact the model
did not hold. Three were closed in the model and two were removed from the
drawing. Drawing the editing paths found nine more: seven were closed in the
model and two were removed from the drawing. They are listed under
[What the drawing changed in the model](#what-the-drawing-changed-in-the-model).

## Current State

- **Routes.** `frontend/src/router.ts` has three pages: the board at `/`, Plan
  at `/plan`, and Settings. Everything else is a popup, a sheet or a modal
  over one of those.
- **Shell.** `AppRail.vue`, `Topbar.vue` and the inset main card, as
  `specs/.archive/shared/console-redesign/shell.md` delivered them.
- **Tokens and primitives.** `frontend/src/styles/tokens.css` and
  `primitives.css`: one accent for what the operator acts on, a five-tone ramp
  for what the system reports, pill controls, matte cards.
- **Where work waits.** A task that needs a person sits in the `waiting`
  column or the failed state. A question, a finished change and a stopped run
  look the same from the board.
- **Conversation.** A popup over the board, and Plan's right pane.
- **Agents.** A settings tab that picks the default harness and configures
  each one. An agent is not something the console shows.

The token names, the radii, the layout sizes and the primitives carry over.
The color values and the type of two primitives change, as
[Design language](#design-language) sets out. The mockup redraws the
primitives it uses, and nothing in it needs a new token name.

## Rules

1. **The rail lists kinds, not features.** Each row is a list of one kind:
   inbox items, threads, tasks, specs, whiteboards, agents. A feature that
   does not have a kind does not get a row.
2. **One queue for what needs a person.** Everything that waits for a person
   is an inbox item, and a card or a tree row only shows that something
   waits. An approval, a question, a failure and a notice are acted on in the
   inbox and nowhere else. A review item opens its task, because the verdict
   is given beside the diff. A person who clears the inbox has nothing left to
   find.
3. **A reference is a chip.** Any mention of a task, spec, repo, pull request,
   whiteboard, thread or agent is the same chip, and it navigates. Where the
   chip is a value of the object on the page that a person may change, such
   as a task's repo or its assignee, it carries a caret and opens the choices
   instead.
4. **Lineage is inline.** Each object shows its `origin`. There is no graph
   screen.
5. **Anything an agent made says so.** The agent's mark, and the run's
   duration and cost, sit beside what it produced.
6. **Color keeps its v1 meaning.** Accent marks what can be acted on. The ramp
   reports: `run` is in motion, `ok` passed or landed, `warn` needs attention,
   `err` failed, `purple` is out for review. A board card carries at most two
   pills.
7. **The stop control and the spend are always on screen.** Both sit at the
   foot of the rail.
8. **A value is changed where it is shown.** No object has an edit mode or a
   settings sheet. [Editing](#editing) sets out which values a person changes
   and how.

## Navigation

The rail, top to bottom: the project switcher; Inbox, Threads, Board, Specs,
Whiteboards, Agents; the project's queued and running runs; the day's spend
against its budget with the stop control; Settings.

| Route | Screen |
|---|---|
| `/inbox` | Inbox. Scoped to the current project, with a switch to all projects. |
| `/p/<key>/threads/<id>` | A thread. |
| `/p/<key>/board` | The board. |
| `/p/<key>/tasks/<number>` | A task. |
| `/p/<key>/specs/<repo>/<path>` | A spec. |
| `/p/<key>/whiteboards/<id>` | A whiteboard. |
| `/p/<key>/agents/<slug>` | An agent. |
| `/settings` | Settings. |

Every object has an address. The task is a page and not a sheet over the
board, so a link to a task opens the task.

## Layout grammar

The shell is the rail (236px) and one main card. Inside the card:

- **Topbar** (52px): a crumb on the left, actions on the right, at most one
  primary action.
- **Body**: up to three panes in a fixed order, list, content, aside.

| Screen | List | Content | Aside |
|---|---|---|---|
| Inbox | Items grouped by kind | The selected item | |
| Thread | Threads | The conversation and the composer | Fleet, and what the thread made |
| Board | | Five columns | |
| Task | | Four tabs: change, runs, instructions, activity | Properties, origin, acceptance |
| Specs | Spec tree by repo | The document | Breakdown, dependencies, activity |
| Whiteboard | | The canvas | |
| Agents | | Agents grouped by how they start | The selected agent |

The aside is always the same thing: facts about the object in the content
pane. The list is always the same thing: siblings of that object.

## Design language

### Type

Two faces, each with one job.

- The sans face carries every word and every number: labels, statuses, counts,
  durations, costs. Numbers that line up in a column use tabular figures.
- The mono face is for literals a person might type or copy: a task key, a
  path, a branch, code.
- Labels and statuses are sentence case. Nothing is set in capitals and
  nothing is letter-spaced.

v1 sets the eyebrow and the pill in mono capitals
(`frontend/src/styles/primitives.css`), and
`frontend/tests/designSystem.test.ts` holds the pill to that. The build
changes both primitives and replaces that assertion.

### Color

The default palette is ink on neutral gray. Surfaces, ink and rules carry no
hue, and the accent is the ink itself: an action is black on light and white
on dark, and a link is underlined. The five-tone ramp is then the only color
on screen, which is what rule 6 asks of it.

| Token | Light | Dark |
|---|---|---|
| `--bg-deep` | `#f0f0f0` | `#0e0e0e` |
| `--bg` | `#fafafa` | `#161616` |
| `--bg-card` | `#ffffff` | `#1e1e1e` |
| `--ink` | `#141414` | `#ebebeb` |
| `--ink-3` | `#6b6b6b` | `#8c8c8c` |
| `--accent` | `#141414` | `#ebebeb` |
| `--accent-fg` | `#ffffff` | `#0e0e0e` |
| `--ok` | `#28704a` | `#86c29a` |
| `--warn` | `#84590d` | `#e2bd7e` |
| `--run` | `#0f766e` | `#45b8ab` |
| `--err` | `#b3353a` | `#e58789` |
| `--purple` | `#8a3fa0` | `#cf9be0` |

The mockup's token block holds the full set, with the hover, rule, shadow and
tint values derived from these.

- **Contrast.** Ink on the canvas is 17.7 to 1 in light and 15.2 in dark; meta
  ink is 5.1 and 5.4; each ramp tone on its own tint is 4.5 or more. These
  meet the floors `frontend/tests/designSystem.test.ts` sets.
- **Text on the accent.** `--accent-fg` differs by theme. v1 holds it white in
  both, and the test's list of tokens a palette may set does not include it;
  the build adds it.

Two candidates give the accent a hue and move one ramp tone out of its way.
The mockup draws each: the three dots at the foot of the rail switch between
them, and `?palette=` selects one by name.

| Candidate | Accent, light and dark | Ramp tone that moves |
|---|---|---|
| `violet` | `#6746e0`, `#a896ff` (hue 253) | `purple` to pink, `#a8327a` and `#ef93c6`, so the review tone stays 70 degrees from the accent |
| `emerald` | `#0b7a4f`, `#5fd3a0` (hue 157) | `run` to blue, `#2458c9` and `#8fb0ff`. The accent shares its hue family with `ok`, so an action and a passed check are both green |

Which palette is the default is an open question. v1's default and its five
alternates in `frontend/src/styles/palettes.css` do not carry over as they
stand: `indigo` sits on `purple`, `amber` on `warn` and `rose` on `err`, and
`paper` and `copper` are built on warm surfaces.

## Shared components

| Component | Shows | Built from |
|---|---|---|
| Chip | A reference: icon for the kind, then a key or a short name | New. Replaces ad hoc links and tags. |
| Pill | One status value | `.pill` and its tints, set in the sans face in sentence case |
| Agent mark | A square with the agent's initial | New |
| Run row | Agent, subject, duration, cost, status | New. Used in the rail, the fleet card, a task's runs, an agent's recent runs. |
| Rows card | A card of label and value rows | `.card`, `.rows`, `.row` |
| Message | A reply with its author, its run and attached object cards | The message list `specs/.archive/shared/console-redesign/chat.md` delivered |
| Diff | File headers, lines, anchored comments | `diffs.css`, `DiffLineRow.vue` |
| Tree row | A status dot, a name, a count | `SpecTreePanel.vue` |
| Segmented control | A choice of two or three | `.seg` |
| Meter | An amount against a limit | New |
| Field | A text value changed in place: a quiet fill on hover, a ring while it is edited | New |
| Menu | The choices for one value: the current one checked, an unavailable one grayed with its reason | New |
| Lock | A value fixed by state, with the reason on hover | New |
| Toast | One line that confirms a change | New |

Spec status keeps the tones `frontend/src/lib/specStatus.ts` assigns:
validated is `run`, testing is `warn`, complete is `ok`, stale is `err`.

## Editing

The model gives every fact one owner. The console offers a change only where
the owner is the person, and offers it once.

1. **Changed where it is shown.** A value a person owns is changed on the
   object's own page, in the place it is read: text in place, a choice
   through a menu on the value. Two lists also take a change, because the
   change is about the list: the board takes a task's column and order, and
   the agents list takes `enabled`. The foot of the rail is the project's own
   place, so the project's pause and its daily budget are changed there.
2. **A reference opens; it does not edit.** A card, a row or a chip that
   stands for an object navigates to it. The object's values are changed on
   its page, so each value has one place where it is changed.
3. **What the system owns shows no control.** A derived or cached value, and
   a record (a run, an event, a sent message, a sent review, an origin, a
   commit), takes no hover, no caret and no text cursor.
4. **A value fixed by state says so.** A value a person could have changed
   earlier carries a lock and the reason: a task's repo once the task has a
   change, its dependencies once it has started, how its change lands once it
   has been in review.
5. **A status changes through a move.** A status opens a menu of every
   status. The ones a person cannot choose stay in the list, grayed, and say
   what moves the object there. On the board the same rule is a column that
   dims while a card is dragged and says why when the card is held over it.
6. **A built-in is copied, not changed.** It shows its values with no control
   and offers a copy.
7. **Removal sits in the object's menu.** Cancel and delete are in the "more"
   menu of the object's page, never beside the primary action.
8. **One change, one operation.** A change is one operation and one event,
   and it is saved when the field is left. A spec's body is a document and
   not a field: it is written to its file as it is typed, one write for each
   pause. A button sends only where sending is the point: a message, an
   answer, a review.

### How a field behaves

- Enter saves a one-line field. A block of text takes Enter as a new line and
  is saved by leaving it, or by Enter with the command or control key.
- Escape puts the value back.
- A field that may not be empty goes back to its value when it is emptied.
- A new object is named in the place where it will sit: a task on its card, a
  spec in the tree, an agent in its header. Leaving the name empty creates
  nothing.
- A toast confirms each change in one line.

### What a person changes

| Kind | In place | Through a menu or an action | Never |
|---|---|---|---|
| Project | The daily budget, on the rail | Pause and resume | `key`; the day's spend |
| Task | `title`, `prompt`, `acceptance` | `status`; `position` by dragging; `repo` until the task has a change; `depends_on` in `backlog` and `ready`; `assignee`; `landing` until the task has been in `review` | `number`, `spec`, `blocked`, `activity`, `usage`, the tasks it blocks, `origin` |
| Change | | | Everything: runs and the provider write `branch`, `commits`, `pull_request` and `checks` |
| Review | A comment drafted on a line of the diff | Approve; request changes, which sends the drafts | A review once sent |
| Run | | Stop; after a failure, continue or start over, from the inbox | A run once ended |
| Thread | `title` | `agent`; new thread | |
| Message | The text in the composer | Send; mention an object | A message once sent |
| Spec | The body | `status`, by the moves the lifecycle allows; `effort`; `depends_on`; new spec | `updated`, `origin`, `dispatched_task_id`, the index row |
| Whiteboard | `title`; a node's `text` | A node's place by dragging; `color`; adding and deleting nodes and edges; converting a selection | `version`, `ref`, `created_by` |
| Agent | `name`, `instructions` | `role`, `harness`, `model`, `enabled`; new, duplicate, delete | A built-in. The project's orchestrator is not deleted. |
| Trigger | `prompt` | `kind`, `schedule`, `event`, `missed`; add, remove, fire now | `last_fired_at`, `next_fire_at` |
| Policy | The four `budget` amounts | A verdict per action class, no wider than the project's; `confinement` | The cap the project's policy puts on a row |
| Inbox item | The answer to a question; the arguments of an approval's operations | Approve, decline, send, continue, start over, dismiss | `title`, `body`, `run`, `resolution` |
| Event | | | Everything |

A repo is not in the table: linking one belongs to Settings, which is not
drawn. The rail's daily budget is `budget.max_cost_per_day` of the project's
policy; the rest of that policy is changed in the project policy editor, which
is not drawn either.

### A person's moves on the board

The model leaves the transition table of `task.status` to the board spec. The
drawing assumes the following, as input to that spec.

| Move | Made by |
|---|---|
| Backlog to Ready, and back | A person, by dragging or from the status menu. An approval does the first for an agent. |
| Order inside Backlog and Ready | A person, by dragging. |
| In progress or Review, to Backlog | A person. The run is stopped and the change is kept. |
| Done to Backlog | A person, from the status menu. The task is reopened. |
| To In progress | Admission, when a run starts. A review that requests changes causes that run. |
| To Review | The run, when it completes. |
| To Done | Landing: approving a change that lands by merge, or the provider reporting the pull request merged. |
| To Cancelled | A person, from the task's menu. |

A card in Done is not dragged. The three moves with a side effect outside the
task are under [Open questions](#open-questions).

## Screens

Each screen lists what it reads from the model. A value on a screen that is
not in its list is a defect in the drawing or a gap in the model.

### Inbox

The queue of open items, grouped by kind in a fixed order: approvals,
questions, reviews, failures, notices. A second list holds the items whose
`state` is `resolved` or `dismissed`.

- A row: `inbox_item.title`, the agent of `inbox_item.run`, `subject` as a
  chip, age.
- An approval: `body`; each entry of `operations` as a numbered step, with the
  arguments a person may change before approving drawn as fields and menus;
  the run's duration and cost; the trigger that caused the run; the rule in
  the run's `policy_snapshot` that turned the request into a question.
  Actions: approve, decline, open the run, continue in a thread.
- A question: `body`; the run's agent, how long it has waited and its usage so
  far; a field for the answer. Action: send the answer.
- A failure: `body`, with the run's `failure` in plain words; its duration and
  usage; the count of `commits` the change kept. Actions: continue the run,
  which queues a run that `continues` it, or start over, which queues one
  that does not.
- A notice: `body`; the run's agent, duration and cost; the trigger that
  caused it. Action: dismiss.
- A resolved item shows its `resolution` where its actions were.

A review item opens the task. A question is answered in place.

### Thread

A project's conversations with its orchestrator.

- The list: `thread.title`, the last message, `thread.subject` as a chip. A
  new thread starts from the list.
- The topbar: `thread.title`, changed in place, and `thread.agent` as a chip
  that opens the project's agents with the orchestrator role.
- A message: `author`, `body`, the duration and cost of `message.run`, and one
  object card per entry in `refs`.
- The composer: the `body` of the next message. A mention adds its object to
  `refs`. Sending queues a run of the thread's agent, which the conversation
  shows as a line.
- Lines between messages: events whose cause leads back to the thread, such
  as an approval or a landed change.
- The aside: the project's queued and running runs against
  `policy.budget.max_concurrent_runs`, and the objects whose `origin` is a
  message of this thread.

The user's own messages carry no name: the store has one user.

### Board

Tasks in five columns, one per `task.status` other than `cancelled`.

- A card: project key and `number`, `title`, `repo`.
- Pills, two at most, chosen in this order: the derived `activity` when it is
  not idle; `blocked` with the blocking task; the change's pull request with
  its checks, or `landing: merge`.
- The last line: the spec leaf, the assignee, the derived `usage`.
- Filters: repo, and a search.
- New task: a card appears at the top of Backlog with its title as a field.
  The task takes the project's default repo.
- Dragging: a card moves between Backlog and Ready and is ordered inside them,
  which writes `status` and `position`.
  [A person's moves on the board](#a-persons-moves-on-the-board) lists the
  rest.

### Task

One task as a page.

- The header: `status` as a menu, `repo`, `title`. The actions follow the
  status and the derived `activity`: move to Ready in `backlog`; back to
  Backlog in `ready`; stop the run in `in_progress`, or a link to the inbox
  item when the run failed or asked a question; request changes and approve
  in `review`. The "more" menu holds duplicate, copy link and cancel.
- Change tab: `change.branch`, `base_branch`, the count of `commits`, the diff
  size, `pull_request`, `checks`, and one line that says what `landing` means
  for this change. Below it the diff, with each review comment anchored to its
  line and labeled with the review's `commit`. A click on a line drafts a
  comment, which is sent with the next review. A task with no change says
  when one is created.
- Runs tab: one row per run on the task or its change, newest first, with the
  agent, the harness from `agent_snapshot`, a phrase for `cause` and
  `continues`, the first line of `result`, turns, usage and status.
- Instructions tab: `prompt`, changed in place and read by the next run.
- Activity tab: the task's events, newest first.
- The aside: `spec`; `depends_on` with each one's status; the tasks that
  depend on this one; `assignee`; how the change lands, which is
  `change.landing`, or `task.landing` and the repo's default before a change
  exists; the derived `usage` with the count of runs; the `origin` chain back
  to its first object; `acceptance`.

### Specs

The spec tree of each linked repo, and one spec.

- The tree: grouped by repo; a status dot per spec; leaf progress on a
  non-leaf; a marker when an open inbox item has the spec as `subject`. A new
  spec is named in the tree and starts as `vague`.
- The document: the frontmatter as chips (`status`, `effort`, `updated`), the
  spec's `origin` as chips, then the body. The body is changed in place and
  written to the file as it is typed; the topbar names the file. `status`
  opens the moves `internal/spec/lifecycle.go` allows from the current one,
  and `effort` its four values.
- The aside: each leaf with its task, that task's repo and status; the specs
  in `depends_on`, added and removed here; the spec's events.
- Actions: break down, dispatch, discuss in a thread. Dispatch is disabled
  when every leaf has a task.

### Whiteboard

One canvas.

- Nodes by `type`: notes, frames, and `card` nodes that render as the board's
  task card.
- A note shows `ref` as a tag when it has been converted, and `created_by`
  when an agent wrote it.
- Edges between nodes, drawn from the two nodes each one joins, so an edge
  follows a move.
- A tool strip, a zoom control, and the saved `version`.
- Direct manipulation: a node is dragged, which writes `x` and `y`; a node
  dropped inside a frame takes it as `parent` and one dropped outside loses
  it, so a frame carries the nodes inside it; a double click changes a note's
  `text`; the note tool places a note and the connector tool joins two nodes.
  Each accepted write increments `version`.
- With a selection, a bar docks at the bottom: the count, `color`, delete, and
  then draft a spec, create tasks, ask the orchestrator. Each of the last
  three creates objects whose `origin` is the selected nodes.

### Agents

A project's agents, grouped by how a run of each starts: the main
orchestrator, which answers threads; workers, which run tasks; and ambient
agents, which have a trigger.

- A row: `name`, `role`, `harness`, how it starts, its last run or its active
  runs, the day's cost, `enabled`.
- The selected agent: `name`, `role`, `harness`, `model` and `instructions`;
  its trigger (`kind`, `schedule` or `event`, `missed`, `prompt`, the derived
  next firing), or how its role starts it when it has none; its policy as one
  row per action class with the three verdicts; `budget` with the day's use;
  `confinement` as what a run can reach on disk and on the network; its recent
  runs with each run's `result`.
- A built-in shows the same values with no control, and a banner that offers a
  copy.
- Run now fires the agent's trigger once by hand. The firing's actor is the
  user and the run's `cause` is the trigger, as for a scheduled firing, and
  the limit of one active run for a trigger still holds.

The policy rows show the effective value. A verdict the project's policy
forbids cannot be selected, and says so.

## What the drawing changed in the model

| Drawn | Gap | Change to the model |
|---|---|---|
| The rail's stop control | Nothing stored says a project is paused. | `project.paused_at`. |
| A reviewer running on a task in `review` | `task.activity` read only runs on the task; a reviewer's run is on the change. | `activity` reads runs on the task or its change. |
| The reviewer listed with how it starts | Automatic review had no stated cause. | It is an event trigger whose agent has the reviewer role. |
| A review comment marked resolved | No stored fact says a comment is resolved. | None. Removed from the drawing; a comment shows the commit it was made on. |
| A card on the spec screen reporting the last drift check | No run has a spec tree as its subject, so the card had nothing to read. | None. Removed from the drawing; the spec's events replaced it. |
| "Lands by" on a task that has no change yet | `landing` sat on the change only, and nothing said what a new change is given. | `task.landing`, optional, and a default on the project's link to the repo. The change copies one when it is created and keeps it once the task has been in `review`. |
| A lock on a task's repo | A change's repo equals its task's, and nothing stopped the task's repo from changing under it. | `task.repo` is fixed once the task has a change. |
| A lock on a started task's dependencies | Only admission reads `depends_on`, and nothing said when it stops being changeable. | `depends_on` is changed only in `backlog` and `ready`. |
| No control on a sent message or a sent review | The model said a run is never modified and was silent on these two. | A message and a review are written once. |
| An approval whose task title, repo and assignee are changed before approving | `operations` had no writer but the agent. | The user may change the `args` of an open approval, as an event of its own. |
| A question or a failure item after its task moved back to Backlog, and a failure item after a retry | A failure item resolved only when a later run started; a question item had no stated end. | A failure item resolves when a later run is queued or the task leaves `in_progress`; a question item when it is answered or its run is cancelled. |
| A task's cost beside a reviewer's run | `task.usage` summed the task's runs, and a reviewer's run is on the change. | `usage` sums the runs on the task and on its changes. |
| Suggested answers under a question | An inbox item holds no list of choices. | None. Removed from the drawing; the answer is typed. |
| A triggered agent's last run reported as a comment on a pull request | No action class covers writing to the provider beyond pushing a branch and opening a pull request. | None. Removed from the drawing; the run reports what it found. |

Drawing the task in review also fixed an order the model's first walk-through
had the other way round: a change that lands by pull request is pushed and its
pull request opened when the task enters review, because the provider's checks
shown on that screen need both.

## Copy

Console copy is in the user register of
[registers](https://github.com/latere-ai/pkg/blob/main/docs/writing/registers.md):
short, plain, no identifier inside a sentence. It does not address the reader
in the second person.

- Policy verdicts read Allow, Ask, Never for `allow`, `ask`, `deny`.
- A failed run names what stopped it in plain words: "Run stopped at the 60
  minute limit", with the failure category on the run's page.
- A status is the model's word in title case. The console invents no synonym:
  a task is Ready, never "Queued up"; a spec is Stale, never "Out of date".

## The mockup

[console/mockup.html](console/mockup.html) is one self-contained file: the
seven screens above in both themes over the Harbor fixture from the model's
walk-throughs. The rail switches screens, a card on the board opens its task,
and the URL fragment and the `theme` and `palette` query parameters select a
screen, a theme and a palette for screenshots.

Every path in [Editing](#editing) acts in the page: a field is typed into, a
menu sets its value, a card and a note are dragged, an inbox item is resolved.
A change crosses screens where the drawing binds them: a task's status
reaches the board, the inbox and the rail, and a renamed task, thread, spec or
whiteboard is renamed wherever it is drawn. The rest keeps the fixture's text,
so a renamed agent keeps its old name on the cards. The page makes no request
and stores nothing, so a reload puts the fixture back. A control for something
under [Not drawn](#not-drawn) says so in a toast.

It is a prototype of how a value is changed, not of the product: no run
executes, a moved task gets no real run, and only one task, one thread, one
spec and one whiteboard are drawn in full. It is laid out for a 1440 by 900
window.

## Not drawn

- Settings, first run, and connecting a repo.
- The project switcher, the command palette, and search.
- The code surface: explorer, editor, and a full diff view.
- A run's transcript.
- The project policy editor.
- The messages of a second thread, the document of a second spec, and the
  diff of a second task.
- On the whiteboard: the text, frame, image and card tools; resizing a node;
  selecting by dragging a box; zooming.
- More than one trigger on an agent, and a trigger's own `enabled`.
- Attaching a file to a message.
- Archiving a thread or a task, and the resolved inbox items of earlier days.
- Undo.
- Empty, loading and error states for each screen.
- Widths below 1280px.

## Open questions

1. Which screen a project opens on: the inbox or its most recent thread.
2. Whether the code surface gets a rail row or opens from a task and a spec.
3. Whether the board needs a sixth column for cancelled tasks or a filter.
4. Whether an approval with several operations can be approved in part.
5. Whether the agents screen should show global agents a project does not
   use.
6. Which palette is the default: ink, one of the two candidates with a hue,
   or another.
7. Whether a change to a spec made in the console is committed, and by whom,
   or left in the working tree for the person to commit.
8. Whether a spec is renamed or moved from the console. Its path is its
   identity, so a move rewrites every `depends_on`, `task.spec` and `origin`
   that names it.
9. What moving a task from Review to Backlog does to an open pull request:
   nothing, a conversion to draft, or closing it. The drawing keeps the change
   and tells the provider nothing.
10. What reopening a task from Done does to its landed change. The drawing
    moves the task to Backlog and expects a new change with the next run.
11. Whether a cancelled task can be brought back, and from where. The board
    draws no place for it, which is question 3 again.
12. Whether a change can be undone, and for how long. The whiteboard keeps a
    `version`; nothing else keeps an earlier value outside the event log.
13. Which worker a task made by hand is given when the project has more than
    one.

## Testing Strategy

- **The drawing.** Each screen is opened in both themes at 1440 by 900 and
  checked for page errors and for text that overflows its box. A second
  script drives each editing path the way a person would (typing a title,
  opening a menu, dragging a card to a column that takes it and to one that
  does not, moving a note, approving and answering in the inbox) and asserts
  what the other screens then show. Both were run by hand for this spec with
  Playwright; the scripts are not part of the tree.
- **The editing table.** Each surface spec turns its row of
  [What a person changes](#what-a-person-changes) into a test: every value in
  the first two columns has a control that writes it through one operation,
  and no value in the third has a control at all.
- **The build.** Each screen gets a scene in
  `frontend/scripts/ui-shots/checks.mjs` with geometry assertions, as
  `specs/.archive/local/visual-verification.md` set up for v1, and light and
  dark screenshots.
- **The field lists.** Each surface spec turns its screen's list above into a
  test that renders the screen from the Harbor fixture and fails on a value
  the fixture does not hold.
- **The design system test.** `frontend/tests/designSystem.test.ts`
  keeps holding every palette to the contrast floor. v2 changes token values
  and adds no token name; the assertion that the pill is mono capitals is
  replaced, and `--accent-fg` joins the tokens a palette may set.
