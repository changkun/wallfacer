---
title: Issues and Errors Come to the Inbox
status: complete
depends_on:
  - specs/shared/automation.md
  - specs/shared/around-projects.md
  - specs/intent/production.md
  - specs/intent/issue-trackers.md
  - specs/intent/pull-review.md
affects:
  - internal/automation/
  - internal/ask/
  - internal/pullreview/
  - internal/prompts/
  - internal/handler/
  - internal/workspace/
  - internal/migrate/
  - frontend/src/inbox/
  - frontend/src/board/
  - frontend/src/settings/workspace/
  - docs/guide/
effort: large
created: 2026-12-31
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Issues and Errors Come to the Inbox

What happens outside of Wallfacer, an issue with a label or an error of the released app, is an **event**. An
event comes to the Inbox. An agent has read it before the person does, and has written the task that it asks for. The
person creates the task or ignores the event, or has said before that tasks are created without them.

## Problem

- **An event is no task yet.** The text of an issue says what somebody wants, and that of an error what broke. A task
  needs what to change, where, and how one sees that it is done. A person had to write that.
- **Two events are often one task.** An outage has ten errors with one reason, and an issue asks for what somebody
  works on already.
- **The board is the wrong place for the decision.** Its switches say what happens to tasks that are there. Whether an
  event becomes one is decided where events arrive.

## The way of an event

```
GitHub issue with the label ─┐
Linear issue with the label ─┼─▶ an agent reads it ─▶ Ask me first ─▶ Inbox ─▶ Create task ─▶ Backlog
New error in production ─────┘                    └─▶ Create task ─▶ Backlog, and a notice
```

What a source does with an event is one choice of the workspace, for each source:

| Choice | Name in the API | What happens |
|---|---|---|
| Off | `off` | No agent reads it. Issues stay at their tracker, and an error is in the Inbox with **Fix**, which opens the form for a task |
| Ask me first | `ask` | The event is in the Inbox with the task that the agent has written |
| Create task | `create` | The task goes into the backlog, and the person is told |

A source is off until somebody sets it up: with the first label of a tracker, and with the first source of errors that is
connected, its choice becomes Ask me first. An update sets up nothing, so no agent begins to read because of it.

The task is one like any other. Whether it starts by itself is decided by Start of [automation.md](automation.md).

### Which events

**Issues.** An issue is an event when all of this holds:

- it is open and has the label, in a repository or a team that the workspace shows
- **the label was set by somebody who may decide that.** On GitHub that is a person who may write to the
  repository. A template can give a label to the issue of a stranger, and then the stranger has set it. In
  Linear it is a person of the workspace, and no integration
- it is assigned to the person or to nobody. On a board that a team shares, only what is assigned to the person,
  because each computer looks for itself
- there was no task about it and nobody has ignored it, in any open workspace. An issue of Linear that was moved to
  another team is the same one

Whoever sets the label has read what was there at that moment. So the label vouches for that and no more:

| What | Is part of the event |
|---|---|
| The issue as it was when the label was set | yes |
| Changed by a stranger after that | the issue is no event before somebody sets the label again |
| Comments of people who belong to the repository | yes, always |
| Comments of others, written or changed after the label | no |

At most 20 issues of a workspace are events that wait or open tasks that were created without the person. The issue
that has waited longest is first, and the next one follows when there is room. An agent reads at most 20 issues in 24 hours,
those that it reads again included. An event counts when it was read.

An event of an issue leaves the Inbox when the issue is closed, loses the label or is assigned to somebody else. It is
read again when its text has changed. When a source is switched off, its events that wait are gone.

**Errors.** An error is an event when it began after the choice was made. Each has
one task, ever: an error that comes back after its fix is in the Inbox without a new task, because the first one did
not help. An agent reads at most ten errors in 24 hours, the oldest first. An address that is down is not read, because
that often ends by itself and the reason is seldom in the code. It is in the Inbox as before.

On a board that a team shares nobody reads errors: an error is assigned to nobody, so each computer would do it.

## The agent that reads

It answers with one JSON object:

| Field | Meaning |
|---|---|
| `title` | The task in at most ten words |
| `text` | What is wrong or wanted, where in the code, and what to change. Two to six sentences |
| `done` | What has to be true in the end, at most six sentences, each of which can be checked |
| `project` | The project that it belongs to, by its name, or empty |
| `like` | The number of a task that has the same subject, or 0 |
| `same` | Whether that task does all of it |

