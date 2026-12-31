---
title: Workflows That Agents Make
status: drafted
depends_on:
  - specs/shared/agents-and-workflows.md
  - specs/shared/messages-between-tasks.md
  - specs/shared/task-hooks.md
  - specs/local/working-copies.md
  - specs/local/stored-format.md
affects:
  - internal/flow/
  - internal/runner/
  - internal/work/
  - internal/store/
  - internal/handler/
  - internal/prompts/
  - internal/migrate/
  - internal/parts/
  - internal/teamboard/
  - frontend/src/agents/
  - frontend/src/board/
  - frontend/src/task/
  - frontend/src/stores/
  - docs/guide/agent-graph.md
  - docs/internals/agents.md
effort: xlarge
created: 2026-12-29
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Workflows That Agents Make

The agent of a task can split its work into **parts**, which other agents do at the same time. It is then the
**lead**: it writes the parts into a file and ends its turn. Wallfacer runs them, checks them, brings their work
together, and calls the lead again when there is something to decide.

## Decision

The plan is data, the lead decides what comes next, and Wallfacer runs it. There is no script.

| Who | Owns |
|---|---|
| Lead | Which parts there are, every change of the plan, the result of the whole |
| Wallfacer | Start, order, places, retry, stop, going on after a crash, checks, merging |
| Person | The goal, stop, a message to the lead or to a part, the merge of the task |

**Why not a script**, as Claude Code runs one:

