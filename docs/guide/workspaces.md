# Workspaces and Git

A workspace holds the folders that belong to one project, and everything Wallfacer knows about it: the board, chats, the whiteboard, the costs. This page explains how to work with several of them, and what Wallfacer does in git.

## Switching

The button at the top of the navigation names the workspace that you see. Its menu lists all of them, the one you opened last first, with what is going on in each, and opens the one you choose. Type in the field above the list to find one by its name or its folder. The arrow keys go through the list, and Enter opens the marked one.

Everything goes on in the other one: its tasks, its [routines](routines.md), the answer of its chat, and its [automation](automation.md) as far as its switches are on. The dot on the button shows the connection to the server.

Two tabs of the browser can show two workspaces. The address of the page contains the workspace, so a link or a bookmark opens the right one. Without it, the console begins with the workspace that you opened last.

If a workspace is deleted while another tab shows it, that tab says so and goes to the next one.

## Setting one up

**Open a folder…** in the menu opens the folder window of your system. The folder you choose is opened at once. If there is a workspace with this folder alone, you get that one, and otherwise a new one with the name of the folder. You can also type the path into the field of the menu, such as `~/projects/my-app`, and press Enter.

The folder window opens on the computer where Wallfacer runs. It is not available on Windows, on Linux without `zenity`, or when the console is open on another computer. The menu then asks for the path.

A project with several folders gets the others in the settings of the workspace. You can change its name there as well. A folder can belong to several workspaces, and each of them has a board of its own.

## Changing one

The gear beside a workspace in the menu opens its settings. Every change is saved at once.

