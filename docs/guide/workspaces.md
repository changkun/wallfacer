# Workspaces and Git

A workspace holds folders that belong together, and everything Wallfacer knows about them: the board, chats, drawings, the costs. This page explains how to work with several of them, and what Wallfacer does in git.

## Switching

The button at the top of the navigation names the workspace that you see. Its menu lists all of them, the one you opened last first, with what is going on in each, and opens the one you choose. Type in the field above the list to find one by its name or its folder. The arrow keys go through the list, and Enter opens the marked one.

Everything goes on in the other one: its tasks, its [routines](routines.md), the answer of its chat, and its [automation](automation.md) as far as its switches are on. The dot on the button shows whether the page reaches Wallfacer. If your computer has joined [several organizations](team.md#several-organizations), the list has a group for each of them.

Two tabs of the browser can show two workspaces. The address of the page contains the workspace, so a link or a bookmark opens the right one. Without it, the console begins with the workspace that you opened last.

If a workspace is deleted while another tab shows it, that tab says so and goes to the next one.

## Setting one up

**Open folder…** in the menu opens the folder window of your system. The folder you choose is opened at once. If there is a workspace with this folder alone, you get that one, and otherwise a new one with the name of the folder. You can also type the path into the field of the menu, such as `~/projects/my-app`, and press Enter.

The folder window opens on the computer where Wallfacer runs. It is not available on Windows, on Linux without `zenity`, or when the console is open on another computer. The menu then has no **Open folder…**: type the path into its field.

A project with several folders gets the others in the settings of the workspace. You can change its name there as well. A folder can belong to several workspaces, and each of them has a board of its own.

For several goals in the same folders, one workspace with several [projects](projects.md) is usually better than several workspaces: its tasks know when they change the same file, and one line of work goes to the branch.

## Changing one

The settings of a workspace are pages of **Settings**, in a group with its name. The gear beside a workspace in the menu opens them, also for one that you do not have open. Every change is saved at once.

| Page | Setting | What it does |
|---|---|---|
| **General** | **Name** | What the workspace is called. |
| | **Specs** | [Where the specs are](plan.md#where-specs-are): in the app, or in a folder of the repository. |
| | **Parallel tasks** | How many tasks can run at the same time. If empty, the default under Settings › Execution applies. |
| | **Parallel tests** | The same for tests. |
| | **Turns without you before a pause** | How many times in a row tasks can message each other without you. Then the task waits for you. The default is 5; 0 means no limit. See [Messages between tasks](board.md#messages-between-tasks). |
| | **Share notes with agents** | Whether agents in tasks and chats can read its [notes](notes.md). |
| | **Folders** | **+** adds a folder, with the folder window or by its path. **×** removes one. The tasks stay, whatever you change. Specs in the app of a removed folder are hidden until you add it again. |
| | **Delete workspace…** | Deletes its tasks, with their working copies and branches, their history, its chats, notes, drawings and [pages](files.md#pages) for good, and specs in the app when no other workspace has their folder. The files in its folders stay as they are. |
| **Hooks** | | Commands that must pass before a finished task is merged. See [Hooks](#hooks). |
| | **Start command** | The commands that a [preview](preview.md) of a task runs. |
| **Shipping** | | How a finished task is merged and released. See [Shipping](shipping.md#setup). |
| | **Review** | The [files that a person must review](automation.md#files-that-a-person-always-looks-at), and whether [commits record who approved them](shipping.md#who-accepted-a-change). |
| **Team** | | To which organization the workspace belongs, sharing the board with it, what the board is called there, and the [rules](rules.md) that hold. The page is there once the computer is [connected to a server](plan.md#connecting-to-a-server). See [Team](team.md). |
| **Linear teams** | | The teams whose issues a [new task](board.md#a-task-from-an-issue) can begin with. **All teams** is what counts while none is on. The page is there once [Linear is connected](configuration.md#linear). |
| **Analytics** | | What the workspace [has spent](oversight.md#the-workspace). The page is there for the workspace that you have open. |

A workspace marked **No folder** has tasks of an earlier version of Wallfacer, which did not store where their project is. Select it in the menu and add the folder to use it again.

## Hooks

A hook is a command that Wallfacer runs at a certain moment of every task, such as `make check` or `npm test`. The hooks under **Before merging** run when a finished task is about to be merged, on its work together with everything that was merged before it. The work is merged when all of them have passed.

Press **+** to add one, and a hook to change or delete it. Only the command is needed. **More options** has the rest:

| Field | What it does |
|---|---|
| **Name** | What the hook is called in the settings, instead of its command. |
| **Working directory** | A folder in the repository in which the command runs, such as `frontend`. |
| **Windows command** | The command on Windows, if it is a different one there. |
| **Time limit** | After this time the command is stopped. |

They run one after the other. If one fails, the agent of the task gets the end of its output and goes on working, and after three attempts the task waits for you. If the program of a hook is missing, or its time is over, the task waits for you at once.

If the workspace has several folders, choose one under **Repository** to give it hooks of its own. They replace those of the workspace, and **Reset** removes them again.

A hook starts in the working copy of the task and gets no input. What it changes in the files is not merged. These variables tell it more:

| Variable | Value |
|---|---|
| `WALLFACER_MOMENT` | `landing` |
| `WALLFACER_TASK` | The ID of the task |
| `WALLFACER_FOLDER` | Your folder of the repository, which the command should not change |
| `WALLFACER_COMMIT` | The last commit of the work |
| `WALLFACER_BASE` | The commit that the work was put on, so `git diff $WALLFACER_BASE` shows it |

## Branches

Under the name of the workspace, each git repository has a row with its branch. While there is something to do, buttons with the number of commits stand below it:

| Button | What it does |
|---|---|
| **Pull** | Gets the new commits of the remote branch and puts yours on top. |
| **Push** | Sends your commits to the remote branch. |
| **Rebase** | Puts the commits of your branch on top of the newest main branch. It is there while the main branch has commits that yours does not have. |

A press on the branch opens the list of branches. You can switch to one, type a new name to create one, or open the folder in the file manager.

You can do all of this while tasks are at work, because each has a working copy of its own. Only while a task is being merged in the same repository, you are asked to try again in a moment. A rebase that meets a conflict is undone and changes nothing.

When accepted work cannot go onto a branch, the reason stands below it, and the tasks for this branch wait:

- **Local and remote have diverged.** Both have commits that the other does not have, and Wallfacer does not change yours without asking. **Rebase local commits** puts them on top of those of the remote. You can also do it yourself in a terminal; the tasks go on by themselves then.
- **The remote is unreachable.** Wallfacer tries again every 30 seconds, or at once with **Retry**.

The list that opens with a press on the branch also names the tasks that are merged there, in their order.

## The working copy of a task

When a task starts, Wallfacer makes a copy of each repository in a folder of its own under `~/.wallfacer/worktrees/`, on a branch `task/…`. The agent works there. The copy takes little space, because it uses the history of your repository. Your branches and your stash are left as they are. Files that git ignores, such as installed packages, are not in the copy; an agent installs what it needs.

**Accept** has the work [merged](board.md#merging), and the copy is removed then. Until then it stays, whatever happens. Cancelling a task removes its copy with the changes. Your own uncommitted changes in the folder are left as they are.

After 7 days without use, or when you archive the task, the files of the copy are deleted to free space. The changes are kept, and the files are written again when the task goes on; only what git ignores has to be installed again. **Settings › Storage** shows what each task takes, and **Free space** does this at once.

### Folders without git

The task works on a copy of the folder, with a git repository only for keeping track of the changes. **Changes** looks the same, and **Accept** writes the changed files back. If you have changed one of them in the meantime, the agent brings both versions together, and you look at the result and press **Accept** again. There are no branches, and nothing to push.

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
