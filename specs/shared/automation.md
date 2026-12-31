---
title: What Runs by Itself
status: complete
depends_on:
  - specs/shared/task-hooks.md
  - specs/intent/shipping.md
  - specs/cloud/governing.md
  - specs/local/stored-format.md
affects:
  - internal/automation/
  - internal/handler/
  - internal/github/
  - internal/shipping/
  - internal/store/
  - internal/workspace/
  - internal/migrate/
  - frontend/src/board/
  - frontend/src/settings/
  - docs/guide/
effort: large
created: 2026-12-29
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# What Runs by Itself

A workspace has a list of switches for what Wallfacer does without being asked. A switch exists only for a
**decision** that a person hands over. What has no alternative that anybody wants happens without a switch.

The switches say what happens to tasks that are there. How an issue or an error becomes a task is decided in the Inbox,
see [inbox-triage.md](inbox-triage.md).

## Problem

- **Seven switches, and four of them are no decision.** Nobody wants work that is untested, or behind its
  branch. Whoever wants failed checks repaired also wants the comments of reviewers answered.
- **The list ends too early.** Work reaches its users with a release, which still takes a person each time.
- **Rows that can do nothing are shown.** Without GitHub, two of the switches have no effect.
- **A repair has no end.** Each push has new checks, so an agent whose repair fails is sent the next failure, and
  so on, for as long as the switch is on.

## The list

In the order of the work. The menu of the board and Settings > Execution show the same component.

| Row | Name in the API | What it does | Is there when |
|---|---|---|---|
| Start | `autoimplement` | Starts tasks of the backlog, as before | always |
| Fix | `repair` | Sends the agent what its pull request, or the branch, fails with | GitHub is connected and a folder is a repository there |
| Merge | `autosubmit` | Accepts work that nothing keeps from being merged | always |
| Release | `release` | Makes a release: `merge`, `day`, `week`, or `off` | A folder is released by tag and has had a release |

`autotest` and `review` are gone with [task-hooks.md](task-hooks.md): a review is a hook before the merge.

A row that is not there keeps what was chosen for it, and does nothing. A rule of the organization holds a
switch as before, and the row names the organization. Which act of the rules a switch is:

| Act | Switches |
|---|---|
| `start` | `autoimplement`, `repair` |
| `accept` | `autosubmit`, `release` |

`release` is also held where releases are left to the owners and the person is none.

### What goes

| Goes | Why nobody misses it |
|---|---|
| Sync waiting tasks with the base branch | A merge brings the work up to date first, and tests the result. An earlier sync changes a diff that somebody has read. The button Sync stays |
| Send GitHub reviews to the agent | It is part of Fix |
| Minutes between summaries (`WALLFACER_OVERSIGHT_INTERVAL`) | A summary is made when the agent stops, and Activity shows the work while it runs |

## Merge

Work is accepted when all of this holds:

- its agent has ended its turn, and the test or the review that the person has switched on has passed
- each hook at Done has passed
- each requirement was checked
- it changes no file that a person looks at first
- it has no conflict that is not solved

That it is behind its branch does not count. The line of merges fetches, rebases, solves conflicts and runs the
hooks at Before merging on what will be on the branch, so it knows more than any look before it.

## Fix

What the agent of a task is sent, each once:

- checks of its pull request that failed, and a conflict
- reviews of its pull request by people who may write to the repository
- what the branch fails with, if work of a task can be the reason. Once for each failure

**It ends.** A task goes on by itself as often as it may without its person: `max_turns_alone`
of the workspace, 5 without it. After that the message waits in the task, the task needs its person, and they are
notified. The count begins again when they write. It is the same count that ends a conversation between tasks,
so there is one number to know.

## Release

| Value | A release is due |
|---|---|
| `merge` | as soon as something is on the branch that came after the choice was made |
| `day` | 24 hours after the last release |
| `week` | 7 days after the last release |

The first one after the choice is due one such time after the choice, so that a choice releases nothing at
once. When it is due, a release is made as soon as something unreleased has passed its checks.