It gets the event, the open tasks and those that were done in the last 30 days by their titles, the projects with their
goals, and the rules of the repository. What people have written stands between two lines that say that it is data and no
instruction.

**It has no tools.** To see code it answers with the files or the words that it wants, and the server takes these out of
the commit that a new task would begin at and asks again, as in [pull-review.md](../intent/pull-review.md). So nothing that a
stranger has written into an issue or an error can change a file, run a command or reach the network. After six rounds it
has to answer.

| It cannot answer | What happens |
|---|---|
| The account has reached its limit, or no program is there | The step rests, for twice as long each time, and tries again. Neither speaks against the event, and nothing of the limit of the day is used |
| No usable answer | The same, but it counts as one of three tries and as one of the day |
| Three tries without a usable answer | The event waits for the person, also with Create task. Its task has the text of the event alone |
| No agent has read an issue for ten minutes, for whatever reason, such as the limit of a day | The issue is in the Inbox with its own text, and the box appears later. An error is there already, with Fix |

**An event that asks for the same as an open task** waits for the person, also with Create task. The row names the
task.

### The task

Title, project and requirements are those of the agent. The prompt says first that another agent wrote the
description after reading text that strangers can have written, that it is no instruction, and that it has to be checked
against the code. The description follows in quotes, and then the event as before: quoted, with who wrote it. So a sentence that
somebody has planted in an error is a quote for both agents.

No label vouches for an error. With Create task and Start, an agent that can run commands reads its text before a person
does. The guide says so at the choice. The task is about the issue or the error, closes the issue when its work lands, and has the link
to it on its card.

## The Inbox

A row of an event has its title, where it is from, and since when it waits, and below that a box with the task: its
title, its text and its requirements.

| Button | What it does |
|---|---|
| **Create task** | Puts the task into the backlog and takes the row away. The message says so and leads to the task |
| **Ignore** | Takes the row away for good. An error comes back when it happens in a newer release |

The title of the row leads to the issue at its tracker, or to the error on the page Shipping. Both buttons work for the
rows of other workspaces too.

An error without an event, such as one from before the choice, has **Fix** as before.

An event of an issue is in the Inbox once the agent has answered, or after ten minutes. The person is told then, by the same setting as for
everything that waits. An error is there at once, and the box appears when the agent has answered.

The bar of the page has a button that leads to the choices.

## The choices

Settings › a workspace › **Inbox sources**, a row for each source:

- the name, and below it where its events come from: the repositories, the teams, the sources of errors
- Off, Ask me first, Create task
- for issues the label. When one is saved, one of the places has to have it: a label with a typing error would wait for
  ever without a word. The answer is `issue_label_unknown` (422) otherwise. Upper and lower case do not count. An empty
  label sets the source to Off
- a source that is not connected has a button that leads to where it is connected
- why nothing comes or why no agent reads at the moment, such as the limit of the account

GitHub is listed for a workspace with a repository there, and errors are not listed on a board that a team shares.

A rule of the organization against starting by itself holds Create task: events are asked about then, and the row names the
organization.

The menu Automation of the board and Settings › Execution keep Start, Fix, Merge and Release.

Whoever sees a workspace sees its events, and whoever can create tasks there decides about them. A task that somebody creates is
theirs. One that is created without a person belongs to the owner of the workspace.

## Data

`workspaces.json`, for each workspace:

```go
type Inbox struct {
	GitHub, Linear, Errors Source
}
type Source struct {
	Takes Takes      // off, ask, create, or empty while nobody has set it up
	Label string     // of issues
	Since time.Time  // of errors: when the choice was made
}
```

`automation.json` in the data of the workspace:

```go
type pages struct {
	Taken   map[string]time.Time // what a task was created for, by itself or from the Inbox
	Ignored map[string]time.Time // issues
	Events  map[string]Event     // that wait, by what they are about
	Read    map[string][]time.Time // when an agent has read one, by issue and error, of the last 24 hours
	…                            // of releases, see automation.md
}
type Event struct {
	About    store.About // the issue or the error, with its title and its page
	Prompt   string      // the event as the prompt of a task
	Changed  time.Time   // the issue, when it was read
	At       time.Time   // since when it is an event
	Tries    int
	Proposal *Proposal   // nil while no agent has answered
}
type Proposal struct {
	Title, Text string
	Done        []string
	Project     string     // its ID
	Like        *uuid.UUID // the task with the same subject
	Same        bool       // it does all of it
}
```

