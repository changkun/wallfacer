---
title: How a Task Is Checked
status: drafted
depends_on:
  - specs/shared/agents-and-workflows.md
  - specs/intent/landing-queue.md
  - specs/intent/shipping.md
  - specs/local/live-serve.md
  - specs/cloud/governing.md
  - specs/local/stored-format.md
affects:
  - internal/hooks/
  - internal/evidence/
  - internal/runner/
  - internal/store/
  - internal/handler/
  - internal/preview/
  - internal/migrate/
  - frontend/src/
  - docs/guide/
effort: xlarge
created: 2026-12-29
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# How a Task Is Checked

The agent that does a task also tests it, and shows for each requirement how it was checked. At four moments in
the life of a task Wallfacer runs what the person has set: commands, or an instruction for an agent. Nothing is
set at first.

## Problem

- **"Testing" is an agent that nobody understands.** The page Agents lists it without an instruction. It takes
  over work that another agent knows better, without that conversation, and answers PASS or FAIL. The agent that
  did the work can run the tests itself, and mostly has.
- **A verdict is no proof.** "Test passed" says neither what was looked at nor what was not.
- **What always has to happen is only a request.** Whether `make lint` ran depends on the agent.
- **The same thing is set in three places**: a command before landing in Shipping, the installation in the
  preview, the test in the automation. Only a preview installs packages, so the agent of the same task works
  without them.

## Model

