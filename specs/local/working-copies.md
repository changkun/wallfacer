---
title: "Working Copies of Their Own"
status: complete
depends_on:
  - specs/intent/landing-queue.md
affects:
  - internal/workcopy/
  - internal/runner/
  - internal/pkg/gitbranch/
  - internal/pkg/foldercopy/
  - internal/adversarial/worktree.go
  - internal/handler/git.go
  - internal/handler/task_diff.go
  - internal/migrate/
  - frontend/src/settings/
  - docs/internals/git-worktrees.md
effort: large
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Working Copies of Their Own

Each task works in a copy of the code, so that tasks do not meet and the files of the person
stay as they are. For a repository the copy is a git worktree on a branch `task/<id>`. That
was made for a few tasks at a time. With many it does not hold, and this spec replaces it.

## What is wrong with worktrees

A worktree is a second checkout, but not a second repository. Everything except the files,
the index and `HEAD` belongs to the repository of the person:

| Shared | What follows |
|---|---|
| Branches | Each task leaves one in the person's list, and clean-up has to find it again. A branch can be checked out once, so an agent that checks out `main` keeps the person from it |
| The stash | `git stash pop` of one agent takes the changes of another, or of the person |
| The configuration | `git config user.name` of an agent changes the person's commits. So a landing cannot trust the configuration of the repository, and ignores an address that the person has set there |
| The list of worktrees | A folder that was deleted by hand, a lock or a crash leaves an entry that blocks the next one |
| Locks | Only one worktree is made or removed at a time, for all workspaces |

Two more faults come from how the copies are used, not from git:

- Two folders of the workspace that lie in one repository get two worktrees on one branch. The
  second commit undoes the first.
- A folder of the person cannot be pulled, rebased or switched while any task waits for them.

And nothing limits the space: a task that waits for a month keeps its files, with all that was
installed in them.

## Assumptions and constraints

| Assumption | If it does not hold |
|---|---|
| The repository of the person stays at its path while a task works on it | The copy cannot be read. A worktree could not either |
| The copy and the repository are on this computer | Nothing here works over a network; [handing over](../cloud/local-edge-and-server/shared-board.md) goes through the remote |

Constraints:

- **Work is never lost.** Every step can be cut off by a crash. Afterwards the work is there,
  and the step can be done again.
- **A new copy must cost no more than a worktree.** So it must not copy the history.
- **Git in the copy must behave as in the folder of the person**: remotes, sign-in, identity,
  signing, hooks, ignored files, large files, a shallow or partial history.
- **The person sees nothing of it in their repository**, not in `git branch`, `git stash list`
  or `git worktree list`.

## The copy

A working copy is **a repository of its own that borrows the objects of the person's
repository**. Git has this built in: `objects/info/alternates` names a second place in which
objects are looked for. The copy holds only what was made in it. Making one takes a few
milliseconds and the time to write the files, as for a worktree.

```mermaid
graph LR
    subgraph P["The person's repository"]
        PO["objects"]
        PR["refs/wallfacer/&lt;task&gt;/&lt;copy&gt;"]
    end
    subgraph C["The working copy"]
        CB["branch task/&lt;id&gt;"]
        CO["objects of the work"]
        CS["stash, configuration, locks"]
    end
    CO -. "looks further in" .-> PO
    CB -->|"a landing fetches the work"| P
```

The copy has two parts, beside each other in the folder of the task:

| Part | Where | Has |
|---|---|---|
| The files | `~/.wallfacer/worktrees/<task>/<name>` | What the agent works with. `.git` in it is a file that names the repository |
| The repository | `~/.wallfacer/worktrees/<task>/.repositories/<name>.git` | The commits, the branch, the stash, the configuration |

So the files can go without the work: by a mistake of an agent, or on purpose when nobody needs
them. They are written again from the repository.

In the person's repository there are refs for each copy, on the commits that it borrows: the one
where the work begins, and those that the work has taken in since. They keep `git gc` from
removing these. They are under `refs/wallfacer/`, which no command shows unless it is asked for
all refs, and name commits that the person has made or fetched themselves.

The branch of the task is in the copy only. On the remote there is one when the work goes there
as a pull request, or to another computer.

### What the copy takes over

The configuration is not copied, but included: the copy's file names that of the person's
repository, and puts its own values after it. What the person changes there later holds, and
what an agent sets stays in the copy.

| | How |
|---|---|
| Configuration of the repository, with remotes and sign-in | Included |
| Configuration that holds only for the folder (`includeIf`) | Written into a file of the copy: what git says in the folder and does not say in the copy |
| Extensions, such as the object format and a partial clone | Written into the copy, because git reads them from there only |
| Hooks | `core.hooksPath` names those of the person, unless they have set another place |
| `info/exclude`, `info/attributes`, `info/sparse-checkout`, `shallow` | Copied |
| Large files (LFS) | `lfs.storage` names the folder of the person |
| Branches, tags and what is known of the remotes | As refs. A ref that has commits which only the copy has stays as it is; every other is as in the person's repository |

This is done when the copy is made, and again before each turn of an agent.