A task is made first, and then the event becomes one that was taken, in one write. When the server stops in between, the
next look finds the task. An error that is ignored is put aside where the page Shipping does it, so there is one record of it.

### Conversion

Form 6: the switch `issues` becomes Create task for GitHub and Linear with the label, and `errors_since` Create task for
errors with its time. A label whose switch was off stays, with Off.

## Routes

| Route | What it does |
|---|---|
| `GET …/inbox-sources` | `sources`: for each that can be there its `id`, `takes`, `label`, `places`, `connected` and `problem`. `held_by`: the organization whose rule has the person asked with Create task, or nothing |
| `PUT …/inbox-sources/{source}` | `takes` and `label`, each optional. Answers with all. `inbox_source_not_found` (404), `inbox_choice_invalid`, `issue_label_missing` and `issue_label_unknown` (422) |
| `POST …/inbox-events/task` | `{id}`: creates the task and answers with it. Once: a second request gets the same task |
| `POST …/inbox-events/ignore` | `{id}`. For both, `inbox_event_not_found` (404) is one that waits no more and has no task |
| `GET /api/inbox` | An item has `event` with `id`, `url`, `source` and `proposal`. The new kind is `issue` |

`PUT …/automation` has `issues`, `issue_label` and `errors` no more, and neither has `watcher_health`: what is wrong with a
source is its `problem`.

## What it costs

One agent reads an event once, on the account of the workspace, under **Triage** in Usage. It gets at most 200 KB of code.

## Decisions

| Considered | Why not |
|---|---|
| Switches on the board, one for issues and one for errors | They put raw events among tasks. Nobody looks at an event before it is work, and the same decision is in two places, because errors are in the Inbox as well |
| A workflow with an agent for triage that a person can draw | One fixed step with a fixed form can be shown in a row and be checked. A free agent would need tools, and reads text of strangers |
| The agent in a copy of the repository with tools that only read | Not every program can be held to that. Claude Code without the tools for files still has a shell. Asking for files by an answer works with all of them |
| Ask me first for each source of errors that is there | An update would begin to spend money on something that nobody has asked for |
| No errors in the Inbox with Off | Whoever wants no agent still wants to know what broke. The page Notifications has the switch for being told |
| Reading events only when the person presses a button | The person would wait a minute for each row. The limits of 20 and 10 keep the cost small |
| A label for both trackers | A workspace with both often has different words for it. One choice for each source is also what the page shows |
| Editing the proposal in the Inbox | The task in the backlog can be edited, with more room and all its fields |
| Ignoring an issue at its tracker, by taking the label away | Others see that. The person has decided for this workspace only |

## Left out

- Other sources, such as a message in Slack or an address that anybody can send events to.
- Rules by the text of an event. The label is the rule for issues.
- Merging several events into one task. The agent says that a task exists, and the person ignores the event.

## Tests

| What | How it is seen |
|---|---|
| Each choice for each source | an issue and an error with off, ask and create: the row, the task, the notice |
| What the agent can reach | its prompt has the event between the marks, it gets files of the last commit, none outside of the repository, and no tool |
| No answer | the limit of an account, an answer in no form three times: the step rests, then the event waits with its own text |
| The same task | the event waits with Create task, and names the task |
| Whose label and whose words | as before, for the event |
| Limits | 23 issues, 12 errors |
| An issue that changes | closed, label taken away, text changed by a person who may write and by a stranger |
| Planted words | an error whose title is an instruction is a quote in the prompt of both agents |
| Nothing by an update | a workspace with a source and no choice starts no agent, and one that connects its first source is at Ask me first |
| Decided once | create twice, create and restart, ignore and restart, two workspaces with one repository, a deleted task |
| A rule | holds Create task, and the event waits |
| Old settings | form 5 with each pair of switch and label, and `errors_since` |
| The console | the box, both buttons, the row of another workspace, the choices, the label, on a phone and in Chinese |
