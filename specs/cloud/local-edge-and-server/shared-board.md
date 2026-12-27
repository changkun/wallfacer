---
title: "One Board for a Team"
status: drafted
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
- Every member of the organization sees what is shown, also those who may not read the code.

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

**Then a key, before any text is kept on the server.** When a board is made, the server makes up a
random key, and the computer of whoever makes it pushes the key to `refs/wallfacer/access`. A ref of that
kind is no branch: no clone has it and no build starts by it. Every other computer reads it there and shows it to the
server. Only who can read the repository knows it. This works at every host and needs no app there.

- The server makes a new key each day and has it pushed by a computer that has shown the last one. So
  whoever loses access at the host does not learn the next one.
- The first key goes to the one who makes the board, and all that can be seen with it is that board. So a wrong claim shows
  nobody anything of others. For the comments on specs, it goes to whoever writes the first one in a repository.
- Whoever may not push cannot share a board, and is told so.

It lasts for a day after a computer has shown it last, so that a phone works while the laptop is
closed. A computer that is refused by the host says so, and access ends then.

The third way can be added for teams at GitHub who want access to end at once.

## What anybody with access may do

| Who | May |
|---|---|
| Everybody | Write tasks, take one that nobody owns, propose an owner, write messages, change the text and the order while nobody works on it |
| The owner of a task | Start, stop, land, hand over, give back |
| The reporter | Withdraw it while nobody owns it |
| The owner of the board | Its name and repositories, handing it on, taking it down |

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

A board of the team is in the list of workspaces, beside one's own. The first time, wallfacer looks for its
repositories among the folders that it knows, by their address at the host, and asks for those it
does not find. After that it is a workspace like any other, with the tasks of the team in it.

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

## Steps

Each is of use without the next one.

1. **Access, as the computer says it**, for the page of the organization and the comments on specs.
2. **The key**, for both.
3. **Boards on the server**: writing, changing, taking, giving and messages, on its page.
4. **On the computer**: opening a board, starting what one owns, sending the state.
5. **Sharing a board** that exists.
6. **Handing over** work that has begun.

Showing a workspace, which [The Board of a Team](team-board.md) has, stays until step 5. A workspace that is
shown is then offered to be shared.

## Tests

- For each route and each frame: a member without the repository gets the answer of a board that does
  not exist, and one who has only one of two repositories does, too.
- The owner of an organization without the repository sees nothing.
- Access ends when the host refuses, and a day after the last word of a computer.
- A computer that says it can read, and does not know the key, sees nothing.
- Two members take the same task at once: one has it, the other is told who.
- A task that was given to somebody does not start before they accept it, and not after its text was changed.
- Without a network a task lands, and the board says so afterwards.
- What the server has of a task holds nothing of the output, the changes and the folders.
