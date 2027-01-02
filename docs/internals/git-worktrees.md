# Working Copies and Git

This page says how each task gets a copy of the code to work in, how that work reaches the user's folders, and when the copies are removed. Read it before you change anything that runs git.

A **folder** is a directory of the user that belongs to the workspace. A **working copy** is what a task has in its place, so that several tasks can run at once and the user's files stay as they are until the task is done. For a git repository the working copy is a repository of its own that borrows the commits of the user's. Many names in the code, and the folder on the disk, still say worktree, which is what a working copy was up to version 0.8.

```mermaid
graph LR
    subgraph Main["The user's folder (~/projects/myapp)"]
        MB["branch: main"]
    end
    subgraph Worktree["The working copy (~/.latere/worktrees/&lt;task id&gt;/myapp)"]
        TB["branch: task/a1b2c3d4<br/>the agent runs here"]
    end
    Main -->|"commits are read from it"| Worktree
    Worktree -->|"rebase, deliver the commits, move the branch forward"| Main
```

The copies themselves are made, opened, put away and removed by `internal/workcopy`, which knows no tasks. Wallfacer asks for them through [the border to the code](architecture.md#the-border-to-the-code), where `place.Copies` has the folders of all tasks and `place.Copy` is one copy. `internal/place/computer` does it on this computer: `rooms.go` (the folder of each task, and what is left in it), `copies.go` (make, open, repair and remove one copy), `snapshots.go` (its files as they were at a moment, and putting them back), `copied.go` (put the files of a task away, and find what would be lost with its copies), `commits.go` (commit what is in a copy, and the messages of its commits), `fit.go` (put the work onto its base), `conflicts.go` (what is left of a conflict, and undoing work) and `land.go` (bring the work to the folder of the person, or to the copy of a lead). When a task needs its copies is in `internal/runner`: `worktree.go` (before a run), `files.go` (put files away, and what they take), `line.go` (whose turn it is to land), `landing.go` (one landing), `sync.go` (bring a working copy up to date) and `worktree_gc.go` (repair and removal in the background). The branch that the work belongs on and where the work begins are in `begins.go` of `internal/place/computer`, and what it has changed and committed in `history.go`. Which commit work is put onto for each way to land is in `targets.go`, and `sync.go` brings a branch and that of its remote together. The git commands are in `internal/pkg/gitbranch` (branches and rebases), `internal/pkg/gitfolder` (which repository a folder is in), `internal/pkg/gitref` (what a branch is at, read from the files of git), `internal/pkg/gitchanges` (which files the work has changed), `internal/pkg/gitorigin` (whether there is a remote, and where) and `internal/pkg/gitremote` (fetch and push).

The start of git takes most of the time of a short question, above all on Windows. So three packages save it: `gitref` reads the refs from their files, `internal/pkg/gitsettings` lists the settings again only when one of their files has another content, and `internal/pkg/gitpast` keeps what follows from the hashes of commits alone. Each asks git where the files do not say enough: refs in another format, settings with conditions, or a history that was cloned with a limit. Where the number of starts matters, a test counts them with `testrepo.Starts`.

## What a Working Copy Is

A git worktree has its own files, index and `HEAD`. Everything else belongs to the repository of the user: the branches, the stash, the configuration, the locks. So `git stash pop` of one agent could take the changes of another, and a branch of a task was in the user's list. A working copy shares none of this:

| Path in `~/.latere/worktrees/<task id>/` | What it holds |
|---|---|
| `<name>/` | The files. `.git` in it is a file that names the repository |
| `.repositories/<name>.git/` | The repository of the copy: its branches, index, configuration and the objects that were made in it. `objects/info/alternates` names the objects of the user's repository, which are only read |

The configuration of the user's repository is included in that of the copy, with the values that hold for its folder. The user's hooks run in the copy. Its branches and remotes are there as they are at the start of each turn, so an agent sees `main` as it was then.

The user's repository has only refs below `refs/wallfacer/`, which `git branch` and `git tag` do not list. They keep the commits that a copy needs when the user rewrites a branch and git cleans up. They go with the copy.

The work is known by the commit at which it begins, which is a ref in the copy. A landing takes the commits after it and no other: one that the user has taken out of their branch meanwhile does not come back.

`Deliver` brings the commits of a copy into the user's repository, before a branch there moves. It packs those that the user's repository does not have and unpacks them there, without a ref. When that did not end, because the disk was full or git was killed, the next time brings all of it again. Work on commits that an agent has fetched with a limit is refused, because the user's repository would have a history without its beginning; the message names `git fetch --unshallow`.

## Creating a Working Copy

A run begins with `EnsureTaskWorktrees`. For each folder it creates `~/.latere/worktrees/<task id>/<folder name>` on the branch `task/<first 8 characters of the task id>`, which exists in the copy alone. Two folders with the same name get a number, such as `api-2`. Two folders in one repository get one copy, which has all of the repository. The paths and the branch are stored on the task, and later runs use the same copies.

`Copy.Stands` tells how a stored working copy is. When it is not in order, `Copy.Open` repairs it and never replaces it with an empty one:

| What it finds | What it does |
|---|---|
| Files that name their repository | Leaves them as they are |
| Files without the link to their repository | Links them again. The files stay |
| The repository without files | Writes the files, with the changes that were not committed when they were [put away](#putting-files-away) |
| A worktree of version 0.8 or before | Turns it into a copy, with its files in place |
| Files without a repository | Makes a repository again from where the work began. All that differs from there is not committed |
| Nothing | Fails with `place.ErrLost`. A task that starts from its first turn gets a new copy |

Each of these can be cut off at any point and is then done again. A test has every command of git fail once.

If one folder fails, the copies that this call created are removed, and the others stay.

### Folders That Are Not Git Repositories

A folder without git, or a repository without a commit, is copied in full by `internal/pkg/foldercopy`. The copy becomes a small git repository of its own, so that changes can be shown and committed in the same way. It remembers what the folder looked like. When the task is done, the files that the agent has changed are written back, and those that it deleted are removed. A `.git` in the folder is never touched.

A file that somebody else has changed in the folder in the meantime is not overwritten. The agent gets the other version of it, which is copied to `.git/theirs/` in the working copy, and brings both together. The task then waits, so that the person looks at the result before it replaces their file.

## The Target Branch

The **target** is the branch that the work of a task goes back onto. It is the branch that was checked out in the user's folder when the working copy was made, and it is stored on the task (`Targets`). A person who checks out another branch later does not redirect the work. A task from a version that did not store it has the branch that is checked out now.

## Commit Pipeline

Accepted work is brought onto its target in a **landing**. The task is `committing` for as long. It gets there when the user marks it as done, when auto-submit does it, and at the end of a run for work that was accepted before the agent had to touch it again. The end of an agent's turn alone commits nothing.

One rule holds for every landing: **it waits for no agent and for no person.** It succeeds, or it leaves the line and says why. So one that has a problem does not hold up the others.

### The Line

A landing has its turn when no earlier one shares a repository with it. The work for one repository lands in the order in which it was accepted, and work for other repositories does not wait.

The line is not stored. It is the tasks that are `committing`, sorted by the time that they were accepted (`Landing.AcceptedAt`), and `Runner.KeepLine` puts them in line again when a workspace is opened. Each task stores its place in each repository, which the board shows. Commits are made before the turn comes, because they concern the working copy alone.

A person can take a task out of the line until its work is published, with `POST …/tasks/{id}/take-out`. It then waits again. Other parts of the server that must not run while a branch moves, such as a release, take a repository with `Runner.HoldRepository`.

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
| `check` | Runs the [hooks](hooks.md#before-work-lands) of the workspace, if there are any, on exactly what will be published | The agent gets a message with the end of the output |
| `publish` | One function for each way in `publishers`. By a push it is `git push origin <commit>:<target>`, see [By a Pull Request](#by-a-pull-request) for the other two | The remote has moved: `base` again. It refuses for another reason: a person |
| `here` | Moves the branch of the user's folder forward, or writes the files back to a folder without git | See [The User's Folder](#the-users-folder) |

The first four steps are done for all repositories before the first one is published, because there is no way to push to two places at once. After that each repository goes its own way, and one that has the work keeps it whatever happens to the next.

How work lands is chosen for the workspace, and a repository can differ. `Workspace.ShippingFor` answers which choice holds for a folder. A repository without a remote named `origin` always lands on this computer.

Each step begins by asking git what is there and not what was stored, so a landing that was interrupted starts again from the first step. `Landing.In` keeps the commits that are about to be published. If the target has them after a restart, the push had arrived.

### By a Pull Request

`publish` pushes the branch of the task and opens the pull request, or updates it. That is the end of the landing: the task leaves the line, waits, and holds up nobody while the host decides.

When the pull request was merged or closed, the task enters the line once more, and that landing begins by asking the host (`askHost`):

- **Merged with all of the work**: the commit that the host has made of it counts as published, and only the user's folder is still to be moved.
- **Merged without the last commits**: the task goes to its person. Accepted again, what is left is put on the target and gets a pull request of its own.
- **Closed**: the task goes to its person.

A branch that was pushed is never rewritten, so that no push overwrites a commit of others and a review keeps its place. What is new on the target is therefore merged into it (`grow` in `fit.go`) and not rebased. If the agent has rewritten its commits, they replace the earlier ones as a commit on top.

[Shipping and GitHub](shipping.md) describes who notices that a pull request has ended, and the ones that merge themselves.

### The Base

| The user's branch, compared with the remote's | The work is put on |
|---|---|
| Work lands on this computer | The user's branch. The remote is not asked |
| Equal or behind | The remote's |
| Ahead | The user's. Its commits are pushed along with the work |
| Both have commits of their own | Nothing |

In the last case the line of this repository stops, because only a person may rewrite their commits. The same happens when the remote does not answer. The tasks keep their places. `GET …/git/line-questions` has the reason and `POST` to the same address settles it: it [syncs the branch](#syncing-a-branch), or asks the remote again. A person can also bring the two together by hand. Every 30 seconds the server looks whether that has happened, and asks a silent remote once more.

### When Work Does Not Land

Accepted work never fails. What stops it goes to whoever can do something about it:

- **To the agent of the task**, as a [message](task-lifecycle.md#messages): a conflict, a failed check, or a branch that the agent has left. The task is in progress again, for an ordinary turn. After it, the task takes its old place in the line. After three such turns it goes to its person.
- **To the person**: everything else. The task waits, and `Landing.Stop` has the kind of problem, a sentence and what git or the command said. When they accept it again, they can give a commit message along.

Uncommitted changes of the person are data besides the sentence: `Landing.Stop.Uncommitted` has the files by folder, but only when a commit of all of them is enough. A file that git ignores can be in the way too, and is never committed. `POST …/tasks/{id}/done` with `commit_changes` puts the task in line again as it was accepted, with these files in `Landing.Commit`. When it is the turn of the task, the landing commits exactly them, in the name of the person, and then empties `Commit`, so that later changes to the same files are not committed as well.

The working copies and the branch stay until every target has the work.

### The User's Folder

Uncommitted changes are only touched when the person asks for a commit of them. There is no stash and no checkout. `place.Copy.Land` moves the target like this:

- If the target is checked out, git moves it and changes only the files that the work has changed. If one of them has uncommitted changes, git refuses.
- If it is not checked out, only the branch moves, and only from the commit where it was found.

If git refuses and the work was pushed, the task is done and its timeline says that the branch on this computer stayed behind. If the work lands on this computer, the task goes to its person with the names of the files. `CanLand` finds this out for all repositories before the first one is published.

The commits, the commits before them and the diffs of folders without git are stored on the task, because the diff view needs them after the working copies are gone.

## Sync

`POST …/tasks/{id}/sync`, with `…` for the [address of the workspace](api-and-transport.md#the-address-of-a-workspace), brings the commits of the target branch into the working copies of a task that waits or has failed. Nothing is merged.

The task is in progress for that time. `SyncWorktrees` uses the parts of a landing: for each repository it finds the [base](#the-base) and rebases the task branch onto it. Uncommitted changes in the working copy are in a commit of their own meanwhile, so that they move along. If the remote cannot be fetched, the sync goes on with the commits on this computer.

Afterwards the task waits again. The timeline has one entry for each repository, also for one that was skipped: a folder without git, a missing copy, or one whose user's branch and remote have both gone on.

A conflict goes to the task's agent as a message, as in a landing. The repositories after that one are not synced. Any other error fails the task with the category `sync_error`.

A sync is refused while a rebase, merge, cherry-pick or revert is unfinished in a working copy.

## Syncing a Branch

`POST …/git/sync` brings a branch of the person and that of its remote together. `SyncBranch` has the repository do what git can do alone: fetch, rebase, push. The person's folder changes only at the end, and not at all when their uncommitted changes are in the way. Work that lands on the same branch is waited for, at most `SyncWaitsForLanding`.

When the two sides conflict, `handOver` makes a task. Its work are the commits that only this computer has, in a copy that begins where they do, and `Task.Syncs` names the folder, the branch, its last commit here and the ref of the remote. The task is accepted from its start, so it lands like all others: the conflict goes to its agent as a message, and the same hooks have to pass. Then the branch here moves from the commit in `Syncs` to the work, and what a person has committed in the meantime goes on top. A second press finds the task that is at work and leads to it. A cancelled one leaves the branch as it was.

After an agent has resolved a conflict, in a sync or in a landing, `internal/runner/resolved.go` looks at the result. When markers of the conflict are left, the agent gets another message. When it changed files without a conflict or asks for a person, the landing stops with the problem `resolved`, and goes on when that person has accepted the work again.

Every landing also looks for a conflict that was committed as git wrote it (`wantNoMarkers`), after the work was put onto its base. It is one when the work adds a line `>>>>>>>` that names a commit of this repository, so a text about conflicts is not taken for one. Such work goes back to its agent, whoever has accepted it, and never lands.

## Merging a Part

A [part](task-lifecycle.md#parts) of a task works in a copy of its own, which begins at the last commit in the copy of its lead. Its work goes back there and never to a branch of the person. `mergeParts` (`internal/runner/parts_merge.go`) does that one part after the other, in the order in which they have passed, and only while no agent works in the copy of the lead. It is called when a part has passed, when a run of the lead ends, and when the server starts. It holds the lock of the part and then that of the lead, so that a turn that starts waits.

1. What the lead has left without a commit is committed, for example when the server stopped in its turn. If that is refused, the lead gets a message about `merge`, and all parts wait for it.
2. In every folder, the work of the part is rebased onto the last commit of the lead, in the copy of the part. `Deliver` brings the commits of each copy into the repository of the person, without a ref, where the other one finds them. A folder without git is compared, as in a landing.
3. When all folders fit, `place.Copy.Receive` moves the copy of the lead to the last commit of the part. The commits are recorded on the part first, so that a merge that was cut short is done again without harm. For a folder without git, the changed files are written and committed there with the name of the part.
4. The evidence of the lead counts as from before a change, its count of turns without its person starts again, and the copy of the part is removed.

The history stays one line, and the task lands with all commits of its parts. The repository of the person has no branch of a part at any time.

When a part does not fit, nothing has moved in the copy of the lead. Its agent gets the message of a landing that conflicts, with "the work of the lead" in place of the branch. `BaseCommitHashes` then has the commits that it has to be put on: `ForkPoint` finds the beginning of a part by them, so that the work of others is not reviewed or shown as its own. After three returns in a row, the part waits for its lead. A rebase without a conflict does not repeat the review.

After the merge, the diff of a part is read from its commits in the repository of the person. They are there as long as the copy of the lead or the target branch has them. When the landing has to rebase the task, git can remove them later.

## Putting Files Away

The files of a copy are needed only while something works with them. The repository beside them is small. So `putFilesAway` saves what is not committed as a commit below `refs/wallfacer/saved` in the copy, and deletes the files:

- when the task is archived, or nothing has happened with it for 7 days (`constants.FilesStayFor`). This is looked at when a workspace is opened and once a day.
- at once and for all tasks, when the user asks for it under **Settings › This computer** (`DELETE /api/storage`).

A server that is stopped while it writes the files of a copy leaves a part of them, with a mark in the repository. This part is deleted without being saved, because the repository has all of the work.

Whatever needs the files writes them again first: a turn, a sync, a landing, handing the work over. What works with them outside of a run holds them with `UseFiles`, as a review and the start of a preview do. What only reads the work, such as the diff, the list of changed files and the count of commits behind, asks the repository, at the folder that `workcopy.At` names.

The files stay when they could not all be brought back or something uses them:

| Files | Why they stay |
|---|---|
| Of a task in progress, that lands, or with a running review or preview | They are used |
| With a repository inside that the agent has made | Git would save only its name |
| With an unfinished rebase, merge, cherry-pick or revert | The state of the operation would be lost |
| Of a folder without git | What was left out of the copy is not known |

Files that git ignores, such as installed packages, are not saved. The timeline says so. Some of them cannot be installed again, and nobody has asked for the files of an idle task to go. So when no user has asked, a copy also stays when `OnlyHere` finds a file in it that git ignores, whose name is that of a setting, a key or a database (`.env`, `*.local`, `*.pem`, `*.sqlite` and the like), and that is not the same in the user's folder. It looks at files on their own and at the first level of ignored folders, because packages bring files of such names deeper inside.

`Runner.DiskUse` adds up what the copies take, for the same page.

## Repair and Removal

A working copy is removed when its task has landed, was cancelled or deleted, and when a retry asks for a fresh start. Its folder is moved aside at once, to `.removed-…` in `~/.latere/worktrees`, and deleted in the background; the next start deletes what is left of it. Processes that still run in it are stopped first. The folder [`.task`](task-lifecycle.md#the-folder-of-a-task) beside it goes with it. The records of the task stay (see [Data and Storage](data-and-storage.md)).

Two background jobs cover what a crash or a stray command leaves behind.

**The health watcher** runs at start and every 2 minutes. It repairs damaged working copies of tasks that are in progress, waiting or committing, in every open workspace, and notes it on the timeline. The files of a waiting task may be away. If the work cannot be found, it changes nothing, and the next run or commit of the task fails with the reason.

**The collection** removes working copies that nobody needs. It looks at every folder that `Copies.Kept` names, when a workspace is opened or deleted, and once a day. `WALLFACER_WORKTREE_GC_INTERVAL` sets another interval, such as `6h`.

| Task | Its working copies and branches |
|---|---|
| Cancelled or deleted | Removed |
| Done, and the work is on another branch, on a remote, or copied back | Removed |
| Done, with work that is nowhere else (`Work.Unsaved`) | Kept, with a warning in the log |
| Done, with a copy that is in the folder of the task and not where the task has it | Kept, with a warning in the log |
| Any other status, archived or not | Kept, and the files [put away](#putting-files-away) after a while |
| Of a workspace that is not open | Kept |

Creating, repairing, putting away and removing hold a lock of the task (`Runner.copies`), and the collection reads the task under that lock. A task that starts again at that moment keeps its copies, and tasks do not wait for each other.

When a workspace is opened, the worktrees of version 0.8 and before are turned into copies (`adoptWorktrees`), and their branches in the user's repository are removed. A branch whose commits are nowhere else stays, and the log names it. An older Wallfacer cannot read the copies.

## Going On After a Landing

When a person writes to a task that is done, `EnsureTaskWorktrees` makes new working copies at the same paths. They begin at the stored target, whatever is checked out in the folder. Of the target here and on the remote, the one counts whose history has the work that landed, and the remote comes first when work lands there. The host may have merged a pull request that this computer does not have yet. If neither has the work, it is the target here, and if that is gone, the branch that is checked out. The branch is `task/<first 8 characters of the task id>-<n>`, with 2 for the second time, because the host may know the first one by a pull request that is merged.

The commits of each landing are in `Merges`. `CommitHashes` has the last commit of each repository; one that got nothing new in the last landing keeps the commit of an earlier one.

## Sibling Worktree Access

A task can be allowed to read the working copies of other tasks. This is the field `MountWorktrees`, set when the task is created or while it is in the backlog. The agent then gets a second file beside the [board](task-lifecycle.md#the-board), whose path is in `WALLFACER_SIBLING_WORKTREES_JSON`:

```json
{
  "abcd1234": {
    "/Users/me/projects/myapp": "/Users/me/.latere/worktrees/<task id>/myapp"
  }
}
```

It lists the tasks that share a folder with this one and wait, have failed or are done, while their files are there. A task in progress is left out, because its files change all the time. Nothing prevents the agent from writing to these paths. It is only told that they exist.

## The Diff of a Task

`GET …/tasks/{id}/diff` compares each working copy with the commit it began from, including files that git does not track yet. While the files are away, it reads what was saved of them. When the copy is gone, it uses the commits stored on the task. The answer also says how many commits each repository is behind its target.

The diff is kept in memory: without a limit of time for tasks that are done, cancelled or archived, and for 10 seconds for others. The diff of a task in progress is computed for each request.

## Git Commands for the User's Folders

The console can fetch, rebase, push, switch and create branches in a folder of the workspace. The routes are under `…/git/`, the code in `git.go` and `git_sync.go` of `internal/handler` and of `internal/core`.

Tasks do not mind what happens in the folder, because their copies hang on commits and not on branches. Everything that moves the checked-out branch (sync, rebase, switch, create) is refused with 409 in two cases:

- An unfinished rebase, merge, cherry-pick or revert is in the folder.
- Work lands in the repository at this moment, and does not end within ten seconds. The request holds the repository as a landing does, so the two never meet.

The numbers of commits to pull and push come from what git knows here (`…/git/status`, `…/git/stream`). So that they are true without a press, the remotes are asked for as long as a page has the stream open, which a page out of sight has not (`upstreams` in `git_upstreams.go`):

- All pages share one list of times. One folder is fetched at a time, each every three minutes. After a failure the time doubles, up to 48 minutes.
- `gitremote.FetchFollowed` fetches the remote that the checked-out branch follows, whatever its name and host. A branch that follows none is left alone. `FETCH_HEAD` stays that of the person's own last fetch.
- Nobody has asked for it, so no program may ask for a password or for an unknown host (`gitrun.RunUnseen`), and a failure is only in the log. A press on **Sync** fetches again and shows the reason.

A command goes on when the page that asked for it is closed. After two minutes it is asked to end (SIGTERM), so that git removes its locks, and a rebase that fails or takes too long is undone. A push has neither check.
