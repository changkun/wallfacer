---
title: "Shipping: Two Choices for Each Workspace"
status: complete
depends_on:
  - specs/intent/landing-queue.md
  - specs/shared/messages-between-tasks.md
affects:
  - internal/runner/
  - internal/store/
  - internal/workspace/
  - internal/handler/
  - internal/apicontract/routes.go
  - frontend/src/shell/
  - frontend/src/task/
  - frontend/src/board/
  - docs/
effort: xlarge
created: 2026-12-25
updated: 2026-12-26
author: changkun
dispatched_task_id: null
---

# Shipping: Two Choices for Each Workspace

Teams ship in different ways. One pushes to `main` and releases with a tag, another
needs a pull request with two reviews, a third deploys each commit. A workspace says
which way is its own with **two choices**: how work lands, and how it is released. All
its repositories follow them, and one that is different can have its own. Everything else
follows from the choices, and one page shows what is on its way.

[GitHub](github.md) fills in what GitHub knows. This spec works with any git remote, and
with none.

## Problem

- **One way is built in.** Accepted work is merged on this computer and may be pushed.
  A repository with a protected `main` cannot be used like that, and nothing is known
  about releases.
- **"Done" is not the end.** A task is done when it is merged. Whether `main` still
  passes, and whether users have the change, is found out elsewhere.
- **Without a pull request nobody watches.** Whoever pushes to `main` learns of a failed
  check after the push. Today no part of wallfacer hears of it.

## Two choices, and no editor for workflows

| How work lands | The task is done when |
|---|---|
| **This computer** (the default) | The local branch has the work |
| **Push** | The branch on the remote has the work |
| **Pull request** | Somebody has merged it |
| **Pull request that merges itself** | It was merged, by itself as soon as the rules of the repository are met. It goes through the merge queue where there is one |

| How it is released | What wallfacer does |
|---|---|
| **Not at all** (the default) | Nothing |
| **Each landing** | Shows what became of the commit: its workflow, its deployment |
| **A tag** | Offers the next version, makes the tag, and shows what became of it |

That makes 12 ways, which is few enough to test each one. A free drawing of steps was
considered and is not part of this:

- The repository has one already: its workflows. They know how to build, sign and
  deploy. A second description beside them would have to be kept in step.
- Steps that a person can connect freely cannot all be tested, and where they break
  is found out while shipping.

**Wallfacer decides nothing that the repository decides.** Who has to approve, which
checks are needed, and what a tag starts are rules of the host and of the workflows.
Wallfacer goes there, shows what they say, and brings back what fails.

### What belongs to the choices

```go
// Shipping is how the work of one repository gets to its users.
type Shipping struct {
	Land    Land   // here, push, pull or pull_auto
	Check   string // a command that has to pass before it lands; empty for none
	Release Release // none, landing or tag
	Command string // makes the release in place of wallfacer; empty for a plain tag
}
```

The form of a version is not a choice: the newest tag shows it. Before the first release
a person types it.

On screen it is a sentence, not a form:

> Work lands by **push to main** after `make check`. A release is **a tag** like
> `v0.7.0`, made by `go tool lateregate release {version}`.

### One choice for the workspace, exceptions for a repository

A workspace is usually one team's work, and a team ships in one way. So the choice is made
once, for the workspace. A workspace with several repositories can still need more:

- One has a protected `main` and takes pull requests only, and another takes a push.
- One is checked with `make check` and another with `bun run test`.
- One is a library with tags, and another is deployed.

Such a repository gets **a choice of its own**, which replaces all of the workspace's for
it. Single parts are not mixed: otherwise nobody could tell "no check here" from "the check
of the workspace", and a change of the workspace would reach half of an exception.

```go
type Workspace struct {
	Shipping   Shipping            // for all repositories
	ShippingOf map[string]Shipping // by folder, for those that differ
}
```

The settings show the sentence of the workspace, and below it *Different for a
repository*. A workspace with one repository has only the first.

**What stays with each repository**, because git knows no other way: the branch, its
checks, and its tags. A version belongs to one repository, and two of them are released
one after the other.

**A task in several repositories** is prepared and checked in all of them before the first
one is published. Then each lands in its own way, and the task is done when all have the
work. Until then it says what it waits for: "In `api`. The pull request for `web` waits for
a review."

### Suggested, not guessed

When a workspace is made or gets another folder, wallfacer reads what is there and proposes
the sentence. A repository that does not fit the workspace is proposed as an exception:

