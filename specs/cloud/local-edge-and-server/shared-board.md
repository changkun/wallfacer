---
title: "One Board for a Team"
status: complete
depends_on:
  - specs/cloud/local-edge-and-server.md
  - specs/cloud/local-edge-and-server/team-board.md
affects:
  - internal/coordinator/
  - internal/server/
  - internal/edge/
  - internal/handler/
  - internal/store/
  - internal/workspace/
  - frontend/src/board/
  - frontend/src/server/
  - frontend/src/task/
  - docs/
effort: xlarge
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# One Board for a Team

A team has one board that all of its members work on. Each task on it has a **reporter**, who wrote
it, and an **owner**, who carries it until it is done.

## Problem

Every member has a board of their own, and the page of the organization lays these side by side
([The Board of a Team](team-board.md)). Others can look and write a message. So:

- Nobody can put a task there for whoever has time, and nobody can take one.
- A task has one person, who both wrote it and runs it. Whoever asked for the work is not known.
- Work ends with the person. When they are away, nobody can go on with it.

## What it is

A **board** belongs to the team and not to a computer. It has a name, the repositories that it is
about, and an owner: whoever made it, until they hand it on. Everybody in the organization
who can read all of these repositories can open it, and does the same things there, in their own
wallfacer or on the page of the server.

A **task** has:

| | Who | What it means |
|---|---|---|
| Reporter | Whoever wrote it | Stays. Hears when the task is done, or when its owner asks something |
| Owner | One member, or nobody | Its agents run on the computer of this person, with their accounts and rights. What it costs counts for them |

### How a task goes

1. **Written** by anybody. It is in the backlog and nobody owns it.
2. **Taken**, or given to somebody, who accepts it. Now it has an owner.
3. **Started** by its owner. The agent works on their computer. All see its state as on their own board.
4. **Waiting.** The owner looks at it. Others look at the pull request, at the host.
5. **Done**, once it has landed. The reporter hears of it.

An owner who cannot go on **hands it over**. Their computer pushes the branch, and the one of the new
owner fetches it. The new agent begins with the text of the task, its messages and the branch.
The conversation with the first agent stays where it was.

### The board of one person

It stays as it is, on their computer, and needs no server. **Share this board** makes it one of the team: the tasks that
are not finished go along, with the person as reporter and owner. What is finished stays on the
computer.

## Access follows the repository

**Who cannot read the code sees nothing that is about it.** Not a title, not the name of a
board, not that there is one. A board is there for a person when both are so:

1. They are a member of the organization.
2. They can read *every* repository of the board, at its host, now.

Nothing else gives access. An owner of the organization who cannot read the code does not see it either. The
answer for a board that somebody may not see is the one for a board that does not exist. The same
holds for the comments on specs, which quote them.

### How the server knows

It has no code and no credentials for a host. Three ways were compared:

| | Every host | Holds against a changed program | Needs |
|---|---|---|---|
| The computer asks the host and says so | Yes | No | Nothing |
| **A key in the repository** | Yes | Yes | Somebody who may push, once |
| The server asks the host | GitHub, others one by one | Yes, and at once | An app of the host on the server, and a sign-in there for each person |

**First the computer says so.** It asks with the git credentials of the person
(`git ls-remote`), when it connects and once an hour, because some keys have to be touched each time. This closes what happens without intent, and also a
folder whose address was set to a repository that the person cannot read.

**Then a key, before the text of a task is kept on the server.** Each board has a key in each of its
repositories. It is the ID of a commit that holds nothing but chance, and a ref names it:
`refs/wallfacer/access/<board>`. A ref of that kind is no branch: no clone has it and no build starts by
it. `git ls-remote` tells it to everybody who can read the repository and to nobody else, so one
question to the host answers both, whether the person can read it and what the key is. This works at every host
and needs no app there.

- **Whoever shares a board makes its keys**: their computer pushes them, then names them to the server, which
  keeps only their hashes. Whoever may not push cannot share a board, and is told so.
- **Every other computer** finds the refs when it asks its hosts, once an hour, and shows the server what it found.
  A board is there for the person who has shown the keys of *all* of its repositories.
- **The keys belong to one board.** Somebody who claims a repository that they cannot read gets a board of their own that
  nobody else sees, and learns nothing about the others.
- **They are new each day.** The computer of the owner of the board makes them, after the server has said that
  the last ones are a day old. So whoever loses access at the host does not learn the next one. While that computer is
  away, they stay the same.

What a computer has shown counts for a day, so that a phone works while the laptop is
closed. A computer that is refused by the host says so, and access ends then.

