# Working Copies and Git

This page says how each task gets a copy of the code to work in, how that work reaches the user's folders, and when the copies are removed. Read it before you change anything that runs git.

A **folder** is a directory of the user that belongs to the workspace. A **working copy** is what a task has in its place, so that several tasks can run at once and the user's files stay as they are until the task is done. For a git repository the working copy is a git worktree: a second checkout of the same repository with its own branch. The code calls all working copies worktrees.

```mermaid
graph LR
    subgraph Main["The user's folder (~/projects/myapp)"]
        MB["branch: main"]
    end
    subgraph Worktree["The working copy (~/.wallfacer/worktrees/&lt;task id&gt;/myapp)"]
        TB["branch: task/a1b2c3d4<br/>the agent runs here"]
    end
    Main -->|"git worktree add"| Worktree
    Worktree -->|"rebase, then move the branch forward"| Main
```

The code is in `internal/runner`: `worktree.go` (create and repair), `line.go` (whose turn it is to land), `landing.go` (one landing), `target.go` (the branch that the work belongs on), `sync.go` (bring a working copy up to date) and `worktree_gc.go` (repair and removal in the background). The git commands are in `internal/pkg/gitbranch` (branches and rebases), `internal/pkg/gitremote` (fetch and push) and the shared package `latere.ai/x/pkg/gitutil`.

## Creating a Working Copy

A run begins with `EnsureTaskWorktrees`. For each folder it creates `~/.wallfacer/worktrees/<task id>/<folder name>` on the branch `task/<first 8 characters of the task id>`. Two folders with the same name get a number, such as `api-2`. The paths and the branch are stored on the task, and later runs use the same copies.

When a stored working copy is not in order, the function repairs it and never replaces it with an empty one:

| What it finds | What it does |
|---|---|
| A usable checkout | Leaves it as it is |
| A folder without its link to the repository | Links it again. The files in it stay |
| No folder, but the branch | Checks the branch out again |
| Neither folder nor branch | Fails, because the work is lost. A task that starts from its first turn gets a new copy |

If one folder fails, the copies that this call created are removed, and the others stay.

### Folders That Are Not Git Repositories

A folder without git, or a repository without a commit, is copied in full by `internal/pkg/foldercopy`. The copy becomes a small git repository of its own, so that changes can be shown and committed in the same way. It remembers what the folder looked like. When the task is done, the files that the agent has changed are written back, and those that it deleted are removed. A `.git` in the folder is never touched.

A file that somebody else has changed in the folder in the meantime is not overwritten. The agent gets the other version of it, which is copied to `.git/theirs/` in the working copy, and brings both together. The task then waits, so that the person looks at the result before it replaces their file.

## The Target Branch

The **target** is the branch that the work of a task goes back onto. It is the branch that was checked out in the user's folder when the working copy was made, and it is stored on the task (`Targets`). A person who checks out another branch later does not redirect the work. A task from a version that did not store it has the branch that is checked out now.

## Commit Pipeline

Accepted work is brought onto its target in a **landing**. The task is `committing` for as long. It gets there when the user marks it as done, when auto-submit does it, and at the end of a run inside the Wallfacer process (see [Agents, Fleets and Harnesses](agent-graph-runtime.md)). The end of an agent's turn alone commits nothing.

One rule holds for every landing: **it waits for no agent and for no person.** It succeeds, or it leaves the line and says why. So one that has a problem does not hold up the others.

### The Line

A landing has its turn when no earlier one shares a repository with it. The work for one repository lands in the order in which it was accepted, and work for other repositories does not wait.

The line is not stored. It is the tasks that are `committing`, sorted by the time that they were accepted (`Landing.AcceptedAt`), and `Runner.KeepLine` puts them in line again when a workspace is opened. Each task stores its place in each repository, which the board shows. Commits are made before the turn comes, because they concern the working copy alone.

A person can take a task out of the line until its work is published, with `POST /api/tasks/{id}/take-out`. It then waits again. Other parts of the server that must not run while a branch moves, such as a release, take a repository with `Runner.HoldRepository`.

### One Landing

```mermaid
flowchart TD
    Commit["Commit in every working copy"] --> Turn["Wait for the turn"]
    Turn --> Base["Fetch, and find the base"]
    Base --> Rebase["Rebase the task branches onto it"]
    Rebase --> Check["Run the check on the result"]
    Check --> Publish["Push"]
    Publish -->|"the remote has moved, at most 3 tries"| Base
    Publish --> Here["Move the branch of the user's folder"]
    Here --> Cleanup["Remove the working copies and branches"]
```

