---
title: "Issue Trackers: GitHub and Linear Behind One Interface"
status: complete
depends_on:
  - specs/intent/issues.md
affects:
  - internal/issues/
  - internal/linear/
  - internal/github/issues.go
  - internal/shipping/issue.go
  - internal/handler/issues.go
  - internal/handler/linear.go
  - internal/handler/automation_issues.go
  - internal/store/about.go
  - internal/workspace/
  - frontend/src/task/IssuePicker.vue
  - frontend/src/settings/
  - frontend/src/shell/WorkspaceTeams.vue
effort: large
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Issue Trackers: GitHub and Linear Behind One Interface

A task can [start from an issue on GitHub](issues.md). Teams that keep what there is to do in Linear cannot use it. Now an
issue comes from any tracker that the person has connected, in the same list and with the same steps. Linear is the second one.
Jira can follow as a third, without a change of what is around it.

## Assumptions and constraints

- **The two differ in where an issue lives.** On GitHub it belongs to a repository. In Linear it belongs to a team, and no repository
  is known for it.
- **They differ in how an issue is closed.** GitHub closes it when a commit that names it reaches the default branch. Linear does the same only
  for teams that have set up its GitHub integration. So Wallfacer closes an issue of Linear itself, with a request.
- An agent gets nothing of a tracker but the text that the person has read, as for GitHub.
- A personal key of Linear works for all that its person can see. It is sent as `Authorization: <key>`, without "Bearer". It is a secret as the
  others that Wallfacer keeps.
- Linear allows 2,500 requests in an hour for a person, and answers 429 with `Retry-After` after that.

## The interface

```go
// Package issues is what a task needs of a place where people keep what there is to do.

// A Tracker is such a place, as one person sees it.
type Tracker interface {
	// Open returns the open issues of a source, those that changed last first.
	Open(ctx context.Context, source string) ([]Issue, error)
	// At returns the issue whose page is at an address. ok is false for an address of
	// another place.
	At(address string) (ref Ref, ok bool)
	// Read returns all that people have written in an issue, open or not.
	Read(ctx context.Context, ref Ref) (Text, error)
}

// A Closer is a tracker that has to be told that the work on an issue is done. One that
// reads it in the commits, such as GitHub, is none.
type Closer interface {
	// Close sets an issue to done. It leaves one alone that is closed already.
	Close(ctx context.Context, ref Ref) error
}
```

- A **source** is where issues are listed from: `acme/tally` on GitHub, the key of a team such as `ENG` in Linear.
- A **ref** names one issue for its tracker: the source and the name that people use (`12`, `ENG-123`), which is its `ID`.
- The kinds of errors are the package's own (not connected, connection ended, not allowed, not found, too many requests, refused), so that whoever asks need not know the
  tracker. `internal/github` and `internal/linear` turn theirs into these.
- What turns an issue into a prompt, quotes it and cuts it off is in `internal/issues`, because it is the same for every tracker.
- `store.About` gets `tracker` (`github` or `linear`; an empty one is GitHub, as in all tasks that there are).

`internal/linear` knows only its API: one GraphQL request to `https://api.linear.app/graphql` for each question.

## What a person sees

**Connecting.** Settings has **Linear** beside GitHub: a field for a personal key, with a link to the page of Linear that makes one
(`https://linear.app/settings/account/security`). The key is tried at once. After that the row says whose key it is and offers to disconnect.

**Which teams.** Issues of all teams that the person is in are offered. A workspace can choose some of them, because its code is seldom about all
of them. This choice is in the settings of the workspace, and is there once Linear is connected. While no team is chosen, all are offered.

**Picking one.** *From an issue* in the form for a task shows the issues of all trackers in one list: those of the person first, then the last changed.
Each row has the name that people use, `#12` or `ENG-123`. The search takes such a name or an address of either place. When one tracker cannot be read,
the others are shown, with a line that says which one is missing and why. One that the person has not connected is not mentioned beside another.

An address in Linear counts only for the workspace of Linear that the key is for. Two workspaces there can have an issue of the same name, and the key would
read the wrong one.

**The task.** The same quote, the same switch *Close it when the work lands*, the same link in its details.

## Closing in Linear

| The work lands | When the issue is closed |
|---|---|
| by a push | when the commits are on the target branch at the remote |
| by a pull request | when it is merged |
| on this computer only | when the branch has been pushed |

- Only when the target is the default branch of the repository, as for GitHub, and only when the switch is on.
- To close is to set the state of the type `completed` with the lowest position of the team. One that is completed or cancelled already is left alone.
- It is tried again when Linear cannot be reached, also after a restart, and at most once for each landing. When Linear refuses for good, the task
  says so with a sentence, and the person closes the issue by hand.
- The computer that lands the work closes the issue, with the key of its person. Without a key there it says that the issue stays open.
- What is left to do is kept with the task: one that has landed says that its issue is open until it has an outcome. A watcher looks every minute whether the
  default branch at the remote has the commits. This one question answers for each way to land. A repository without a remote never has them.
- Work in several repositories closes the issue when all of them have it.
- A workspace that nobody looks at stays open for this until a day after the landing. After that the next one who opens it starts the search again.

## Facts of Linear's API

From its published types (`@linear/sdk`) and its [documentation](https://linear.app/developers/graphql):

- `issues(first, orderBy: updatedAt, filter: {state: {type: {nin: ["completed", "canceled", "duplicate"]}}, team: {key: {in: [...]}}})`. A page
  has 50 unless `first` says otherwise. A query may cost at most 10,000 points: 1 for an object, 0.1 for a field, times `first`.
- `issue(id: "ENG-123")` takes the name that people use. Fields: `id identifier number title description url updatedAt`, `state { id type }`,
  `team { key name }`, `creator { name displayName }` and `assignee { isMe }`, which can be null, `comments { nodes { body user { displayName } } }`.
- `viewer { name teams { nodes { id key name } } }`.
- Types of a state: `triage`, `backlog`, `unstarted`, `started`, `completed`, `canceled`, `duplicate`.
- `issueUpdate(id, input: {stateId})` answers `success`.
- Errors come as `errors[]` with `extensions.type`, also with status 200. The SDK names the types `AuthenticationError`, `Forbidden` and `Ratelimited`; in the answer they
  are words in small letters, such as `authentication error`, `forbidden`, `ratelimited` and `invalid input`, beside an `extensions.code` such as
  `RATELIMITED`. Both forms are understood. A wrong key gives a status from 400 on.
- An issue that is not there, or that the person does not see, is an error of the type `invalid input`.
- The order of the comments is not promised. So up to 250 are asked for, and the newest are chosen here.
- `viewer { organization { urlKey } }` is the workspace of the key, as it is in the addresses.
- Addresses: `https://linear.app/<workspace>/issue/ENG-123/<words>`.

## Left out

- Jira.
- A sign-in at Linear with OAuth: it needs an app of Linear with a secret, which a program on a computer cannot keep.
- Writing comments, setting an issue to *in progress*, following it while the task works, tasks that make themselves from issues.
  The reasons are those for [GitHub](issues.md#left-out).

## Tests

- Both trackers pass one table of tests for the interface, each against a stand-in for its API.
- One tracker fails, the other's issues are shown.
- An address of each place, one of neither, a number, a name such as `eng-123`.
- Closing: each way of landing; another branch; the switch off; closed already; Linear away and back; the server started again in between; refused for good.
- The key is in no answer of the API, in no log and in no backup, as the other secrets.