### Where the work begins

The copy has a ref `refs/wallfacer/start` on the commit that its work builds on. It moves when
the work is put on another commit. The work is what comes after it, or after the last commit
that it has in common with its target, whichever is later. So a landing puts exactly the work
on its base (`git rebase --onto <base> <start>`), also when the person has rewritten their
branch meanwhile.

### Made whole, removed whole

The repository is made under another name and moved into place when it is complete, and its ref in
the person's repository is set before. Files are written under a mark in the repository, which
is taken away at the end. Files with the mark are those of a start that was cut off: nobody has
worked with them, and they are written again.

What is there when a task goes on decides what is done:

| What is there | What is done |
|---|---|
| Both parts | Nothing |
| The files without their link | The link is written. The files stay |
| The repository alone, or files with the mark | The files are written |
| The files alone | The repository is made again where the work began, and all that differs from there is not committed |
| Neither | The work is lost, and the task says so. One that starts from its first turn gets a new copy |

To remove one, its folder is moved aside, and its ref goes. The place is free at once. In the
background the programs that still run in it are ended, and the files are deleted. What a crash
has left aside is deleted at the next start.

### One owner

`internal/workcopy` owns all of this. The runner asks it for a copy, and nobody else runs git on
the person's repository for one. There is a lock for each task. The repositories need none:
all that happens in them is that git sets one ref.

### Two folders of one repository

They get one copy, which has all of the repository. It counts for the first of the two. Folders
that are two worktrees of one repository have different branches checked out, and each gets a
copy of its own.

### Folders without git

They are copied as today (`internal/pkg/foldercopy`), but made and removed in the same way.

## Landing

Only two things change. The base is put under the work as above, and before a commit goes to the
target or to the remote, the person's repository fetches it from the copy.

The name and address in the commit are those that git says in the person's folder. Nobody else
can set them there any more.

A repository that the agent has made inside the copy is not part of the work: git would record
only that it exists. The landing says so to the agent, who takes its `.git` away or has git ignore
it.

## The folder of the person

It is free. Pull, rebase, switch and create work while tasks are under way, since each task
knows its target and its start. Two reasons to refuse remain: the person has left an operation
of git unfinished there, or a landing moves the branch at this moment.

These commands go on when the page that asked for them is closed. When they take too long, git
is asked to end and is not killed, so that it removes its locks.

## Putting files away

The files of a copy are needed while somebody works with them. After 7 days in which nothing has
happened with a task, or when it is archived, they are deleted, and the repository stays. This
is looked at when a workspace is opened and once a day:

1. What is not committed becomes a commit under `refs/wallfacer/saved`. The branch does not move.
2. The files are moved aside and deleted.

When the task goes on, the files are written again, changed ones as changed. The changes, the
commits and what is behind are read from the repository, so the task looks the same as before.

Files that git ignores are not saved, such as installed packages. So a copy stays as it is when it
has a repository of its own inside or an unfinished operation, and folders without git are never
put away: what they ignore is not known. A copy stays too when a file that git ignores seems to be
only there: a setting, a key or a database, and not the same in the person's folder. The timeline
says when files were put away.

**Settings › This computer** shows what all copies take, and puts all away at once that nothing
uses. The person is told before that what git ignores is lost, so this does not ask about it again.

## From worktrees to copies

When a workspace is opened, each worktree of a task becomes a copy in place:

1. The repository of the copy is made, with the branch of the task, and with the files that git
   keeps for this worktree: `HEAD`, the index, an unfinished rebase.
2. The link `.git` names it from then on. The files are not touched.
3. The branch and the entry are removed from the person's repository, after the ref that keeps
   the commits is set.

A branch whose folder is gone becomes a copy whose files are put away. Each step first looks
whether it was done. Branches named `task/…` or `review-critic-…` that belong to no copy are
removed when another branch has their commits or when they were made for a review; the others
stay, and the log names them.

An older Wallfacer cannot read the copies. The changelog says so.

## What is not done

- **No clone from the remote.** It would need the network and miss commits that were not pushed.
- **No copy on write of the whole folder.** It is instant on some file systems and slow on
  others, and it would bring along what the person has not committed.
- **No pool of ready copies.** Installing packages again costs time, but a used copy could change
  the result of the next task.

## Steps

| Step | What is true afterwards |
|---|---|
| 1 | A copy is a repository of its own, made and removed whole; old ones are converted |
| 2 | Work lands from its start, the identity is the folder's, nested repositories are found |
| 3 | The person's folder is free |
| 4 | Files are put away, and the settings show what the copies take |
| 5 | Guide, internals and changelog say so |

## Tests

- Two copies of one repository: `git stash` and `git config` in one are not seen in the other or
  in the person's.
- After a landing, a cancel and a delete, the person's repository has the refs from before and
  no other.
- The person rewrites their branch and runs `git gc --prune=now` while a task works: the work
  lands with only its own commits.
- Making, removing, putting away and converting are cut off after each step, and done again.
- Hooks, `includeIf`, an address of the repository, a shallow history and a repository with SHA-256
  work in the copy as in the folder.