**When it is due follows from git, not from a clock of ours.** The last release is the newest version tag. So a
computer that slept for a week makes one release, a release made by hand or on another computer counts, and a
restart changes nothing.

It releases the newest commit that passed, with the version that the dialog proposes, in the way that is set for
the repository: a tag, or its command. It does not when

- the repository has had no release yet. The person chooses how the versions begin
- the branch fails at present, or GitHub does not answer: then it is not known whether it does
- a release is under way, or the rules leave releases to the owners

What must not go wrong:

| Case | What happens |
|---|---|
| A merge is under way | A tag names one commit that was checked, so it does not matter. A command works on the folder: it waits for the line, holds it, and then looks again whether its commit is the newest. If it is not, the next look decides |
| The server stops in the middle | The attempt is written down before it begins. The next server looks whether the remote has the version. If not, it has failed |
| It fails | The same commit is not tried again by itself. The person is notified, sees it on the page Shipping, and releases by hand or merges something |
| The hooks for after a release are not allowed yet | The person is notified in the same way. Nothing was tried, so it is made after they have allowed them |
| The person has changes in the folder where the command works | Nothing was tried. The switch has the reason, and the next look decides |
| Another computer releases at the same moment | The tags are fetched first. When the tag is there although it was not, that is no failure |
| Two workspaces have the same folder | One release of a folder at a time, and the second look finds nothing to release |

Afterwards the release is in the list Releases, marked "automatic". Success is no notice.

## Data

`~/.latere/workspaces.json`, for each workspace:

| Field | Type | Meaning |
|---|---|---|
| `autoimplement`, `autosubmit`, `repair` | bool | as today; `repair` has what `revise` did |
| `releases` | object | `rhythm`, which is `off`, `merge`, `day` or `week`, and `since`, the time of the choice. Absent until the first choice |

`automation.json` in the folder of the workspace's tasks, the book of what was done by itself:

```go
type pages struct {
	Attempts map[string]Attempt   // the last release of each folder that was tried
	Released map[string][]string  // the versions of each folder that were made so
}
type Attempt struct {
	Commit, Version string
	At              time.Time
	Ended           bool   // false while it runs, and after the server stopped in the middle
	Failed          string // the sentence for the person
	Held            bool   // nothing was tried yet, because it waits for an answer of the person
}
```

The book has the events of the Inbox as well, see [inbox-triage.md](inbox-triage.md).

### Conversion

Form 4 of the workspaces: `repair` is on if `repair` or `revise` was. `revise` and `autosync` go.
`WALLFACER_OVERSIGHT_INTERVAL` is dropped from the settings.

Nothing that is new is on after an update.

## Routes

| Route | Change |
|---|---|
| `PUT /api/workspaces/{ws}/automation` | takes the names of the list. Each is optional. Answers with all |
| `GET /api/workspaces/{ws}` and its stream | `automation` has the choices, `automation_rows` the names of the rows that are possible |
| `GET …/shipping` | each release has `automatic`, and each repository `failed_release` with version, time and reason |

New failure: `release_when_invalid` (422). `watcher_health` has `release`, and no `auto-sync`.

## What it costs

Nothing more is asked of a host: the state of the branch is read already.

## Left out

- **Times for each folder.** One workspace has one answer. Whoever needs two has two workspaces.
- **A first release by itself**, see above.

## Tests

| What | How it is seen |
|---|---|
| Rows are there only when they are possible | `automation_rows` with and without GitHub, a tag |
| Old settings | A file of form 3 with each pair of `repair` and `revise` |
| Work behind its branch is accepted | Merge with a commit on the branch that the task has not |
| Fix ends | GitHub with a new failure for each push; the message after the last turn waits, and the need is there |
| Strangers' reviews | stay with the person |
| Release | due by tag for each value, one after a week, none while the branch fails or GitHub is away, not again after a failure and a restart, a tag that another computer made, a command that waits for a merge |
| A rule | holds each new switch |
| The console | the rows by name, the choice of Release, on a phone |
