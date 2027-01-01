---
title: Pages Around the Project
status: validated
depends_on:
  - specs/shared/one-purpose-per-page.md
  - specs/shared/organizations-and-projects.md
  - specs/shared/messages-between-tasks.md
  - specs/shared/console-redesign.md
affects:
  - frontend/src/shell/
  - frontend/src/projects/
  - frontend/src/inbox/
  - frontend/src/chat/
  - frontend/src/lib/links.ts
  - internal/project/
  - internal/agentsession/
  - internal/handler/
  - internal/apicontract/
  - docs/guide/
effort: xlarge
created: 2026-12-29
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Pages Around the Project

A project is a page: a conversation with its agent, and beside it everything that is done for the project, from what
waits for the person to what its users have. What waits in all projects is one list, the **Inbox**.

## Problem

The console is divided by function. Chat, Plan, Board, Shipping, Schedule, Notes, Files, Whiteboard and Agents are nine
pages, and [each answers one question](one-purpose-per-page.md). A person does not work on a function. They want
one thing to be done, and for it they go through four pages and put together themselves what belongs together:

- A task is wished for in Chat, looked at on Board, merged there, and released under Shipping. Its spec is under Plan.
- What waits for the person is in four places, each with a number of its own: Board, Shipping, the next steps of Plan,
  and the list of Schedule.
- An agent in a chat proposes tasks and hears of them again only when the person writes. It cannot start one, write
  to one, or put them into an order, and says nothing when one is ready.
- A project exists, with a goal, tasks, chats, notes and specs. On the screen it is a filter in a menu.
- One chat of a workspace is answered at a time. A long answer in one project holds up all others.

## Decision

| Before | After |
|---|---|
| Chat | The conversation of a project, on its page. Earlier ones are in its history |
| Plan | A tab of the project, and stays over all projects. A spec opens there |
| Board | Stays, over all projects |
| Shipping | Stays, over all projects: a release belongs to a repository and not to a project |
| Schedule | Stays |
| Notes, Whiteboard | **Ideas**, one entry with two tabs. The notes of a project are also on its page |
| Files | **Library**, one entry with the tabs Files and Artifacts |
| Agents | A page of Settings |
| What waits, in four places | **Inbox** |

