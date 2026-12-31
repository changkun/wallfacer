---
title: "Organizations, Workspaces, Projects and Roles"
status: complete
depends_on:
  - specs/cloud/local-edge-and-server.md
  - specs/cloud/local-edge-and-server/shared-board.md
  - specs/shared/messages-between-tasks.md
affects:
  - internal/workspace/
  - internal/store/
  - internal/runner/
  - internal/notes/
  - internal/handler/
  - internal/edge/
  - internal/server/
  - frontend/src/
  - docs/guide/
effort: xlarge
created: 2026-12-27
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Organizations, Workspaces, Projects and Roles

One model says who belongs together, where work lands, what belongs to one goal, and who may do
what. It has four levels and two roles, and nothing in it can be configured.

## Problem

- **What an organization is was never said.** It has members and rules, but whether it is a company or a
  team is open, and with it whether it needs teams inside.
- **A workspace is one context.** Everything in it is known to every agent: all tasks, all notes. Work on two
  goals in the same repository mixes, and an agent reads about things that do not concern it.
- **Rights come from five places**, each written where it was needed: the membership, the repository at its host,
  the owner of a board, the owner of a task, and its reporter. No page lists them together.
- **A computer belongs to one organization**, although a person can be in several.

## The levels

```mermaid
flowchart TB
  O["Organization<br/>people who work together"]
  W["Workspace<br/>repositories, and how work lands there"]
  P["Project<br/>one goal, with everything that is known about it"]
  T["Task<br/>one change"]
  O --> W --> P --> T
```

| Level | Is | Has | Answers |
|---|---|---|---|
| **Organization** | A team | Members, rules, workspaces | Who? |
| **Workspace** | A set of repositories | Shipping, landing queue, projects. On a computer also the folders | Where does it land? |
| **Project** | One goal | Tasks, specs, chats, notes, files, a lead | What for, and what is known about it? |
| **Task** | One change | A reporter and an owner | Who does it? |

