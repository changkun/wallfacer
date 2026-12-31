# Team

A team can work on one board. Everybody writes tasks on it, takes them, and sees who does what. The agents of each member run on their own computer, with their own accounts.

Your computer has to be [connected to a server](plan.md#connecting-to-a-server) of your team. There is no public one, so somebody has to [run it](plan.md#running-a-server). It needs a version newer than v0.8.0. Without a server, your board is yours alone, as before. If you work for more than one team, see [Several organizations](#several-organizations).

## Sharing a board

1. Open the settings of the workspace, with the gear beside it in the menu.
2. On the page **Team**, press **Share…**. The question before it says what goes to the server.

The workspace then shows the board of the team. Its open tasks are on it, as yours. What is finished stays on your computer, and so do its [routines](routines.md).

Each folder of the workspace has to be a git repository with a remote at a host, such as GitHub, and you have to be able to push there: Wallfacer puts a [key](#who-sees-a-board) into each of them. A board keeps the repositories that it was shared with. For others, share another workspace.

## Opening one

When one of your workspaces has the repositories of a board, the empty board offers it with **Open**. All boards that you see are also in the menu of the workspaces, under **Team boards**. If a repository is not on your computer yet, you are asked for its folder.

The board gets a workspace of its own. A board that you had before with the same folders stays, and is yours alone.

A new board is there for the others within moments. A repository that you add to a workspace later is checked for boards right away, and all of them once an hour.

## Tasks of the team

The card of a task shows who wrote it and who does it. In a new task, **Assignee** decides:

| Choice | What happens |
|---|---|
| **Me** | It is yours, and your agent can start |
| **Unassigned** | It is on the board, and anybody can press **Take** |
| A member | They are asked, and can **Take** or **Decline** it |

A task that you take comes to your computer and is there like any other: start it, look at the changes, press **Merge**. Others see its column, since when it is there, whom it waits for, and its pull requests. **Everyone**, at the top, narrows the board to one person, or to the tasks that nobody has.

- **Automation** starts only tasks that are yours.
- **The text** can be changed by everybody while the task is in the backlog, and always by whoever does it. When somebody changes the text of a task of yours, the card says who, and the automation waits until you press **Mark as read**. Read it: your agent does what it says, with your rights.
- **The order of the backlog** is the same for all. Drag a card to change it.
- **A task can wait** for one of somebody else. It starts when that one is done. A task of your own can wait only for tasks that are on your computer.
- **Delete** takes a task off the board for everyone, while it is in the backlog.
- **Finished tasks** leave the board after seven days. They stay on the computer that did them.
- **Files and pictures** go with the text of a task. The others see them, and the agent of whoever takes the task gets them. This does not include files that you send to your agent in a message. A board can have 1 GB of files. One for which there is no room stays on your computer, and the open task says so.

A card that says **Only on this computer** has not reached the server. This is normal while there is no connection.

### Handing a task over

**Assign…** in an open task gives it to somebody, or to whoever wants it. If its agent works, it stops. What it has done is committed and pushed to a branch, `task/…`, at the host. Whoever takes the task gets the commits, the pull request if there is one, and what the team has said about it. Their agent is told that somebody has begun.

What you and the agent have said to each other stays on your computer, and so do files that git ignores. Work that is being merged cannot be handed over.

**Take over** takes a task from somebody. The lead of its project and the owner of the board can do that, and everybody once that person [has left](#who-can-do-what). What they have done and not pushed stays on their computer, so this begins anew.

### Writing about a task

Every task has a field for messages, which all who see the board can read. In a task of yours it is under **Team**.

You are told, if [Tasks waiting for you](configuration.md#notifications) is on, when somebody writes about a task that is yours or that you wrote, when somebody asks you to take one, and when one that you wrote is finished.

Agents do not get these messages. **Quote** puts one into the field for your next message to the agent, where you can change it before you send it.

## Projects and notes

**The [projects](projects.md) are the same for all.** Everybody can make one, and whoever makes it leads it: they change its name and its goal, close it, and can leave it to somebody else in its form. A task that you take is in the project that it had. A project is not closed while anybody has open work in it. The owner of the board leads the first one.

**A [note](notes.md) is yours alone until you share it.** Choose **Share** in the menu of an open note. Everybody who sees the board can then read it, write in it and find it, and their agents are told of it. Its recording, its transcript and what Wallfacer proposed from it stay with you, and only you can record, have it summarized or delete it.

- **When two people write at the same time**, the text that reaches the server first counts. What the other one wrote becomes a note of their own, with "(my version)" in its title, and the shared note has a link to it.
- **Stop sharing** takes a note away from the others. You keep it.
- **Deleting a shared note** deletes it for everybody, so it needs the server.

Whoever does not see the board any more loses the notes that others have shared. What they wrote in one without a connection stays with them.

## Who sees a board

Only members of the organization who can read all of its repositories at their host. The others are not told that there is one, and this includes the owners of the organization.

To check this, Wallfacer puts a key into each repository: a small reference named `refs/wallfacer/access/…`, which is no branch and starts no build. Whoever can read the repository can read the key, and their Wallfacer shows it to the server. It asks the hosts with your git credentials when it connects and once an hour. The key is a new one each day while the computer of the board's owner is on. The [comments on specs](plan.md#who-gets-a-comment) have a key of their own.

If you do not see a board that you expect:

- Each of its repositories has to be in a workspace of yours, and `git fetch` has to work there.
- Your computer has to be connected to the server, or was in the last 24 hours.
- The folders of both of you need the same address of the repository. SSH and HTTPS are the same, but an address with an SSH alias, such as `git@github-work:acme/shop.git`, counts as another repository.

When the host refuses your access, the board is gone for you at the next question. Your own tasks stay on your computer.

## Who can do what

Everybody who sees the board can write tasks, change them in the backlog, take one that nobody has, ask somebody to take it, write about it, make projects and say what belongs to them. The rest is up to these:

| What | Who can do it |
|---|---|
| Start, stop and answer the agent of a task, hand the task over | Whoever has the task |
| Take a task from somebody | The lead of its project, the owner of the board |
| Delete a task | Whoever wrote it, the lead of its project, the owner of the board |
| Stop sharing a note | Whoever shared it, the lead of its project, the owner of the board |
| Change the name and the goal of a project, close it, say who leads it | Its lead, the owner of the board |
| Change the name and the owner of the board, delete it | The owner of the board |

Whoever has left the organization, or cannot read the code at the host any more, holds nothing on the board. Anybody can take their tasks. The owner of the board leads their projects. When it is the owner of the board who has left, anybody can take the board over in its settings. A computer that is switched off changes none of this.

The owners of the organization have no rights of their own on a board. They say who is a member and which [rules](rules.md) hold.

## What is where

| Where | What |
|---|---|
| The server of your team | The text of the tasks with its files, their titles, tags and order, who wrote them and who has them, what is said about them, their column and their pull requests; the projects; the notes that somebody has shared; the [comments on specs](comments.md#in-a-team), with what agents answered to them |
| The computer of whoever does a task | The code, the changes, everything else that the agent says, what it costs. Recordings and transcripts are on that of whoever made them |
| The host | The branches and pull requests |

Whoever runs the server can read what is on it.

## What the team agrees on

An owner of the organization can say how work is merged, who looks at it before, and what agents may do and cost. See [Rules](rules.md).

## Without a connection

Your own tasks go on, and are merged. You can write new ones. The others see all of it once you are connected again. Taking and giving tasks needs the server.

## The board in the browser

The page of the organization on the server has the same boards, under **Board**. You can write, take and give tasks and messages there, for example from a phone. Agents start on your own computer: a task that you take there comes to it. Notes are not shown there.

## Its name and its end

The page **Team** in the settings of the workspace has, under **Board**, the name of the board, its owner and who sees it. Whoever shared the board is its owner, and can give it to somebody else. If the owner has left, anybody can press **Take over**.

- **Leave…** ends it for your workspace. Your open tasks stay with all that was done, and are yours alone. On the board they become unassigned, without your changes.
- **Delete…** deletes the board for everybody. Tasks that nobody works on are gone, with what was said about them. Each member keeps the tasks that they work on. Only the owner of the board can do this.

In both cases the notes that others have shared are gone from your computer, and your own stay.

## Several organizations

A computer can join several [organizations](plan.md#connecting-to-a-server), also at different servers: for example the one of your company, and one of an open source project. You work for all of them at the same time, without switching.

**Each workspace belongs to one organization, or only to you.** **Owner**, under **Team** in its settings, shows which one. It decides who can share its board and who sees the comments on its specs.

- What you have is of the first organization that you join. If you join a second one, that stays so.
- With two or more, Wallfacer asks for the **Owner** when you open a new folder.
- The menu of workspaces then has a group for each organization, and **Only you** for the rest.
- If you are [signed in at latere.ai](getting-started.md#signing-in), your organizations there can own a workspace too. They have no boards of a team.
- While a workspace shows a board of the team, it cannot be given to another organization. Press **Leave…** first.

A server is told only of the workspaces of its organization. It does not learn the repositories of another one, or of what is only yours. If a repository is in workspaces of two organizations, both servers know of it, and the comments that you write go to the organization of the workspace in which you write them.

**[Rules](rules.md) follow the repository**, not the workspace. When two organizations have rules for the same repository, those of the one that you joined first hold.

**When you leave one** in **Settings › Organizations**, its workspaces stay with all that is in them. They are only yours then, and their comments go to nobody. If you join it again, they belong to it as before.

**Sync**, on the same page, is for all organizations at once. While it is off, nothing goes to any server, and the rules that are here still hold.

## Workspaces that you show

Before there were boards of a team, a workspace could be shown to the others: they saw the titles and the state of its tasks, and could write about one. If you show one, this goes on. **Share…** takes its place, and **Hide** ends it. No other workspace can be shown.