| Step | What it does | When it cannot |
|---|---|---|
| `commit` | An agent writes one message for all repositories, and the changes are committed with it. The name and address are those of the user's git configuration, even if the agent set others | A person writes the message |
| `base` | Fetches, if work is published, and chooses the commit to build on | The line of the repository stops, see below |
| `rebase` | Puts the task branch onto the base, in the working copy | The agent gets a message with the files in conflict and what came in |
| `check` | Runs the command of the workspace, if there is one, on exactly what will be published | The agent gets a message with the end of the output |
| `publish` | One function for each way in `publishers`. By a push it is `git push origin <commit>:<target>`, see [By a Pull Request](#by-a-pull-request) for the other two | The remote has moved: `base` again. It refuses for another reason: a person |
| `here` | Moves the branch of the user's folder forward, or writes the files back to a folder without git | See [The User's Folder](#the-users-folder) |

The first four steps are done for all repositories before the first one is published, because there is no way to push to two places at once. After that each repository goes its own way, and one that has the work keeps it whatever happens to the next.

How work lands and the check are chosen for the workspace, and a repository can differ. `Workspace.ShippingFor` answers which choice holds for a folder. A repository without a remote named `origin` always lands on this computer.

Each step begins by asking git what is there and not what was stored, so a landing that was interrupted starts again from the first step. `Landing.In` keeps the commits that are about to be published. If the target has them after a restart, the push had arrived.

### By a Pull Request

`publish` pushes the branch of the task and opens the pull request, or updates it. That is the end of the landing: the task leaves the line, waits, and holds up nobody while the host decides.

When the pull request was merged or closed, the task enters the line once more, and that landing begins by asking the host (`askHost`):

- **Merged with all of the work**: the commit that the host has made of it counts as published, and only the user's folder is still to be moved.
- **Merged without the last commits**: the task goes to its person. Accepted again, what is left is put on the target and gets a pull request of its own.
- **Closed**: the task goes to its person.

A branch that was pushed is never rewritten, so that no push overwrites a commit of others and a review keeps its place. What is new on the target is therefore merged into it (`grow`) and not rebased. If the agent has rewritten its commits, they replace the earlier ones as a commit on top.

[Shipping and GitHub](shipping.md) describes who notices that a pull request has ended, and the ones that merge themselves.

### The Base

| The user's branch, compared with the remote's | The work is put on |
|---|---|
| Work lands on this computer | The user's branch. The remote is not asked |
| Equal or behind | The remote's |
| Ahead | The user's. Its commits are pushed along with the work |
| Both have commits of their own | Nothing |

In the last case the line of this repository stops, because only a person may rewrite their commits. The same happens when the remote does not answer. The tasks keep their places. `GET /api/git/line-questions` has the reason and `POST` to the same address settles it: it puts the user's commits on top of the remote's, or asks the remote again. A person can also bring the two together by hand. Every 30 seconds the server looks whether that has happened, and asks a silent remote once more.

### When Work Does Not Land

Accepted work never fails. What stops it goes to whoever can do something about it:

- **To the agent of the task**, as a [message](task-lifecycle.md#messages): a conflict, a failed check, or a branch that the agent has left. The task is in progress again, for an ordinary turn. After it, the task takes its old place in the line. After three such turns it goes to its person.
- **To the person**: everything else. The task waits, and `Landing.Stop` has the kind of problem, a sentence and what git or the command said. When they accept it again, they can give a commit message along.

The working copies and the branch stay until every target has the work.

### The User's Folder

Uncommitted changes are never touched. There is no stash and no checkout. `gitbranch.Forward` moves the target like this:

- If the target is checked out, git moves it and changes only the files that the work has changed. If one of them has uncommitted changes, git refuses.
- If it is not checked out, only the branch moves, and only from the commit where it was found.

If git refuses and the work was pushed, the task is done and its timeline says that the branch on this computer stayed behind. If the work lands on this computer, the task goes to its person with the names of the files. This is found out for all repositories before the first one is published.

The commits, the commits before them and the diffs of folders without git are stored on the task, because the diff view needs them after the working copies are gone.

### What a Test Has Seen

`Tested` has, for each repository, the commit that the work was built on when it was tested, and how many commits of others it was put on since. The console says so beside the result. The number says how much the test did not see; it does not keep the work from landing. A check does, because it runs on the result.

## Sync

`POST …/tasks/{id}/sync`, with `…` for the [address of the workspace](api-and-transport.md#the-address-of-a-workspace), brings the commits of the target branch into the working copies of a task that waits or has failed. Nothing is merged. [Automation](automation.md) does the same for waiting tasks when auto-sync is on.

The task is in progress for that time. `SyncWorktrees` uses the parts of a landing: for each repository it finds the [base](#the-base) and rebases the task branch onto it. Uncommitted changes in the working copy are in a commit of their own meanwhile, so that they move along. If the remote cannot be fetched, the sync goes on with the commits on this computer.

Afterwards the task waits again. The timeline has one entry for each repository, also for one that was skipped: a folder without git, a missing copy, or one whose user's branch and remote have both gone on.

A conflict goes to the task's agent as a message, as in a landing. The repositories after that one are not synced. Any other error fails the task with the category `sync_error`.

The results of the last test and the last review are dropped when there was a conflict, because neither has seen its resolution. After a rebase without conflicts they stay, and the test counts what came in.

A sync is refused while a rebase, merge, cherry-pick or revert is unfinished in a working copy.

## Repair and Removal

A working copy is removed when its task has landed, was cancelled or deleted, and when a retry asks for a fresh start. Processes that still run in it are stopped first. The folders beside it go with it: [`.task`](task-lifecycle.md#the-folder-of-a-task) and the records of a [review](automation.md#review). The records of the task stay (see [Data and Storage](data-and-storage.md)).

Two background jobs cover what a crash or a stray command leaves behind.

**The health watcher** runs at start and every 2 minutes. It repairs damaged working copies of tasks that are in progress, waiting or committing, in every open workspace, and notes it on the timeline. If the work cannot be found, it changes nothing, and the next run or commit of the task fails with the reason.

**The collection** removes working copies that nobody needs. It runs when a workspace is opened or deleted, and once a day. `WALLFACER_WORKTREE_GC_INTERVAL` sets another interval, such as `6h`.

| Task | Its working copies and branches |
|---|---|
| Cancelled or deleted | Removed |
| Done, and the work is on another branch, on a remote, or copied back | Removed |
| Done, with work that is nowhere else | Kept, with a warning in the log |
| Any other status, archived or not | Kept |
| Of a workspace that is not open | Kept |

Creating, repairing and removing all hold `worktreeMu`, and the collection reads the task under that lock. A task that starts again at that moment keeps its copies.

## Going On After a Landing

When a person writes to a task that is done, `EnsureTaskWorktrees` makes new working copies at the same paths. They begin at the stored target, whatever is checked out in the folder. Of the target here and on the remote, the one counts whose history has the work that landed, and the remote comes first when work lands there. The host may have merged a pull request that this computer does not have yet. If neither has the work, it is the target here, and if that is gone, the branch that is checked out. The branch is `task/<first 8 characters of the task id>-<n>`, with 2 for the second time, because the host may know the first one by a pull request that is merged.

The commits of each landing are in `Merges`. `CommitHashes` has the last commit of each repository; one that got nothing new in the last landing keeps the commit of an earlier one.

## Sibling Worktree Access

A task can be allowed to read the working copies of other tasks. This is the field `MountWorktrees`, set when the task is created or while it is in the backlog. The agent then gets a second file beside the [board](task-lifecycle.md#the-board), whose path is in `WALLFACER_SIBLING_WORKTREES_JSON`:

```json
{
  "abcd1234": {
    "/Users/me/projects/myapp": "/Users/me/.wallfacer/worktrees/<task id>/myapp"
  }
}
```

It lists the tasks that share a folder with this one and wait or have failed, and those that are done while their copies still exist. A task in progress is left out, because its files change all the time. Nothing prevents the agent from writing to these paths. It is only told that they exist.

## The Diff of a Task

`GET …/tasks/{id}/diff` compares each working copy with the commit it began from, including files that git does not track yet. When the copy is gone, it uses the commits stored on the task. The answer also says how many commits each repository is behind its target.

The diff is kept in memory: without a limit of time for tasks that are done, cancelled or archived, and for 10 seconds for others. The diff of a task in progress is computed for each request.

## Git Commands for the User's Folders

The console can fetch, rebase, push, switch and create branches in a folder of the workspace. The routes are under `…/git/`, the code in `internal/handler/git.go`.

Everything that moves the checked-out branch (sync, rebase, switch, create) is refused with 409 in two cases:

- An unfinished rebase, merge, cherry-pick or revert is in the folder.
- A task depends on the folder: it is in progress, waiting or committing, or it has failed and its working copy exists. The answer lists these tasks. The target branch would otherwise change under them.

A rebase that fails is undone. A push has neither check.

## See Also

- [Task Lifecycle](task-lifecycle.md): what happens before and after a commit
- [Automation](automation.md): automatic sync, test and submit
- [Workspaces and Configuration](workspaces-and-config.md): how folders are chosen
