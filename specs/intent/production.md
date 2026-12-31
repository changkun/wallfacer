---
title: "Production: What Happens After a Release Comes Back"
status: complete
depends_on:
  - specs/intent/shipping.md
  - specs/intent/github.md
affects:
  - internal/production/
  - internal/shipping/
  - internal/store/
  - internal/handler/
  - internal/edge/
  - internal/notice/
  - internal/apicontract/routes.go
  - frontend/src/production/
  - frontend/src/shipping/
  - frontend/src/task/
  - docs/guide/shipping.md
effort: large
created: 2026-12-26
updated: 2026-12-26
author: changkun
dispatched_task_id: null
---

# Production: What Happens After a Release Comes Back

Wallfacer follows work until it is released. Then it stops looking. When the release
breaks something, a person learns of it elsewhere, looks for the change that did it, and
types what they found into a new task.

After this spec, the Shipping page also says how the project does in production, which
release and which task an error came with, and makes a task of it with one press.

## Assumptions

| Assumption | If it does not hold |
|---|---|
| Wallfacer runs on a laptop that sleeps and that nobody outside can reach | It asks, and nothing is sent to it. What happened while it slept is found when it wakes |
| Something already collects the errors: Sentry, a log, a monitoring service | Then only "does it answer" is known |
| A trace names files of the repository, or something close to them | The error has its release, but no task |
| A person decides what is worth a repair | Nothing starts by itself |

Constraints that the design has to respect:

- **The text of an error was written by strangers.** A message can hold what a user typed,
  and that can be an instruction to an agent. Agents of tasks have tools. So no such text
  reaches an agent before a person has seen it.
- **It can hold data of users.** Only what a repair needs is read: the kind of error, its
  message, the places in the code, the release, the environment, how often. Not the user,
  the request or what they did before.
- **A key for production is worth more than one for code.** The one that is asked for only
  reads, it is kept like the connection to GitHub, and no agent, no answer of the API and no
  log has it.
- **A laptop without a network sees everything as down.** That must not wake anybody.
- **Many errors are old.** A new connection to a running project must not produce a hundred
  tasks or notices.

## Sources

What is looked at belongs to the **workspace**, as the two choices of shipping do. There are
three kinds, at most ten in a workspace, and each answers the same question: *what is wrong
now?*

| Kind | What a person enters | What is wrong |
|---|---|---|
| **Address** | `https://website.example/health` | One error while it does not answer |
| **Sentry** | Organization, key, and if they like project and environment | The unresolved errors of the last 14 days, at most 100 |
| **Command** | `./ops/errors.sh` and the folder it runs in | What it prints |

The command is the way for everything else, so that Wallfacer needs no code for each
service. It prints one JSON object in each line and ends within 30 seconds:

```json
{"id": "a81f", "title": "TypeError: week is undefined", "at": ["web/app.js:14"], "count": 41, "people": 12, "first": "2026-12-26T09:12:00Z", "last": "2026-12-26T10:40:00Z", "release": "v0.8.0", "url": "https://…"}
```

`id` and `title` are required. Without `first`, the error began when it was in an answer
first, and those of the answer with which the source is connected are not new. What it does not print any more is not wrong any more, so a
line that is no JSON makes the whole answer invalid: half of one would make the other half
look repaired. The command is a choice of the workspace and is never read from the
repository, because an agent can change every file there.

A source is asked once before it is saved, so a wrong key or address is found at once.

**An address** answers when a `GET` ends below 400 within 10 seconds, after at most five
redirects. One miss is nothing. After the second, a minute later, it is down. When its name
could not be looked up, this computer is as likely to be the reason, so nothing is down and
the source says that there was no answer. The other failures of a connection say "does not
answer from this computer".