**An organization is one team, and has no teams inside.** A company with five teams makes five
organizations, or one with five workspaces. It needs no groups to keep these apart, because
[access follows the repository](../cloud/local-edge-and-server/shared-board.md#access-follows-the-repository):
the host has teams already, and says who reads what. Groups of our own would be a second answer to
the same question.

**A person alone is the smallest case** and needs no server. Their workspaces belong to them. The rest is the same.

**A board is a view and not a level.** It shows the tasks of a project, or those of all projects of the
workspace. What is shared today as a board is the workspace, with everything in it.

## Projects

A project has a name, one sentence that says what should come out of it, a lead, and whether it is open.
Everything that is written belongs to one project: a task, a chat, a note, a file, a routine. A spec is a file of the
repository, so the project names the specs that belong to it, each with those below it.

**A workspace begins with one project, and shows none.** There is a choice of project only when there
are two. So who does not need them never meets the word. On a phone, the page Projects has its one row, because the
project itself has its parts where the other pages were.

Work can be moved to another project. A closed project keeps everything and leaves the lists.

### Where a project is kept

`internal/project` keeps them in `projects.json` in the data of the workspace, as notes and comments are kept:

```go
type Project struct {
	ID      string     // empty for the first one, which every workspace has
	Name    string
	Goal    string     // what should come out of it
	Specs   []Spec     // folder and path, each with those below it
	Created time.Time
	Closed  time.Time  // zero while it is open
}
```

**The first project has no ID,** so everything that exists belongs to it, and nothing has to be changed on the disk.
It is called "General" until somebody renames it, and it cannot be closed.

A task, a chat and a note have the ID of their project in a field `project`. A routine is a task.

### What new work belongs to

Work belongs to the project of what it comes from. Only what a person begins from nothing takes the project that
they look at.

| Made from | Belongs to the project of |
|---|---|
| A chat, a note, a routine, a spec, work that is taken back, a comment on the work of a task | That |
| The composer, a new chat, a new note, an issue, a pull request, a comment on other code | The view, and the first one when the view shows all |
| Wallfacer itself, such as a repair of `main` | The task that broke it, else the first one |

A new spec that a chat writes belongs to the project of the chat, unless it is below one that has a project.

### On the screen

- The bar over a page shows the project beside the name of the page, with a menu: all projects, each one, **New
  project…** and **Edit this project…**. It is there with two projects or more, and only on the pages that it changes:
  Board, Plan, Chat and Notes. The others are about the workspace. On a phone it is above the content of the
  page, because what is open and its tools need the bar.
- **New project…** is also in the menu of workspaces and in the command palette, which is where the first one comes from.
- The view is remembered for each workspace in the browser. A link to a task, a chat or a note opens it whatever
  the view is.
- In the view of all projects, a card, a routine and a note name theirs in grey, unless it is the first one. A chat
  names it beside its title, where it can also be moved.
- Counts, notices and what is at work are those of the workspace, whatever the view is.
- **A project with open tasks is not closed.** The refusal says how many there are.

### What agents know of each other

| | Same project | Another project of the workspace | Another workspace |
|---|---|---|---|
| The goal, and the names of the open tasks | Yes | Yes, to know whom to write to | No |
| State and changed files of a task | Yes | No | No |
| Specs, notes, files, results of finished tasks | Yes | No | No |
| Messages | To each task | To each task | No |

When tasks of two projects change the same file, Wallfacer tells both, as it does within a project today. It names the
file and whom to write to, and nothing else.

`board.json` has the tasks of the project as today, and of the others the ID, the title and the name of the project.
The list of notes that an agent is given is that of its project. The goal stands in the first prompt of a task and in
the instructions of a chat. With one project and no goal, an agent reads exactly what it reads today.

This is what an agent is *told*. An agent runs with the rights of its person and could read the folder of another project. A
boundary that holds against an agent needs agents with rights of their own, which is not part of this.

## Rights

**Each right has one source**, and each source says one thing:

| Source | Says |
|---|---|
| The host of a repository | Who may read the code, and all that is about it; who may push |
| The role in the organization | Who may change the organization itself |
| Owner of the workspace, lead of a project, owner or reporter of a task | Who carries the work |

The organization has two roles: **owner** and **member**. It has at least one owner and can have several. What they may
do is one question, *is this an owner?*, and one place in the server asks it (`directory.own`):

| | Member | Owner |
|---|---|---|
| Read the members, the rules and how the organization ships | ✓ | ✓ |
| Invite and remove members, change roles, rename it | | ✓ |
| Rules, exceptions, how the organization ships | | ✓ |

What is done to the work has a table of its own:

| | Everybody who sees the workspace | Reporter | Owner of the task | Lead of the project | Owner of the workspace |
|---|---|---|---|---|---|
| See it and all in it; write tasks, notes, comments, messages; make a project; move work to one | ✓ | | | | |
| Change the text of a task that nobody has begun | ✓ | | | | |
| Take a task that nobody has | ✓ | | | | |
| Start, stop, answer, accept, hand over; change the text once it has begun | | | ✓ | | |
| Withdraw a task that nobody works on | | ✓ | | ✓ | ✓ |
| Take a task from whoever has it | | | | ✓ | ✓ |
| End that a note is shared, also its author | | | | ✓ | ✓ |
| Rename and close a project, change its goal, give it to somebody else | | | | ✓ | ✓ |
| Rename the shared workspace, stop sharing it, give it to somebody else | | | | | ✓ |

Three rules keep the table short:

- **Who sees the workspace** is a member who can read every repository of it, at its host. An owner of
  the organization who cannot read the code is not one of them.
- **Who has gone holds nothing.** That is somebody who is no longer a member, or whom the host refuses the code. Their
  task is one that nobody has. Their project is led by the owner of the workspace. Their workspace is there for
  whoever takes it. A computer that is switched off says nothing: its person has not gone.
- **Whoever holds the larger thing can do what the holder of the smaller one can.** So nothing is stuck while a
  lead is on holiday, and a project without a lead has the owner of the workspace.

No right can be given one by one, and there are no roles of one's own. A third role is added when
somebody shows what it would be for.

### One table for all

`teamboard.Rights` is this table: what somebody wants to do, and who may. `teamboard.May` is the only function that reads
it on the server and on the computer. The server sends the table with each view of a board, so a page offers what the server
allows and has no rule of its own. Before, both had one, and they had come to disagree: after a day with a computer
switched off, the page offered everybody to take over the tasks of its person, and the server refused it.

Whether something is *possible now* is not a right. A task that is over cannot be taken by anybody, and
that stays where the state of a task is looked at.

### The lead

Whoever makes a project leads it. The projects that a workspace has when it is shared are led by whoever shares it. The
lead is kept on the server with the project and nowhere else: a person who works alone has no lead, because there is
nobody to tell apart.

A change of a name, a goal or the end of a project that somebody has made on their computer without the right goes
back to what the team has. The page does not offer it, so this happens only when the lead changed in the meantime.

## Several organizations on a computer

**A workspace belongs to one organization, or to the person.** A computer is connected once for each organization, and
holds these connections beside each other. They do not have to be at the same server.

`workspace.Workspace` has one field for it, `organization`. It takes the place of the two that named one, for who is shown the tasks
and for the shared board. It is empty while nobody has said anything:

| The computer has joined | A workspace of which nobody has said it belongs to |
|---|---|
| None | The person |
| One | That one. So who is in one organization never meets the question |
| A second one | The first, which is written down before anything goes to the second. A new workspace asks |

**An organization is told of its own workspaces and of nothing else.** Its server gets the names of the repositories in them, the keys
of these, and what people write there. A repository of another employer is not named there, and neither is one of a
workspace that belongs to the person. Leaving an organization gives its workspaces to nobody: they stay as they are,
without a team, until the person says otherwise or joins it again.

### What there is once for each organization

One type has all of it, and it is made when the computer joins and ends when it leaves: the connection, the answers of the
hosts about the repositories of its workspaces, the comments that others have written, the client for the boards, and
what asks for the rules. A `Board` asks which one its workspace belongs to, each time it needs one.

**Rules follow the repository**, as they do today, and not the workspace. Otherwise, a workspace of one's own with the same
folder would get around them. When two organizations have rules for one repository, those of the one that was
joined first hold.

One switch says whether anything goes to a server at all, for all of them.

### Joining and leaving

`server.json` has a list, and each token is a secret of its own. A file with one server, as version 0.8 writes it, is read
as a list of one.

| | Does |
|---|---|
| `wallfacer auth login --server <address>` | Joins one more. The same organization again takes the place of the connection before |
| `wallfacer auth logout --server <address>` | Leaves those at this server |
| `wallfacer auth logout` | Leaves all, and signs out at latere.ai |
| `wallfacer auth whoami` | Lists them |

**Settings → Organizations** lists them with their server, as whom the computer is connected, and whether it is at
the moment. There one can be left, and another one joined: the page asks for the address, shows the code and opens the page
of the server that confirms it.

### On the screen

- The menu of workspaces groups them under the names of the organizations, and those of the person under **Only you**, as soon as there
  are two groups.
- The settings of a workspace say under **Team** whom it belongs to. While it shows a board of the team, that is fixed.
- A new workspace asks for it when the computer has joined two or more.
- The boards of a team that one can open name their organization when there are two or more.

## Steps

1. **Done.** Projects on one computer: made, renamed, closed; tasks, chats, notes and routines belong to one.
2. **Done.** What agents are told follows the project.
3. **Done.** Specs belong to a project.
4. **Done.** A shared board becomes a shared workspace: its projects, and its [notes and files](shared-notes-and-files.md), are on
   the server.
5. **Done.** A project has a lead, once a workspace has more than one person. One function for all rights, with the table above as its test.
6. **Done.** Several organizations on a computer: a list of memberships, and a workspace that says whom it belongs to.
7. **Done.** One can be joined and left in the settings.

## Tests

- A workspace from before has one project, and no screen and no prompt names it.
- A task that a chat proposes, one that a routine starts, and one that takes work back are in the project of
  that.
- The agent of a task reads the state of the tasks in its project, and of the others only whom to write to.
- It is told of the notes of its project and of no other, and of the goal.
- A message reaches a task of another project.
- Two tasks of two projects that change one file are both told.
- A project with open tasks is not closed, and the first one never.
- Each row of the table of rights, for each of its columns and for somebody who has gone, as requests to the server.
- After two days with a computer switched off, nobody but the lead can take its tasks.
- A computer in two organizations tells each server only of the repositories in the workspaces of that one, and shows a comment
  of one organization in no workspace of the other.
- What was there before the second organization was joined belongs to the first.

## Out of scope

- Agents with an identity and rights of their own.
- Groups inside an organization, roles of one's own, and projects that some members with access cannot see.

## Decided

1. An organization is one team, without teams inside.
2. Everybody who can read the repositories of a workspace sees all of its projects. A private project would
   hide what others are about to change in the same code.
3. Two roles are enough. Who may only look is somebody whom the host lets read and not push.
4. Agents may read the names of tasks in other projects, and nothing else. Without them there is nobody to write to.
