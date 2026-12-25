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
    Worktree -->|"rebase, then fast-forward"| Main
```

The code is in `internal/runner`: `worktree.go` (create and repair), `commit.go` (commit and merge), `sync.go` (bring a working copy up to date) and `worktree_gc.go` (repair and removal in the background). The git commands themselves are in the shared package `latere.ai/x/pkg/gitutil`.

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

A folder without git, or a repository without a commit, is copied in full. The copy becomes a small git repository of its own, so that changes can be shown and committed in the same way. When the task is done, `rsync` copies the files back and also deletes what the agent deleted. A `.git` in the folder is never touched. Where `rsync` is missing, as on Windows, files that the agent deleted stay in the folder.

The files are copied back over whatever is in the folder at that time. There is no merge, so changes that the user made in the meantime are overwritten.

## Commit Pipeline

`Runner.Commit` brings the work of a task into the user's folders. It runs when the user marks the task as done, when auto-submit does it, and at the end of a run inside the Wallfacer process (see [Agents, Fleets and Harnesses](agent-graph-runtime.md)). The end of an agent's turn alone commits nothing.

```mermaid
flowchart TD
    Check["Check and stage every working copy"] --> Message["An agent writes one commit message"]
    Message --> Commit["Commit in every working copy"]
    Commit --> Rebase["Rebase every task branch onto its target"]
    Rebase -->|conflict| Resolve["An agent resolves it, at most 3 attempts"]
    Resolve --> Rebase
    Rebase -->|all ready| Merge["Fast-forward every target branch"]
    Merge --> Cleanup["Remove the working copies and branches"]
    Cleanup --> Push["Push, if automatic push is on"]
```

The **target branch** is the branch that is checked out in the user's folder. When none is checked out, it is the default branch of `origin`, or `main`.

What always holds:

- **No target moves before all branches are ready.** A conflict in one repository leaves the others as they were. If a merge fails after others went through, the error names the repositories that have the work.
- **One task at a time lands in a repository.** The locks of all its repositories are held from the first rebase to the last merge, and are taken in sorted order so that two tasks cannot block each other.
- **The working copies go last.** They are removed only when every repository has the work.
- **The commit has the user's identity.** The name and address come from the global git configuration, even if the agent set others in the working copy.
- **The user's uncommitted changes are kept.** The merge puts them into git's stash and takes them out again. If they do not fit with what was merged, they stay in the stash, and an error on the timeline of the task says so.
- **The task branch is what gets merged.** If the agent switched to a branch of its own, the task branch is moved to its commit. If the task branch has commits that the agent's branch lacks, the commit fails.

The resulting commits, the commits before them and the diffs of folders without git are stored on the task, because the diff view needs them after the working copies are gone.

A conflict is resolved by an agent that runs in the working copy, in the session of the task. This is a turn of the task, and its tokens are counted under `commit_message`.

### When It Fails

| What failed | The task | The working copies |
|---|---|---|
| The commit message, or a working copy is missing | Waits again | Stay |
| Anything else | Fails | Stay |
| The push | Stays done, with an error on the timeline | Already removed |

A pushed branch is not part of the result: the commits are in the user's folder and can be pushed by hand. Automatic push needs `WALLFACER_AUTO_PUSH` and a remote, and waits until `WALLFACER_AUTO_PUSH_THRESHOLD` commits (1 if unset) are ahead of it.

## Sync

`POST …/tasks/{id}/sync`, with `…` for the [address of the workspace](api-and-transport.md#the-address-of-a-workspace), brings the commits of the target branch into the working copies of a task that waits or has failed. Nothing is merged. [Automation](automation.md) does the same for waiting tasks when auto-sync is on.

The task is in progress for that time. For each repository, `SyncWorktrees` does this:

1. It fetches from `origin`. If that fails, the sync goes on with the commits on this computer.
2. It puts uncommitted changes into git's stash.
3. It rebases the task branch. An agent resolves conflicts, as in the commit pipeline.
4. It takes the changes out of the stash again.

The lock of the repository is held from step 2 to step 4, because its worktrees share one stash and a commit moves its main branch.

Afterwards the task waits again. The timeline has one entry for each repository, also for one that was skipped: a folder without git, a missing copy, or one that cannot be compared with its target.

If the conflict remains after three attempts, or the stashed changes do not fit any more, the task's own agent gets a turn with a prompt about it. The repositories after that one are not synced. Any other error fails the task with the category `sync_error`.

The results of the last test and the last review are dropped when a conflict was resolved, because neither has seen that code. After a rebase without conflicts they stay.

A sync is refused while a rebase, merge, cherry-pick or revert is unfinished in a working copy.

## Repair and Removal

A working copy is removed when its task is committed, cancelled or deleted, and when a retry asks for a fresh start. Processes that still run in it are stopped first. The records of the task stay (see [Data and Storage](data-and-storage.md)).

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

## Sibling Worktree Access

A task can be allowed to read the working copies of other tasks. This is the field `MountWorktrees`, set when the task is created or while it is in the backlog. The agent then gets a second file beside the [board](task-lifecycle.md#board-context), whose path is in `WALLFACER_SIBLING_WORKTREES_JSON`:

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