- A script needs a tool of the program or a way to the server. The programs have neither in common
  ([what every one can do](messages-between-tasks.md#what-every-harness-can-do)). All of them can write a file and
  end a turn.
- What decides a loop or a condition here is a text: an answer, a review. A script has to ask a model as well.
- After a crash a script is run again from the top with stored answers. A list of parts has nothing to repeat.
- A person can read a list, and stop one line of it.

A script is better at one thing: the same step for hundreds of items without a decision between them. Here the
lead writes parts for groups of items, at most 20 in one file.

### Where the first design did not fit

| The design | What the code says | Here |
|---|---|---|
| One engine: a fixed workflow is a plan that nobody changes | The steps of a workflow share one copy, see files that are not committed, go on in their conversations and send work back (`back_to`). As parts, each would get a copy, a merge and a review | A workflow is the order **inside** one task, parts are **below** a task. Each part runs through `flow.Execute`, so there is still one engine |
| Both dynamic orders go | *First agent delegates* is what this spec builds, and people have chosen it by this name | It stays and runs on parts. *Agents hand off freely* goes |
| A part is merged by the landing code with another target | `landing` is tied to acceptance, the line of the person's repository, rules, pull requests and the record | Its lower functions are used, as a sync does already |
| Only a part that changes files has a copy | A part that reads would see files change under it when another one is merged | Every part has a copy |
| Work is merged when a part is done | The lead can be working in that copy: it was called for another part, or the person wrote | Merged only while no turn of the lead runs. Until then the part waits and holds no place |
| Another agent checks each part | A part that only reads leaves no change that a review could look at | Only parts that change files. The lead judges an answer |
| The lead asleep is a task at work | `in_progress` takes a place. With one place, no part could ever start | It is `waiting`, and shown under *In progress* |

## What it stands on

| Assumption | If it does not hold |
|---|---|
| Parts mostly change different files | Merges conflict and go back to agents. It costs turns and loses nothing |
| An agent can write this JSON | It is told all mistakes at once and tries again. After 3 files in a row that cannot be used, the task waits for the person |
| Bringing one part into the copy of the lead takes seconds | A person's message to the lead waits that long |
| The lead remembers the plan | Codex and Topos do not go on with a conversation. So the state of all parts is a file, and no prompt relies on memory |

**What varies**: the program and model of each agent, the places for work at the same time (also one), the number
of folders in a workspace, folders without git, the name of the branch, the rules of an organization.

**Constraints**

- Only files and the end of a turn. No code asks which program runs.
- No hard limit on money, tokens or parts. A budget informs.
- The lead cannot call a part done. A part cannot split again.
- A part may do no more than its lead: it has the same folders and accounts, and only agents of the same workflow.
- Only the task lands, once, by the person or the automation that they have switched on.
- What can be merged alone is a task and not a part. The lead is told so and names it in its answer.

## When a task has parts

When its workflow has the order *First agent delegates* (`dynamic: true`, as today). The first agent is the lead.
The others are agents that it can give a part to. With no others, all parts are done by the agent of the lead.

A new workflow comes with Wallfacer: **Implement in parts**, with one agent and this order. A person chooses it for a
task or as the [usual one of the workspace](agents-and-workflows.md), so there is no new setting.

**No other task may split its work**, and *Implement* stays as it is. This holds until the owner decides otherwise. If
every task could, each would have about 400 more words in its prompt, and agents would split what one does faster.
After some weeks of use, time, cost and returned parts can be compared with those of *Implement*.

A task has no parts when an organization lets [nothing](../cloud/governing.md) start without a person: a part is work
that nobody has started. The lead is not told of parts then, and does all of it itself.

## The file

The lead writes `$WALLFACER_TASK_DIR/parts/plan.json`. It is read once, at the end of the turn, and removed.
Where a program cannot write there, the answer ends with the line `--- plan` and the same JSON, as for messages
and evidence.

```json
{
  "why": "Import and export share only the format, so that comes first.",
  "parts": [
    {"name": "format", "do": "Write the fields of the file as types in src/format.ts. The present ones are in docs/file.md.",
     "done": ["Each field in docs/file.md has a type"]},
    {"name": "old-files", "do": "Find every place that reads the old file. Answer with path and line of each.",
     "reads": true, "size": "small"},
    {"name": "import", "do": "Read the file in src/import.ts with the types of src/format.ts. …",
     "done": ["A file of version 1 opens", "A broken file is refused with its line"], "after": ["format"]},
    {"name": "export", "do": "…", "done": ["What was exported can be imported"], "after": ["format"], "review": "consensus"}
  ],
  "cancel": []
}
```

| Field | |
|---|---|
| `why` | One sentence for the person: why the work is split so, or why the plan changes |
| `name` | What the part is called everywhere, and how it is found again |
| `do` | All that its agent has to know, at most 16 KB as in a message. Longer material is a file that it names |
| `done` | The requirements, at most 12 of 200 characters. Each is a given one in the [evidence](task-hooks.md#evidence) |
| `after` | Parts whose work it builds on |
| `reads` | It changes nothing, and its answer is the result |
| `size` | `small`: the *Model for titles and summaries* of Settings, for simple work. Left out or `""`: the model of the task |
| `review` | `one` (if left out), `consensus` or `debate` |
| `agent` | The short name of another agent of the workflow |

**The file has only what changes.** Parts that it leaves out stay as they are, so a forgotten line cancels nothing.
A part that is there under its name gets the new text: one that has not begun is replaced, one at work gets it as a
message, one that is blocked, failed or stopped goes on with it, in its copy and its conversation. What the file
leaves out of such a part stays too. The same text again changes nothing.

**A part that is blocked, failed or stopped may get another `agent` or `size`**, so that work which was too much for
one can go on with another. Cancelled and added under a new name, it would lose its copy and its history. A new agent
begins a conversation of its own in the same copy. It is told that it takes the part over, and where the last answer,
evidence and review are. The first one goes on in its own conversation if the part comes back to it. `after`, `reads`
and `review` cannot change once a part has begun, and `agent` and `size` not while it works, is reviewed or merged.

**A field that nobody knows is a mistake.** Left out without a word, a `depends_on` in place of `after` would start a
part too early, and only its work would show it.

A file is taken whole or not at all. Its mistakes go to the lead at once, in the same run and in one message, each with one
sentence:

| When | Sentence |
|---|---|
| No JSON | The plan could not be read: *line 4: invalid character '{' after array element (expecting ',' or ']')*. |
| A field that nobody knows | There is no field "depends_on" in "export". There are: "name", "do", "done", "after", "reads", "size", "review", "agent". / There is no field "tasks" in the plan. There are: "why", "parts", "cancel". |
| Neither a part nor a name to cancel | The plan is empty. |
| A first plan of one part that changes files, or whose parts all wait for each other | No two parts can run at the same time. Do it yourself, or split it so that two can. |
| More than 20 parts | The plan has 24 parts. One file can have 20. |
| A bad name | "Import CSV" cannot be a name. Use 1 to 40 of the characters a–z, 0–9 and "-". |
| A name twice | Two parts have the name "import". |
| The name `lead`, to which parts write | "lead" is the name of the agent that splits the work. Use another one. |
| The name of a part that is done or cancelled | "import" is done and cannot change. Add a part with another name. / "import" was cancelled and cannot change. Add a part with another name. |
| More than another `do` and `done` for a part at work | "import" is at work. Only its "do" and "done" can change now. |
| Another `after`, `reads` or `review` for a part that is blocked, failed or stopped | "import" has begun. Its "after", "reads" and "review" cannot change. |
| No `do`, or a long one | "import" has no "do". / The "do" of "import" is longer than 16 KB. Name a file in place of its content. |
| No `done` on a part that changes files | "import" changes files and has no "done". Add at least one requirement. |
| Too many or long requirements | "import" has more than 12 requirements, or one longer than 200 characters. |
| `after` or `cancel` with an unknown name | "export" comes after "fromat", and there is no such part. / "cancel" has "fromat", and there is no such part. |
| `after` with a cancelled part, also when this file cancels it and a part that is queued comes after it | "export" comes after "format", which was cancelled. |
| A circle | "import" and "export" wait for each other. / "import" waits for itself. |
| `cancel` with a part that is done | "import" is done and cannot be cancelled. |
| A name in `parts` and in `cancel` | "import" is in "parts" and in "cancel". |
| Another `size` | The "size" of "import" can only be "small", or "" for the model of the task. |
| Another `review` | The "review" of "import" can be "one", "consensus" or "debate". |
| `review` on a part that reads | "old-files" changes nothing, so it has no "review". |
| An unknown `agent` | "import" has the agent "writer". There are: "implement", "reviewer". |
| An agent that only reads, for a part that changes files | "import" changes files, and the agent "reviewer" only reads. |
| From a part | A part cannot be split. Ask the lead with a message to "lead". |
| The workflow has a fixed order, or a rule is against it | This task cannot have parts. |

The rule about a first plan is the only one on the use of parts that can be checked. The rest is in the prompt.

## What is stored

A part **is a task** of the kind `part`. Turns, messages, evidence, reviews, output, usage, stop and copies are those
of every task; a struct inside the task would need all of them a second time.

```go
const TaskKindPart TaskKind = "part" // beside "" and "routine"

// Part is what a task of the kind part has besides: Task.Part.
type Part struct {
	Lead    uuid.UUID
	Name    string       // Task.Title too, so nothing makes one up
	Reads   bool
	Small   bool
	Review  hooks.Method // empty when it reads
	Returns int          // how often its work did not fit the copy of the lead
	Dropped bool         // the lead has begun again from nothing; only the costs count
}

// PlanChange is one file that was taken: Task.Plan of the lead.
type PlanChange struct {
	Turn                      int
	At                        time.Time
	Why                       string
	Added, Changed, Cancelled []string // names
}

// PartsCount is how far the parts are, and what they have used: Task.Parts of the lead.
type PartsCount struct {
	All, Done, Going int
	Usage            TaskUsage
	WorkedMS         int64
}
```

- `do` is `Prompt`, `done` is `Criteria`, `after` is `DependsOn`, the agent is the workflow `agent/<short name>`. The
  commits in the copy of the lead are `CommitHashes`.
- **The lead has no list of its parts.** `Store.PartsOf(lead)` finds them. "4 of 7" is `Task.Parts`, which the store counts
  with each change of a part and does not save, so that a card needs nothing else.
- New parts and their `PlanChange` are one change of the store. The file is removed afterwards; read again after a
  crash, it changes nothing.
- **`ListTasks` and what is built on it leave parts out.** Over 25 places would otherwise have to skip them, and one that
  is forgotten puts a part on the board. The few that need them ask `Store.ListWork`: recovery, places, the
  collection and repair of copies, the usage, and the stream of the board. A part is found by its ID like any task.
- **The stream has parts beside the tasks**: an event `parts` before each `snapshot`, and `part-updated`. A page that knows
  neither shows what it showed before.
- `internal/parts` reads and checks the file, as `internal/evidence` does with its own. The type `part` in
  `internal/runner` (the work of a task in one folder) gets another name first.

## The states of a part

No new state. The lead sleeps in `waiting`; `Task.WaitsForParts()` tells it apart, as `WaitsForAnswer()` does for a
question.

| On screen | Status | Who brings it there |
|---|---|---|
| Queued, or *Waits for format* | `backlog` | Wallfacer, from the file; and after a failure that passes by itself |
| Working, Reviewing | `in_progress` | Wallfacer, when all of `after` are done and a place is free |
| Merging | `committing` | Wallfacer, when evidence and review have passed. It holds no place |
| Done | `done` | Wallfacer: its work is in the copy of the lead, or its answer is there |
| Blocked | `waiting` | The agent of the part asks the lead; or Wallfacer after the last round, see [Circles](#circles) |
| Failed | `failed` | Wallfacer, when no retry is left |
| Cancelled | `cancelled` | The lead by the file, the person by *Stop part*, or the end of the task |

## Turn by turn

| # | Lead | Wallfacer |
|---|---|---|
| 1 | Reads the code, writes the file above, ends its turn | Checks the file, commits what the lead has changed, creates the parts, starts `format` and `old-files` |
| 2 | Asleep | `old-files` ends. `format` shows its evidence, passes its review, is merged into the copy of the lead. `import` and `export` start from there |
| 3 | Asleep | `import` is merged. `export` asks: "Which separator?" The lead is called at once |
| 4 | Answers with a message to `export`, ends its turn | `export` goes on |
| 5 | Asleep | `export` is merged. Nothing runs and nothing can start: the lead is called |
| 6 | Looks at the whole, fixes a little, shows its evidence, ends its turn without a file | No part is open: the task goes on as every other, with its hooks and to the person |

**The lead is called** when no part works, is merged or can start; when a part is blocked or has failed; and when the
person writes. A single part that is done does not call it, because each call reads the whole conversation again. A
lead that wants to look in between ends its plan there.

- The call is a message from Wallfacer with a new topic, `parts`. One that was not read yet is replaced by the next.
- It needs a free place, as an answer of another task does, and comes before new parts. A message of the person needs
  none, as today. Parts go on while the lead works.
- **A turn that leaves parts open is not the end of the work.** No evidence is asked for and no hook runs. The
  automation does not submit, review, sync or summarize the task, and it does not count as waiting for the person.
- **A turn without a file and without an open part is the end.** A blocked or failed part is open. If only such parts
  are left, the lead gets one more message that names them: change them, cancel them, or do their work.
- A part writes to `lead` and to nobody else. The lead writes to a part by its name.
- Other tasks write to the lead as before. Parts are not on `board.json`, and two that change one file are not told of
  it as tasks are: the merge finds it.

## Copies and merging

**Before a part starts**, the lead's changes are a commit: with `commitWorktrees`, so with a written message and the
commit hooks of the person. It is made at the end of each turn that leaves parts open. If a hook refuses it, the
lead gets the output, as at a landing.

**The copy of a part** is made when it starts, from the last commit of the lead's copy, so the work of `after` is in it.
`WorktreePaths` stays by the folder of the person: hooks, their confirmation, programs and settings are found as for
every task. A part that reads gets one too, without the hook `made`; what it changes is thrown away.

**A part is merged** in every folder of the workspace, one part at a time for each lead, in the order in which they
passed, under the lock for the copies of the lead (`Runner.copies`). The next turn of the lead waits for it. For that
a run has to take the lock at its start: today it does so only when a copy is made or repaired, and not when it goes on
in one that is in order.

1. Commit what the part has not committed, with the commit hooks. This is before the review.
2. Put its copy on the last commit of the lead's copy, in every folder (`Runner.rebase`).
3. Only when all of them fit, move the lead's copy forward to it. The history stays one line.
4. The part is `done`, its copy goes, and the evidence of the lead counts as from before the last change.

This was tried with `workcopy` and real git: `Deliver` brings the commits of both copies to the person's repository
without a branch, where each finds those of the other. The lead's copy is moved with `merge --ff-only`, and its `Refresh`
has the repository keep them. Then the copies of the parts were removed and `git gc --prune=now` ran, and the lead still
had everything. `gitbranch.Forward` cannot be used, because it takes the repository of a copy for its files; `workcopy`
gets a function `Forward` of its own.

**A folder without git** is copied from the copy of the lead with `foldercopy.Make`, and brought back with `Compare` and
`Apply`. This was tried as well: a file that two parts have written is reported as a clash, and the lead's copy still
finds its way back to the folder. Wallfacer then commits in the copy of the lead with the message of the part.

| What happens | What follows |
|---|---|
| The work does not fit | Its copy is as before, and nothing has moved in that of the lead. The agent of the part gets the message that a landing sends (`conflictMessage`), with "the work of the lead" in place of the branch. Then evidence and review again. After 3 returns the part is blocked |
| The lead has changed the same files | The same. Its changes are committed, so nothing of it can be overwritten |
| The lead has files that no commit holds, because the server stopped in its turn | They are committed before the merge. Git would refuse it otherwise, without losing any |
| A commit hook refuses the part | Its agent gets the output, as at a landing |
| The server stops in between | The step is done again. A copy that has the commit already is left alone |
| Two parts work alone and not together | Nobody has seen them together before. The lead has to show the whole, and `done` hooks and the review of the task look at it |

## Checks

A part that changes files is done when, in this order:

1. its evidence has an entry for each requirement; what is missing is asked for once, and what is still not checked
   goes to the lead as such,
2. the review has passed, by the method of the part. It is the function that `landing` uses, with the start of the part
   as the base of the change. A failure goes to its agent, 3 rounds at most,
3. it is merged. A rebase without a conflict does not repeat the review.

**Every part that changes files is reviewed**, also in a workspace that reviews no tasks: by one reviewer, unless the
file names another method. This holds until the owner decides otherwise. It costs one agent that reads for each part.
Without it nobody but its own agent has looked at a part, and the lead builds on it.

| Hook | For a part | For the task |
|---|---|---|
| `made` | Yes, when it changes files: its agent needs the packages. One that the person has not allowed yet, because the lead has changed the file, waits for them, and the lead is not called | Yes |
| `done` | No. Ten parts would run ten test suites at once, and the whole is tested anyway | Yes, after the last turn |
| `landing`, `landed`, `released` | No | Yes |

An organization that asks for a review asks for that of the task. The reviews of parts do not count for it.

## Stop, failure, restart

| Event | What happens |
|---|---|
| *Stop* on the task | The turns of the lead and of all parts end. Nothing starts or is merged until the person writes. The lead then decides which parts go on, by naming them |
| *Stop part* | It is cancelled, and the lead is called |
| The task is cancelled, deleted or run again from the start | So are its parts, in the same change. Restoring the task brings them back |
| The person writes to a part | It goes to its agent as for a task. For one that is over it goes to the lead, with the name of the part |
| The agent of a part breaks off | It is tried again as a task is, twice after a crash. Then it has failed and the lead is called |
| The lead breaks off | It is tried again in the same way. Its parts go on and are merged |
| The server restarts | Done parts stay done, queued ones queued. **A part that worked goes on by itself**, and so does a lead with open parts: with the message that the server was restarted and that it looks at its files first. Other tasks still wait for the person, as today |
| The files of a copy are gone | A part fails as a task does. The lead can cancel it and add another |

### Circles

Nothing limits what a plan may cost. These counts end one that gets nowhere:

| Count | Ends in |
|---|---|
| 3 failed reviews or 3 returns at the merge, of one part | Blocked, and the lead is called |
| `max_turns_alone` of the workspace (5, 0 for no limit), for the lead. **It begins again when a part is merged**, or a long plan that goes well would stop after five calls. A part has no such count: it goes on because of a turn of its lead, which has | The task waits: "Paused after 5 turns without you". Parts at work finish |
| 3 files in a row that cannot be used | The task waits for the person |
| 3 turns of a part in a row whose work cannot be committed | Blocked, and the lead is called |

A part that only reads does not begin the count again, so a lead that only asks questions stops. **What does not stop**
is a lead that keeps adding parts that pass. Each is a commit, a row and a sum on the screen, and the lead is told what
the budget has left. This follows from the decision that budgets only inform.

## What counts how

| | |
|---|---|
| Places | A part `in_progress` takes one of the workspace and one of the server, like a task. Lead asleep and merging take none. When one is free: messages, then parts, then the backlog, because begun work should end |
| Landing | Parts are never in the line of a repository. Others land while parts work |
| Costs | A part records its own. The card, the budget and `budget.md` have the sum of the task and its parts; the sums of a workspace count each once; the lists by task show it under the lead. Time worked is that of all agents, and the card shows the time since the start |
| Record in the commits | As today: the landing writes that of the task into each commit that is not published, also those of parts. A part has none of its own |
| Rules | They are about what lands, so about the task. *Nothing without a person*: no parts |
| Board of a team | The task is *In progress*. Parts and their number are not sent. It cannot be given to somebody else while parts are open |
| Notices, *needs you*, routines, map, search, dependencies, projects, titles, summaries | Only the task. A part gets no title and no summary written, which saves two agents for each |

## What the agents are told

**The lead**, once in a conversation, after what every agent is told (`parts.tmpl`):

> Other agents can do parts of this task at the same time, each in a copy of the files. Split it only when at least two
> parts can run at the same time, or when somebody who has not done the work has to look. Otherwise do it yourself.
> What can be merged alone is no part: name it as a task of its own in your answer. Up to {places} agents work at the
> same time here.
>
> To split it, write {file}: *the example, then one line for each field*
>
> Then end your turn. What you have changed is committed, and every part starts from there. So write first what
> several parts need. You are called when the parts have ended, when one needs you, or when the person writes. {state}
> has all of them, and {folder}/<name>/ what each has come to. Write a part again to change it. Put its name into
> "cancel" to end it. Answer its question with a message to its name.
>
> The task is done when you end a turn without this file and no part is open. Look at the whole then, and show how you
> checked it. If you cannot write there, end your answer with the line "--- plan" and the JSON.

**The lead when it is called**: one line for each part that has news, and paths for the rest.

> - import is done.
> - old-files is done.
> - export is blocked, because its work has failed its review several times.
>
> Not begun yet: docs waits for export.
>
> {state} has all parts of your task, and {folder}/<name>/ what each has come to: answer.md, evidence.json when it was to
> show something, and against.md when something is against its work.

`parts/state.json` is written before each turn of the lead and of a part: name, state, `after`, time, cost, commits, and
the paths of answer, evidence, what is against it and, until it is merged, copy.

**A part** (`part.tmpl`) is told, in this order: that it does one part of a task and that a lead has split it; that it
changes only what its part needs, cannot split it, and asks "lead" with a message when only the lead can decide; the
path of the whole task as a file, for orientation, and of `state.json`; then `do`. The evidence instruction follows with
`done` as the given requirements. It is not told of other tasks, notes or the budget.

**Cache.** The parts begin with the same text and what differs comes last. The lead has one conversation for all calls,
and nothing before its newest message changes. The cache of a provider lasts from minutes to an hour, and parts often
take longer: a call then pays for the whole conversation. That is why it is called for a batch, and gets paths and not
answers.

## Screens

**Card.** One, under *In progress*, from the first turn to the last. The line that says what the agent does says
"4 of 7 parts · 38m" while parts are open, with the time since the task began, also while the lead itself works.
Cancelled parts are not counted. A blocked part is no badge, because the lead takes care of it.

**Open task**, *Overview*: a section *Parts* above the text of the task, with the count beside the title.

```
Parts  2 of 4 done
Export needs its own separator, so there is a part for it.
✓  format         Done                                    6m
✓  old-files      Done                                    2m
◐  export         Reviewing                              14m
○  docs           Waits for export
```

- The line under the title is the last `why`. All of them are in *Activity*, each at its time, with the names of the
  parts that were added, changed and cancelled one press away.
- A row says what is done in the part now. When no agent works on it, it says why: *Done*, *Queued*, *Waits for* with the
  names of the parts before it, *Blocked*, *Failed* or *Stopped*.
- The rows are in the order in which the parts were added and stay there. Cancelled ones are folded at the
  end, behind one line with their number.
- A press anywhere on a row opens the part **in the same dialog**, with the name of the task above it to go back. A part
  is a task, so it has its *Overview*, *Activity*, *Changes* and field for a message without a new screen. It has
  no *Done*, *Review*, preview, project or tags; its menu has *Stop part*, which asks first, because the changes of the part are
  discarded. After the merge its *Changes* are read from its commits in the copy of the task, and are part of those of
  the task once that has landed.
- *Done*, *Review* and *Sync* on the task are absent while parts are open; *Stop* is there.

**Phone.** The same list. A row has the name, in full, and state and time below it. A part fills the screen, with the name of
the task beside the arrow back at the top.

**Agents.** *Order* has two entries, *In sequence* and *First agent delegates*. The drawing and the list of the second show the
first agent, and the others beside each other as agents for parts (`legsOf` with `handedOut`, which is there already). *Max hand-offs* goes.

## What becomes of the old orders

| Stored in a workflow | Becomes |
|---|---|
| `dynamic: true` | The same, now with parts |
| `topology: orchestrator-worker` | Dropped |
| `topology: mesh` | Dropped. The first agent is the lead |
| `max_handoff_depth` | Dropped |

`internal/migrate` changes the files once, with the next number of the [format](../local/stored-format.md). A file with
`topology: mesh` that is put there later is listed with the reason "it names an order that there is not". Tasks keep the
steps that they have recorded.

What changes for whoever used them, and is in the release notes and the guide:

- Agents work at the same time and in copies. Before, they shared one, one after the other.
- An agent cannot ask another one directly. It asks the lead, which adds a part: one more turn.
- A second request to the same agent is a new part with a new conversation, unless the first is not done yet.

It leaves `internal/flow` (`handOver`, `handsOn`, `mostHanded`, `usualDepth`, `Topology`, `Input.Asked`, `Returned`, `HandsTo`,
`Outcome.Hands`) and `internal/runner` (`sayHanding`, `sayAsked`, `sayReturned`, `office.crew`, `office.handed`,
`knowsHanding`). With `dynamic`, `flow.Execute` runs the first step only. This goes in the step that brings the
replacement, not before.

## Tests

Through a request, with the stand-in for agents and real git. Each is broken once to see it fail.

- Two parts run at the same time and a third after them; its files have the work of both. The lead has had two turns.
- With one place, a plan of three parts ends.
- Each refusal in the table, by its sentence; nothing of such a file is taken. The same by the answer (`--- plan`).
- A forgotten part goes on. The same file twice creates nothing.
- A part that has failed goes on with another agent, in the copy with what the first one has changed.
- Two parts change one line: the second is told, resolves it, and both changes are in the lead's copy. After three
  returns it is blocked, and the lead's copy has nothing of it.
- A part passes while the lead works: its work arrives after that turn, and no file changes during it.
- After the merge and `git gc --prune=now` in the person's repository, the task lands. The repository has no branch
  of a part, and its main branch has one line of commits with the record of the task.
- The same with two folders of which the second does not fit, and with a folder without git.
- A part whose review fails is not merged, whatever the lead writes.
- The server stops while one part works, one is merged and one is done: the done one has no second turn, the others end.
- *Stop* ends every agent. Cancelling and deleting leave no agent, copy or ref.
- Six calls with a merge between them do not pause; five without one do.
- No list, notice, count or team board has a part; the cost of the task is the sum, that of the workspace counts once.
- A second workspace on screen changes nothing. A rule against starting alone: the lead is not told, and a file is refused.
- Console: a row opens the part and the way back returns; the rows keep their places; the card counts.
- A stored workflow of each old order opens as described and runs.

## Steps

Each can be merged alone. Until step 5 only *Implement in parts* and a workflow with the order *First agent delegates* and
a single agent have parts. The old orders with several agents work as today until then.

| Step | What | Size |
|---|---|---|
| 1. Room for it (built) | The other name for the type `part`; the kind `part`; `ListWork`; `internal/parts` with the file and its refusals, which is there. Nobody sees anything | 20 files, 700 lines with tests |
| 2. Parts that read (built) | The file at the end of a turn, start, places, the lead asleep and called, messages, stop, restart, costs, prompts. A part that changes files is refused until step 3. Useful alone: several look for something at the same time | 25 files, 1,500 lines |
| 3. Parts that change files (built) | Commit of the lead, copies from its copy, evidence, review, merge, conflicts, folders without git, *Implement in parts*, guide and internals. Needs the methods of review | 15 files, 1,200 lines |
| 4. Screens (built) | Card, list, the part in the dialog, activity, phone | 15 files, 700 lines |
| 5. The orders | *First agent delegates* with several agents on parts, conversion, the page Agents; the old code goes | 22 files, 500 lines more and 600 fewer |
| 6. Save as workflow | See [Open](#open) | 8 files, 300 lines |

## Open

Decided here unless somebody objects:

- **Saving a plan as a workflow** is the last step. *Save as workflow* in the menu of the section *Parts* stores the
  parts in a field `plan` of the workflow. A lead is given it as a file to begin with and writes its own; it does not
  start by itself, because its texts are about another task. It is built when somebody has a plan to save.
- **`done` hooks for parts**: no. A lead that wants a test of a part writes it into `done`.
- **A part that is done cannot be asked again.** Its conversation is there, so it could. Wait until a lead needs it.
- **A copy could share packages with the lead's.** Each part installs its own by `made`. Measure it first.

## What this answers

The questions of [sessions that spawn and fork](sessions-that-spawn-and-fork.md), which keeps only the last two:

| Question | Answer |
|---|---|
| Task or session as the unit | The task. A part is a task that has a lead |
| What a spawn is on the board | A row in the open task and a number on its card |
| Context without a mess | An instruction and files by path; no conversation is shared. Each part has a copy |
| Git | Wallfacer merges into the copy of the lead. Only the task lands |
| Limits | See [What counts how](#what-counts-how) |
| Hosting | Nothing new: parts run where their lead runs |
| Fork as an action of a person; planning by fork | Open, there |

## Not in this spec

- Parts of parts, and a part in another workspace.
- Tasks that an agent creates. A lead can only name one.
- Subagents of a program. An agent may use them inside its turn, and Wallfacer knows nothing of them.
