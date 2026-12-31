# Workspaces and Git

A workspace holds folders that belong together, and everything Wallfacer knows about them: the board, chats, drawings, the costs. This page explains how to work with several of them, and what Wallfacer does in git.

## Switching

The button at the top of the sidebar names the workspace that you see. Its menu lists all of them, the one you opened last first, with what is going on in each, and opens the one you choose. Type in the field above the list to find one by its name or its folder. The arrow keys go through the list, and Enter opens the marked one.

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
| | **Parallel tasks** | How many tasks can run at the same time. If empty, the number under Settings › Execution applies. |
| | **Folders** | **+** adds a folder, with the folder window or by its path. **×** removes one. The tasks stay, whatever you change. Specs in the app of a removed folder are hidden until you add it again. |
| | **Delete workspace…** | Deletes its tasks, with their working copies and branches, their history, its chats, notes, drawings and [artifacts](artifacts.md) for good, and specs in the app when no other workspace has their folder. The files in its folders stay as they are. |
| **Hooks** | | What runs in every task, such as the installation of packages, your tests, or an agent that looks at the result. See [Hooks](#hooks). |
| | **Start command** | The commands that a [preview](preview.md) of a task runs. |
| **Shipping** | | How a finished task is merged and released. See [Shipping](shipping.md#setup). |
| | **Review** | The [files that a person must review](automation.md#files-that-need-your-review), and whether [commits record who approved them](shipping.md#who-approved-a-change). |
| **Inbox sources** | | Which [issues and errors](inbox.md#issues-and-errors) an agent reads, and whether you are asked before a task is created. |
| **Team** | | To which organization the workspace belongs, sharing the board with it, what the board is called there, and the [rules](rules.md) that hold. The page is there once the computer is [connected to a server](plan.md#connecting-to-a-server), or you are [signed in](getting-started.md#signing-in) and in an organization at latere.ai. See [Team](team.md). |
| **Linear teams** | | The teams whose issues a [new task](board.md#a-task-from-an-issue) can begin with. **All teams** is what counts while none is on. The page is there once [Linear is connected](configuration.md#linear). |
| **Usage** | | What the workspace [has spent](oversight.md#the-workspace). The page is there for the workspace that you have open. |

A workspace marked **No folder** has tasks of an earlier version of Wallfacer, which did not store where their project is. Select it in the menu and add the folder to use it again.

### In the file

Three settings that nearly nobody changes are only in `~/.latere/workspaces.json`, in the entry of the workspace. Change the file while Wallfacer is stopped.

| Name | What it does |
|---|---|
| `max_checks` | How many commands of [hooks](#hooks) can run at the same time. `0` means no limit. Without it, the number of all workspaces applies, which is 2. |
| `max_turns_alone` | How many times in a row a task goes on without you, because another task has written to it or its checks have failed. Then it waits for you. `0` means no limit. Without it, it is 5. See [Messages between tasks](board.md#messages-between-tasks). |
| `notes_hidden` | `true` keeps the [notes](notes.md) from the agents in tasks and chats. |

One that is set is shown under **General**, with **Reset**.

## Hooks

A hook runs at a certain moment of every task, or after a release. It is a command, or an agent with instructions of yours. Before the merge, other agents can also [review](#review) the work.

| Moment | When it runs | Example |
|---|---|---|
| **After checkout** | In each new [working copy](#the-working-copy-of-a-task), before the agent starts | `npm ci` |
| **Agent done** | Each time the agent has finished and the task would wait for you. It does not run while the agent asks you something. | `make test` |
| **Before merging** | When a finished task is about to be merged, on its work together with everything that was merged before it. The work is merged when all hooks have passed. | `make check` |
| **After merging** | When the work of a task has been merged. If it goes into a pull request, this is when that is merged. | `make deploy` |
| **After release** | When you have made a release on the [Shipping page](shipping.md). You have this moment if **Release** is **Tag** there. | `npm publish` |

Press **+** to add one, and a hook to change or delete it. A hook in grey is a suggestion from the files of your repository, such as `npm ci` for a lock file or `make test` for a `Makefile` with that target. Press it to add it. Only the command, or the instructions of the **Agent**, are needed. **More options** has the rest:

| Field | What it does |
|---|---|
| **Name** | What the hook is called, instead of its command or the first line of its instructions. |
| **Working directory** | A folder in the repository in which the command runs, such as `frontend`. |
| **Windows command** | The command on Windows, if it is a different one there. |
| **Watched files** | Files, separated by commas. The hook runs again when one of them has changed. This is only for **After checkout**. |
| **File access** | Whether the agent may change files. This is only for **Agent done**; at the other moments it can only read. |
| **Model** | What the agent runs on. The default is the model of the task. |
| **Environment** | A file with [passwords and keys](#passwords-and-keys) for the command. This is only for **After merging** and **After release**. |
| **Time limit** | After this time the hook is stopped. The default is 15 minutes after checkout and 30 minutes otherwise. |

The hooks of a moment run one after the other. They run only in repositories that the task has changed, except after checkout. After a release they run in the released one.

If the workspace has several folders, choose one under **Repository** to give it hooks of its own. They replace those of the workspace, and **Reset** removes them again.

### After checkout

A working copy has the files that git keeps, and nothing that git ignores, such as installed packages. A hook after checkout adds what your project needs. It runs once in each working copy, and again

- when one of its files under **Watched files** has changed, for example because the agent added a package,
- when the working copy had to be created again.

A [preview](preview.md) of a task needs the same, and starts the app when the hooks have passed. Two run at the same time, unless you have [another number](configuration.md#execution).

If one fails before the agent has started, the task fails with "Hook failed" and the output. Correct the hook and press **Retry**. Later in a task, the agent gets the end of the output and repairs it. If the program is missing, or its time is over, the task fails also later. Its work stays.

What a hook changes in files that git keeps is undone, because it would be part of the work. The history of the task names these files. Only when a preview runs the hooks, the changes stay, because you or the agent may be working in the files at that time. New files stay, unless git ignores them, and become part of the work.

### Agent done

Use this moment for your tests and for whatever the agent should put right before you look at its work. If a hook fails, the agent of the task gets the output and goes on working. When hooks have failed three times in a row, the task waits for you. If the program of a hook is missing, or its time is over, the task waits for you at once. A message of yours lets the agent try three times again.

**An agent** gets the task and the changes and follows your instructions, for example "Check that every new option is documented". What it finds goes to the agent of the task, like the output of a command. If it may change files, it works before the commands, and its changes become part of the work. The agent of the task then tests the work again. So does what a command changes, such as a formatter. The history of the task names the files.

Each hook has a line in the [checks](board.md#checks) of the task. The [automation](automation.md#merge) leaves work alone that a hook has not passed. You can still merge it.

A hook that has passed runs again only when files have changed since, also before merging.

### Before merging

If a hook fails, the agent of the task gets the end of its output and goes on working, and after three attempts the task waits for you. It waits for you at once if the program of a hook is missing, if its time is over, or if the agent finds nothing to change, for example because a server does not answer. What a hook changes in the files is not merged.

An agent looks at the work before the commands run. Meanwhile other tasks are merged.

### Review

Other agents can review the work before it is merged. Under **Review**, choose who does:

| Review | What happens |
|---|---|
| **Off** | Nobody reviews the work. This is the setting at first. |
| **One** | An agent that did not write the change looks at it. |
| **Consensus** | Several reviewers look at it at the same time, and none knows of the others. More than half have to pass it, or all of them with **Unanimous**. |
| **Debate** | A reviewer names problems, the agent that did the work answers, and the reviewer looks at them again. |

A reviewer gets the task, its requirements and the changes, and can read the project and run commands. What it changes is not kept. It passes the work when every requirement is met and it has found no problem.

- **Options** has the model of each reviewer. With **Auto**, one reviewer uses the [default model](configuration.md#models). Of several, each uses another of your connected accounts, as far as there are enough, and the first one another than the agent that did the work.
- A debate goes back and forth once. **Rounds** changes that.
- In a workspace with several folders, a repository can have a choice of its own under **Repository**.

If the work does not pass, its agent gets the problems, puts them right, and the work is reviewed again. After three attempts it waits for you. It also waits when a reviewer could not answer and its vote would have decided. **Merge** on work that did not pass a review merges it: the last word is yours.

To have a waiting task reviewed before you merge it, choose **Review** in its menu. Before the merge, the same work is not reviewed a second time. What was found is in the [checks](board.md#checks) of the task.

A review costs what its agents use, and that is a part of the cost of the task. More reviewers and rounds find more and cost more.

### After merging and after release

Use these moments to deploy, to publish, or to do what follows from a change. The commands run in a new copy of the merged commit, or of the release, and not in your folder. In each repository they run for one merge after the other, in the order of the merges. If a hook fails, those after it do not run.

A failed hook does not undo the merge. The task stays done, its card has the name of the hook, and you get a [notification](configuration.md#notifications) if you have switched them on. Open the task, press the hook under **Checks** to see its output, and press **Rerun**. After a release, you find the output on the Shipping page: press the version under **Releases**.

If Wallfacer was closed while a hook ran, the hook is stopped and does not run again by itself, because a second deployment can do harm.

**New task** starts a task with your instructions, for example "Update the documentation". Its agent also gets the commit that was merged, or the release. When the work of this task is merged, it starts no other task, but the commands run.

#### Passwords and keys

Write them into a file outside of the repository, with one `NAME=value` on each line, and enter its full path under **Environment**. No agent reads what these commands print. In the output that you see, the values from the file and those of variables such as `NPM_TOKEN` are replaced by `•••`. Only exact copies are found, so do not print them on purpose.

### What a hook gets

A command starts in the working copy of the task, or in the copy of what was merged or released, and gets no input. These variables tell it more:

| Variable | Value |
|---|---|
| `WALLFACER_MOMENT` | `made` after checkout, `done` when the agent is done, `landing` before merging, `landed` after merging, or `released` after a release |
| `WALLFACER_TASK` | The ID of the task. It is empty after a release |
| `WALLFACER_FOLDER` | Your folder of the repository, which the command should not change |
| `WALLFACER_BASE` | The commit that the work begins at, so `git diff $WALLFACER_BASE` shows it |
| `WALLFACER_COMMIT` | Before and after merging, the last commit of the work. After a release, its commit |
| `WALLFACER_VERSION` | After a release, its version |

A hook does not get the **Environment** of a [preview](preview.md), nor a port, because an agent reads what a hook prints before the merge. Put what needs them into the start command of the app, for example `npm run migrate && npm start`.

### Hooks in the repository

A repository can have its hooks in a file `wallfacer.yaml` at its root, so that everybody who works on it has the same ones:

```yaml
hooks:
  made:
    - run: npm ci
      again: [package-lock.json]
  done:
    - run: make test
      windows: go test ./...
    - ask: Check that every new option is in the README.
  landing:
    - run: make check
```

`made` is after checkout, `done` when the agent is done, `landing` before merging, `landed` after merging, and `released` after a release. Each hook has a command (`run`) or instructions for an agent (`ask`), and may have these keys:

| Key | Field in the settings |
|---|---|
| `name` | **Name** |
| `within` | **Working directory** |
| `windows` | **Windows command** |
| `again` | **Watched files**, a list |
| `changes` | **File access**: `true` lets the agent change files |
| `model` | **Model** |
| `minutes` | **Time limit** |

A review is an entry `review: one`, `review: consensus` or `review: debate` under `landing`. It can have `reviewers`, a list of models, `all: true` for a consensus, and `rounds` for a debate. If the file has none, the review of the workspace stays, so nobody can switch it off with a change of the file.

The file cannot name an **Environment**, because that is different on each computer. A hook that needs one belongs into your own settings.

**You allow the file before anything in it runs.** The page **Hooks** has a line for it, with **Allow…**. Press it to see every command and instruction in the file, with what has changed since the version that you allowed last.

- **Allow** is for this version of the file, in this folder, on this computer. When the file changes, you are asked again.
- **Ignore** leaves the file out. The hooks of the workspace run instead. You can allow the file later.

Until you have answered, the automation starts no task there, and tasks that need these hooks wait with "Hooks to allow" on their cards. They go on by themselves after your answer. Work is merged without waiting for the hooks after merging, which then run after your answer. A release is not made before. A file with a mistake is **Not valid** and cannot be allowed; its line opens to the reason.

The hooks in the file replace those of the workspace for each moment that it names. An empty list, such as `made: []`, means that nothing runs then. To have different hooks on your computer, press **+** at that moment. **Reset** goes back to the file.

The file counts as it is on the branch that the work is merged into, not as a task has changed it. When a task changes the file, you see this change before the work is merged, and accepting it allows the new version. In a folder without git the file counts as it is in your folder.

You allow the commands, not what they start: `make check` runs the `Makefile` of the task, which its agent can change. If you want to see such changes before they are merged, add the file to [those that a person always looks at](automation.md#files-that-need-your-review).

## Branches

Under the name of the workspace, each git repository has a row with its branch. While your branch and the remote differ, **Sync** stands at its right with the number of commits to get (↓) and to send (↑). One press gets the new commits, puts yours on top and pushes them.

When your commits and those of the remote change the same lines, an agent resolves the conflict:

1. The conflict becomes a task on the [board](board.md), named for example "Sync main with origin/main". The button shows **Resolving** and leads to the task. Your branch and your folder stay as they are meanwhile, and you can go on working or close the page.
2. When the agent is done and your [hooks](#hooks) for **Before merging** pass, the result goes onto your branch and is pushed.
3. The agent may have to change more than the lines in conflict, or be unsure which side is right. The task then waits for you, and the button shows **Review**. Look at the changes and press **Merge**, or reply to the agent.

If you cancel the task, nothing changes and **Sync** is back. You can then resolve the conflict yourself in a terminal.

**Rebase** stands below the branch while the main branch has commits that yours does not have. It puts the commits of your branch on top of the newest main branch.

While you look at Wallfacer, it asks the remote of each repository for new commits every three minutes, whatever host it is on. It never asks for a password: a remote that needs one is left alone, and **Sync** shows what is wrong. On a phone, the button is under **More**, and a dot there shows that there are commits to sync.

A press on the branch opens the list of branches. You can switch to one, type a new name to create one, or open the folder in the file manager.

You can do all of this while tasks are at work, because each has a working copy of its own. Only while a task is being merged in the same repository, you are asked to try again in a moment. A rebase that meets a conflict is undone and changes nothing.

When accepted work cannot go onto a branch, the reason stands below it, and the tasks for this branch wait:

- **Local and remote have diverged.** Both have commits that the other does not have, and Wallfacer does not change yours without asking. **Sync** brings the two together. You can also do it yourself in a terminal; the tasks go on by themselves then.
- **The remote is unreachable.** Wallfacer tries again every 30 seconds, or at once with **Retry**.

The list that opens with a press on the branch also names the tasks that are merged there, in their order.

## The working copy of a task

When a task starts, Wallfacer makes a copy of each repository in a folder of its own under `~/.latere/worktrees/`, on a branch `task/…`. The agent works there. The copy takes little space, because it uses the history of your repository. Your branches and your stash are left as they are. Files that git ignores, such as installed packages, are not in the copy; an agent installs what it needs.

**Merge** brings the work [onto its branch](board.md#merging), and the copy is removed then. Until then it stays, whatever happens. Cancelling a task removes its copy with the changes. Your own uncommitted changes in the folder are left as they are.

After 7 days without use, or when you archive the task, the files of the copy are deleted to free space. The changes are kept, and the files are written again when the task goes on; only what git ignores has to be installed again. A copy stays when it has a file that git ignores and that nothing would write again, such as an `.env`, a key or a database that your folder does not have in the same form. **Settings › This computer** shows what all copies take. **Free space** does this at once, also with such files.

### Folders without git

The task works on a copy of the folder, with a git repository only for keeping track of the changes. **Changes** looks the same, and **Merge** writes the changed files back. If you have changed one of them in the meantime, the agent brings both versions together, and you look at the result and press **Merge** again. There are no branches, and nothing to push.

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
