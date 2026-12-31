---
title: "GitHub: Connection, Pull Requests, Checks and Reviews"
status: complete
depends_on:
  - specs/intent/shipping.md
  - specs/intent/landing-queue.md
  - specs/shared/messages-between-tasks.md
affects:
  - internal/github/
  - internal/runner/
  - internal/store/
  - internal/handler/
  - internal/edge/signin.go
  - internal/apicontract/routes.go
  - frontend/src/settings/
  - frontend/src/task/
  - frontend/src/board/
  - docs/
effort: xlarge
created: 2026-12-25
updated: 2027-01-01
author: changkun
dispatched_task_id: null
---

# GitHub: Connection, Pull Requests, Checks and Reviews

A person connects their GitHub account once. From then on wallfacer knows what GitHub
knows about a repository, and what happens there comes back: a failed check and a review
reach the agent that did the work, a merge ends the task, and the task says when its work
is in production.

[Shipping](shipping.md) says how a workspace lands and releases its work and has the
page that shows it. A pull request is one of those ways and none has to use it: whoever
pushes to `main` and releases with a tag gets the checks, the logs and the state of the
release from this connection all the same.

This replaces the plan of October 2026 to remove GitHub and to wait for a connector of
the platform.

## Problem

- **A pull request needs a terminal.** Nothing pushes the branch of a task. The task's
  window shows the `git push` that the person has to run first.
- **Nothing comes back.** Checks and reviews are not read. The person copies a failed
  log or a comment into the task.
- **The state of the repository is nowhere.** That `main` or a release fails is found out
  on GitHub, often after more work has landed on it.
- **A merged pull request disappears from its task**, because only open ones are looked
  up. The task then waits for something that has happened.
- **A protected `main` is a dead end.** The [landing queue](landing-queue.md) pushes to
  the target, and such a repository refuses that.
- **The connection was borrowed**, until step 1 below was built. It existed only for
  somebody who was signed in to latere.ai and had connected GitHub there. It could not be
  ended in the console, did not work with GitHub Enterprise Server, and had the
  permissions of an app that others use too.

## Connecting is not signing in

| | Sign-in | Connection |
|---|---|---|
| Answers | Who is this? | What may wallfacer do with this account? |
| Needed | On a server for a team | Also by one person without any sign-in |
| Asks GitHub for | Nothing but the name | The permissions below |
| Is kept | A session, by the server | A token, by the edge |

Somebody who signs in with Google can connect GitHub, and somebody who signs in with
GitHub has connected nothing by that. A server never gets the token
([local edge and server](../cloud/local-edge-and-server.md)): code and git credentials
stay on the edge.

## The connection

**A GitHub App, and the token of the person.** Unlike an OAuth app, a GitHub App is
given to chosen repositories, has a permission for each kind of thing, and its token
reaches only
[what both the person and the app may reach](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app).
What wallfacer does there carries the person's name, which is right: they accepted the
work.

**With a code.** The console shows a code, the person enters it on github.com and
chooses the repositories. This is GitHub's device flow. It needs no address that GitHub
could reach and no secret in the program, and it works when wallfacer runs on another
machine. GitHub advises it for programs on a command line only, which is what
`wallfacer run` is.

**The token** is valid for 8 hours and is renewed with a second one that is valid for 6
months. For a token from a code, renewing needs
[no secret either](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens).
Both are kept in the keyring, like the keys of the model providers. Renewing makes the
old pair invalid, so it happens in one place, once at a time, and the new pair is stored
before it is used.

**Which app.** The program carries the id of one public app, which is not a secret. A
team that wants its own, or has GitHub Enterprise Server, sets the address and the
client id. The guide has a link that fills in GitHub's form with the permissions; the
device flow has to be switched on there by hand. The same app can serve the team's
sign-in, and an edge that joins that server is told its id.

| Permission | Level | For |
|---|---|---|
| Contents | Write | Merging |
| Pull requests | Write | Opening them, reading reviews, answering |
| Checks, Commit statuses | Read | The state of the checks |
| Deployments | Read | Which commit runs where |
| Actions | Write | Logs of a failed job, and running it again |
| Issues | Read | [A task that starts from one](issues.md) |

