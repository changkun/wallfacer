---
title: The Product Is Called Neutron
status: drafted
depends_on:
  - specs/local/stored-format.md
  - specs/local/working-copies.md
  - specs/local/backup.md
affects:
  - internal/product/
  - internal/cli/
  - internal/edge/
  - internal/envconfig/
  - internal/migrate/
  - internal/workcopy/
  - internal/newer/
  - frontend/src/
  - site/
  - docs/
  - scripts/
  - install.sh
  - .github/workflows/
effort: large
created: 2026-12-29
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# The Product Is Called Neutron

Wallfacer becomes Neutron. The repository stays `wallfacer`.

## The rule

**What a person reads or types is Neutron. What only programs read keeps its name.**

A name that no person meets is worth nothing when it changes, and each change of one can lose a sign-in or part
two computers of a team. An old name that a person has typed somewhere goes on working, without an end: each is
read by one function, and to stop reading it could empty somebody's server.

It goes into the next release. That one converts what v0.8.0 has stored anyway, so people stop, update and
convert once.

## Where the name is

6,470 times in 1,482 of 2,918 files.

| Kind | Times |
|---|---|
| Go module path `latere.ai/x/wallfacer` | 3,314 |
| Tests and their data | 832 |
| `WALLFACER_…` | 832, of them 64 variables that the program reads and 54 that the guide names |
| Specs / guide / internals / changelog / website | 498 / 425 / 157 / 182 / 73 |
| `~/.wallfacer` | 126 |
| Sentences for people, in Go / in the console | about 55 / about 57 |
| Keys in the storage of the browser | 49 names |
| The repository on GitHub / the address of the website | 26 / 14 |
| `refs/wallfacer/` | 27 |
| Series in `/metrics` | 11 names |
| Texts for agents | 4 |

The kinds overlap. The name is in none of these: commit trailers, branch names (`task/…`), pull requests and
issues, the tables of a server, the messages between a computer and a server. There is no Homebrew formula,
container image, chart, systemd unit, service worker or web manifest, and no app at Google or Slack that is
ours.

## What changes and what stays

| | Becomes Neutron | Stays, and why |
|---|---|---|
| Screens, messages, help, notifications, titles | all | |
| Texts for agents | all, since an agent repeats the name to the person | Templates that a person has replaced are theirs |
| Guide, website, README, internals, specs | all. README and *Getting started* say once "formerly Wallfacer", for whoever looks for it | Sections of the changelog for released versions: they are history |
| Command, files of a release, title of a release | `neutron`, `neutron-<system>-<processor>` | |
| Variables | `NEUTRON_…` | The old ones are read too |
| Folder | `~/.neutron` | |
| Names of backup files | `neutron-…` | What is in the zip, `wallfacer-backup.json`, so that every version can restore every backup. The daily backup also counts and deletes the files with the old name |
| Reflog of a person's repository, author of our own commits | "neutron: work landed", `Neutron` | "wallfacer: not committed yet": the commit is found again by it |
| App at GitHub, manifest for Slack | the names that the forms propose | An app that a person has made is theirs |
| Repository, import path, packages | | An address: imports, checksums, the signatures of releases and the line that installs hang on it, and a person sees it only in links |
| `refs/wallfacer/`, files in `.git` | | Computers of a team find the key of a board by it, and working copies their beginning |
| Entries in the keyring | | They cannot be listed, and a locked keyring cannot be converted |
| Cookies, storage of the browser, `__WALLFACER__`, `X-Wallfacer-…`, user agent | | Each would sign somebody out or forget a layout |
| Client IDs `wallfacer` and `wallfacer-cli`, audience `wallfacer` | | They are registered at latere.ai, and a server that is older accepts no other |
| `"wallfacer"` as the sender of a message or the holder of a rule, name of the service in traces | | Stored in tasks; read by programs only |
| `wallfacer_…` in `/metrics` | | The one name that people type and that stays: an alarm whose series is gone is silent |

## The folder

`neutron run` renames `~/.wallfacer` to `~/.neutron` before it reads anything. The other commands use the folder
that is there and move nothing, as with [conversions](../local/stored-format.md).

1. It needs the folder alone, by the locks that a conversion takes, and asks at its address for a server up to
   v0.8.0, which holds none. On Windows it lets go of the locks right before the next step, because an open
   file keeps a folder from being renamed.
2. `os.Rename`: one step, because both names are in one folder. A link in the place of `~/.wallfacer` is renamed
   as a link.
3. It writes a **file** `~/.wallfacer` with one line that names the new folder.
4. The usual conversion follows, in the new folder. It repeats step 3 when a start was cut off before it: the
   tasks still name the old folder then (`copies`, below).

**When renaming fails** (Windows while something has a file of it open, a folder that is a mount, another server
that uses it) the old folder is used, the log says why, and the next start tries again. Nothing depends on the
name, so nothing is refused and nothing is ever copied.