The third way can be added for teams at GitHub who want access to end at once.

## What anybody with access may do

| Who | May |
|---|---|
| Everybody | Write tasks, take one that nobody owns, ask somebody to take it, write messages, change the text and the order while nobody works on it |
| The owner of a task | Start, stop, land, hand over, give back |
| The reporter | Withdraw it while nobody owns it |
| The owner of the board | Its name, handing it on, taking it down, and taking a task from an owner who is away |

When a member leaves the organization, what they owned can be taken as if nobody owned it: a task by everybody, and the
board by the first one who wants it.

Whether something may land is up to the host, as before.

**A text by somebody else is an instruction to an agent that has my rights.** So:

- A task that somebody gives to me is a question. It is mine once I accept it, and I see the text then.
- The automation starts only tasks that I have taken or accepted, on my computer.
- When somebody changes the text afterwards, the card says who did, and the automation leaves it until I
  have looked.
- Messages reach the agent only by a press of the owner, as [today](team-board.md#writing-to-a-person-about-a-task).

## Where what is

| Where | What |
|---|---|
| The server, in Postgres | The text of a task, its title, reporter, owner, order, tags, what it waits for, its messages, and who did what when |
| The computer of its owner | The working copy, the agent and all it says, the changes, the results of tests |
| The host | The branch, the pull request, its review |

**This moves the [data boundary](../data-boundary-enforcement.md).** Until now no prompt was on the
server. The text of a task on a shared board is, because the team could not read it otherwise. It
happens only by sharing a board, and the question before it says so. The server is the team's
own, and whoever runs it can read what is on it. Code, changes and the output of agents stay away from it.

**Each field has one writer**, so nothing has to be merged. The server has the last word on the text, the
owner and the order. The computer of the owner has it on the state, since when, and the pull
requests, and sends them.

**Without a network** the owner's tasks go on and land as before, and their state arrives later. Writing,
taking and giving need the server, and say so.

## Opening it on a computer

A board of the team is in the list of workspaces, beside one's own, once all of its repositories are in workspaces of
this computer: before, nobody can know that the person may see it. Its folders are those in which these
repositories are. After that it is a workspace like any other, with the tasks of the team in it.

Switches, limits, programs and models stay a matter of each computer.

## Assumptions

- Up to about 50 members, 100 boards and 10,000 tasks in an organization.
- Members with access to the code trust each other with the tasks, not with each other's
  computers.
- At least one member of a board may push to its repositories.

## Constraints

- A person alone, without a server or a network, has every function that they have now.
- A computer with an older wallfacer sees no shared board. It shows its own work as before.
- The names of people are those of the server, as on its other pages.

## Left out

- **Several owners of a task.** Then nobody carries it. Split it into tasks that wait for each other.
- **Agents on the server**, which [stays without them](../local-edge-and-server.md#the-two-parts).
- **Keeping the board in the repository itself**, as commits of its own. Access would follow by itself, but
  the board of a public repository would be public, a name that was written once could not be
  taken back, and a phone could not read it.
- **Encryption that the server cannot read.** The page of the server would need the key in the browser.
- **Other repositories for a board that exists.** All members would have to prove their access again, and find a
  folder for the new one. Another set of repositories is another board.
- **Starting from the page of the server.** An agent starts on the computer of its owner, by a press there or
  by its automation.
- **Files and pictures of a task.** They stay on the computer on which they were added.
- **Waiting for a task of somebody else, written as my own.** A task that is made here waits for tasks that are here. One that
  is written for others can wait for any on the board.

## Design

### What is kept on the server

Five tables, beside those of the people (`internal/server/boards`, migration 4):

| Table | A row is |
|---|---|
| `boards` | A board: its name, its owner, a revision that grows with each change, and when its keys were made |
| `board_repositories` | A repository of it, by its address at the host, with the hash of its key |
| `board_readers` | A computer that has shown all keys, and when it did so last |
| `board_tasks` | A task, with the revision of the board at which it changed last |
| `board_entries` | What happened to a task: a message, or who took, gave or changed it |

A reader asks for what has changed after the revision that it knows. So a computer that was away for a
minute gets the changes of this minute, and one that comes for the first time gets the tasks that are not over and
those of the last seven days.

Whether somebody is a member is asked in the directory at each request, and whether they see the board in the same transaction in
which it is read or changed.

### Requests

A person and a computer do the same things, so the routes are the same twice: under `/api/o/{org}/boards` for a
browser that is signed in, and under `/api/edge/boards` for a computer with its token.

| Request | What it does |
|---|---|
| `GET …/boards` | The boards that one sees |
| `GET …/{board}?after=` | The board, who sees it, and the tasks that have changed. Without their texts |
| `GET …/{board}/live` | The same as a stream, for a browser |
| `PATCH …/{board}`, `DELETE …/{board}` | Its name and owner; taking it down |
| `POST …/{board}/tasks` | Writes a task |
| `GET`, `PATCH`, `DELETE …/tasks/{task}` | All of it, with its messages; its text; withdrawing it |
| `POST …/tasks/{task}/owner` | Take, ask, decline, give back |
| `POST …/tasks/{task}/move`, `…/messages` | Its place in the backlog; a message |

Four more are for computers alone: `PUT /api/edge/boards/keys` shows what was found at the hosts, `POST
/api/edge/boards` shares a board, and `PUT …/tasks/{task}/status` says how a task stands. With `PUT …/{board}/keys` the computer of the
owner of the board gives it the keys of the day.

Over the connection that a computer holds the server says only *that* something is new: `boards` to those who see
a board that has changed, and `board-keys` to all computers of the organization when a board was shared, so
that they look at their hosts now and not within the hour. Neither says what it is about. What is new is always
asked for, so nothing is lost with a connection.

### On the computer

**The tasks of others are not in the store of a workspace.** The store has what this computer works on, and
nothing else: what somebody else wrote cannot be started by the automation, because it is not there. The console
puts both together in the columns.

A workspace names its board. While it is open, one loop brings the two sides together. It begins at each change on
either side, and compares instead of repeating what happened, so it makes no difference whether there was a network
meanwhile:

| When | It does |
|---|---|
| A task is mine, and no computer works on it | Says that this one does. The first one gets it. Then makes the task here |
| A task here is not on the board, and is not over | Writes it there, with me as reporter and owner |
| The text is another one there | Takes it over. Unless I have written it myself, the card says who changed it, and the automation waits until I have looked |
| The text is another one here | Changes it there. When both have changed, that of the server counts, and mine is kept in the history of the task |
| A message is new there | Puts it on the task here |
| A task here stands differently than there | Says so |
| A task here is somebody else's now | Stops its agent. One with working copies stays as it is, no longer connected with the board, and one without them goes to the trash |

So **sharing a board that exists** is two things: making the keys, and naming the board in the workspace. The loop does
the rest. It is also why a task that is written on the train is on the board in the evening.

**Opening a board makes a workspace of its own**, and sharing one turns the open workspace into it. A person who opens a
board would otherwise have put all that they had before on it. The tasks that are only here, such as routines, stand behind
those of the team, because their places come from two orders.

Two computers of one person can open the same board. Each task is worked on by one of them, and the other one
says so.

**What a task waits for** can be the task of somebody else. The computer then holds it until the board says that this one
is done.

### Handing over work

The old computer commits what is in the working copies, pushes them to a branch that nobody has had before (`task/<task>-<commit>`), or to that of the open pull request, and tells the
server the branch, the commit and the pull request of each repository. The task is in the backlog again, with this
work. Whoever takes it gets a working copy that begins at the commit, and goes on with the same pull
request. Its agent is told what the task asks for, what was said about it, and that there is work already. A
folder without a repository cannot be on a board, so nothing is left behind unsaid, except for the files that git ignores.

## Built

All of the above, in these steps: access as the computer says it, boards on the server with their keys, a board on the
computer, sharing one that exists, handing over work that has begun, and the pages of both. [Boards of a Team](../../../docs/internals/team-boards.md)
says how the code does it.

The comments on specs have no board, so the key of one does not protect them. [Proof of Access for the Comments on
Specs](comment-keys.md) has what is missing there.

**Showing a workspace**, which [The Board of a Team](team-board.md) has, is replaced by sharing. Workspaces that are shown stay so
until their person shares them or takes them back, and the console offers it for no other.

## Tests

- For each route and each frame: a member without the repository gets the answer of a board that does
  not exist, and one who has only one of two repositories does, too.
- The owner of an organization without the repository sees nothing.
- Access ends when the host refuses, and a day after the last word of a computer.
- A computer that says it can read, and does not know the key, sees nothing.
- Two members take the same task at once: one has it, the other is told who.
- A task that was given to somebody does not start before they accept it, and not after its text was changed.
- Without a network a task lands, and the board says so afterwards. One that was written meanwhile is on it.
- A computer that finds an old key gets nothing by it once there is a new one.
- Work that was handed over goes on with the commits and the pull request that it has.
- What the server has of a task holds nothing of the output, the changes and the folders.
