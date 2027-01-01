# Plan

Plan is where work is written down before an agent does it. The page of a [project](projects.md) has its specs under **Plan**. **Plan** in the sidebar, on a phone under **More**, has those of all projects, and **p** switches between it and the Board. A spec is a Markdown file that says why something is done, what limits it, what it depends on, and how to tell that it is done. When it is ready, it is dispatched to the [Board](board.md) as a task. [Concepts](concepts.md) shows where specs sit in the whole.

![Plan with the list of specs, an open spec and its contents](images/plan.png)

## The page

**List**, **Columns** and **Map**, in the menu **View** in the top bar, show the same specs in three ways. This page is about the list. [The map](plan-map.md) shows what depends on what.

On the left is the list, on the right what is open: a spec, the roadmap of a folder, or the text of a task. While nothing is open, the page shows [what comes next](#what-comes-next). The address names it, so it can be bookmarked and sent, and Back returns to the spec before, at the place where you left it.

- **The list** shows the roadmap and the specs of each folder of the workspace, and below them the [tasks](#tasks-in-the-plan) in the backlog. **New** in the top bar begins a spec in the chat. On a phone, write what you want to have built into **Describe a feature** at the foot of the page, and an agent makes a spec of it. Find a spec by its title or path. The menu beside the search lists only the specs with one status. How they are arranged is chosen in [View](#showing-the-specs-your-way). In the list, the arrow keys move, Enter opens and Space selects. Drag the edge to change the width; draw it very narrow, or press the arrow at the top, to hide the list. The button beside the name of the page shows it again.
- **A spec** starts with its title and one line: its status, what speaks against going on, if anything does, and the button for the next step. The text follows. **More** in the line shows its file, its task and pull request, the specs it depends on and the files it affects. The menu **⋯** in the top bar has the steps that are needed less often, such as **Break down** and **Archive**.
- **Contents** and **Comments** are in a column beside the text. Press one of the two words to see it. In a narrow window, the contents are behind a button in the top bar, and a comment opens below its lines when you press them. **Next comment** leads through all of them. On a phone, both are in the menu **⋯**.
- **The chat** opens above the page with **c**. It knows which spec is open, so `/refine` or `/validate` mean that one.

In a window narrower than 900 pixels, the list and the open page take turns: the arrow at the top left leads back to the list, and **Next steps** above the list to [what you can go on with](#what-comes-next). The search and the menu with the statuses are in the top bar then.

In a workspace without specs, **New** opens the chat. While there are no tasks either, the list and **View** are not there. Write what should be built, in as many words as you like, and send it. The first sentence becomes the title and the name of the file, and the agent works from all of it. The new spec opens, and the chat goes on about it, also when another one was open. A new spec goes to the group that has most open specs, in the folder of the workspace where that is. The first one goes to the group `default`. [Where specs are](#where-specs-are) says where the files are.

## Showing the specs your way

**View**, in the top bar, changes how the specs are arranged, as it does on the [Board](board.md#showing-the-board-your-way). Each arrangement is a small drawing of your specs, in the colors of their status. A press changes the page at once and changes no spec. Your choice is kept in this browser, for you alone.

| Arrangement | What it is |
|---|---|
| **List** | The list, with the open spec beside it. |
| **Columns** | A card for each spec, in a column for each status that a spec has. Press a card to open the spec; Back returns to the columns. A phone does not have this one. |
| **Map** | [The map](plan-map.md) of specs and tasks. |

| Choice | What it does |
|---|---|
| **Group**, for the list | **Folder** is the tree of `specs/`, with each spec under the one that it is a part of. **Status**, **Project** and **None** list every spec by itself, those of all folders of the workspace together. **Project** is offered while the page shows [several projects](projects.md). |
| **Order**, for the list and the columns | **Default** follows the links in the specs, as described [below](#what-a-spec-is). **Updated** puts the last changed first, by the date in the header. **Name** is alphabetical. |

The menu beside the search has which specs are listed: **All** but the archived ones, those that are **Open**, or those with one status, such as **Archived**.

At the end of a row is what tells the specs apart: the progress of a spec with others under it, the day of the last change when the list is ordered by it, a mark in the color of its status for a task that is open, and the status. What all rows have in common is not there.

A press on the head of a group folds it, and it stays folded until you open it. While you search or filter, all groups are open at first.

## What comes next

While no spec is open, Plan shows **Next steps**: the specs that you can go on with, each with the button for its step. Those that are nearest to their end come first.

| Spec | Button |
|---|---|
| **Testing**, when the work of its task is to be compared with the spec | **Open task** or **Complete** |
| Its task was deleted | **Unlink** |
| **Validated**, without a task, and with nothing open before it | **Dispatch** |
| **Drafted** | **Validate** |
| **Outdated** | **Reopen** |

A press on a row opens the spec. Specs that wait for their task or for another spec are not there. The last row says how many tasks wait for you, and leads to the [board](board.md).

## What a spec is

A spec is a Markdown file with a header in YAML, and its path begins with `specs/`. The list follows the folders: the first level under `specs/` groups the specs, and a file with a folder of the same name has the specs in that folder under it. These are in the order in which the text of that file links to them, and the others after them by the name of their file. `specs/README.md`, if there is one, is the **Roadmap**, a document without a status. A new spec gets a row in it, and the row follows the status. Wallfacer does not make this file.

```yaml
---
title: Human-readable title
status: drafted            # vague | drafted | validated | testing | complete | stale | archived
effort: medium             # small | medium | large | xlarge
created: 2026-07-01
updated: 2026-07-01
author: ada
depends_on:                # optional: prerequisite spec paths
  - specs/shared/date-formats.md
affects:                   # optional: code paths the work will touch
  - src/export/
dispatched_task_id: null   # leaf specs only; set on dispatch
---
```

`title`, `status`, `effort`, `created`, `updated` and `author` are required. `depends_on` names the specs that come first; they must not form a circle. Only a spec without others under it can have a `dispatched_task_id`. A dependency is named by its path from the folder, such as `specs/default/login.md`, or by the path beside the spec. It can be in another folder of the workspace. A spec whose dependency is not found is not validated and not dispatched, and Wallfacer names what is missing. The `/validate` command in the chat and `wallfacer spec validate` on the command line check the fields and their values, the order of the dates, the dependencies, the link to the task, and that every spec past `vague` has a text.

A spec with others under it shows how many of them are complete, such as `4/6`.

A file whose header cannot be read is missing in the list. Opened by its address or by a link, it shows its text as it is in the file and says what is wrong.

## Where specs are

A repository with a folder `specs/` has its specs there. For one without, they are in the app, and nothing is written into the repository. **Specs** in the [settings of the workspace](workspaces.md#changing-one) shows the place and changes it:

| Value | Where the specs are |
|---|---|
| **In the app** | On this computer, beside the tasks and chats. They are in no commit, and nobody else sees them. |
| A folder, such as `specs` or `docs/specs` | In the repository. They are committed like other files, and your team gets them with git. |

In a workspace with several folders, **Override for** in the same menu gives one of them a place of its own.

The page of a spec has the path of its file below the title. Press it to open the file in the editor. In links, in `depends_on` and in the chat its path always begins with `specs/`, also when the folder has another name.

**In the app**, a spec works as it does in a repository. A chat reads and changes it, a task gets its text, and **Undo** and **Unarchive** bring an earlier version back. A [backup](backup.md) contains these specs. All workspaces with the same folder show the same ones. If you remove the folder from a workspace, they are back when you add it again. If you delete the last workspace with the folder, they are deleted too.

### Move specs to the repository

1. Open the settings of the workspace, press the value beside **Specs** and choose **Move…**.
2. Enter the folder, `specs` or another one, and press the button below, which names how many specs it moves.

All specs of the repository are moved in one commit. Their tasks, comments and dependencies stay. If the folder has other files with the same names, nothing is moved and the files are listed. While an agent answers in a chat about the repository, the specs cannot be moved.

If a `specs/` folder comes with a pull while the app has specs, those in the app stay. Plan says that the folder is hidden, and moves the others there with **Move…**.

There is no way back into the app. If you choose **In the app** for a repository with specs, the files stay where they are, and Plan does not show them.

If your team keeps specs in a folder that is not called `specs`, each of you chooses it once.

## Lifecycle

A spec has one of seven states. By hand it can go from one to another as the second table says.

| Status | Meaning |
|---|---|
| `vague` | Initial idea, not yet fleshed out |
| `drafted` | Written up with structure, not yet validated |
| `validated` | Reviewed, dependencies checked, ready for dispatch |
| `testing` | Implementation merged; the drift check is pending or in progress |
| `complete` | Implemented and verified |
| `stale` | Overtaken by upstream changes; needs re-review |
| `archived` | Taken out of circulation; hidden from the live tree |

| From | To |
|---|---|
| `vague` | `drafted`, `archived` |
| `drafted` | `validated`, `stale`, `archived` |
| `validated` | `testing`, `stale`, `archived` |
| `testing` | `complete`, `stale`, `archived` |
| `complete` | `stale`, `archived` |
| `stale` | `drafted`, `validated`, `archived` |
| `archived` | `drafted` |

On the way to `complete` a spec is in `testing`, where the work is compared with it. Without the drift check, and after `/wrapup`, it skips that; see [Completion and the drift pipeline](#completion-and-the-drift-pipeline). A validated spec can become stale when a spec it depends on changes.

On the page, `stale` is called **Outdated**. The page offers the steps that fit the status:

| Status | Steps |
|---|---|
| Vague | Archive. When an agent has written the text in the chat, the spec becomes `drafted` |
| Drafted | **Validate**, break down, archive |
| Validated | **Dispatch**, break down, archive |
| Validated, with a task | **Open task**, undispatch, break down; archive when the task is finished or cancelled |
| Testing | **Open task**; **Complete** when the comparison failed; archive |
| Complete | Reopen as a draft, to build it again; archive |
| Complete, and its code [has changed](#finished-specs-whose-code-has-changed) | **Reopen**, **Dismiss**, archive |
| Outdated | **Reopen** as a draft, archive |
| Archived | Unarchive |

The `/status <state>` command in the chat follows the same rules, and `/status stale` marks a spec as outdated without reopening it. When a change is not possible, the chat says which are.

## Working a spec in chat

The typical progression maps to slash commands: `/create` a draft, `/refine` it against the codebase, `/validate` the structure, `/impact` to gauge blast radius, `/break-down` into children, `/review-breakdown` to sanity-check the decomposition, `/dispatch` to the board, then `/review-impl`, `/diff`, and `/wrapup` after implementation. The steps are not mandatory or strictly linear; small specs can go straight from creation to dispatch. The full command table is in [Chat](chat.md).

`/break-down` picks its mode from the spec's state: **design mode** (sub-design specs with options and open questions) for `vague` or `drafted` specs, **tasks mode** (implementation-ready leaves with goal, steps, tests, and boundaries) for `validated` ones. Override with `/break-down design` or `/break-down tasks`. **Break down** on the page, or **b**, asks first and then sends `/break-down` to the chat. Children land in a subdirectory named after the parent file.

Planning rounds that write spec files are committed per round and can be undone from the latest assistant response; the undo is a forward `git revert`, so history is preserved.

## Dispatch to the board

Dispatching makes a validated spec a task on the board. Press **Dispatch** or **d**, type `/dispatch` in the chat, or select several specs in the list and dispatch them together. A spec with others under it stands for all of those.

The question before it names the specs that should come first and are neither complete nor on the board. You can dispatch anyway; the new task does not wait for them. In the chat there is no question: the line that says that the task was created names them.

For each leaf, the server creates a task with the title and the text of the spec, wires `depends_on` relationships into task dependencies, and writes the task's ID back into the spec's `dispatched_task_id`. The whole batch is atomic: task creation and frontmatter writes either all succeed or all roll back. Drafted ancestors of a dispatched leaf become validated along the way. A spec that is not validated is left out and named with the reason.

**Undispatch** takes the spec back: its task is cancelled if it is not finished, with the agent that works on it, and the spec is validated and without a task again. When the task was deleted, **Unlink** does the same for the spec.

## Completion and the drift pipeline

What happens when a dispatched task finishes depends on the drift tester gate:

- **Default** (`WALLFACER_DRIFT_TESTER` unset): the spec's status is written to `complete` directly when its task reaches `done`.
- **With `WALLFACER_DRIFT_TESTER=1`** (experimental): the spec moves `validated → testing` and records the implementation commit range. A drift-assessment agent compares the implementation against the spec, and the verdict classifies the spec as `complete` or `stale`. A stale verdict fans out: dependent specs (via `depends_on` and overlapping `affects`) are marked stale as well. An **Outcome** section documenting the verdict is appended to the spec. All of it is a single commit, so one `git revert` undoes both the status changes and the fan-out. If the tester itself fails, the spec holds in `testing` with the reason in `testing_pending`. The page shows the reason and offers **Complete**.

Work that was done without a task has nothing that completes its spec. Send `/wrapup` in the chat. An agent checks that all of it is there, writes the section **Outcome**, and then the spec becomes `complete`. When something is missing, the agent says what, and the spec stays as it is. For a spec that is complete already, `/wrapup` only writes the outcome. While its task is open, or a spec under it is not complete, it is refused.

## Finished specs whose code has changed

A complete spec says how the code was when it was built. Plan looks for those whose `affects` files have changed since, and shows above the list how many there are, such as **3 outdated specs**. Press the row to see only them, and its cross to see all again.

Such a spec is marked **Outdated**. Press **Code changed** on its page to see what is different in these files since the last update of the spec. **Reopen** makes the spec a draft again, and **Dismiss** confirms that it describes the code as it is now. While the list shows only them, **Dismiss** in that row confirms this for all.

## Comments

Select some text of a spec and press **Comment**. The comment is beside the text, or below its lines in a narrow window. An agent gets it at once, changes the spec and answers below the comment. Without the tick at **Send to agent** the comment waits, and **Send** gives all that wait to the agent. [Comments](comments.md) says how this goes.

Comments are not kept in the repository. They are yours alone until you share them, and those on a spec [in the app](#where-specs-are) always are. A Wallfacer server then passes them on to everybody in your organization on it who works on the same repository, that is, who has a folder with the same git remote and can read the repository at its host. There is no public server, so somebody in your team has to [run one](#running-a-server).

### Who gets a comment

Only members of your organization who can read the repository at its host. To check this, Wallfacer puts a key into the repository with the first comment: a small reference named `refs/wallfacer/access/comments`, which is no branch and starts no build. Whoever can read the repository can read the key, and their Wallfacer shows it to the server. There is a new one each week. A repository without comments gets no key.

- **You do not have to be able to push** to write comments. Until somebody who can push has commented too, there is no key, and the server relies on what each computer says about its access. Your comments are protected by the key once there is one and your computer has found it.
- **Everybody needs this version of Wallfacer.** The server sends no comments to a computer with v0.8.0 or older, and takes none from it. Comments are complete for the whole team when all computers are updated.
- **If a comment of somebody else is missing**, check that `git fetch` works in the folder. Wallfacer asks the host when it connects, once an hour, and when somebody has made a new key.
- Whoever loses access to the repository gets no comments after the next question to the host.

### Connecting to a server

1. Open **Settings › Organizations**, enter the address of the server and press **Join**.
2. Press **Open** and sign in on the page.
3. Check that the page shows the same code as the settings, choose the organization to work for, and press **Connect**.

The organization is then in the list, and nobody has to sign in to the console for it. In a terminal, `wallfacer auth login --server https://wallfacer.example.com` does the same. A Wallfacer that is already running takes the connection up within a few seconds.

If you work for several organizations, join each of them in this way. [Several organizations](team.md#several-organizations) says how they are kept apart.

The server learns the name of your computer, its version of Wallfacer and the addresses of those repositories that you can read at their host. It is told only of those in workspaces that belong to its organization. To find these, Wallfacer runs `git ls-remote` with your git credentials when it connects, and once an hour. The server also gets the [keys](#who-gets-a-comment) in these repositories, and keeps only a hash of those that a comment has. It gets your comments with the text of the spec that they are about, but no code and no paths of your computer. Of your tasks it gets something only when you [share a board](team.md#what-is-where).

**Settings › Organizations** shows which organizations the computer has joined and as whom. **Leave** disconnects it from one; you are still a member. You can also disconnect a computer on the server, under **Account → Computers**. When you leave an organization there, your computers that work for it are disconnected.

The comments of others have the name and the picture that they have on the server, and a new name also appears on older comments. The names of people who have left the organization stay on what they wrote. A server of an older version sends no names; people are "Person 1", "Person 2" and so on then.

### Running a server

The same program is the server. It needs a computer that all of you can reach, a PostgreSQL database, and a service that people sign in with, such as Google, GitHub or the sign-in of your company:

```bash
WALLFACER_URL=https://wallfacer.example.com \
WALLFACER_DATABASE_URL='postgres://user:password@localhost:5432/wallfacer' \
WALLFACER_SIGNIN=github \
WALLFACER_SIGNIN_GITHUB_CLIENT_ID=… \
WALLFACER_SIGNIN_GITHUB_CLIENT_SECRET=… \
wallfacer web -addr :8080
```

[Signing in](configuration.md#signing-in) says how to get the last two, and [wallfacer web](configuration.md#wallfacer-web) lists all variables. Without a database the server keeps everything in memory, and a restart loses it: people, organizations, connected computers, boards and comments. That is enough to try it out.

Put the server behind a proxy that adds HTTPS and lets WebSocket connections through.

A second process can [stand by](configuration.md#a-second-process-that-stands-by), so that an update or a crash interrupts nobody for longer than a moment. `wallfacer web backup` [saves the server](configuration.md#backup-of-a-server) in one file.

When you update the server, update the computers as well. One with v0.8.0 or older gets no comments from a newer server.

On the server, everybody who signs in has an organization of their own. To work together, one of you opens the menu at the top right, chooses **New organization…**, and presses **New** under **Invitations** for each of the others, which makes a link. A link lets one person join, within seven days. Owners can also change the role of members and remove them. One person can own 50 organizations, and one organization can have 200 links that nobody has used yet.

The page of the organization has four tabs. **Board** has the [boards of the team](team.md) that you can see. **Members** has the people and the invitations. **Shipping** has the [setup](shipping.md#a-setup-for-an-organization) that the organization suggests. **Rules** has the [rules](rules.md) for everybody's work.

### With an account at latere.ai

People with an account at latere.ai can connect to a server without signing in on it. This works on each `wallfacer web`, also on one without `WALLFACER_SIGNIN`:

1. Add the address of the server to `~/.latere/.env` and start Wallfacer again:

   ```bash
   WALLFACER_COORDINATION_URL=wss://wallfacer.example.com/api/coordination/ws
   ```

2. [Sign in to latere.ai](getting-started.md#signing-in). To share comments with the people of an organization there, sign in for it: `wallfacer auth login -org <id>`. `wallfacer auth whoami` lists the IDs of your organizations. If you are signed in with the `latere` command, sign out first, because its sign-in does not open a comment server.

In a workspace that belongs to this organization, comments on specs then reach its people who are connected to the same server. All other workspaces keep their comments on this computer. If you have signed in for yourself, it is the other way round: comments in the workspaces that are only yours reach your other computers, and those of an organization stay here. **Owner**, under **Team** in the settings of a workspace, says whom it belongs to. Comments do not reach those who are connected as described above. Wallfacer presents your sign-in to this address, so name only a server whose owner you trust. A computer that has joined an organization as described above uses that connection and not this one.

## Documents without a header

A Markdown file among the specs without a header is shown as a document, without a status. **Add header** on its page makes it a draft, with the first heading as its title; the text stays as it is, and the change is committed. The list offers to do this for all such files at once, until you close the offer.

## Tasks in the plan

**Tasks**, below the specs, lists the tasks in the backlog; **Waiting** adds those that wait. The text of a task opens like a spec, and looking at it changes nothing. In the chat you can then work on it: a request for a change ("make the error handling explicit") ends with a new text of the task, and each change is recorded there as a numbered event. A question gets an answer and leaves the text as it is, and so does a question the agent asks back.

**Undo** in the chat about a task rewinds the latest round by restoring the previous text and recording a revert event; no git operations are involved, since the text of a task lives in the task store rather than in files. Editing locks as soon as the task leaves the backlog or waiting states and unlocks if it returns.

## Archive and unarchive

Archiving takes a spec out of circulation without deleting it: the spec (and, cascading, all non-archived descendants) moves under `specs/.archive/` with statuses flipped, in a single commit. The cascade is rejected with a conflict error if any target still has a live dispatched task; cancel or finish the task first. The page names the specs that are archived along, and the message afterwards has an **Undo**. Links to it from other Markdown files of the repository, and the status in the roadmap, are changed in the same commit. Archived specs can only be read, are listed only when you choose **Archived** in the menu beside the search, and are not checked. When every spec is archived, the list stays, so that they can be brought back.

**Unarchive** brings the spec back with everything that was archived along. Each has the status that it had before, and a change that was made to its text in the archive stays. Without a commit that archived it, the spec comes back as `drafted`.

### Condensing the archive

`specs/.archive/` keeps every archived spec in full, so it grows. Send `/condense` in the chat to make it smaller. The agent reads the archived specs that have not changed for 30 days, writes what is worth keeping into `specs/ideas.md`, and deletes their files. Words after the command choose other specs, such as `/condense all of them` or `/condense those about the terminal`.

`specs/ideas.md` is sorted by subject. It has ideas that were not built and why, and decisions whose reason still holds. The chat reads it before it designs something new.

The result is one commit, and **Undo** in the chat takes it back. A spec that is condensed is no longer listed under **Archived**. It is still in git. These commands put it back into the archive, and **Unarchive** then restores it with the status that it had:

```sh
commit=$(git log -1 --format=%H --diff-filter=D -- specs/.archive/local/login.md)
git checkout "$commit^" -- specs/.archive/local/login.md
git commit -m "Restore login.md" -- specs/.archive/local/login.md
```

To have it done by itself, make a [routine](routines.md), type `/` in its text and choose **Condense specs**. Each run is a task, so you see what is deleted before it is merged.

For specs [in the app](#where-specs-are), run these commands in the directory below `~/.latere/specs/` that begins with the name of your folder. No routine can condense them, because a task works in a copy of the repository.

In a folder without git, a deleted file is gone. For specs there, `/condense` writes down the ideas and deletes nothing, and a routine for it should not be made.

## Keyboard shortcuts

| Key | Action |
|---|---|
| `p` | Switch between Board and Plan |
| `c` | Open or close the chat |
| `d` | Dispatch the open spec |
| `b` | Break the open spec down |

## See also

- [Board](board.md): where dispatched specs execute
- [Chat](chat.md): the same chat on the page of its project
- [The map of the plan](plan-map.md): specs and tasks, and what depends on what
- [Getting Started](getting-started.md): first workspace and first spec
- [Configuration](configuration.md): sign-in, coordination, and the drift tester gate
- [Plan Mode internals](../internals/plan-mode.md): tree building, dispatch, drift, and undo implementation