| There is | Used |
|---|---|
| only `~/.neutron`, or neither | `~/.neutron` |
| only the folder `~/.wallfacer` | it, and `run` renames it |
| both, and `~/.neutron` is ours: it has `.env` or `worktrees`, which every start makes, `server.lock` of a restore or `server.json` of `neutron auth` | `~/.neutron`. The log and `neutron doctor` name the other and `neutron run -home ~/.wallfacer`, which opens it. Two histories cannot be joined without a guess |
| `~/.neutron` with other things only (an empty one is no obstacle) | It belongs to another program: `~/.wallfacer` if it is there; else the start ends and names `-home` |

**An older version that is started afterwards** cannot make its folder, because a file is in its place, and
ends. A link would be worse: v0.8.0 looks at no number, and would write its old form over the tasks. Nothing at
all would show an empty board. The file goes at the first start after 90 days, and nothing needs it.

**`-home` and `NEUTRON_HOME`** name a folder that a person has chosen. It is never renamed. A path in a flag or a
variable, such as `DATA_DIR`, that leads to `~/.wallfacer` or into it after it has moved is read as the same path
in `~/.neutron`; otherwise the board would be empty.

**Three things hold the path of the folder:**

- *Tasks* name their working copies (`worktree_paths`, `review_session_dir`), and each copy its repository in the
  file `.git`. `format.json` of the tasks gets the field `copies`, the folder that these paths begin with. When
  it is not the present one and is gone, the conversion changes the beginning of the paths and the links. This
  also serves tasks in another `DATA_DIR`, a `-home` that somebody has moved, and a restored backup.
- *Worktrees of v0.8.0* are known to the person's repository by their old path. The conversion writes the new one
  there, because git forgets a worktree that is not where it was. Where the repository is away at that moment,
  `Copy.entry` goes by the file `.git` in the worktree, which names the entry. Otherwise a staged change or an
  unfinished rebase is lost when the worktree becomes a copy.
- *The entry in the keyring and the cookie of the session* have names made from the path (`secretRing`,
  `sessionCookieName`). For `~/.neutron` both are still made from `~/.wallfacer`, by one function. Otherwise
  GitHub, Linear, Slack, calendars and teams are disconnected for whoever keeps secrets in the keyring, and the
  console asks to sign in again.

**What it costs:** Claude Code keeps its conversations by the path in which it runs. So the agent of a task that
is open begins a new conversation the next time, once. It is told the task and what happened, as whenever a
session is gone (`startOver`), and the timeline says so. Chats are not affected, since they run in the person's
folder. To leave the copies of open tasks at the old place would avoid it, but then `~/.wallfacer` stays as long
as one such task does, and everything that looks through the copies has to look in two folders.

What a tool has stored with the path of a copy in it, such as a Python environment, does not work any more and has
to be set up again. The guide says so.

## Variables

- `NEUTRON_X` for every `WALLFACER_X`, and `NEUTRON_WEB_ADDR` for `WALLFACERD_ADDR`.
- **In the environment**, the first thing that the program does is to set the new name from the old one, unless it
  is set, and to remove the old one. All other code knows one name. Removing matters: `IsOwnSecret` and the
  filter of a preview go by the name, and an old `WALLFACER_SERVER_API_KEY` that stays would reach every agent.
- **In the file of the settings**, `internal/migrate` changes the names, also in lines that are commented out,
  whenever it finds old ones. So a restored backup and another `--env-file` are covered. `neutron auth` converts
  them too, because they say whether secrets are kept in the keyring.
- **Which wins:** the new name over the old one in the same place, and the environment over the file, as today.
- **The log** has one line at the start with the old names in the environment and their new ones, never a value.
- **For agents** (`…_TASK_DIR`, `…_BOARD_JSON`, `…_SIBLING_WORKTREES_JSON`, `…_AGENT`) both names are set, because
  conversations that go on and people's own instructions use the old ones. Hooks are new and get only the new
  names.
- `install.sh` reads `NEUTRON_VERSION` and `NEUTRON_INSTALL_DIR`, then the old ones, which v0.8.0 and the guide
  have told people.

## The command

The program does the same under any file name and calls itself `neutron`.

| Installed by | After the update |
|---|---|
| The script | `neutron`. A `wallfacer` of ours in the same folder becomes a link to it, on Windows a copy, so that cron, aliases and habits go on. Whoever is new gets no second name |
| A file that was downloaded | Whoever puts it in the place of the old one goes on typing `wallfacer`. The guide says to name it `neutron` and to delete the old one |
| `go install` | The file is called `wallfacer`, after the repository. It has no console, so the guide does not offer it, and that stays |
| Homebrew, container | We have none. Whoever builds an image names the file themselves |

- The script does not write over a `neutron` that is not ours: the client of OpenStack's network service has the
  same name. Ours has the module path in it, which `grep` finds.
