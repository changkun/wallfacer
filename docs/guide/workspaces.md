# Workspaces and Git

A workspace holds folders that belong together, and everything Wallfacer knows about them: the board, chats, drawings, the costs. This page explains how to work with several of them, and what Wallfacer does in git.

## Switching

The button at the top of the navigation names the workspace that you see. Its menu lists all of them, the one you opened last first, with what is going on in each, and opens the one you choose. Type in the field above the list to find one by its name or its folder. The arrow keys go through the list, and Enter opens the marked one.

Everything goes on in the other one: its tasks, its [routines](routines.md), the answer of its chat, and its [automation](automation.md) as far as its switches are on. The dot on the button shows whether the page reaches Wallfacer. If your computer has joined [several organizations](team.md#several-organizations), the list has a group for each of them.

Two tabs of the browser can show two workspaces. The address of the page contains the workspace, so a link or a bookmark opens the right one. Without it, the console begins with the workspace that you opened last.

If a workspace is deleted while another tab shows it, that tab says so and goes to the next one.

## Setting one up

**Open a folder…** in the menu opens the folder window of your system. The folder you choose is opened at once. If there is a workspace with this folder alone, you get that one, and otherwise a new one with the name of the folder. You can also type the path into the field of the menu, such as `~/projects/my-app`, and press Enter.

The folder window opens on the computer where Wallfacer runs. It is not available on Windows, on Linux without `zenity`, or when the console is open on another computer. The menu then asks for the path.

A project with several folders gets the others in the settings of the workspace. You can change its name there as well. A folder can belong to several workspaces, and each of them has a board of its own.

For several goals in the same folders, one workspace with several [projects](projects.md) is usually better than several workspaces: its tasks know when they change the same file, and one line of work lands on the branch.

## Changing one

The gear beside a workspace in the menu opens its settings. Every change is saved at once.

| Setting | What it does |
|---|---|
| **Name** | What the workspace is called. |
| **Tasks at the same time** | How many tasks may run here. Without a number, the one under Settings › Execution holds. |
| **Tests at the same time** | The same for tests. |
| **Turns without you** | How often in a row a task goes on because another task has written to it. Then it waits for you. Without a number it is 5; 0 is no limit. See [Messages between tasks](board.md#messages-between-tasks). |
| **Agents know the notes** | Whether the agents of its tasks and chats are told where its [notes](notes.md) are. |
| **Team** | To which organization the workspace belongs, sharing the board with it, and what the board is called there. It is there once the computer is [connected to a server](plan.md#connecting-to-a-server). See [Team](team.md). |
| **Folders** | Add folders, with the folder window or by their path, or remove them. The tasks stay, whatever you change. |
| **How the app starts** | The commands that a [preview](preview.md) of a task runs. |
| **Shipping** | How a finished task is checked, merged and released. See [Shipping](shipping.md#setup). |
| **Teams in Linear** | The teams whose issues a [new task](board.md#a-task-from-an-issue) can begin with. While none is on, those of all your teams are offered. It is there once [Linear is connected](configuration.md#linear). |
| **Delete the workspace…** | Deletes its tasks, with their working copies and branches, their history, its chats, notes, drawings and [pages](files.md#pages) for good. The files in its folders stay as they are. |

A workspace that says **needs a folder** has tasks of an earlier version of Wallfacer, which did not store where their project is. Open its settings and add the folder to use it again.

## Branches

Under the name of the workspace, each git repository has a row with its branch. While there is something to do, buttons with the number of commits stand below it:

| Button | What it does |
|---|---|
| **Pull** | Gets the new commits of the remote branch and puts yours on top. |
| **Push** | Sends your commits to the remote branch. |
| **Rebase** | Puts the commits of your branch on top of the newest main branch. It is there while the main branch has commits that yours does not have. |

A press on the branch opens the list of branches. You can switch to one, type a new name to create one, or open the folder in the file manager.

You can do all of this while tasks are at work, because each has a working copy of its own. Only while the work of a task lands in the same repository, you are asked to try again in a moment. A rebase that meets a conflict is undone and changes nothing.

When accepted work cannot go onto a branch, the reason stands below it, and the tasks for this branch wait:

- **It has commits here that are not on the remote, which has others.** Wallfacer does not change your commits without asking. **Rebase my commits** puts them on top of those of the remote. You can also do it yourself in a terminal; the tasks go on by themselves then.
- **The remote does not answer.** It is asked again every 30 seconds, or at once with **Ask again**.

The list that opens with a press on the branch also names the tasks that land there, in their order.

## The working copy of a task

When a task starts, Wallfacer makes a copy of each repository in a folder of its own under `~/.wallfacer/worktrees/`, on a branch `task/…`. The agent works there. The copy takes little space, because it uses the history of your repository. Your branches and your stash are left as they are. Files that git ignores, such as installed packages, are not in the copy; an agent installs what it needs.

**Done** has the work [land](board.md#landing), and the copy is removed when it has. Until then it stays, whatever happens. Cancelling a task removes its copy with the changes. Your own uncommitted changes in the folder are left as they are.

After 7 days without use, or when you archive the task, the files of the copy are deleted to free space. The changes are kept, and the files are written again when the task goes on; only what git ignores has to be installed again. **Settings › Storage** shows what each task takes, and **Free space** does this at once.

### Folders without git

The task works on a copy of the folder, with a git repository only for keeping track of the changes. **Changes** looks the same, and **Done** writes the changed files back. If you have changed one of them in the meantime, the agent brings both versions together, and you look at the result and press **Done** again. There are no branches, and nothing to push.

## The terminal

`` Ctrl+` `` opens a terminal under the page, in the first folder of the workspace. It runs on the computer where Wallfacer runs, with your shell; on Windows this is PowerShell. If you prefer another one, set the environment variable `SHELL` to its path before you start Wallfacer.

The panel can hold several shells, each in a tab. In a workspace with several folders, **New shell** asks in which one, and the tabs name it. You can move the panel to another edge of the window. Pull its edge with the mouse or a finger to change its size, or go to the edge with `Tab` and use the arrow keys. A shell goes on while you look at another workspace. It ends with the tab of the browser, or when you close it, and with it everything that runs in it; an editor or another program with a window of its own stays open.

`WALLFACER_TERMINAL_ENABLED=false` in the [settings file](configuration.md#environment-variables) switches the terminal off.

## See also

- [Projects](projects.md): several goals in one workspace
- [Board](board.md): what you can do with a task
- [Preview](preview.md): run the app from the working copy of a task
- [Shipping](shipping.md): pushes, pull requests and releases
- [Configuration](configuration.md): limits and variables
- [Git operations](../internals/git-worktrees.md): branches, commits and conflicts in detail