| Name | What it is |
|---|---|
| **Hook** | A command or an instruction that runs at a **moment**: `made`, `done`, `landing`, `landed`, or `released`, which is `landed` for a release |
| **Hook run** | One run of a hook for a task: on which files, how it ended, its output |
| **Evidence** | What the agent shows for each **requirement**, one thing that has to be true when the task is done |
| **Review** | A hook that comes with Wallfacer: other agents look at the change, by a [method](#review) |

```go
type Hooks map[Moment][]Hook // package hooks; in the order in which they run

type Hook struct {
	Run       string   // a command line, or
	Ask       string   // an instruction for an agent, or
	Review    Method   // how other agents look at the change: one, consensus or debate; at landing only
	Reviewers []string // the model of each; empty: chosen by itself
	All       bool     // a consensus needs all of them
	Rounds    int      // of a debate; 0: 1
	Name      string   // empty: the command, or the first words of the instruction
	Within    string   // folder in the repository in which the command runs
	Windows   string   // the command there, if it is another one
	Again     []string // for made: files whose change makes it run again, such as a lock file
	Minutes   int      // 0: 15 for made, 30 for the others; at most 240
	Model     string   // for an instruction; empty: that of the settings
	Changes   bool     // the agent may change files
	Variables string   // file with secrets; landed and released only, never from a repository
}
```

`Workspace` gets `Hooks` and `HooksOf map[folder]Hooks`, in place of `Shipping.Check` and `Program.Prepare`. A
repository can have the file `wallfacer.yaml` at its root with the same names. It is one file and no folder, and other
things that a team shares about a repository can get a key beside `hooks` later:

```yaml
hooks:
  made:    [{run: npm ci, within: frontend, again: [frontend/package-lock.json]}]
  done:    [{run: make lint test}]
  landing: [{run: make check}, {review: one}]   # or consensus, debate
```

**Whose list counts** is decided for each moment: the person's exception for the repository, else its file, else
the workspace. Lists are never mixed, and an empty one means that nothing runs. Only Review is different, so
that a file cannot switch it off: it runs when the workspace, the file or a rule asks for it. The method is that of
the file, if it names one. The person's
exception for the repository can switch it off, but not against a rule.

| Moment | Command | Agent that only reads | Agent that may change files |
|---|---|---|---|
| `made` | yes | no | no |
| `done` | yes | yes | yes, the changes are part of the work |
| `landing` | yes | yes | no: only its own agent changes accepted work |
| `landed`, `released` | yes | yes, the answer is in the history | It becomes a new task, because its changes have to land too. Such a task starts no other |

A command fails when its exit code is not 0. An instruction fails unless the answer ends with the line PASS, as
in a workflow (`howToJudge`). A command runs in each repository that the task has changed, at `made` in each
copy. An instruction runs once for the task and sees all copies. The workspace is always that of the task
(`homeOf`), whichever is on screen.

**What has passed is not run again** on the same files: same command, same folder, same tree
(`place.Copy.Snapshot`). *Run again* does it anyway.

## The moments

Hooks run in the order of the list. Only at `done`, agents that change files come first and agents that read
come last, so that the commands see the final files.

| `made` | The working copy is made |
|---|---|
| When | Before the first agent. Again when a file of `Again` has changed since (a sync, a rebase, the agent), and when a copy that was put away is opened: ignored files such as `node_modules` are not saved |
| Where, input | In each copy. `WALLFACER_BASE`, the commit where the work begins |
| Changed files | Tracked ones are taken back and named in the history. They would be in the diff of the task |
| On failure | The task does not start: `failed` with the new reason `hook` and the end of the output. The first failure ends the moment, and automation does not try it again. Later in the task the failure goes to the agent, as at `done` |

| `done` | The agent says that it is done |
|---|---|
| When | The whole workflow has ended normally, files have changed since the last time, and the agent does not wait for an answer |
| Where, input | In the copies as they are; nothing is committed for it. `WALLFACER_BASE`. An agent gets the requirements, the evidence and the change |
| Changed files | They stay, are part of the work and are named. This is how a formatter works |
| On failure | All commands run. The agent hears of all failures in one message: command, exit code, the last 8 KB, the path of the whole. After 3 rounds without a word from the person the task waits for them |

Whether the [evidence](#evidence) is complete is looked at before. That is always so and is no hook.

| `landing` | Before the merge |
|---|---|
| When | Agents after the acceptance and the commit, **before** the task has its turn in the line. Commands in the turn, after the rebase, where the check is today |
| Where, input | In the copies; a command sees exactly what will be published. `WALLFACER_BASE`, `WALLFACER_COMMIT` |
| Changed files | Dropped, as today: all of the work is committed |
| On failure | No merge. The first failure goes to the agent, and the task keeps its place. After 3 returns (`MaxLandingReturns`), or when a command fails on the same files again, it goes to the person |

| `landed`, `released` | Afterwards |
|---|---|
| When | The work is on the target; with a pull request, when Wallfacer learns of the merge. `released`: after the tag. One after the other in each repository |
| Where, input | In a new copy of the commit, never in the person's folder. `WALLFACER_COMMIT`, `WALLFACER_VERSION`, the file of `Variables` |
| Changed files | Thrown away with the copy |
| On failure | Told once, as a notice and on the card. The task stays done, and no agent hears of it |

`shipchoice.Command`, which makes a release, is the release itself and stays.

## How a command runs

- **Shell and environment**: `internal/pkg/shell`, so `sh -c`, on Windows `cmd /S /C`. The environment of the
  programs of the preview (the server's without `WALLFACER_*`), and `NO_COLOR=1`, `GIT_TERMINAL_PROMPT=0`,
  `WALLFACER_MOMENT`, `WALLFACER_TASK`, `WALLFACER_FOLDER` (the person's folder) and the inputs above. The
  variables of git, such as `GIT_DIR`, are removed.
- **No text of a task is put into a command.** A title with `$(…)` would run.
- **Not possible is not failed.** A program that is not there (126, 127) or a limit that is reached goes to the
  person. An agent would change good code. `cmd` does not tell the two apart, so on Windows the agent is told,
  as today.
- **How many**: commands take no place of an agent. At `made` and `done` two run at the same time on a computer
  (`MaxTestParallel`, from now *Checks at the same time*); at `landing` the line is the limit. An agent of a
  hook takes a place, and its cost counts for the task.
- **Stopping**: a hook is entered in `workingAgents`, so *Stop*, *Cancel* and the end of the server end it with
  all that it started. A container that it started elsewhere stays.
- **After a crash of the server** `made`, `done` and `landing` run again. `landed` and `released` do not,
  because deploying twice can do harm: the person is told that the end is not known.
- **Output**: a file in the data of the task, `hooks/<run>.log`, without colors, at most 1 MB with the middle
  left out. The agent has a copy at `$WALLFACER_TASK_DIR/hooks/<name>.log`.
- **Secrets**: up to `landing` a command knows no more than a preview does, and an agent can see its output.
  Secrets come only with `Variables`, and that output goes to no agent. Its values, and those of variables with
  `KEY`, `TOKEN`, `SECRET` or `PASSWORD` in the name, are replaced by `•••` before anything is stored. This
  finds exact copies only and is [no promise](https://docs.github.com/en/actions/reference/security/secure-use).
  No output goes to a server or a team.
- **Time**: a landing takes what its commands take, as today: with 5 minutes, 12 tasks land in an hour. Agents
  add nothing to the line, and what has passed at `done` is not repeated when nothing else came in. `made` is
  new time for each task; the caches of the package managers are shared.

## Evidence

| Kind | For | Has |
|---|---|---|
| `picture` | Something on a screen | PNG, JPEG, WebP or GIF, up to 5 MB |
| `test` | A fault, or behavior with a test | The command, its end now, and for a fault its end before the change |
| `output` | Everything else that a command can show | The command and its output |
| `none` | What was not checked | Why |

**Asked for** by a new template, `evidence.tmpl`, for every agent that changes files: test your work yourself,
list what the task asks for, show each one, say openly what you did not check. It names the start commands of
the workspace's programs, so that the agent can make a picture. A conversation has it once, and again when the
requirements or the programs have changed. A later turn has one line: bring it up to date. It is no setting, and
a task that changes no files needs none.

**Handed in** as `$WALLFACER_TASK_DIR/evidence/evidence.json`, with the pictures beside it. That folder lies
beside the copies, so nothing in it can be committed.

```json
{"requirements": [
  {"says": "The theme stays after a reload", "by": "picture", "file": "dark.png"},
  {"given": 1, "by": "test", "run": "go test ./internal/theme", "before": "--- FAIL: …", "after": "ok …"},
  {"says": "Works with the account of a bank", "by": "none", "why": "There is no test account."}
]}
```

`{"question": "…"}` in its place says that the agent waits for an answer. Then no hook runs. Claude, Grok Build,
OpenCode, Pi and Topos can write to the folder; Codex gets it with `--add-dir`, as for messages. From an agent whose
sandbox lets it write only in the copy, the answer ends with the line `--- evidence` and the same JSON, the pictures are
in `.wallfacer-evidence` of the copy, which its git ignores, and Wallfacer takes them out after each turn, before
anything is committed. Every agent is told both ways, so no code knows the programs apart.

**What a requirement is.** The lines of *Requirements* in the form of the task (`Task.Criteria`, before
"What a test should check") and the acceptance list of its spec are given, with numbers, and none may be
missing. The rest the agent lists from the prompt and the messages, at the end, when it knows what was asked. No
other agent splits the task before: that costs a call for each task, and guesses. Whether the list leaves
something out is a question for Review.

**Complete** means that each given requirement has an entry and each entry what its kind needs. If not, the
agent is asked once in a run, at its end. The answer to that is not the result of the task, unless the agent has
changed files again. What is still missing is shown as not checked. When nothing at all is shown and a file has
changed, the whole of the work was not checked. Work without a changed file has nothing to show.

**Kept short**: at most 12 requirements of 200 characters and 2 KB for each output. Only the last evidence is
kept, in the data of the task. An entry that a turn has left as it was although it has changed files says "before
the last change", counts as not checked, and is asked for with what is missing. The file of the agent has `"old": true`
there until it has checked it again. Commits of the base branch that came in without a conflict change nothing in this. The task has the numbers only (`Evidence{Shown, NotChecked, Nothing}`). It stays on this computer, because
a picture can show anything.

It is the word of the agent, and the screen does not call it more. Wallfacer vouches for its hook runs.

## Review

Off at first. It has a method, which is a choice of the workspace with an exception for each repository, and can be
another one when a person presses *Review* on a task:

| Method | What happens | Passed when | What can be set |
|---|---|---|---|
| **One reviewer** (the usual one) | An agent that did not write the change looks at it once | it says PASS | model |
| **Consensus** | Several look at the same time. None knows of the others, and each has another provider as far as accounts are connected | more than half say PASS, or all, if that is set | number (3), majority or all, models |
| **Debate** | Reviewers name faults, one reviewer after the other. The implementing agent answers, and the reviewer keeps or withdraws each fault, in rounds, until nothing is left open | no fault is left open | reviewers with their models, most rounds |

A method is one function from the work to a verdict: PASS or FAIL, each requirement with whether it is met, the faults
with file and line, and the vote of every reviewer. What starts a review, what follows from its verdict, how it is
stored and how it is shown is the same for all of them, and knows no method by name.

- **A reviewer** has a new conversation, rights to read only, the requirements, the evidence and the change. It says
  of each requirement whether it is met, names faults and what the list leaves out, and ends with PASS or FAIL.
  Reading only is [no wall](agents-and-workflows.md), so the files are compared afterwards and what it changed is
  dropped.
- **A FAIL** goes to the implementing agent, as any failure at `landing`, with the faults of all who said FAIL.
- **A vote that was lost is shown**, never dropped: "Passed, 2 of 3" opens the faults of the third.
- **A reviewer that gives no answer** does not count as a PASS. If too few are left to decide, the review could not be
  done, and the task waits.

It can also be pressed on a task that waits. The result counts at the landing while the tree is the same. It is
not repeated after a rebase, and then says "before 3 other changes came in".

## Hooks of a repository

- **Which version**: that of the target branch, read with git. At `made` it is the commit where the work begins,
  at `done` the tip, at `landing` the base of the rebase, afterwards the landed commit. It is never that of the
  working copy. For a folder without git it is the person's folder.
- **What is confirmed**: the SHA-256 of the path of the folder, a line break and the content of the file, as in
  [direnv](https://direnv.net). Any change asks again.
- **What is shown**: each command and instruction in full, by moment, and what differs from the version
  confirmed last. A file with characters that cannot be seen is refused, as in `shipchoice.Proposal`.
- **The answers**: *Allow*, or *Ignore*; then the list of the workspace counts. They are in
  `~/.latere/hook-trust.json`, are about this computer and in no backup.
- **Until then** nothing is skipped in silence. Automation starts no task there, a task at a moment waits, a
  landing leaves the line with the new problem `hooks`. One notice says so, also on a phone. The version
  confirmed before does not run instead: it is not the check that the repository asks for.
- **A task that changes the file** has to be looked at by a person: the file is always among the paths of
  `internal/look`. Accepting after the look confirms the new version, so there is one question, not two.

**What this does not protect from.** `make check` runs the Makefile of the task's branch, which the agent can
change. When a task changes a file that a hook uses (the script it names, `Makefile`, `package.json`), the open
task says "changes what checks it", and does not stop. Whoever wants that adds the file to the paths to look at.
An agent is a program of the same user; nothing here is a wall against one.

## Teams and rules

- **The person sets the hooks of their workspace.** A team shares them by the file in the repository, and each
  member confirms it.
- **An organization proposes and never runs.** Its proposal for shipping has hooks for `landing` in place of
  `check`, which a member takes with one press.
- **A computer runs the hooks of its own tasks.** `landed` runs once, on the computer that landed the work.
- **The rule that an agent looks at work** (`rules.Review: agent`) switches Review on. *Land without it* with a
  reason stays, and so do `Alone` and `OwnersRelease`.
- **The record of a commit** keeps its form: `Tested:` names the commands that passed, `Reviewed:` is from
  Review.

## Data and routes

```go
type HookRun struct { // in Task.Hooks: the last run of each hook in each folder, at most 40
	ID, Name       string
	Kind           hooks.Kind        // command, instruction or review
	Method         hooks.Method      // of a review
	Problems       int               // that stand after a review
	Moment         hooks.Moment
	Of             string            // hash of what ran, to find it again
	Folder         string            // empty for an instruction
	Trees          map[string]string // by folder, when it began
	Since          int               // changes of others that the work was put on afterwards
	Outcome        Outcome           // empty while it runs; passed, failed, impossible, stopped
	Answers        []HookAnswer      // Turn, Model and Outcome of each agent; none for a command
	Started, Ended time.Time
}
```

**No new state of a task.** At `made` and `done` it is `in_progress`, at `landing` `committing`, afterwards
`done`. What runs is the run without an outcome. `Task.HookRounds` takes the place of `TestFailCount`.

| Route | |
|---|---|
| `PUT /api/workspaces/{id}` | Takes `hooks` and `hooks_of` too |
| `GET …/hooks`, `GET …/hooks/proposals` | For each repository the list that counts, where it is from, whether it is confirmed; what its files suggest |
| `PUT …/hooks/trust` | `{folder, hash, answer}`; 409 when the file is another one by now |
| `POST …/tasks/{id}/hooks/{run}/again` | Run a hook again that ran at `done`, while the task waits |
| `POST …/tasks/{id}/hooks` | `{review: "one"}`, or another method: review it now. In place of `…/test` and `…/review` |
| `GET …/tasks/{id}/hooks/{run}/verdict` | What a review has found, by reviewer |
| `GET …/tasks/{id}/hooks/{run}/output` | The output, followed while the hook runs; `?answer=` for one of several agents |
| `GET …/tasks/{id}/evidence`, `…/evidence/{file}` | The list, and a picture |

Runs of `released` belong to no task. The workspace keeps the last 50, and Shipping shows them at the release.

## Proposals

The settings suggest, and nothing runs without a yes. The preview and the hooks read the files with one
function, which moves from `internal/preview/proposal.go` to `internal/hooks`.

| Found | Suggested |
|---|---|
| Lock file of npm, pnpm, yarn or bun | `made`: the installation that leaves the lock file alone, with `Again` |
| `Makefile` with such targets | `done`: `make lint`, `make test`. `landing`: `make check` |
| Otherwise `package.json`, `go.mod`, `Cargo.toml`, or a sign of pytest (`pyproject.toml` that names it, `pytest.ini`, `conftest.py`) | `done`: its scripts `lint`, `typecheck`, `test`; `go vet ./...`, `go test ./...`; `cargo test`; `pytest` as `uv`, `poetry` or Python runs it |

The first row and the others are looked for apart: a repository with a lock file and a `Makefile` gets both. A
folder below the top is looked at only where the top has nothing.

## Screens

**Settings of the workspace**, page *Hooks*, in place of the check in *Shipping* and the preparation in *How
the app starts*. Four rows: *After checkout*, *Agent done*, *Before it lands*, *After it
landed*. Each has its hooks as words that are pressed and a `+`; the third also has the switch *Review*. A suggestion has a
`+` before it, and one press takes it. With several repositories a menu chooses all or one. Hooks of a repository have its
glyph and are not edited here. Until they are confirmed the row has *Allow…*, which opens what is in the
file below it. The address names the open file, so that a notice and a task that waits can link to it.

**The open task, *Checks* of the overview**, one list ([Task Detail](console-redesign/task-detail.md)):

- *Requirements*: a row for each, with the glyph of its kind or the picture in small. A fault has `✕ → ✓`, what
  was not checked a dash and the reason. A press opens the picture or the output.
- *Checks*: a row for each hook run: glyph, name, time. A press opens the output, or what Review found. *Run
  again* and *Review* are in the head.

**The board.** While a hook runs, the card has the spinner of an agent with the name of the hook. Afterwards it
speaks only of exceptions: "`make test` fails", "2 not checked", "Hooks to allow". The switches *Test* and
*Review* leave the menu of the automation.

**Agents** shows the person's own workflows and agents. *Testing* and *Implementation* are gone from it, and so
is the group *For every task*. In a workflow the step is still called *Implementation*: it says what is
done there, and shows the model and the instructions that it works with
([Agents and workflows](agents-and-workflows.md#the-page)).

**Settings › Models** has the default model. Those for reviews and for small things, which are titles, summaries
and commit messages, have a row only once somebody has set them, and so has the number of checks at the same time under
**Execution** ([Settings](console-redesign/settings.md)). Each reviewer has its model in the review itself.

## What becomes of what is there

`internal/migrate` converts it once. Each step below that converts something raises the format by one.

| Today | Afterwards |
|---|---|
| `Check` of `Shipping` and `ShippingOf` | A command at `landing`, for the workspace or as an exception |
| `Program.Prepare` | A command at `made`, once if several programs have it. It now runs for each task. No notice says so, because no released version had a setup command. A preview runs `made` itself when its copy has not had it. It gets neither the environment file of the program nor `{port}`: before the merge no hook has secrets, and one that runs once for a copy has no port. What needs them belongs to the start command |
| `Autotest` or `Review` on | Review on |
| `Autosubmit` | Accepts when the agent ended normally, the hooks of `done` passed on these files and the evidence is complete |
| `implement-and-check` as a default, in a routine or a task | `implement`; Review on for the workspace if it was the default |
| An own workflow with the step `test` | Goes on: *Testing* is written as an own agent of the person that reads only, with the text of `test.tmpl` or their version of it |
| `LastTestResult`, `Tested`, `ReviewOutcome` and the like | Hook runs named *Test* and *Review*. Reports stay in the history. A test that runs during the update ends as stopped |
| `CustomPassPatterns`, `CustomFailPatterns` | Dropped: the exit code says it, and the console never offered them |
| `WALLFACER_TEST_MODEL`, `WALLFACER_MAX_TEST_PARALLEL` | `WALLFACER_REVIEW_MODEL`, `WALLFACER_MAX_CHECKS` |
| Costs under `testing`, `test`, `oversight-test` | Stay, shown as *Test* |

Removed: `execute_testrun.go`, `Work.Test`, `automation_tests.go`, `automation_review.go`, `test.tmpl`, and the
special cases for the slug `test` in `workers.go`, `briefing.go` and `budget.go`.

**Earlier specs that this changes**

- [Landing queue](../intent/landing-queue.md): "a landing never waits for an agent" now holds for the line. An
  accepted task with Review waits for its own agent, before its turn, and holds up nobody.
- [Shipping](../intent/shipping.md): "the choices are not kept in a file of the repository", because an agent
  could change the rule for its own work. For hooks, the version of the target and the confirmation answer that.
- [Live serve](../local/live-serve.md): the installation belongs to the task and no longer to the program.

## What others have learned

[Git](https://git-scm.com/docs/githooks) takes no hooks from the content of a repository, and GitHub can hold the
workflows of a fork until somebody approves them: whoever changes the check decides what passes. The hooks of
[Claude Code](https://code.claude.com/docs/en/hooks) can hold a turn 8 times in a row, then it ends: a check that
sends work back needs a limit. They work in one program only, so they cannot be the base here. In
[Cursor](https://forum.cursor.com/t/new-worktree-command-requires-approval-for-setup-steps/158484) the agent runs
the setup of a copy and gets stuck at questions for permission. Here Wallfacer runs it.

## Not in this spec

Hooks for chats and notes. Hooks at each use of a tool, which the programs of the agents have. Proof by
Wallfacer that a test failed before, for which it would run the new test on the first commit. Evidence in a pull
request.

## Work

| Step | What | Needs |
|---|---|---|
| 1. The base (done) | `internal/hooks`, `HookRun`, output files; commands at `landing` in place of `Check`; the section *Hooks* with this row | |
| 2. `made` (done) | In place of `Prepare`; `Again`; copies that were put away; the proposals for `made` | 1 |
| 3. `done` (done) | Commands and instructions, rounds, the message to the agent, *Checks* in the open task and on the card; instructions at `landing` too. *Run again* is at each hook and not in the head. The proposals for `done` and `landing` | 1 |
| 4. Evidence | Done. Template, folder and the way for a sandbox, storage, *Requirements*, the field of the form | |
| 5. Review (done) | The hook with its three methods, the rule, *Submit*; Testing has gone with its switches, routes and settings, and what is stored is converted. A model of its own for title, summary and commit message each is open | 3, 4 |
| 6. Repositories (done) | The file, confirmation, waiting in automation and in the line. A check that an organization proposes is offered as a hook at `landing` already | 1 |
| 7. Afterwards (done) | `landed`, `released`, `Variables`, hiding secrets, tasks made by a hook | 1 |

1 and 4 can begin at the same time; after 1 also 2, 3, 6 and 7. Each step updates its guide.

## Tests

Through a request or a command, with the stand-in for agents and real git.

- `made` fails: no agent has run, and the task has the output. It runs again after the lock file changed.
- `done` fails twice, then passes: one message for each round, and the path in it can be read. After the third
  failure the task waits, and a word from the person starts the count again.
- A program that is not there never reaches the agent. *Cancel* ends a command and what it started.
- A formatter at `done` is in the diff; a file changed at `landing` is not in the commit.
- While Review looks at one task, another one lands.
- The branch of a task changes `wallfacer.yaml`: the version of the target runs. After the landing nothing runs, and
  automation starts nothing, until the person has confirmed.
- A second workspace on screen does not change which hooks run. A value of `Variables` is in no stored output.
- Evidence arrives by the folder and by the answer. No picture is in the commit. What is missing is asked for
  once.
- Data of the earlier format with each row of the table above opens as described.

## Decided by the owner

1. **Automation never accepts work that has something not checked.** The task waits for the person. This is built with
   step 4, for a given requirement also when no agent has handed in anything, and for work that nothing is shown for.
   Work without a changed file has nothing to show, and goes on. When the agent changes accepted work because of a
   conflict or a failed hook, the same is asked before it is merged.
2. **There are several methods of review**, because each is right for some work: one reviewer, a consensus of several
   that look at the same time, and a debate. The three settings of the debate go to its method.
