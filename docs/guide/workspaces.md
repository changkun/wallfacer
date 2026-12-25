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
| **Folders** | Add folders, with the folder window or by their path, or remove them. The tasks stay, whatever you change. |
| **Shipping** | How accepted work gets onto its branch and to the people who use it. See [How work lands](#how-work-lands). |
| **Delete the workspace…** | Deletes its tasks, with their working copies and branches, their history and its chats for good. The files in its folders stay as they are. |

A workspace that says **needs a folder** was found in the stored data of an older version, without knowing where its project is now. Open its settings and add the folder to use it again.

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

## How work lands

**Shipping**, in the settings of the workspace, says how work gets from a task to its branch. It is a sentence that you change by pressing its words:

| Work lands | What happens with accepted work |
|---|---|
| **on this computer** | It goes onto your branch, and nothing is sent anywhere. This is the default. |
| **by a push** | Wallfacer gets the newest commits of the remote, puts the work on top and pushes it. Your branch follows. Commits of yours that are not on the remote yet are pushed along. |

A push is never forced. If somebody else pushed in the same moment, the work is put on top of theirs and pushed again.

The field after it takes a command that has to pass before anything lands, for example `make check`. The choice holds for all repositories of the workspace, and a single one can have its own. A repository without a remote always lands on this computer.

## The working copy of a task

When a task starts, Wallfacer makes a branch `task/…` for it in each repository, and checks it out in a folder of its own under `~/.wallfacer/worktrees/`. The agent works there. Files that git ignores, such as installed packages, are not in the copy; an agent installs what it needs.

**Done** has the work [land](board.md#landing), and the copy is removed when it has. Until then it stays, whatever happens. Cancelling a task removes its copy with the changes. Your own uncommitted changes in the folder are left as they are.

Copies that are no longer needed are cleaned up once a day (`WALLFACER_WORKTREE_GC_INTERVAL`), and one that has disappeared while its task still needs it is restored.

### Folders without git

The task works on a copy of the folder, with a git repository only for keeping track of the changes. **Changes** looks the same, and **Done** writes the changed files back. If you have changed one of them in the meantime, the agent brings both versions together, and you look at the result and press **Done** again. There are no branches, and nothing to push.

## GitHub

With a connection to GitHub, a task can open a pull request, show its state and comment on it. Connect your account once, under Settings › GitHub, and choose the repositories there. [Configuration](configuration.md#github-tab) has the steps.

The open task then shows its **pull request** and can open one, with the title of the task and its commit message as text. Wallfacer does not push the branch of a task. Do that first, from the folder of the project:

```bash
git push origin task/1a2b3c4d
```

The name of the branch stands at the top of the open task.

## See also

- [Board](board.md): what you can do with a task
- [Configuration](configuration.md): limits and variables
- [Git operations](../internals/git-worktrees.md): branches, commits and conflicts in detail
