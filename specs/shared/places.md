---
title: "Places: Where the Work on a Task Is Done"
status: drafted
depends_on:
  - specs/shared/core-api-and-clients.md
  - specs/cloud/local-edge-and-server/shared-board.md
  - specs/cloud/latere-integration.md
affects:
  - internal/core/
  - internal/place/
  - internal/runner/
  - internal/executor/
  - internal/store/
  - internal/teamboard/
  - internal/server/
  - internal/edge/
effort: xlarge
created: 2027-01-01
updated: 2027-01-02
author: changkun
dispatched_task_id: null
---

# Places: Where the Work on a Task Is Done

The work on a task is done on the computer at which a person sits, on another computer of theirs, or
on a machine in the cloud that exists for this one task. This page says how a task gets its place,
who leads it, what the server and the computers keep, and what an agent can reach in each place.

The first place is built. The others are not, and neither is the wall around agents that
[Safety](#safety) asks for.

**Who is not signed in has everything on this computer**: tasks, data and agents. Nothing of it goes
to a server of Wallfacer. Signing in adds two things that a person can choose, a copy on the
server and work in the cloud. Without a network, a computer goes on with the tasks that are its own,
signed in or not.

## The parts

```mermaid
flowchart TB
  clients["Apps and the console"]
  subgraph computer["Wallfacer on a computer"]
    corea["Core<br/>tasks, projects, schedule, automation"]
    files[("Files")]
    here["This computer<br/>worktrees, agents, tests"]
    corea --> files
    corea --> here
  end
  subgraph server["Wallfacer on a server"]
    coreb["The same core"]
    people["People, organizations"]
    db[("Postgres")]
    coreb --> db
    people --> db
  end
  subgraph cloud["Cloud"]
    machine["A machine for each task"]
  end
  host["Git host"]
  clients --> corea
  clients --> coreb
  corea <-->|"what both may know"| coreb
  coreb --> machine
  here <--> host
  machine <--> host
```

A person can have several computers with Wallfacer, and as many machines in the cloud as tasks that
run there. How many run at once is a limit of the workspace and of the plan that pays for them.

## One place and one lead

**Each task has one place, and the core at that place leads it.** To lead a task is to start it, to
decide what follows, to run its checks and to land it.

| Place | Led by | When the computers are off |
|---|---|---|
| This computer | its core | the task waits |
| Another computer of the person | the core there | the task waits for it, and says so |
| The cloud | the core of the server | the task goes on |

- A task has its place from the start, also while it is in the backlog: the one that the workspace
  has chosen, unless the person picks another for the task.
- Automation runs in both cores, each for the tasks that it leads. So no task is started twice, and
  the two need not ask each other.
- A routine and a chat have a place in the same way. A routine in the cloud starts on time with
  every computer off.
- Nothing moves to another place by itself. A task whose computer is away waits for it, because the
  work so far is there.

**A person starts work on another computer by giving the task that place.** The computer finds it
when [the two sides are brought together](#what-is-kept-where), and starts it by its own rules. To
stop it or to answer it is a change of the task as well. So the server sends no command to a
computer. A stolen sign-in can still give it a task, which is what [Safety](#safety) is about.

**A task changes its place as work is
[handed over](../cloud/local-edge-and-server/shared-board.md#handing-over-work)**: what is in the
working copies is committed and pushed, and the new place begins at that commit. The next agent has
the text of the task, its messages and the commits. The conversation with the first one stays where
it was.

## What the core asks of a place

The core decides and the place does. The border between them is one interface, so that the core is
the same whether the code is beside it or on a machine far away:

```go
// Package place is the border between what Wallfacer decides and where the code is.
package place

// A Place is where the code of a workspace is, and the work of its tasks.
type Place interface {
	// Repository returns a folder of a workspace as git knows it.
	Repository(folder string) Repository
	// Files returns the files of a folder, which need not exist.
	Files(folder string) Files
	// Work returns what was done for a task, in all folders of its workspace.
	Work(task *store.Task) Work
	// Ask has an agent do a run, and returns the exit code of its program when it has ended. While the
	// agent works, told gets what it does. The end of ctx ends the agent at once. The error is a
	// NotStarted when no agent has worked.
	Ask(ctx context.Context, run Run, told Told) (exit int, err error)
	// Running returns the agents that work now.
	Running(ctx context.Context) ([]Running, error)
	// Check runs the command of a hook on work, such as the tests of a project, and writes what it
	// prints to out as it comes. The error says why the hook has not passed.
	Check(ctx context.Context, hook hooks.Hook, on hooks.Work, out io.Writer) (hooks.Outcome, error)
	// Serve runs a program of an app for as long as it wants, and writes what it prints to out.
	Serve(ctx context.Context, program Program, starts func(), out io.Writer) error
	// Print runs a command line in a folder and returns what it prints, no more than most.
	Print(ctx context.Context, folder, line string, most Most) (Printed, error)
	// FreePorts returns a port that nobody uses for each of those that are wanted.
	FreePorts(ctx context.Context, wanted []int) []int

	Copies

	// Beside returns the folder that is beside the working copies of a task.
	Beside(owner string) TaskFolder
}

// A TaskFolder is where a task and its agents hand each other files. Agents write in it, and no
// link that they make leads out of it.
type TaskFolder interface{ … }

// Copies are the working copies in which agents work. The place decides where they are. It makes
// room for those of a task (Plan), removes them (Close), and knows what is left of any.
type Copies interface {
	// Copy returns the working copy of a folder that is at dir. It need not be there.
	Copy(folder, dir string) Copy
	…
}

// A Copy is a folder of the person once more, for somebody to work in. It is made, opened, mended
// and removed. Its files can be named as they are at a moment, compared, and put back.
type Copy interface {
	Landing
	…
}

// Landing is what is done to a copy whose work is to go somewhere else. Each step that only the
// code decides is one call.
type Landing interface {
	// Pending and Save commit what is there.
	…
	// Fit puts the work on a base. The error is a Conflict, or a Clash in a folder without git.
	Fit(ctx context.Context, onto Onto) (Changes, error)
	// Messages and Reword read and write the messages of the commits that nobody else has yet.
	…
	// Marked, Resolved and Besides say what somebody has made of a conflict. Undo takes work back.
	…
	// Land gives the folder of the person the work, and CanLand says whether that would work.
	CanLand(ctx context.Context, home Home) error
	Land(ctx context.Context, home Home) error
	// Receive is Land for the copy of a lead that gets the work of a part.
	Receive(ctx context.Context, part Part) error
}

// A Run is a piece of work for an agent: the prompt, the folder, the model, what the agent may do,
// and the task that it is for, if any.
type Run struct{ … }

// Told gets what happens in a run, as it happens.
type Told struct {
	// Agent is told of each thing that the agent says or does, and knows afterwards what came of it.
	Agent *harness.Listener
	// Began is called once there is an agent that works: until then the run can wait for others to
	// end. stop asks the agent to end, and gives it a moment to put its things away.
	Began func(stop func())
	// Stdout and Stderr get what the program prints, as it comes.
	Stdout, Stderr io.Writer
}

// A Repository is a folder as git knows it. It is asked for its branch and its remote, and it
// switches, fetches and pushes.
type Repository interface {
	Versions
	Targets
	…
}

// Targets are the branches that work goes onto: where they are, which commit work is put on for
// each way to land, and getting a commit from the remote or to it. It brings a branch of the person
// together with that of the remote.
type Targets interface{ … }

// Versions are the commits of a folder, and the files in them: the log, a text as it was, such as
// the hooks that a repository brings, and what is not committed. It saves files in a commit and
// undoes one.
type Versions interface {
	Committed
	…
}

// Committed is what the commits of a folder have, for somebody who reads it and is not to reach
// anything else: a file or a folder at a commit, the names of all files, the lines with some words,
// where two histories part, and the whole change between two commits.
type Committed interface{ … }

// Files are the files of a folder as they are now, whether or not git knows them. A file is named
// by its path in the folder.
type Files interface {
	// ReadsFiles lists, reads and watches them, and finds the file that a path from a browser means.
	ReadsFiles
	// ArrangesFiles makes, renames and deletes what a person points at, and nothing outside of the
	// folder, whatever a link leads to.
	ArrangesFiles
	// WritesFiles saves a file, and writes, adds or moves several of them, all or none.
	WritesFiles
}

// Work is what was done for one task.
type Work interface {
	// Patches are the changes in each folder, whether its files are there, are away or have landed.
	Patches(ctx context.Context) ([]Patch, error)
	// Lost, InConflict and Behind say what is wrong with it.
	…
	// Target is the branch that the work in a folder goes onto, and Begins the commit after which
	// its changes begin. Changed and Commits list them.
	…
	// Unsaved says what would be lost if the copies were closed.
	Unsaved(ctx context.Context) error
	// PutAway takes the files from the disk until Copy.Open is asked for them. What was not
	// committed is kept.
	PutAway(ctx context.Context) (Leftover, error)
	// OnTarget, Incoming, OnlyMerged and LookAt say what a landing asks of the work: whether it is
	// there already, what it gets from the target, and which changes a person has to see.
	…
}
```

Nobody opens a place or a folder first. A question finds its answer whether the files of a working
copy are there, are put away or are on a machine that sleeps. Who is about to work in a copy opens
it, which writes the files when they are away, and otherwise changes nothing.

There are two of them. **This computer** is `internal/place/computer`, which works with `workcopy`
and `executor`. **The cloud** does the same on a machine. Another computer is no third one: its own
core leads the work, and its own place does it.

What is in a repository, such as specs, hooks and the instructions for agents, belongs to the code.
The core asks a place for it, and the server has none of it.

## The cloud

**Each task has a machine of its own.** It is made when the first agent or check needs it, stops
when nothing happens on it, and is removed when the task is over. Its files survive a stop. They do
not survive the time that a plan gives a machine, so the work is pushed to the branch of the task
after each turn, and a new machine goes on from there.

**An agent runs there in one of two ways**, and the model that a person has chosen decides which, as
it [does on a computer](models-not-programs.md):

| | Topos | The program of another maker, such as Claude Code or Codex |
|---|---|---|
| What is started | A session at the Agents capability of Latere, which opens the machine itself | The program, in a sandbox of the Environments capability |
| What comes back | The events of the session | What the program prints, read by the `harness.Harness` that reads it on a computer |
| Where it is built in | An `Ask` of its own, which tells the events of the session: [Hosted Agents](../cloud/latere-integration/topos-remote-executor.md) | The same `Ask` as on a computer, with a second `executor.Backend` beneath it |
| Pays for the model | Credit at Latere | An API key, or credit at Latere |

Latere publishes how
[Claude Code runs in such a sandbox](https://platform.latere.ai/docs/environments/getting-started)
with a key that never enters it. Work in the cloud takes such a key, or credit. The plan of a person
at Anthropic or OpenAI pays for work on their own computers only, see [Open](#open).

**A machine works on while the server starts again.** Such a place is asked for a run that has begun
already, by its ID. It tells what follows, and starts no second agent.

**Landing happens at the git host.** The machine has pushed the branch, and the server lands it by
the rules of the workspace: it merges the pull request, or has the machine bring the branch up to
date and push to the target. Checks run on the machine first. Every computer gets the result with
its next fetch. A repository without a host cannot have work in the cloud.

## What is kept where

**Each thing has one place where it is changed, and everywhere else is a copy.** So nothing has to
be merged, and no side has to guess which of two versions is right. It is the rule of
[shared boards](../cloud/local-edge-and-server/shared-board.md#where-what-is), and holds for what
one person has on several devices as well.

| What | Changed at | Copies |
|---|---|---|
| Text of a task, its place, order, tags and messages; projects, routines, notes, whiteboards | the server, once the workspace is there, else this computer | each computer that has the workspace |
| How a task stands, what it waits for, results of checks, pull request, costs | whoever leads the task | the server, and the other computers from there |
| The conversation with an agent, its steps and the changes, of a task or a chat in the cloud | the server | each computer that has the workspace |
| The same of a task or a chat on a computer | that computer | none. Another device that asks is [shown](#from-another-device) it |
| Code, specs, hooks | the repository | each checkout |
| Settings of the person, such as the language and the models that they prefer | the server when they are signed in, else this computer | their computers |
| Folders, programs, limits, which hosts an agent may reach | the computer that it is about | none |
| Keys, sign-ins, variables, paths | the computer that it is about | none |

**A workspace is on its computer alone until the person puts it on the server.** That is a decision
for each workspace, as sharing a board is, and the question before it says what goes. Being signed
in sends nothing by itself. Once it is there, a phone has it with the computers off, and another
computer can open it.

**A task or a chat in the cloud is the same on every device**, also one that was begun on a
computer. The server has its conversation as it is written, and so a browser and a phone show it
with the computers off. The computer follows it, shows it like any other, and keeps a copy for the
time without a network. What a person writes to the agent goes to the server from wherever they are.

**To give a task the cloud puts this one task on the server**, where its workspace is on a computer
alone: its text, its messages, the conversation from then on, the name of the workspace, and the
checks and the branch that it is for. What an earlier agent said on the computer stays there, and so
do the other tasks of the workspace. A chat goes to the cloud in the same way.

**One loop brings the two sides together**, the one that
[shared boards have](../cloud/local-edge-and-server/shared-board.md#on-the-computer). It compares
what both have and does not repeat what has happened, so an hour without a network makes no
difference: a task that was written on the train is on the server in the evening. When a text was
changed on both sides, the one of the server counts, and the other stays in the history of the task.

**Both programs use one interface for storage**, with files behind it on a computer and Postgres on
the server. Tasks have it (`store.StorageBackend`, with files only), and chats, projects, routines
and notes get it when they move. What goes from one side to the other are the types of the contract.
No side knows the files or the tables of the other.

### From another device

A phone asks the server, which answers with what it has: the tasks, how they stand, and all of a
task in the cloud. In the same network a phone can ask the computer directly, as today, and then
needs no server.

**What only a computer has is passed on, and the server cannot read it.** The request goes over the
connection that the computer holds to the server. Two things can be asked for in this way: the
conversation and the steps of a task on that computer, and its changes. The terminal, files,
settings and anything that changes something cannot be.

- The computer and the device encrypt it between them. They agree on a key when the person adds the
  device, with a code that one shows and the other reads.
- A person switches it on for each computer. It is off at first, and apart from the switch that lets
  work come from elsewhere.
- A browser gets its page from the server, and so cannot hold a key that the server is not to know.
  It shows what the server has, and says that the rest is on the computer. This takes an app.

## Safety

An agent reads what strangers have written, and may do what it says. So what counts is what it can
reach, and the place limits that. It does not depend on the program that runs or on what it was
told.

Today most programs run on a computer with all rights of the person: Claude Code is started with
`--dangerously-skip-permissions`. Codex brings a sandbox of its own, which lets it write only into
the folders of the task and for temporary files.

| | On a computer | In the cloud |
|---|---|---|
| Who can have work done there | The person whose computer it is, and nobody else | The person who has put the task there |
| Files | The working copies of the task and the tools. Nothing else in the home folder can be read, apart from the sign-in of the program itself | The repositories of the task. No machine sees another |
| Network | The hosts that the computer allows: the model, the git host and the sources of packages, and what the person adds | The hosts that the workspace allows, enforced outside the machine |
| Keys | Stay with the program and with git. Keys for SSH, for clouds and in the keychain are out of reach | None are on the machine. They are added to a request on its way out, and only for the host that they belong to |
| What is written down | Each start and its origin, on the computer itself | Each start, on the server |

**The computer has the last word.** What may run on it, in which folders and with which hosts, is
set there and cannot be widened from elsewhere, not by the server either. A person switches on for
each computer that work may come from their other devices. It is off at first, and the computer
shows each start that came this way.

**No work from elsewhere without the wall.** A person who sits at the computer can see what an agent
does there. Somebody who has stolen a sign-in would otherwise have a shell on every computer of that
person. So a computer takes a task from the server only when it can hold the agent within these
limits, and says so when it cannot. On macOS the system has what it takes, and on Linux
`bubblewrap`. The
[local runtime of Cella](https://github.com/latere-ai/cella/blob/main/docs/local-runtime.md) uses
both and is the first candidate. It has nothing for Windows, so a computer with Windows takes no
work from elsewhere until there is a wall for it.

**The server has no code and runs no agent.** It knows more than before, though:

- The text of the tasks in a workspace that a person has put there.
- The conversations of tasks in the cloud. They quote code. Without them nobody could read or answer
  such a task while the computers are off. They come only from tasks that a person has put there,
  which the question before the first one says, and they are deleted with the task.

For a task on a computer, [the data boundary](../cloud/data-boundary-enforcement.md) stays as it is:
the server cannot read its code, its changes or the output of its agent.

**What holds for automation holds in each place.** It lands nothing that was not checked, and starts
nothing with a text that somebody else has changed since the person last saw it.

## Steps

| # | Step | Needs |
|---|---|---|
| 1 | `internal/place` with this computer behind it. The core does not use `runner`, `workcopy` and `executor` any more but through it. Nothing changes for a person. It goes [one subject at a time](#the-border-one-subject-at-a-time) | |
| 2 | The wall around agents on macOS and Linux, for every start, at first as a choice | 1 |
| 3 | Chats, projects, routines and notes behind the interface for storage | |
| 4 | The server has the core and its store. A person puts a workspace there, and a phone shows it with the computers off | 1, 3 |
| 5 | The cloud with Topos | 4 |
| 6 | The cloud with the programs of other makers | 5 |
| 7 | A computer takes work from the other devices of the person | 2, 4 |
| 8 | A phone shows the conversation and the changes of a task on a computer | 4, and an app for the phone |

What belongs to one person in `core.App`, such as settings, keys and connections, comes with the
owner of the board from step 4 on, because the server has many of them.

### The border, one subject at a time

Step 1 moves code and changes no behavior. Each row can land alone:

| Subject | What goes behind the border |
|---|---|
| What git knows, for the core | Every question of `internal/core` to git: branches, remotes, the changes of a task, conflicts, and where its work begins. This is the first row, and [it is built](../../docs/internals/architecture.md#the-border-to-the-code) |
| The same for the API | The questions of `internal/handler` to git, such as who wrote a line, and its buttons for branches. It is built, too: a handler reads the request and the core asks the place |
| Chats and specs | The commits of specs: what a chat has written (`internal/agentsession`), its undo, the archive, and the repository for specs that are kept in the app (`internal/spec`, `internal/specplace`). It is built: a `spec.Place` has the place of its folder, and asks it |
| Agents | `Ask`: the start of an agent, for a task, a chat or anything else, and what it does until it ends. It is built: the choice of the model, what a failure means, retries and the limit for an agent that is silent stay with the caller |
| Checks | `Check`: the commands of [hooks](task-hooks.md), and the file with which a repository brings its own. It is built: which hooks run, how long one may take, how many run at once and what follows from how one ends stay with the caller |
| Landing | `Landing` of a copy, `Targets` of a repository and what `Work` says of them: every step between accepted work and its branch, here and at the remote. Syncing a branch or a working copy, merging a part, handing work over and taking it back use the same steps. It is built: whose turn it is, hooks, pull requests, who hears of a problem and what is stored stay with the caller, see [why it is several calls](#decisions) |
| Working copies | `Copies`, `Copy` and what `Work` tells of them: what makes, puts away, repairs and removes them, and the files and commits in them. It is built: when a task needs its copies, who may change them at a time and how long files stay is decided by the caller. Which hooks a copy has had is noted in it |
| The folder of a task | `TaskFolder`: what the agents of a task are given to read, and what they write for others, beside the working copies. It is built: what is in the files, when they are written and what follows from them stay with `internal/runner` |
| The files of a folder | `Files`: what the explorer shows, saves, renames and deletes, the lines under comments, the files that a prompt can name, and the texts of specs. It is built: who may see a folder, what a name may be, whether a file has changed since it was opened, and what a change to specs is stay with the caller. The long texts of a prompt are files as well, and `internal/material` still writes these itself |
| Releases | The commands of a release, its history, and what a commit says of who accepted it. It is built: which tags are versions and which comes next, when a fetch is tried again, whose work a line is, and why a release is not made stay with `internal/release`, `internal/shipping` and `internal/record` |
| Reviews of pull requests | What the commits of a pull request change, and the files and lines of a commit that an agent without tools asks for. It is built (`Committed`, a part of `Versions`): what an agent may ask for, how an answer is cut and the order of files stay with `internal/pullreview` and `internal/codebase` |
| The address and the keys of a repository | Where the remote of a folder is, which says what repository at a host it belongs to, and the keys that show who can read one: those of [shared boards](../cloud/local-edge-and-server/shared-board.md) and of the [comments on specs](../cloud/local-edge-and-server/comment-keys.md). It is built (`Address`, `Keys`): the form in which two computers name the same repository stays with `internal/coordinator`, and what a key is for, how long it is used and what a server keeps of it stay with `internal/boardkey` |
| Other commands of a project | The programs of a [preview](../../docs/internals/preview.md), and the command that reads the [faults of production](../intent/production.md). It is built (`Serve`, `Print`, `FreePorts`): the phases of a preview, its log, its limits and the search for its page stay with the caller, and so does what the end of a command means |

`TestParts` in `internal/cli` fails when a package above the border reaches git, starts an agent or
runs a command line itself. It also fails when `internal/core`, `internal/handler`, `internal/spec`
or `internal/specplace` opens a file itself. The exceptions are in it with a reason each.

## Tests

- Without a sign-in, no request goes to a server of Wallfacer, whatever a person does.
- The same tests run against each `Place`: a folder is found again, a run that has begun is not
  started twice, and work that was not pushed is never lost without a question.
- The same tests run against both stores.
- Two cores with the same tasks: each starts only those that it leads, also when they have not met
  for a day.
- A text that was changed on both sides is that of the server everywhere, and the other is in the
  history.
- An agent that tries to read a key for SSH, to write beside its folder and to reach a host that is
  not allowed fails at each.
- A computer without a wall, and one that has not switched it on, starts nothing that came from the
  server.
- A task that was made on a computer and given the cloud shows the same conversation there and in a
  browser, also after the computer was away, and no other task of its workspace is on the server.
- What the server has of a task on a computer holds nothing of the output, the changes and the
  folders, and what it passes on is not readable there.
- A device without the key, and a computer that has it switched off, get and give nothing. A request
  for the terminal, a file or a change is refused by the computer.

## Decisions

**The place decides who leads.**

| Way | What speaks for it | Why not |
|---|---|---|
| The server leads every task | One place that decides | Without a network nothing starts or lands on the computer at which a person sits, and who is not signed in would need a second way |
| The computers lead every task, those in the cloud too | The server stays as it is | Work in the cloud stops between two steps when the laptop is closed, and two computers have to agree on who goes on |
| **The core at the place leads** | Each of the two goes on without the other | The core has to work above files and above Postgres |

**One place for each change, and no copy of the folder.** To copy `~/.latere` from one side to the
other would bring keys and paths along, and would end with two versions of a task that were both
changed. The files would also become a format that programs of different versions have to agree on.
Data types that merge by themselves (CRDT) solve the second problem for texts and not for a task
that was started on two sides.

**A machine for each task and not one for each person.** One for a person would be a second computer
that is always there: it keeps its files and has everything set up. But tasks on it see each other's
files and keys, a fault ends them all, and it costs while nobody works. With one for each task,
several run at once without touching each other.

**Programs of other makers run beside Topos and not inside it.** Topos is an agent: it asks the
model and runs the tools. Claude Code and Codex do the same for themselves. Inside Topos, each of
their steps would have to be translated into its log, and two programs would decide about the same
permission. A sandbox runs any program, and Wallfacer can already read these.

**Work in the cloud lands at the git host.**

| Way | What speaks for it | Why not |
|---|---|---|
| A computer of the person fetches the branch and lands it | The landing that exists is used as it is | Work waits until a computer is on, although it was given to the cloud so that it does not have to |
| The server has a clone and lands there | One way for every repository | The server would have code |
| **The git host merges, or the machine of the task pushes to the target** | It lands with every computer off, and the server has no code | Needs a repository at a host, and a credential there that the server may use |

**A landing is several calls and not one.**

| Way | What speaks for it | Why not |
|---|---|---|
| One call lands the work | The core knows nothing of bases, conflicts and branches | Between two steps somebody else decides: a hook checks the work on its new base, an agent resolves a conflict, a person looks at changes that they have not seen or answers a question about the branch. The place would have to ask the core for each of them, and to know again where it was when a server starts anew |
| A call for each command of git | The place is thin | The core would know refs and the order of commands, a machine far away would be asked dozens of times, and a folder without git would need a second way |
| **A call for each step after which the core decides or stores something** | The core has the order and what follows, and the place everything that only the code decides. A landing that was cut off asks again and goes on | The interface has more calls |

**What is passed on is encrypted.**

| Way | What speaks for it | Why not |
|---|---|---|
| The server reads what it passes on | Works in a browser too, and needs no key for each device | Code and output of every task go through the server in the clear, also from workspaces that were kept away from it for that reason |
| Nothing is passed on | No more to build | Away from home, a person sees that an agent waits and not what it has done |
| **Encrypted between the computer and the device** | The server learns only that something was asked | A key for each device, and not in a browser |

**The same core on the server, and not a whole Wallfacer for each person there.** A copy of the
program for a computer, on a machine in the cloud, would need no change of the core. It would have
to be awake for each routine and each look at the board, though, and a team would have no common
place.

## Open

- **For whom the server acts while the person is away.** A routine in the cloud needs a sign-in at
  Latere and one at the git host. How long the server may keep them, and how a person takes them
  back, is to be decided before step 5.
- **How a private repository gets to a machine** that Wallfacer has asked for itself (step 6). Cella
  cannot fill a folder from git yet, so the first command on the machine has to clone, with a
  credential that is added on the way out.
- **Plans of Anthropic and OpenAI in the cloud.** No sign-in may be on a machine, and no way is
  known to use either plan without that. This has been read and not tried:
  - Claude Code takes a
    [token that holds for a year](https://code.claude.com/docs/en/authentication#generate-a-long-lived-token).
    It is sent as a header, so it could be added on the way out like a key. Somebody would have to
    keep it for the person, and
    [Anthropic's page on this](https://code.claude.com/docs/en/legal-and-compliance#authentication-and-credential-use)
    says that a product may not. A person may sign in to the program where it runs, and then the
    sign-in is on the machine.
  - Codex [renews its sign-in itself](https://learn.chatgpt.com/docs/auth/ci-cd-auth) and writes it
    to a file beside it, which only one machine may use. So it cannot be added on the way out.
- **Which programs work inside the wall.** macOS refuses to start a sandbox inside another one that
  has different rules (tried on macOS 26), and Codex brings one. Claude Code keeps its sign-in in
  the keychain, which the wall closes. Step 2 begins with these two.
- **Latere in use.** That its sandboxes keep files over a stop, and how long it takes until one is
  ready, has been read and not tried.