| Found | Proposed |
|---|---|
| `main` on the host needs a pull request | Pull request |
| `main` has a merge queue | Pull request that merges itself |
| Tags in the form of a version, and a workflow that starts with a tag | A tag |
| A deployment for most commits of `main` | Each landing |

A proposal changes nothing until the person takes it. When `main` refuses a push, the
task shows the sentence of the host and says where to choose pull requests.

### An organization

On a [server](../cloud/local-edge-and-server.md) an owner says how the organization ships,
with the same sentence. The others read it on the page of the organization.

- **It is a proposal and changes no workspace by itself.** Its commands run on the computer
  of whoever takes it, with their rights. A person sees the whole sentence with its commands
  before one press makes it the choice of the workspace. When the owner changes it, the new
  one is proposed again.
- **It is proposed in the workspaces that are [shown](../cloud/local-edge-and-server/team-board.md)
  to the organization.** Those are its work. What a person keeps to themselves stays without
  it.
- **It leaves exceptions alone.** It is for the workspace. A repository with a choice of its
  own keeps that, and one whose host takes only pull requests still says so by itself.
- **A command that the organization leaves empty is no choice.** The workspace keeps its own.

The computer asks the server for it when it looks for proposals, and waits three seconds
at most. Nothing is kept on the computer, and
without the server there is one proposal less.

**The choices are not kept in a file of the repository.** An agent works in the
repository and could change the rule that its own work has to pass. They are in the data
of wallfacer, where a person changes them.

## The way of a task

The two choices give the steps. A task shows them as one line with the present one
marked, and a card shows the one fact that matters now:

| Choices | The line |
|---|---|
| This computer, not at all | On main |
| Push, a tag | On main ─ Checks ─ Released |
| Pull request, each landing | Pull request ─ Checks ─ Review ─ On main ─ Checks ─ Deployed |
| Pull request that merges itself, a tag | Pull request ─ Checks ─ Review ─ Merge queue ─ On main ─ Checks ─ Released |

- A step that the repository does not have is left out, for example the review where
  none is needed.
- What comes before the first of them, the place in our line and the check command, is
  told where the task tells of its landing.
- **What a step is known by is a fact of git or of the host, never our own note.** "On
  main" is `git merge-base --is-ancestor`. "Released" is the first tag that contains the
  commit. "Deployed" is a deployment whose commit contains it. So a release that somebody
  makes in a terminal counts as well.
- `done` stays the end of the task's work. The steps after it are shown on the finished
  task and do not bring it back, except when it is asked to repair something.

## The shipping page