Pushing a branch stays plain git with the person's own credentials. So wallfacer needs
no permission for workflow files, and a push works or fails as it does in a terminal.

**Agents do not get the token.** It is in no environment variable, no file they are
told about, and no prompt.

## Landing through a pull request

This is for repositories that land by *pull request*, whether a person merges it or it
merges itself. The task is done when GitHub says that the pull request was merged.

Steps 1 to 4 of a landing stay. Step 5 becomes: push the task's branch, open the pull
request, or push again if there is one. Then the landing is over and the next one
starts, because **a landing never waits for a person or for a check of GitHub**.

```mermaid
stateDiagram-v2
  waiting --> landing: accepted
  landing --> on_github: pull request open
  on_github --> done: merged
  on_github --> in_progress: failed check, review or conflict, told to the agent
  in_progress --> landing: the agent is finished
  on_github --> waiting: closed without a merge
```

*On GitHub* is not a new state of the data. The task is `waiting`, and its pull request
says what for. It is in the column of the tasks that wait, automation leaves it alone,
and a message to it starts a turn as always. After such a turn it goes back into the
line by itself: the person has accepted the task, and GitHub has the last word now.

```go
// A PullRef names the pull request that the work of a task is in, by folder.
type PullRef struct {
	ID     string
	Number int
	URL    string
	Head   string // the last commit that a landing has pushed to it
	Merged string // the commit as which it was merged
	Closed bool   // without a merge
	Asked  string // the last commit that GitHub was asked to merge
}
```

- **Its text** is the commit message and what was tested. No agent is asked for it. The
  person can change it on GitHub, and wallfacer does not write over it.
- **The branch grows, it is not rewritten.** After the first push the target is merged
  into the branch instead of rebasing it, so no push has to be forced and reviews keep
  their place. The repository decides whether its history gets one commit from it.
- **Several repositories**: each lands in its own way, and the task is done when all have
  the work.
- **It is pushed again only for a reason**: the agent has changed the work, a person asks
  for it, or GitHub wants the newest target in it. That the target has moved is none, since
  a push can take approvals back.
- **After the merge** the target is fetched and the local branch moved forward by the
  rules of the landing queue. The commit of the task is the one that GitHub names,
  because a squash makes a new one. The worktree and the branch are kept until GitHub
  says "merged" *for the commit that was pushed last*.
- **The branch on GitHub** is left to the setting of the repository.
- **Tasks that depend on it** start when it is merged.

## What comes back