**Sentry** is asked for the
[issues of the organization](https://docs.sentry.io/api/events/list-an-organizations-issues/),
which has neither the release nor the trace. Both are asked for when an error is new or
opened, from the [issue](https://docs.sentry.io/api/events/retrieve-an-issue/) and its
[newest event](https://docs.sentry.io/api/events/retrieve-an-issue-event/), for five errors
with each answer. The key needs [`event:read`](https://docs.sentry.io/api/permissions/). The
organization can be entered as the address of its page, which also says the host, for a
server of one's own. Wallfacer writes nothing there: it does not resolve or assign anything.

The key is an `envconfig.Secret` with the name `production-<source>`: in the keyring, or in a
file beside `.env`. It is deleted with the source and with the workspace.

## How often

| When | How old an answer may be |
|---|---|
| Within an hour after a landing or a release, or while the Shipping page is loaded | 50 seconds |
| An address has missed one question | A minute |
| Otherwise, while the workspace is open | 5 minutes |
| The workspace is not open | Nobody asks |

A watcher of the workspace looks every minute. With notices about production on, the
workspace stays open for it, as it does for the others.

When a source says that it takes no more questions, the next one waits as long as it says.
When it does not answer, what it said last stays, with its time. The state is held once for
the workspace and not for each page, and two that ask at once get one answer. A page waits
three seconds for a slow source and then shows the answer from before.

## An error

It has a name in its source, a title, the places in the code, how often it happened and for how
many people, when first and last, and a link to its page. What Wallfacer adds:

**New** is an error that began after the source was connected. The others are counted, and listed
on request.

**The release it came with.** The source names it, by a tag, by `name@version` or by a commit.
Otherwise it is the last release before the error began, and in a workspace that releases each
landing, the last landing before it.

**The task that is the likely reason.** For the places in the code, from the innermost:

1. The file of the repository whose path ends like the one in the trace. When several do, the place
   says nothing.
2. The commit that wrote this line, as of the version that was in use when the error happened last
   (`git blame`).
3. The task of this commit, if it came with the release that the error came with. Where each landing is
   a release, it can be one of the last 24 hours before the error.

The first place that names a task counts. It is shown as "probably from", since a line can fail
because of another one. When no place does, the tasks of the release are listed.

## On the page

*Changed on 2026-12-29:* a new error is a row at the top of the Shipping page, with everything else that
waits for the person. The others are in its tab **Errors**. A source is connected on the page Shipping of the settings of the
workspace, in the row **Errors**. Before, they had a part of their own:

```
In production  asked 1m ago                                          Sources…
  ● TypeError: week is undefined   41×   Since v0.8.0, probably from “Report of the month”    Fix it
  ● deadline exceeded               3×   Repaired, not released yet
  12 older
```

A row opens to how often it happened, the places in the code, the tasks, and the rest that can be done.

- **Fix it** opens the form for a new task with everything that is known. The person reads it,
  changes it, and adds it. The text from outside stands in a block of its own that says
  where it is from, so that the agent does not take it for the wish of the person.
- **Take back** is there when one task is the likely reason. It is [the one of shipping](task-revert.md),
  and lands like any work.
- **Not now** hides the error until it happens in a newer release.
- **An address that does not answer** is a red notice over the whole page, as a branch that fails
  is. It has no *Not now*: it goes when the address answers.

### After the repair

A task knows which error it is for (`Task.About`). When several are, the newest one counts. So the
page can say how it goes on:

| | |
|---|---|
| The task is open | "“Longer timeouts” is for it" |
| Its work has landed, but not in every repository in a release | "Repaired, not released yet" |
| It is released for less than an hour | "Repaired in v0.8.1, released 10m ago". Users can still have the version before |
| It is released, and the error did not happen since | "Gone since v0.8.1", for a week |
| It is released, and the error happened again after that hour | "Happened again after the repair in v0.8.1". **Fix it** opens the form for another task, which is told of the first |

## Elsewhere

- **Notices** get a fourth kind, off at first like the others: an address that is down, and
  new errors. Several at once are one notice, and each is told once. What is new while they are off is no
  news later.
- **The number** beside Shipping counts a new error with everything else that waits for the person there: no
  task is for it, and it was not put aside. Nothing has to be marked as read. It comes with the stream of the tasks.
- **The day** has the same errors.
- **The automation** makes a task of each new error when the person has switched that on, see
  [What Runs by Itself](../shared/automation.md#tasks-from-errors). An address that is down stays with the person.

## API

| | |
|---|---|
| `GET …/production` | The sources with their state, and the errors |
| `POST …/production/sources` | Try one, and connect it. The key is in the request and in no answer |
| `DELETE …/production/sources/{source}` | Forget it, with its key |
| `GET …/production/sources/{source}/errors/{error}` | Its places, its release, the likely task, and the text for a new task |
| `POST …/production/sources/{source}/errors/{error}/aside` | Not now |
| `POST …/tasks` | `about` names the error that the task is for |

`internal/production` asks the sources and holds what they said. It knows nothing of tasks.
`internal/shipping` puts errors, releases and tasks together, as it does for everything else on
the page.

A server for several people has none of this.

## Left out

- **Metrics and thresholds.** A command can turn one into an error.
- **Repairing without a person**, for the reason above.
- **Pushing to the laptop**, by a webhook. A server of a team could pass that on later.
- **Resolving at the source.** It would need a key that writes.
- **Traces of minified pages** without a source map: the place then names no file.
- **The number of errors at each release** in the list of releases. The errors name their release.

## Not verified

The questions to Sentry are tested against a server of the test that answers as its documentation
says, and not against the service.