**The project stays what it is** ([Projects](organizations-and-projects.md#projects)). It gets a page and one more field,
[what its agent may do alone](#what-the-agent-may-do). Nothing that is stored has to change.

### Assumptions

| Assumption | If it does not hold |
|---|---|
| Most people have one to ten projects open in a workspace | The list in the sidebar scrolls, and those that were not used for 30 days fold into **More** |
| Whoever needs no projects never made one | They have the first one, called General, and its page is where they work. They learn nothing new |
| An agent names a task by the link that it was told | A name without a link is text, as today |
| What waits is short: a person decides on it | A long Inbox is grouped by project |

**What varies:** the number of projects, workspaces and repositories; the program and model of the agent; whether the
work lands by push, pull request or queue; whether there are releases at all; the width of the window; one person or a team.

**Constraints**

- One place decides what waits for a person, for the Inbox, the numbers in the sidebar, the notices and the morning notice.
- An agent has files and the end of its turn, and no way to the server
  ([what every program can do](messages-between-tasks.md#what-every-harness-can-do)).
- What an agent does with the board goes through the same functions as a press, with the rights of the person who
  asked for it, and under the rules of the organization.
- Never by an agent of a chat: merging, releasing, deleting, throwing work away, a setting.
- An address that worked leads to where its content is now.

## The sidebar

```text
website ⌄            ←   the workspace, the way back, its branch and Sync
New chat                 it belongs to no project
Search

Inbox            3
Schedule
Ideas
Library

Projects         +
  Monthly report 2       the number that waits, in gold; or a moving mark while something is at work
  Sign-in        ◌
  General

All projects
  Board
  Plan
  Shipping

Chats                    the newest that belong to no project
  Names of the commands

Running                  only while an agent works
  Export the week
Settings
```

- A project has a tile with its first letter, in a color that follows from its ID, so nobody chooses one.
- **Only Inbox and the projects have a number.** Those of Board and Shipping go: they would count the same twice.
- The list **Running** at the foot stays. The mark at the project says that something is at work. The list names every agent
  that works, also those that belong to no project, such as the one that sums up a note, and leads to the place of its work.
- General stands last. A closed project is not in the list; **Closed** in the menu of **+** opens those.
- On a phone the bar at the bottom has Inbox, Projects, Board, Schedule and More. Projects is a page with the same list.

The console opens on the page that was open last. The first time it is the page of General.

## The page of a project

`/projects/<id>`; the first project has the ID `first` there, because its own is empty.

### Conversation

At the left, in the width of a text. It is the chat of the project that was used last. **History** opens the others,
and **New chat** in it begins another one, which is then the one that is shown. There is no second kind of chat:
an agent that was asked about a task yesterday answers in that chat, wherever it stands in the list.

- `?chat=<id>` names a chat. A chat of no project has a page of its own as well, `/chat?chat=<id>`, on which nothing is beside it.
  The page of General shows the same chats beside its work.
- Below the field are the model and [what the agent may do](#what-the-agent-may-do).
- The window over other pages stays, and shows the chat of the project that the page is about. It is not on this page.

### Work

At the right, in tabs: **Work**, **Plan**, **Notes**. The tab is kept in the browser, and is in the address (`?tab=plan`).
Its [edge](console-redesign/panels-and-overlays.md#edges) is pulled from 300 px up to what leaves the conversation 400 px. Without a
choice it is a good third of the page (`projects/sideWidth.ts`).

| Part of Work | Has | In a row |
|---|---|---|
| **Waiting** | What the Inbox has of this project, as cards | Why, and the usual step: Merge, Answer, Retry, Changes |
| **In progress** | Tasks at work, landing, and those whose parts work | The step, how long, "2 of 3 parts" |
| **Backlog** | Tasks and routines that begin later | After which task, or when |
| **Merged** | Tasks that landed and are in no release yet, with **Release** | When |
| The last release | One row | Its name, its day, and *Live* where a deployment says so |

- A part without content is not there. A project with nothing at all shows the field and one line: *No tasks yet*.
- **Release** opens the dialog of Shipping. A release takes everything that landed in the repository, so the dialog names
  the other projects whose work goes out too. Where the workspace has no releases, Merged has the tasks of the last
  seven days and no button.
- The head of the page says *5 of 9 done*: finished tasks of all that were not cancelled.
- A task opens on its page. Back returns here.
- **Plan** is the list of the specs of the project with the next step of each. A spec opens on the page `/plan`, with the
  list of this project at its side. The list of all projects and the map are in the menu of the tab.
- **Notes** are those of the project. A note opens on its page.
- **+** makes a task, a spec or a note in this project, by the open tab.

Below 1100 px the parts do not fit beside each other. The page then has the tabs Chat, Work, Plan and Notes in its
bar, Work with the number that waits, and shows one of them. On a phone they are [the bar at the
foot](console-redesign/shell.md#the-bar-at-the-foot-of-a-phone).

## Inbox

One list of what cannot go on without this person, the newest first. An item says what it is about, why it waits, its
project, since when, and has the button that is the usual step. A press on the rest opens it.

- On a wide window an item is a row.
- On a phone it is a card: its project and since when in grey, then its mark and its name, then why, and below them its
  buttons beside each other. A task has **Changes** there as well. It is the same card as on the page of a project.

| Waits | From | Button |
|---|---|---|
| A task: ready, asks, failed, stopped, blocked | `whyItNeedsPerson` | That of its card |
| Hooks of a repository that are not allowed | `hooksToAllow` | Allow |
| A message of somebody in the team about a task | `UnreadRemark` | Reply |
| A pull request to merge, to update, or for review | Shipping | Merge, Update, Review |
| A branch that fails and that no agent repairs | Shipping | Fix |
| A deployment that waits, a release that failed, a hook that failed after one | Shipping | Approve, Retry |
| An error in production | Production | Fix |
| A folder in which merging is paused | The landing line | Open |
| Proposals in a note | Notes | Open |

- The server decides, in one function for each workspace (`Board.waiting`), out of what `needsNow`, `GetDay`
  and `frontend/src/shipping/needs.ts` decide today in three places. `GET /api/inbox` has the items of all workspaces of
  the person. The answer of Shipping says of each change whether it waits, and no page works it out again.
- An item has the ID of its project, and is empty where it belongs to none: a branch, a deployment, a folder.
- The numbers in the sidebar are counted from the same answer.
- It takes the place of `GET /api/day`, of "Waiting", proposals and "Merged" over the list of Schedule, and is what the
  morning notice counts. The calendar has only what has a time.
- An item of another workspace names it, and a press opens that workspace. Its button is there only when it leads somewhere: what
  Merge or Fix does depends on how that workspace is set up, which the console knows of the open one.
- What still ends by itself is not in it yet (`stop.after`). A next step of Plan is not either: it does not wait, it is possible.
- With nothing in it, the page says *Nothing waits for you*, and nothing else. What is at work is in
  the list Running of the sidebar.

## Tasks and specs in a conversation

An agent names a task as `[Export the week](task:1a2b3c4d)` and a spec as `[Export](spec:specs/export.md)`. The console shows
the task as a chip with the mark of its state, which changes as the task does. A press opens it. An ID that is unknown
leaves the words.

In the field, **@** finds tasks and specs besides files, and writes the same link. The agent is told the task's title,
state and where its work is.

## What the agent may do

Below the field is a choice for each project: **Ask first**, which is how each begins, and **On its own**.

An agent changes the board by blocks in its answer. `task` exists, `board` is new, with one change in each line:

````text
```task Export the week as CSV
What to change and why, where, and how to tell that it is done.
```

```board
start 1a2b3c4d
message 1a2b3c4d: Leave running entries out.
after 5e6f7a8b: 1a2b3c4d
first 5e6f7a8b
stop 9c0d1e2f
cancel 9c0d1e2f
```
````

| Change | Does | Ask first | On its own |
|---|---|---|---|
| `task` | Makes a task; it starts when all that it waits for has landed | A row with **Add** and **Start** | Made and started |
| `start` | Starts one of the backlog | A row with the button | Done |
| `message` | Writes to its agent | A row with **Send** | Done |
| `after` | Lets it wait for another one | A row with **Apply** | Done |
| `first` | Puts it at the top of the backlog | A row with **Apply** | Done |
| `stop` | Stops its agent; the work stays | A row with **Stop** | Done |
| `cancel` | Throws its work away | A row with **Cancel** | **A row with Cancel** |

- **The server reads the blocks**, once, when the answer is there (`internal/agentsession`). A message has them as
  `changes`, in their order and with what became of each. The parser in the console goes. While an answer is being
  written, the console shows one line in their place.
- A change that cannot be done says why in its row, and the agent is told with its next turn.
- A `task` block can begin with the line `after: 1a2b3c4d`, or with the title of another task of the same answer, which has
  no ID yet.
- What an agent does on its own is done in the name of the person who sent the message, and the record of the task says
  that the agent of the chat did it. Where a rule of the organization lets nothing begin without a person, the choice is **Ask
  first** and cannot be changed.
- The choice holds for the chats of the project on one computer. On a shared board each person makes their own, because the
  agents work in their name and at their cost, and the others are not told of it.
- A change is only about tasks of the project of the chat.

### What it knows of the board

The chat has a folder outside the repository, as a task has, with `board.json` in the form that tasks get, written before each
turn. The instructions name the file and the links. They have the tasks of this chat with their state, which is told again only
when it changed.

## News

When something ends that the agent of a chat began, it hears of it and says what it means. The person need not ask.

| Task of the chat | The agent |
|---|---|
| Waits for the person: ready, asks, blocked | Gets a turn |
| Failed, and no retry is left | Gets a turn |
| Landed, and it was the last one of this chat that was open | Gets a turn |
| Landed, and others are open | Is told with its next turn |
| Taken back or cancelled by the person | Is told with its next turn |

- A task has stood still for a minute before its chat hears of it. All that the agent of the chat does not know is then one
  turn. In the chat it is one grey line with the tasks, each with its state, and the answer below.
- A person who has written to the task itself follows it there. The chat hears of that task with its next turn.
- The agent is asked to say what the person needs to know or decide, in few sentences, and nothing that its row says already. In
  **On its own** it may answer a question of a task from what it knows.
- After as many turns in a row without the person as a task may take (`TurnsAlone`, five at first), news waits
  for the next message of the person. An answer to news that nobody has read yet does not get another one below it: the
  next news waits until they have seen it, or for an hour.
- The agent answers in one chat of a workspace at a time, and a person comes first: their message ends a turn for news, of
  which nothing is kept, and the chat hears of the tasks again.
- The turn changes no files. It can ask for changes of the board like any other.
- News that a chat of a closed project, a chat about a task or a deleted chat would get goes nowhere. It is in the Inbox all
  the same.

This costs the tokens of a turn in an open conversation. Under **Usage** it is counted with the chats.

## Several conversations at once

Each chat has one turn at a time, and all chats of a workspace can have one at the same time. `agentsession.Runtime` keeps its
turns by chat. A message waits only for its own chat.

**Whose a change of a spec is.** The specs that a turn wrote are found by comparing the folder before and after it. With two turns at
once, that finds the files of both. A file belongs to the turn whose steps name it. One that no step names, as when a script
wrote it, belongs to the turn that ends last. Commits are made one after another.

Two chats that change the same file at the same time see each other's changes, like two people in one folder. Nothing keeps
them apart: larger changes are tasks.

## Steps

Each can be used when it is done. The second, the fourth, the fifth and the sixth are.

1. **Several conversations at once.** The runtime, the stream by chat, whose a spec is.
2. **Inbox.** `Board.waiting`, the route, the page, the numbers, the calendar without what waits.
3. **Tasks and specs in a conversation.** The links, the chips, `@`.
4. **The frame.** Sidebar, page of a project, Ideas and Library, Agents under Settings, the phone, addresses that lead on, the guide and the scenes.
5. **What the agent may do.** Blocks read by the server, `board`, the choice, `board.json` for chats.
6. **News.**

## Tests

- *Several conversations:* two chats answer at the same time with a stand-in for the program; stopping one leaves the other; a
  spec that each wrote is in the round of its own chat; undoing one leaves the other.
- *Inbox:* for each row of the table a request that brings it there, and one that takes it away; two workspaces; somebody who may
  not see a task; the number of a project and the items of its page are the same list.
- *Conversation:* a chip changes when the task does; an unknown ID leaves the words; `@` finds a task by a word of its title.
- *Frame:* each old address leads to its content; a project page is used as a person would, in a wide and in a narrow window;
  no page has two numbers for the same thing.
- *Changes:* each line of the table in both choices; `cancel` never without a press; a rule against starting; a task of another
  project is refused; the same answer read twice does nothing twice.
- *News:* one turn for two tasks that end together; none while the last answer is unread; none after the limit; a restart
  between the end of a task and its turn loses nothing.

## Not in this

- Agents of several projects that agree on something among themselves.
- A project over several workspaces.
- A date by which a project should be done, and progress as a chart.