- For a version up to v0.8.0 the script asks for the file with its old name. New releases have the new names
  only: twice as many files would ask everybody which one to take, and a script that wants the old one fails
  aloud.
- `newer.updateCommand` takes a program with either name.

## Computers and servers of different age

Nothing between them has a name that changes, so any order of updates works as it does today. The lock of the
database (`"wallfacer web " + schema`) stays too: during an update an old and a new process share it.

## One place for the name

- **`internal/product`** has `Name`, `Command`, `Folder` and `Prefix`, the old ones, and the functions that read
  the old ones. Paths, variables, file names, titles and app names are made from it; the console has the same in
  `lib/product.ts`. A sentence has the name in it as a word: it is read and translated as a whole.
- **`internal/product/stays.txt`** is the only list of exceptions. A line is a pattern, the files in which it
  holds, and the reason: the import path, the addresses on GitHub, `refs/wallfacer/`, `'wallfacer-` in the
  console, `testdata/`, released sections of the changelog, this spec.
- **`scripts/rename-product.go`** goes through all files that git tracks, leaves what the list names, and
  replaces the rest in its three spellings (`Wallfacer`, `wallfacer`, `WALLFACER`), also in identifiers and
  comments. It then runs the generators. Running it again changes nothing.
- **A test in `internal/product`** reads the same list and fails with the file and line of every other old name.
  It also fails for a line of the list that matches nothing, so the list does not outlive its reasons.

The script is what makes the change safe beside other work. Its result is a commit of its own and is never
edited: what needs a hand is a commit before or after. A branch that is still open runs the script itself and is
then merged, so both sides have made the same change; the test finds what a merge brings in. After a conflict,
take either side and run it again.

## No folder of ours in a repository

There is none, and there will be none under either name: a repository belongs to its people, and what Neutron
needs to know is in `~/.neutron`. What a team wants to share about a repository goes into one file, `neutron.yaml`, if
they make it. See [How a task is checked](task-hooks.md#hooks-of-a-repository).

## Outside the code

For the owner, in this order. The repository is not renamed, so the import address and the signatures need
nothing.

| | If it is forgotten |
|---|---|
| 1. Look whether the name is free to use for software of this kind: OpenStack Neutron is known | It has to change once more |
| 2. On the web server: `/tools/neutron/`, the right of the key `SITE_KEY` to write there, and a permanent redirect from `/tools/wallfacer/` with the rest of the path | The release cannot publish the website, or old links lead nowhere |
| 3. At latere.ai: the name that people see for the clients `wallfacer` and `wallfacer-cli`. Not their IDs | The page to confirm a sign-in asks about Wallfacer |
| 4. On GitHub: description, website and preview picture of the repository | A shared link and the search show the old name |
| 5. The GitHub App, when there is one for everybody, is registered as Neutron | GitHub shows the old name to everybody who connects |

## Steps

After the open branches are joined. Each step takes lines out of `stays.txt`, runs the script and adds what needs
a hand, so each can be joined alone and leaves everything working. The guide changes with each. No release
between 1 and 4, because it would have two names. Steps 1 to 4 are built.

| Step | What |
|---|---|
| 1. Words | `internal/product`, the list, the script and the test. Screens, messages, texts for agents, guide, website, specs. Command, variables and folder are still in the list |
| 2. Command | Help, `Makefile`, `install.sh`, files of the release, `newer` |
| 3. Variables | Old names at the start and in the settings, both for agents, `postgres.prefix` in `.lateregate.yaml` |
| 4. Folder | Keyring and cookie first, then `copies` with the next format, `Copy.entry`, renaming, `doctor` |
| 5. Pictures | With the new logo: 34 of the guide, 2 of the README, the film in 4 forms, the card. The address of the website, after point 2 above |

The notes of the release begin with the new name, and say that scripts which read `~/.wallfacer` need the new
path.

## Tests

- `run` in a home with a folder of v0.8.0 that has a task with a staged change, a waiting task, a routine, a chat
  and a connection in the keyring: all are there afterwards, and the folder is `~/.neutron`. With a folder
  of a build after v0.8.0, whose cookie is named after the path, the browser stays signed in.
- The start is cut off after each step of the move, and the next one ends in the same state.
- The folder cannot be renamed: the server runs with the old one, and the next start moves it.
- Each row of the table of folders. A folder of `-home` keeps its name.
- `DATA_DIR=~/.wallfacer/data` shows the same tasks as before.
- An agent and a preview get no old name of a secret. With both names set, the new one counts.
- `install.sh` over `wallfacer`: both commands start the new program. Beside a foreign `neutron` it stops.
- `neutron web` with `WALLFACER_DATABASE_URL` alone uses the database.
- A backup from before is restored, and its settings count.
- The script runs twice: the second time changes nothing.
