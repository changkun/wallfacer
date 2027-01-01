# Projects

A project is one goal in a workspace, with the tasks, specs, chats and notes that belong to it. Projects help when you work on several things in the same folders and want to keep them apart: you see one at a time, and its agents know what belongs to it and are not told the rest.

A workspace begins with one project, which is called **General**. You can rename it.

![The board with the menu of projects open](images/projects.png)

## Making one

Press **+** beside **Projects** in the sidebar. On a phone, **Projects** is in the bar at the foot, and **+** is beside it. Give the project a name, and say in a sentence or two what should come out of it. The agents of the project read that sentence. It can stay empty.

All that was there before stays in the first project.

## In the sidebar

The sidebar lists the open projects, and a press opens the page of one. A gold number says how many of its tasks wait for you. A turning ring says that an agent is at work in it, when nothing waits for you. The menu at the end of a row, which a right click opens as well, has **Edit…** and **Close**.

Below **Board**, **Plan** and **Shipping**, **Chats** lists the newest [chats](chat.md) that belong to no project. The menu of a chat moves it to one.

The arrow at the top leads back to the view before. While the sidebar is folded, and on a phone, it is at the left of the bar over the page.

Drag the right edge of the sidebar to change its width. A double click there brings back the usual one.

A project in which nothing has happened for 30 days is behind **More**, below the others. It comes back when something happens in it. **General** is always at the end.

## The page of a project

At the left is the conversation with the agent, and at the right what comes of it. You describe what you want at the left, and the tasks that the agent proposes appear at the right once you have started them. The heading has the name of the project and how many of its tasks are done, without those that were cancelled.

Drag the line between the two to give one of them more room. A double click on it brings back the usual width.

![The page of a project](images/project.png)

### The conversation

The page opens the chat of the project that was used last. The clock in the heading lists the others: a press opens one, **New** begins another one, and the menu of a row renames, moves, archives or deletes it. All that a [chat](chat.md) can do, it can do here.

### Work

| Part | What it has |
|---|---|
| **Waiting** | tasks that go no further without you, each with the reason and its next step, such as **Merge**, **Answer** or **Retry** |
| **In progress** | tasks that an agent works on, with the step and how long it has taken, and tasks that are being merged |
| **Backlog** | tasks and routines that begin later, with what they wait for or when they begin |
| **Merged** | tasks that are merged and in no release yet, with **Release** |

Below them is the last release, with **Live** when a deployment has it. A part without tasks is not shown.

**Release** opens the same dialog as [Shipping](shipping.md). A release takes everything that is merged in the repository. When tasks of other projects go out with it, the dialog names these projects. In a workspace without releases, **Merged** has the tasks of the last seven days.

A press on a task opens it, and the arrow at the top left leads back to the project, where you left it.

### Plan and Notes

**Plan** lists the specs of the project with the next step of each. A press on one opens it on the [Plan](plan.md) page. The menu beside the tabs leads to the specs of all projects and to the map. **Notes** lists the [notes](notes.md) of the project.

**+** makes a task, a spec or a note in this project, depending on the tab that is open. The funnel opens a field beside the tabs that filters by name. **Esc** closes it.

### In a narrow window

The conversation, the work, the plan and the notes are tabs, and one of them is shown. The number beside **Work** says how many tasks wait for you. On a phone, **Work** has the backlog at the end, below what is merged. The tabs are the bar at the foot, **+** is beside them, and the arrow at the top left leads to the list of projects. The other chats are behind **History** in the menu at the top right, and so is the filter by name.

## Seeing one or all

[Board](board.md) and [Shipping](shipping.md) are about all projects. The bar over the board, the plan and the notes shows which project you see. Press it to see another one, or **All projects**.

- What you make belongs to the project that you see. When you see all, it belongs to the first one. The form of a task lets you choose.
- What comes from something else goes along with it: a task from a chat, a note or a spec, and each run of a routine.
- In the view of all projects, a card, a note and a routine say which project they are from, except for those of the first one.

The choice stays when you come back, for each workspace. A link to a task or a chat opens it, whatever project you see.

## Moving something

An open spec, chat or note shows its project, and an open task has it under **Details**. Choose another one there, and it moves. A spec takes the specs below it along, and a task its chat. The project of a routine is in its form.

Work that has begun goes on after a move.

## What agents know of each other

| | In the same project | In another project of the workspace |
|---|---|---|
| The goal of the project | yes | no |
| What the others work on, and which files they have changed | yes | only the names of open tasks |
| The [notes](notes.md) | yes | no |
| [Messages](board.md#messages-between-tasks) | yes | yes |

When tasks of two projects change the same file, both agents are told the next time that they work, and they can settle it between them.

This is about what an agent is told. The agents run with your rights, and one that looks for it can still read the files of the whole workspace.

## Closing one

Press **Close** in the menu of its row in the sidebar. Its tasks, chats, specs and notes stay, and leave the lists. Once a project is closed, **+** beside **Projects** is a menu: **Closed** in it lists those projects, and **Reopen** in the menu of one brings it back.

A project in which tasks are open or routines are switched on cannot be closed. Finish them first, or move them to another project. The first project is always open.

## In a team

A [board that a team shares](team.md#projects-and-notes) has the same projects for all. Whoever makes a project leads it. The lead and the owner of the board change its name and its goal, close it, and choose under **Lead** who does so from then on. For the others the menu has **Details…**, which shows the lead and the goal. Everybody can move work and specs into it.

If you change a project without a connection and somebody else leads it by then, your change of its name or its goal goes back once you are connected. When two people change one at the same time, each change stays if they changed different things, such as the name and the goal. Two people who make a project of the same name without a connection get two, and one of them can be renamed.

A project in which somebody else has open work cannot be closed. Specs belong to a project for all if they are in a repository of the board.

## See also

- [Workspaces](workspaces.md): the folders that a workspace has
- [Board](board.md): what you can do with a task
- [Notes](notes.md): what was said, and what came of it