| Setting | What it does |
|---|---|
| **Name** | What the workspace is called. |
| **Tasks at the same time** | How many tasks may run here. Without a number, the one under Settings › Execution holds. |
| **Tests at the same time** | The same for tests. |
| **Turns without you** | How often in a row a task goes on because another task has written to it. Then it waits for you. Without a number it is 5; 0 is no limit. See [Messages between tasks](board.md#messages-between-tasks). |
| **Agents know the notes** | Whether the agents of its tasks and chats are told where its [notes](notes.md) are. |
| **Show it to …** | Whether the members of your organization who can read its repositories see what goes on here. It is there once the computer is [connected to a server](plan.md#connecting-to-a-server), and off at first. See [Showing it to others](#showing-it-to-others). |
| **Folders** | Add folders, with the folder window or by their path, or remove them. The tasks stay, whatever you change. |
| **How the app starts** | The commands that a [preview](preview.md) of a task runs. |
| **Shipping** | How accepted work gets onto its branch and to the people who use it. See [Shipping](shipping.md). |
| **Delete the workspace…** | Deletes its tasks, with their working copies and branches, their history, its chats and its notes for good. The files in its folders stay as they are. |

A workspace that says **needs a folder** was found in the stored data of an older version, without knowing where its project is now. Open its settings and add the folder to use it again.

## Showing it to others

People who are connected to the same [Wallfacer server](plan.md#connecting-to-a-server) can see what the others work on. Each decides this for each workspace: in its settings, switch **Show it to …** on.

Only members who can read all of its repositories at their host, such as GitHub, see the workspace. The others do not see it and are not told of it, and this includes the owners of the organization. If you do not see a workspace that you expect:

- Each of its repositories has to be in a workspace of your own. Wallfacer asks the host about those, with your git credentials, when it connects and once an hour. If `git fetch` works in the folder, the host lets you read it.
- Your computer has to be connected to the server, or was in the last 24 hours.
- The folders of both of you need the same address of the repository. SSH and HTTPS are the same, but an address with an SSH alias, such as `git@github-work:acme/shop.git`, counts as another repository.
- A workspace with a folder that has no address at a host is seen by nobody but its owner.

The server then has the workspace on the page of the organization, under **Board**. That page has the columns of your own board, with the tasks of everybody who shows theirs, and changes as the work does. It can be narrowed to one person or one workspace.

| Others see | They do not see |
|---|---|
| The name of the workspace | Its folders |
| The title of each task. One without a title is called "Untitled task" | Its prompt, what the agent writes, its results and changes |
| Its column, since when it is there, and that it waits for you | Why it waits |
| The addresses of its pull requests | Its branches and its costs |
| What the members [say about a task](#writing-about-a-task) | What you write to the agent |

They cannot start, stop or change your tasks, but they can write to you about one. Archived tasks and routines are left out, and finished work stays for seven days.

The server keeps none of it. When you switch it off, or your computer is not connected, your work is gone from the page, which then says that your computer is not connected. When the computer works for another organization later, you decide again.

The organization can also propose [how its work ships](shipping.md#how-an-organization-ships). You are asked in the workspaces that you show.

### Writing about a task

A press on the title of a task on that page opens it. What the members have said about it is there, with a field to write to the person it belongs to. Everybody in the organization can read it.

When somebody has written about a task of yours, its card says so, it is among what [waits for you](schedule.md#what-else-needs-you), and you are told if [Work needs you](configuration.md#notifications-tab) is on. Open the task to read and answer it under **What others say**. You can also answer on the page of the organization, for example from a phone.

The agent does not get these messages. **Pass on to the agent** puts one into the field for your next message to the agent, where you can change it before you send it.

The messages are kept with the task on your computer, the last 50 for each task. A message arrives only while the computer that shows the task is connected. If it does not arrive, the page says so and keeps the text in the field.

## Branches

Under the name of the workspace, each git repository has a row with its branch and with how many commits it is ahead of the remote (↑) or behind it (↓). What evens it out stands beside it:

| Button | What it does |
|---|---|
| **Pull** | Gets the commits of the remote branch and puts yours on top. |
| **Push** | Sends your commits to the remote branch. |
| **Rebase** | Puts the commits of your branch on top of the newest main branch. |

A press on the branch opens the list of branches. You can switch to one, type a new name to create one, or open the folder in the file manager.

While tasks have working copies here, pulling, rebasing and changing the branch are refused, because the tasks were started from what is there now. The message names the tasks. A rebase that meets a conflict is undone and changes nothing.

When accepted work cannot go onto a branch, the reason stands below it, and the tasks for this branch wait:

- **It has commits here that are not on the remote, which has others.** Wallfacer does not change your commits without asking. **Rebase my commits** puts them on top of those of the remote. You can also do it yourself in a terminal; the tasks go on by themselves then.
- **The remote does not answer.** It is asked again every 30 seconds, or at once with **Ask again**.

The list that opens with a press on the branch also names the tasks that land there, in their order.

## The working copy of a task

When a task starts, Wallfacer makes a branch `task/…` for it in each repository, and checks it out in a folder of its own under `~/.wallfacer/worktrees/`. The agent works there. Files that git ignores, such as installed packages, are not in the copy; an agent installs what it needs.

**Done** has the work [land](board.md#landing), and the copy is removed when it has. Until then it stays, whatever happens. Cancelling a task removes its copy with the changes. Your own uncommitted changes in the folder are left as they are.

Copies that are no longer needed are cleaned up once a day (`WALLFACER_WORKTREE_GC_INTERVAL`), and one that has disappeared while its task still needs it is restored.

### Folders without git

The task works on a copy of the folder, with a git repository only for keeping track of the changes. **Changes** looks the same, and **Done** writes the changed files back. If you have changed one of them in the meantime, the agent brings both versions together, and you look at the result and press **Done** again. There are no branches, and nothing to push.

## The terminal

`` Ctrl+` `` opens a terminal under the page, in the first folder of the workspace. It runs on the computer where Wallfacer runs, with your shell; on Windows this is PowerShell. If you prefer another one, set the environment variable `SHELL` to its path before you start Wallfacer.

The panel can hold several shells, each in a tab, and you can move it to another edge of the window. A shell goes on while you look at another workspace. It ends with the tab of the browser, or when you close it, and with it everything that runs in it; an editor or another program with a window of its own stays open.

`WALLFACER_TERMINAL_ENABLED=false` in the [settings file](configuration.md#environment-variables) switches the terminal off.

## See also

- [Board](board.md): what you can do with a task
- [Preview](preview.md): run the app from the working copy of a task
- [Shipping](shipping.md): pushes, pull requests and releases
- [Configuration](configuration.md): limits and variables
- [Git operations](../internals/git-worktrees.md): branches, commits and conflicts in detail
