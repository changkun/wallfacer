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
is seen, how the screens are laid out, which components they share, and seven
screens drawn as a static mockup at
[console/mockup.html](console/mockup.html). It is design only. Its purpose is
to prove, before any code changes, that every surface can be drawn from the
model's fields and nothing else, and to fix the grammar the surface specs
write against.

Drawing the screens found five places where a screen needed a fact the model
did not hold. Three were closed in the model and two were removed from the
drawing. They are listed under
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
2. **One place for what needs a person.** A card or a tree row shows that
   something is waiting; the action is in the inbox and nowhere else. A person
   who clears the inbox has nothing left to find.
3. **A reference is a chip.** Any mention of a task, spec, repo, pull request,
   whiteboard, thread or agent is the same chip, and it navigates.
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
| Task | | Change, runs | Properties, origin, acceptance |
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

Spec status keeps the tones `frontend/src/lib/specStatus.ts` assigns:
validated is `run`, testing is `warn`, complete is `ok`, stale is `err`.

## Screens

Each screen lists what it reads from the model. A value on a screen that is
not in its list is a defect in the drawing or a gap in the model.

### Inbox

The queue of open items, grouped by kind in a fixed order: approvals,
questions, reviews, failures, notices.

- A row: `inbox_item.title`, the agent of `inbox_item.run`, `subject` as a
  chip, age.
- The detail of an approval: `body`; each entry of `operations` as a numbered
  step; the run's duration and cost; the trigger that caused the run; the rule
  in the run's `policy_snapshot` that turned the request into a question.
- Actions: approve, decline, open the run, continue in a thread.

A review item opens the task. A question is answered in place.

### Thread

A project's conversations with its orchestrator.

- The list: `thread.title`, the last message, `thread.subject` as a chip.
- A message: `author`, `body`, the duration and cost of `message.run`, and one
  object card per entry in `refs`.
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

### Task

One task as a page.

- The header: `status`, `repo`, `title`. The primary action follows the
  status: approve in `review`, start in `ready`.
- Change tab: `change.branch`, `base_branch`, the count of `commits`, the diff
  size, `pull_request`, `checks`, and one line that says what `landing` means
  for this change. Below it the diff, with each review comment anchored to its
  line and labeled with the review's `commit`.
- Runs: one row per run on the task or its change, newest first, with the
  agent, the harness from `agent_snapshot`, a phrase for `cause` and
  `continues`, turns, usage and status.
- The aside: `spec`, `depends_on` with each one's status, the tasks that
  depend on this one, `assignee`, the derived `usage`; the `origin` chain back
  to its first object; `acceptance`.
- Other tabs: the full run list, the instructions (`prompt`), and the task's
  events.

### Specs

The spec tree of each linked repo, and one spec.

- The tree: grouped by repo; a status dot per spec; leaf progress on a
  non-leaf; a marker when an open inbox item has the spec as `subject`.
- The document: the frontmatter as chips (`status`, `effort`, `updated`), the
  spec's `origin` as chips, then the body.
- The aside: each leaf with its task, that task's repo and status; the specs
  in `depends_on`; the spec's events.
- Actions: break down, dispatch, discuss in a thread. Dispatch is disabled
  when every leaf has a task.

### Whiteboard

One canvas.

- Nodes by `type`: notes, frames, and `card` nodes that render as the board's
  task card.
- A note shows `ref` as a tag when it has been converted, and `created_by`
  when an agent wrote it.
- Edges between nodes.
- A tool strip, a zoom control, and the saved `version`.
- With a selection, a bar docks at the bottom: draft a spec, create tasks, ask
  the orchestrator. Each creates objects whose `origin` is the selected nodes.

### Agents

A project's agents, grouped by how a run of each starts: the main
orchestrator, which answers threads; workers, which run tasks; and ambient
agents, which have a trigger.

- A row: `name`, `role`, `harness`, how it starts, its last run or its active
  runs, the day's cost, `enabled`.
- The selected agent: its triggers (`schedule`, `missed`, `prompt`, the
  derived next firing); its policy as one row per action class with the three
  verdicts; `budget` with the day's use; `confinement`; its recent runs with
  each run's `result`.

The policy rows show the effective value. A verdict the project's policy
forbids cannot be selected.

## What the drawing changed in the model

| Drawn | Gap | Change to the model |
|---|---|---|
| The rail's stop control | Nothing stored says a project is paused. | `project.paused_at`. |
| A reviewer running on a task in `review` | `task.activity` read only runs on the task; a reviewer's run is on the change. | `activity` reads runs on the task or its change. |
| The reviewer listed with how it starts | Automatic review had no stated cause. | It is an event trigger whose agent has the reviewer role. |
| A review comment marked resolved | No stored fact says a comment is resolved. | None. Removed from the drawing; a comment shows the commit it was made on. |
| A card on the spec screen reporting the last drift check | No run has a spec tree as its subject, so the card had nothing to read. | None. Removed from the drawing; the spec's events replaced it. |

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
walk-throughs. The rail switches screens, a card on the board opens the task,
and the URL fragment and the `theme` and `palette` query parameters select a
screen, a theme and a palette for screenshots. It makes no request and stores nothing.

It is a drawing and not a prototype: controls do not act, and it is laid out
for a 1440 by 900 window.

## Not drawn

- Settings, first run, and connecting a repo.
- The project switcher, the command palette, and search.
- The code surface: explorer, editor, and a full diff view.
- A run's transcript.
- The project policy editor.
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

## Testing Strategy

- **The drawing.** Each screen is opened in both themes at 1440 by 900 and
  checked for page errors and for text that overflows its box. This was done
  by hand for this spec with Playwright; the script is not part of the tree.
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