*The order of the page and what stands in it was changed on 2026-12-29, see
[One Purpose per Page](../shared/one-purpose-per-page.md#shipping). What follows holds except for the drawing.*

**Shipping** is a page of the workspace, in the rail below Plan. It answers: is `main`
healthy, what is on its way there, and what do users not have yet?

```
latere-ai/wallfacer                                    main  Open on GitHub

  main fails since 14:02                                Fix it   Take back
  ci, lint · c61e0458 "store: one lock" · from the task Rename the store

  On the way to main
      New logo                #8    Merge queue, 1st · about 6 min
      Quote in a reply        #9    Approved · 5 checks passed       Merge
      Sign in with Google     #12   2 of 5 checks passed · running
      Faster search           #11   Changes requested by anna        Send to the agent
      Smaller pictures        1st   Checking `make check` here

  By others
      Fix a typo              #14   bob · waits for your review      Review

  Not released yet            14 tasks since v0.7.0                  Release
      Rename the store        c61e0458   20 min ago · fails
      Smaller menus           9e70c925   3 h ago

  Released
      v0.7.0                  Oct 2 · 31 tasks · release passed
```

- **One list, the closest to `main` first.** A row is one piece of work wherever it is:
  in our line, in review, in the queue of the host. It has a name, one fact and at most
  one action. The fact is what holds it up.
- **A press on a row** opens the task. For a pull request of somebody else it opens the
  pull request on the host.
- **A row opens downwards** for its checks: name, state, time, and for a failed one the
  end of its log. The usual question, "what is broken?", needs no other tab.
- **Color is for states**: a dot is red, yellow, green or running. All else is neutral, and
  only what repairs `main` has a filled button.
- **On a phone** the number stands above the fact, and the action is in the opened row.
- **Parts that a workspace does not have are not there.** With *this computer* and
  without releases, the page is our line and the last commits.
- **With several repositories** there is still one list on the way to `main`, and each row
  names its repository. A task in two of them is one row, with the fact that holds it up.
  Only what fails and what is not released is told for each repository, because each has
  its own `main` and its own versions.
- **In the top bar** the branch button has a dot while `main` fails or runs checks. It is
  the only sign on other pages.

What the page leaves out: issues, closed pull requests, searching, settings of the
repository. In June 2026 there was a page with such lists, and it was removed because it
was a smaller GitHub. This one shows what a host cannot: work before it is a pull
request, the agent behind it, and what waits for a release.

## When main fails

With pull requests the checks run before the merge. With a push they run after it, and
the way back has to be as short.

1. **Where it began.** The check passed at one commit and fails at a later one. Often
   there are commits between them without a result, because a newer push ends the run of
   an older one, as in this repository. Then all of them count.
2. **Who repairs it.** If the commits come from one task, that task goes on: it gets a
   [message](../shared/messages-between-tasks.md) with the name of the check, the end of
   its log and the commits. If they come from several, or from a person, "Fix it" starts
   a task with the same text.
3. **Whether by itself.** A switch of the workspace, *Fix*,
   covers pull requests and `main`. It is off until somebody turns it on. While it is off
   a person presses "Fix it". A failure that no task can have caused is left to the
   person also while it is on, and so is a second try after a repair that did not help.
4. **Or take it back.** "Take back" uses [task revert](task-revert.md), which is quicker
   when users are affected.
5. **The line goes on.** The repair has to land as well. A repository that wants more
   sets a check command, which keeps most failures away from `main` in the first place.
6. **No release of a commit that fails.** The button says why, and offers the last commit
   that passed.

## Releasing with a tag

"Release" opens one dialog:

- **The commit**: the newest on `main` whose checks have passed. An older one can be
  chosen.
- **The version** follows from the changes: the first number for one that others have to
  follow, the middle one for a feature, and the last one for everything else. While the first number is
  0, the middle one stands for both. The other numbers are one press away, and a repository
  with another form of version types it.
- **What is in it**: one line for each task since the last tag, and for each fix or feature
  that no task made. Housekeeping without a task stays out, and a count of commits never
  gets in, because the readers are users. This is the message of the tag, and can be edited.

Then one of two things happens, by the settings:

- **Wallfacer makes the tag**: an annotated tag on that commit, pushed with the person's
  own git credentials.
- **The command makes it.** Many repositories have one that also writes the notes or a
  version file. It runs in the person's folder, as it would in a terminal, with `main`
  checked out and no uncommitted changes. Wallfacer looks for the tag afterwards and
  shows the output when there is none.

What the tag started is shown until it ends: "Release v0.8.0, 3 of 4 jobs passed". When it
fails, there is the log, "Run again", and "Fix it".

**Only a person decides that something is released**, with a press or once and for all with
the switch [Release](../shared/automation.md#release). A tag is seen by everybody, and tools keep copies of what it
named. For the same reason wallfacer never moves or deletes a tag. A broken release is
followed by the next version.

## What is known without a host

| | Any remote | With GitHub |
|---|---|---|
| Our line, landing, pushing | Yes | Yes |
| On main, released in which tag | Yes, by git | Yes |
| Making a release | Yes | Yes |
| Checks, reviews, merge queue | No. The check command runs here | Yes |
| What a tag or a landing started, deployments | No | Yes |

The runner asks a host through one small interface, and GitHub is the one that exists:

```go
// A Host is the service that a remote lives on. A repository may have none.
type Host interface {
	// State returns what the host knows about a repository now.
	State(ctx context.Context, repo Repo) (State, error)
	// Propose opens a pull request for a pushed branch, or finds the one there is.
	Propose(ctx context.Context, repo Repo, branch, onto, title, text string) (Pull, error)
	// Merge merges a pull request now, when it is ready, or through the queue.
	Merge(ctx context.Context, pull Pull, how Merge) error
	// Log returns the end of the log of a failed check.
	Log(ctx context.Context, check Check) (string, error)
	// Again runs the failed jobs of a check once more.
	Again(ctx context.Context, check Check) error
}
```

Other build systems need nothing of their own as long as they report to the host, which
Buildkite, Jenkins and CircleCI do as statuses of a commit.

## Checked against how teams work

| Who | Lands | Before | After | Release |
|---|---|---|---|---|
| One person, no remote | This computer | A command | | Not at all, or a tag |
| This repository | Push | `make check` | Checks on `main` | A tag, by its own command |
| A library | Pull request | Checks, a review | | A tag, a workflow publishes it |
| A web service, small team | Pull request that merges itself | Checks | A deployment | Each landing |
| A larger organization | Pull request that merges itself, through the queue | Checks of the group, reviews of owners | Staging | A tag, or each landing with an approval on the host |
| A plain git server | Push | A command | | A tag |

### Where two cases meet

| Case | What happens |
|---|---|
| The choice changes while work is on its way | The next landing follows the new one. A pull request that is open is followed to its end |
| Work lands by a push while its pull request is open | The task says so, and the person closes the pull request |
| A person wants a pull request for one task, in a workspace that uses none | It is accepted for one. What changes later goes there too, and the task is done when it is merged. Closed without a merge, the work lands as the workspace has chosen when it is accepted again |
| A pull request is opened and merged by hand for work that nobody has accepted | What was merged is done. Changes that were not in it, also those in another repository, wait for the person |
| It is closed, opened again and merged | Done, as with any merge |
| A person cancels a task with an open pull request | The pull request stays open, and the shipping page shows it until somebody merges or closes it. Closing it is seen by others, so it needs a press on the host |
| One repository is in two workspaces | It has one line and one release at a time. Each workspace follows its own choice for its own tasks |
| A task works on another branch than the main one | It lands there. The page and the steps count from the main branch of the remote, so it says "waits" until that branch was merged |
| Other pull requests are merged first, and the repository wants the newest `main` in each | One that merges itself is brought up to date by itself, one after the other, so that the checks do not run for all of them at once. For another one there is "Update" |
| A task has many commits | A push keeps them as they are. With a pull request the repository decides how many remain |
| A release is made by a command while work lands | The release waits for the landing, and the next landing for the release |
| The connection to GitHub ends while work is in pull requests | The work waits, and the page says why. After connecting again everything goes on |

**Not covered yet**: branches for old versions and moving a fix to them, several packages
with tags of their own in one repository, pull requests that build on each other, a
pull request from a fork to the original repository, the template that a repository has
for pull requests, a time in which nothing may land, more than one account on a host, and
telling somebody who does not look at wallfacer that `main` fails. Each would be one more
value or field, not another design.

## Assumptions

- Landing is a branch and releasing is a commit of that branch, for all teams above.
- The workflows of a repository do the release and the deployment.
- A version has three numbers and an optional word before or after them. Others type it.

## Constraints

- No force push, and no tag is moved or deleted.
- Nothing leaves this computer before a person chose a way that does so.
- A release is started by a person, or follows a rhythm that a person has chosen.
- Without a host, and without a network, landing on this computer works as today.

## Steps

Steps 1 to 6 are built. Step 7 waits for the server.

1. **The choices** of a workspace and its exceptions, with *this computer* and *push* from
   the landing queue behind them, and the sentence in the settings.
2. **The shipping page** with our line, the last commits and what is not released.
3. **Releasing with a tag**, by wallfacer or by a command. No host is needed.
4. **Checks of `main`** and "Fix it". From here on it needs the connection of
   [GitHub](github.md).
5. **Both kinds of pull request** as ways to land, and the line of steps on a task.
6. **What a tag or a landing started**, deployments, and the proposals for a new
   workspace.
7. **The choices of an organization**, as a proposal for the workspaces that are shown to it.

## Tests

- Each of the 12 ways from accepting to its last step, with a bare repository as the
  remote and a stand-in for the host.
- A task cannot change how its own repository ships, whatever it writes into the
  repository.
- `main` passes at one commit and fails three later: with the three from one task, that
  task gets one message. With two tasks among them, "Fix it" names both.
- A tag that somebody made in a terminal: the tasks before it are released, those after
  it are not.
- A squashed or rebased task is found in the tag by the commit it was merged as.
- A release is refused while `main` fails, and offered for the last commit that passed.
- The command fails, or ends without a tag: the output is shown, and nothing says
  "released".
- A workspace with two repositories, one with *push* and one with *pull request*: the task
  is done when both have the work, and says until then what it waits for.
- An exception stays as it is when the workspace changes its choice.
- Each row of *Where two cases meet*.

## Open questions

1. **May an owner fix a choice**, so that a workspace cannot leave out the pull request?
   The host can refuse the push already, which is the stronger rule. Suggested: later,
   when a team without such a rule asks for it.
2. **A release on a schedule?** Yes, see [What Runs by Itself](../shared/automation.md#release)
   for what it does not release.
3. **Is the release dialog also for *each landing*?** Some teams deploy each commit and
   still name versions. Suggested: they choose *a tag*; deployments are shown with it too.