| On GitHub | In the task |
|---|---|
| A check fails | A message to the agent: its name, and the end of the log of the failed step, at most 16 KB |
| A review asks for changes, or has comments | One message for the review, with each comment's file, line and text |
| The target moved and does not fit | A message with the files, as for any conflict |
| Approved, or all checks passed | Shown |
| Merged | Done, as which commit |
| A check fails on `main`, or in what a tag started | See [when main fails](shipping.md#when-main-fails) |
| Deployed | "In production since 14:20", with the name of the environment |
| Closed | "The pull request was closed" and the task waits for the person |

These are [messages](../shared/messages-between-tasks.md) like all others, with their
limits: after 5 turns that no person started, they wait.

**Whether they are sent without a press** is the switch *Failed checks go to the agent*
for checks, and one more, *Reviews go to the agent*. Both are off until somebody turns
them on. While one is off the message is prepared, and the person presses "Send to the
agent".

**Text of strangers is never sent without a press**, whatever the switch says. On a
public repository everybody can write a comment, and an agent that reads it can run
commands. Only reviews of people who may write to the repository count as known.

**What was written is shown where it belongs.** A comment on a line stands below that line in the
changes of the task, with its replies, whoever wrote them; so it does on the page for the review of
somebody else's pull request. A line is found by its number and its words. When the work went on
and the line has moved, the only one with the same words is taken, and without one the comment stays
with its review. Reviews and the comments below the pull request stand above the files. All of this
is asked again every minute while somebody looks, because GitHub tells a computer nothing by itself.
The agent gets only the reviews, as above: what is shown to a person is not thereby sent.

**Answering.** The agent's answer to a review is offered as a reply, and the person
posts it. Nothing is written on GitHub in the person's name without a press, except the
pull request itself, which they asked for by accepting the task.

## Merging

The task and the shipping page have one button, by what the repository allows:

| The target | The button | What it does |
|---|---|---|
| Has a merge queue | Add to the merge queue | `enqueuePullRequest`; the card shows the place |
| Allows auto-merge | Merge when ready | `enablePullRequestAutoMerge` |
| Neither | Merge | Merges now, or shows GitHub's reason |

With *pull request that merges itself* the same is done without a press, once for each
last commit. Wallfacer has no rules of its own for approvals and checks: GitHub knows those
of the repository, and two places that know them would come to disagree. Three things are
not left to it, because GitHub would merge at once where a repository has no rules:

- No check may have failed, or still run.
- Right after a push GitHub knows of no checks, which is not the same as "passed". Only
  after five minutes without one the repository counts as one that has none.
- Nobody asks for changes.

**Behind the target.** Some repositories want the newest target in a pull request before
they merge it. GitHub does not do that by itself. The task goes through our line again,
which merges the target into its branch and pushes. For those that merge themselves it is
done without a press, for one at a time: after each merge the next one is behind again.

A pull request that GitHub takes out of its queue is open again, and the failed check of
the group reaches the agent as above. It goes back into the queue when the work was
changed, or with a press.

Our line and GitHub's do not stand in each other's way. Ours ends when the pull request
is open, and theirs begins after that.

## On screen

The shipping page, the line of steps on a task and the fact on a card are in
[shipping](shipping.md#the-shipping-page). Beside them:

- **A task** has its failed checks, its reviews and the comments below its pull request below its
  steps, each with its action. Its changes have the comments on lines. This takes the place of today's section with a comment field.
- **Continue in a task**, on a pull request that no task made, takes over its branch, for
  example for an update of a library whose checks fail.
- **Settings, GitHub**: "Connect", then the account, "Choose repositories" (opens GitHub)
  and "Disconnect". Disconnecting deletes the tokens here and links to the page where
  GitHub forgets the app.

## Deployments

GitHub knows deployments: an environment, a commit and a state. Actions writes them for a
job with an `environment`, and other systems can too. A job that waits for an approval is
shown as that, with a link to the place where it is given.

Wallfacer does not deploy, and does not take a deployment back.

## How it is watched

An edge has no address that GitHub could call, so it asks. **One GraphQL query for each
repository** returns the checks of `main`, the open pull requests with their checks and
reviews, the merge queue, what the last tag started and the last deployments:

| When | How often |
|---|---|
| The page is open, a check runs, or something of ours is in the queue | Every 30 seconds |
| Otherwise, while the workspace is open or has an open pull request | Every 2 minutes |
| Nobody looks and nothing of ours is there | Never |

That is at most 120 queries an hour for a repository, for whoever has the page open and
however many tabs they have. A person has
[5,000 points](https://docs.github.com/en/graphql/overview/rate-limits-and-query-limits-for-the-graphql-api),
shared with their other tools. By GitHub's formula a query for 50 pull requests costs 1
or 2. When GitHub says to wait, the next one waits, and the page says from when its state
is. The answer goes to the browsers over the live connection that exists.

Webhooks would need a server with a public address. A team's server could pass them on
to the edges later; the query stays for everybody else.

## Assumptions

- The person's own git credentials can push a branch, as the landing queue assumes.
- A repository has at most about 50 open pull requests. The page shows the 50 that
  changed last and says how many there are.
- Checks take minutes and reviews take hours. An answer that is 30 seconds late is good
  enough.

## Constraints

- No force push and no change to a branch that is not the task's, except the merge that
  GitHub does itself. *Continue in a task* makes a branch the task's, and works only for a
  branch of the same repository.
- Work is never lost: a closed pull request leaves the worktree and the branch.
- The [data boundary](../cloud/data-boundary-enforcement.md) stays. Repository, number
  and state may be shown to a team. The text of reviews, logs and changes does not go to
  the server.
- Without a connection everything else works as before.

## Not tried yet

The code was tested against a stand-in for GitHub, and its queries against the schema that
GitHub publishes. GitHub's documentation does not say these things, and the design depends
on them a little:

1. Which permission `enqueuePullRequest` needs. The table of permissions names none for
   the merge queue.
2. Which plans have a merge queue for private repositories. The query answers it for
   each repository, so it only matters for the guide.

## What this changes in earlier decisions

| Spec | It said | Now |
|---|---|---|
| Remove GitHub | No connection until the platform has a connector | Dropped |
| Platform-native | Four decisions, the fourth is to remove GitHub | It was dropped, and later the others were replaced or dropped, too |
| [Landing queue](landing-queue.md) | Pull requests stay out | They are a way to land |
| GitHub integration | Wallfacer borrows the connection of latere.ai | It has its own |
| GitHub integration | GitHub is a fact on a task and no page | A page for shipping, with or without GitHub, which is not a copy of its lists |

## Steps

Each is useful without the next.

1. **The connection**: the code, the keyring, renewing, disconnecting, an own app. What
   exists today (opening a pull request, its state, a comment) uses it. *Built; the
   public app is not registered yet.*
2. **The query**: checks of `main` with their logs, for everybody, also without pull
   requests. *Built.*
3. **A pull request as a way to land**: push, open, wait, merged, closed. *Built.*
4. **What comes back**: checks and reviews as messages. Needs the mailbox. *Built.*
5. **Merging**: the button, "Merge when ready", the merge queue, and pull requests that
   merge themselves. *Built.*
6. **What a tag or a landing started**, and deployments. *Built.*
7. **Answering**: replies to reviews, running failed checks again, *Continue in a task*.
   *Built.*

## Tests

Against a stand-in for GitHub, and a bare repository as its git side:

- A token that ended is renewed once, also when ten requests need it at the same time. A
  restart right after the renewal still has the new pair.
- A task with a pull request does not hold up the ones behind it.
- Merged with a squash: the task is done as GitHub's commit, and the folder is moved
  forward.
- Merged while a newer commit was not pushed yet: the worktree stays, and the task says
  so.
- A failed check reaches the agent once, also over a restart, and not a second time when
  the next query shows it again.
- A comment of somebody who may not write to the repository reaches no agent without a
  press, with the switch on.
- No agent process has the token in its environment. No answer of the API contains it.
- GitHub does not answer, or says to wait: nothing fails, and the page and the task say
  how old their state is.
- Ten tabs with the page open cause as many queries as one.
- A repository without rules: a pull request that merges itself waits for its checks, and
  one whose repository has no checks is merged.
- Three pull requests that merge themselves and are behind: one is brought up to date at a
  time.
- A task that was squashed into a commit is in production as soon as a deployment has a
  later commit, and not before.
- A repository that lands by push needs no permission to write pull requests: a missing
  one is told when it is used, and not before.

## Not included

- GitLab and other hosts. `internal/github` stays behind one small interface of the
  runner, and a second host decides what that has to become.
- Reading and commenting on the changes of a pull request that no task made. "Review"
  opens it on GitHub.
- Google Calendar, mail and Drive. Mail is text of strangers in front of an agent that
  can run commands, and Google asks a yearly
  [security assessment](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification)
  of apps whose servers handle such data. Harnesses have connectors for these services.

## Open questions

1. **Who owns the public app?** It has to be registered once at GitHub by a person.
   Suggested: an app named Wallfacer of its own, beside the one of Latere, so that people
   see what they allow and to whom.
2. **Does the connection over latere.ai stay as a second way?** Suggested: no. Whoever
   uses it connects once more. Two ways to one token would have to be kept in step.
3. **Can a task start from an issue?** Yes: [issues](issues.md).
4. **May an agent review pull requests of others?** The review that exists for tasks could
   be used for them, with a person who posts the result. Suggested: later, after step 7.
