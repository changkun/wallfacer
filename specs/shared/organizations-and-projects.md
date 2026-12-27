---
title: "Organizations, Workspaces, Projects and Roles"
status: validated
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
updated: 2026-12-27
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
are two. So who does not need them never meets the word.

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

- The bar over a page shows the project between the workspace and the page, with a menu: all projects, each one, **New
  project…** and **Edit this project…**. It is there with two projects or more, and only on the pages that it changes:
  Board, Plan, Chat and Notes. The others are about the workspace. In a narrow window it is above the columns of the
  board, because the controls of the board need the bar.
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
| Lead of a project, owner or reporter of a task | Who carries the work |

There are two roles: **owner** and **member**. An organization has at least one owner and can have several.

| | Everybody with access | Reporter | Owner of the task | Lead of the project | Owner of the organization |
|---|---|---|---|---|---|
| See a workspace and all in it | ✓ | | | | |
| Write tasks, notes, comments, messages; make a project | ✓ | | | | |
| Take a task that nobody owns | ✓ | | | | |
| Withdraw a task that nobody owns | | ✓ | | ✓ | |
| Start, stop, answer, accept, hand over | | | ✓ | | |
| Take a task away from an owner who has gone | | | | ✓ | |
| Rename, close, hand over a project | | | | ✓ | |
| Take over a project whose lead has gone | ✓ | | | | |
| Share a workspace, or stop sharing it | whoever shares it | | | | |
| Invite and remove members, change roles | | | | | ✓ |
| Rules, exceptions, how the organization ships | | | | | ✓ |

- *With access* is a member who can read every repository of the workspace, at its host, now. **An owner of
  the organization who cannot read the code is not one of them.**
- *Has gone* is somebody who is no longer a member or lost access.
- No right can be given one by one, and there are no roles of one's own. A third role is added to this table when
  somebody shows what it would be for.
- One function answers all of it, on the server and on the computer: who, what they want to do, and to what. No
  screen and no handler has a rule of its own.

## Several organizations on a computer

A workspace belongs to one organization, or to the person. A computer is connected once for each organization, and
holds these connections beside each other. The menu of workspaces groups them by organization. Which organization's
rules hold follows from the workspace, as it does today.

## Steps

1. **Done.** Projects on one computer: made, renamed, closed; tasks, chats, notes and routines belong to one.
2. **Done.** What agents are told follows the project.
3. **Done.** Specs belong to a project.
4. **Done.** A shared board becomes a shared workspace: its projects, and its [notes and files](shared-notes-and-files.md), are on
   the server.
5. A project has a lead, once a workspace has more than one person. One function for all rights, with the table above as its test.
6. Several organizations on a computer.

## Tests

- A workspace from before has one project, and no screen and no prompt names it.
- A task that a chat proposes, one that a routine starts, and one that takes work back are in the project of
  that.
- The agent of a task reads the state of the tasks in its project, and of the others only whom to write to.
- It is told of the notes of its project and of no other, and of the goal.
- A message reaches a task of another project.
- Two tasks of two projects that change one file are both told.
- A project with open tasks is not closed, and the first one never.

## Out of scope

- Agents with an identity and rights of their own.
- Groups inside an organization, roles of one's own, and projects that some members with access cannot see.

## Open questions

Each has the answer that is built unless the person who decides says otherwise.

1. Is an organization a team, without teams inside? **Yes.**
2. Does everybody who can read the repositories of a workspace see all of its projects? **Yes.** A private project would
   hide what others are about to change in the same code.
3. Are two roles enough? **Yes.** Who may only look is somebody whom the host lets read and not push.
4. May agents read the names of tasks in other projects? **Yes, the names and nothing else.** Without them there is nobody
   to write to.
