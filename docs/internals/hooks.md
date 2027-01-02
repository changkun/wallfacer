# Hooks

A hook is a command, an instruction for an agent, or a review by other agents, that a person has set for a moment in the life of a task. This page tells you how one is stored and run, and what follows when it does not pass. Read it before you add a moment, or run a command of a person anywhere else.

| Package | What it does |
|---|---|
| `internal/hooks` | What a hook is, and what a person may set |
| `internal/workspace` | Keeps the hooks that a person has set |
| `internal/hookfile` | Reads the hooks that a repository brings, keeps what the person has answered to them, and says which list counts |
| `internal/store` | Keeps the runs of a task and what they printed |
| `internal/runner` | Knows when a moment is there, and what follows from how a hook ended |
| `internal/place` | Runs the command of a hook (`Check`) and reads the file of a repository (`TopText`), where the code is. `checks.go` and `top.go` in `internal/place/computer` do it on this computer |
| `internal/review` | What a review is asked, how the answers are read, and what votes come to |
| `internal/adversarial` | The debate, one of the methods of a review |

| Moment | When it is there | Code |
|---|---|---|
| `made` | A working copy has its files, and nothing has run in it | [Before an Agent Works](#before-an-agent-works), `made.go` |
| `done` | The agents of a task have finished a turn, and nobody has to answer them | [When the Agent Is Done](#when-the-agent-is-done), `hooks_done.go` |
| `landing` | Accepted work has its turn | [Before Work Lands](#before-work-lands), `landing.go` |
| `landed` | The work of a task is on its target | [Once Work Is with Others](#once-work-is-with-others), `afterwards.go` |
| `released` | A person has made a release here | The same |

A moment is an entry in `usualLimits` of `internal/hooks` and in `HOOK_MOMENT` of `frontend/src/lib/labels.ts`, and one place in the runner that asks `hooksFor` for its hooks. The settings, the storage and what an agent hears go through these.

## What Is Set

`Workspace.Hooks` has a list for each moment, which holds in every folder of the workspace. `Workspace.HooksOf` has the folders that differ, and it differs by moment: a list there takes the place of the one of the workspace, also when it is empty. So an empty list means "nothing runs here", and a missing one "as in the workspace".

`Hooks.Tidy` refuses what could not run, such as a folder outside of the repository, before it is stored.

### What a Repository Brings

A repository can have hooks in `wallfacer.yaml`. Whoever can write to it could then run any command on every computer that has a copy, and an agent could decide what checks its own work. Two things prevent that.

**The version that counts is never the one of the working copy.** `Runner.hookFileFor` reads it from a commit with git: at `made` the one that the work begins at, at `done` the tip of the target, at `landing` the commit that the work was put on, and at `landed` and `released` the commit that others have now. When the person has deleted the target, `done` and a review that a person starts take the version that the work begins at (`Runner.hookFileToJudge`): the work can be judged without its branch, and only the landing stops there. Only a folder without git has no other than the file in the folder of the person.

**Nothing of it runs before a person has read it.** `hookfile.Book` keeps their answer in `hook-trust.json`, by the SHA-256 of the folder and the content, so an answer holds for one version in one folder. The file is in no backup (`internal/backup`), because it is about this computer. `Book.Before` has the content of the version that was allowed last, for the comparison on the screen.

`hookfile.Book.At` decides which list counts for a folder and a moment: what the person has set for the folder in `HooksOf`, then that of the file, then that of the workspace. Lists are never mixed, with one exception: the review of the workspace stays beside a list of the file that has none, because whoever can write to the repository could switch it off otherwise. A review in the file is allowed with the file, like everything in it. When the file has to be answered to first, it returns `*hookfile.Held`, also for a file that cannot be read as hooks (`File.Fault`): it may name the moment, so running the list of the workspace instead would skip a check in silence.

| Where `Held` comes up | What follows |
|---|---|
| Before the first turn, or when the agent is done | The task waits with `Task.HeldHooks` (`Store.HoldForHooks`), and nothing has failed |
| Before the work lands | It leaves the line with the problem `hooks` (`Store.HoldLanding`) |
| After the work has landed | The task is done, with `Task.HeldHooks` (`Store.Landed`). Nothing holds back a landing for what comes after it |
| A release | It is refused with `hooks_not_allowed` before anything is made (`Runner.MayRelease`), and the person is asked about the version of that commit |
| A preview | It does not start, and its output has the reason |
| The automation | It starts no task (`Board.holdsNewWork`, over `Runner.NewWorkHeld`), and gives `hooks` as the reason |

After an answer, `Board.goOnFromHooks` lets each task go on where it stood. It also looks every minute, because the file can become another one, for example with a pull, and nothing announces that.

**A task that changes the file is looked at.** `lookPaths` always has `/wallfacer.yaml`, so accepting it answers with `task_look_first`, and the automation leaves it alone. `allowLookedAt` then allows the version that the person has seen, unless they had not yet allowed the one before: of that they have seen only the difference.

`hookfile` is strict about what it takes: a key that it does not know, a character that a person does not see (`internal/pkg/unseen`), a command on more than one line, a link in place of the file, or more than 64 KB make a `Fault`, with a sentence that says where.

### What Is Suggested

`hooks.Find` reads the files of the repositories for what they call for, such as the installation that fits a lock file, and `GET …/hooks/proposals` answers with it. It only proposes: a hook is set once a person has pressed it. `hooks.Look` goes through the folders for it and for the [start commands of a preview](preview.md#which-commands-run).

### The Kinds

`Hook.Kind` tells them apart: a command has `Run`, an instruction `Ask`, and a review `Review`, which is its method. `Hooks.Tidy` drops what belongs to another kind. It refuses an instruction at `made`, where there is nothing yet that an agent could look at, and a review anywhere but at `landing`, or a second one there.

What starts a hook, what follows from how it ends, and how a run is stored and shown is the same for all of them. A kind has only its own way to come to a `store.HookEnd`. A run holds the answers of any number of agents.

## How a Command Runs

The runner asks the [place](architecture.md#the-border-to-the-code) of the code for it (`Check`). `internal/place/computer` runs it with `shell.Serve`, which also starts the programs of a [preview](preview.md): by `sh -c`, or `cmd` on Windows, in a process group of its own that ends as a whole. It gets no input.

- **It works in the copy of the task**, in the folder `within` if there is one.
- **It has the environment of the user**, without the settings of Wallfacer, and with `WALLFACER_MOMENT`, `WALLFACER_TASK`, `WALLFACER_FOLDER`, `WALLFACER_BASE`, `WALLFACER_COMMIT` and `WALLFACER_VERSION`. `hooks.Work.Variables` has those, and `shell.Environment` the rest, for a preview too.
- **What it prints is kept up to 1 MB**, without colors. The middle is left out, because a build names the first fault at the beginning and the result at the end.
- **Secrets are replaced before anything is kept or followed** (`hide.go` beside it): the values of the file in `Hook.Variables`, and those of variables whose names have `KEY`, `TOKEN`, `SECRET` or `PASSWORD` in them. It finds exact copies of at least 6 bytes and nothing else. `Hooks.Tidy` takes `Variables` only at the moments after the merge, since an agent reads the output of the others, and `hookfile` refuses it at all.

| Outcome | When | What it says of the work |
|---|---|---|
| `passed` | it ended with 0 | it holds |
| `failed` | it ended with another number | it does not |
| `impossible` | there is no such program or folder (126, 127), its time was over, or an agent gave no answer | nothing, so no agent is told |
| `stopped` | a person, or the end of the server, stopped it | nothing |

## How an Instruction Runs

An agent of its own follows it in a turn of the task (`instruction.follow` in `hook_agent.go`). So its steps, its cost and *Stop* are those of any agent, and it takes a place among those that may work at once. It begins without the conversation of the agent that did the work, and is given the task, the requirements, the last answer, the evidence and how to see the changes (`internal/prompts/hook.tmpl`).

- **It ends with PASS or FAIL** (`review.Line`). Anything else but PASS is `failed`, because an unclear answer must not let work through. An agent that could not work is `impossible`.
- **One that only reads leaves nothing behind.** Some harnesses let it write in spite of what they were told, so `asItWas.putBack` gives the copies the files and the commit that they had.
- **One that may change files** (`Changes`, only at `done`) makes its changes a part of the work.

## How a Review Runs

Other agents judge the work, and neither what starts them nor what follows knows by which method. A method is one function from the work to a verdict, `review.Judge`, and `judges` in `reviewing.go` is the only list of them. `review.Work` is what it gets to know, `review.Agents` whom it can ask, and `review.Verdict` what it returns: an outcome, and one vote for each reviewer with the requirements and the faults that it names.

| `Method` | Function | How it decides |
|---|---|---|
| `one` | `review.ByVote` | The one reviewer |
| `consensus` | `review.ByVote` | More than half of the reviewers, or all with `Hook.All` |
| `debate` | `adversarial.Debate` | No fault stands after the rounds |

**A vote is read from JSON** (`review.read`), with the last line `PASS` or `FAIL` for an answer that has none. Whoever names a fault or a requirement that is not met has not passed the work, whatever it says besides. A text of an agent becomes one plain sentence (`review.Sentence`), because it is shown as one.

**Silence is no vote.** A reviewer without an answer never counts for the work. When the vote would have been decided with it, the run is `impossible` and no agent hears of it.

**A debate** is one exchange after the other, each between a reviewer and the agent that did the work (`exchange` in `debate.go`). The reviewer names faults, the author answers, and the reviewer decides about each of them, `Rounds` times. A reviewer that finds nothing, or has withdrawn everything, is not asked again. No reviewer hears of the others. All of it is kept in memory. The author answers in a copy of its session, if its harness can copy one, on the model that it worked with, and without the tools that write. Any other harness is told the task, how to see the change and what was said. A fault that the author admits stands, because nobody has put it right.

Both sides write lines that begin with a word (`form.go`), which a model gets right more easily than JSON with commands and quotes in it:

| Who | Line | What it means |
|---|---|---|
| Reviewer | `FAULT:` with a sentence, then `WHERE:` with file and line, and `SHOWN:` with how it is seen | A new fault. The names `F1`, `F2` and so on are given by the server |
| Reviewer | `NO FAULTS` | It has found nothing |
| Reviewer, later | `KEEP F1:` with the sentence for the person | The fault stands |
| Reviewer, later | `WITHDRAW F1:` with the reason | The fault is gone |
| Author | `REBUT F1:` with the reason, `AGREE F1:` with what has to change | The fault is `disputed` or `agreed` |

**In doubt, a fault stands.** Marks of Markdown, a code fence and text around these lines do not matter, and a fault counts without its place and without how it is seen. But only the reviewer that has named a fault can take it back, by its name. One that it leaves out stands, and so does one that it keeps and withdraws in the same answer. `NO FAULTS` has to be the first or the last line, because between others it can be a quote.

**An answer that cannot be read is asked for once more**, with what was wrong and with the answer itself (`ask.For`). When that fails too, the vote is `impossible` with a sentence for the person, also when faults were named before: they are listed, but nobody has decided about them. The other reviewers are asked all the same, since a fault that one of them names can be put right.

**What others have written is data.** In the prompts (`prompts.go`) the task and what both sides have said stand between two lines with a mark that is new each time (`ask.Mark`), so a text that looks like a decision is none.

**No review ends because of what it uses.** There is no limit of tokens. Nobody gets the change as text either, in no method: `sayChanges` names the commands that show it, because a long one would be cut and its end overlooked.

**Each reviewer has a turn of the task**, so its steps, its cost (`SandboxActivityReview`) and *Stop* are those of any agent, and the reviewers take places among the agents that may work at once. They begin without the conversation of the agent that did the work, and may only read. What one of them changes all the same is undone (`asItWas.putBack`).

**What each runs on** is chosen by `reviewers.seats`: the model in `Hook.Reviewers`, or `WALLFACER_REVIEW_MODEL` for the first without one. The others are spread over the accounts that are ready, beginning with one that has not done the work: another model has other blind spots.

| When a review runs | Where |
|---|---|
| Accepted work, before it has its turn | `landing.review`. Others land meanwhile, see [Before Work Lands](#before-work-lands) |
| The [rules](rules.md) want one and the workspace has none | The same. `Runner.hooksOf` adds the review of the workspace, or one reviewer |
| A person asks for it on a task that waits, with `POST …/tasks/{id}/hooks` and `{"review": "consensus"}` | `Runner.ReviewBackground`. The hook of that method counts with its reviewers and limits (`reviewBy`). What follows is as after a turn |

**It is not repeated for the same files.** `Hook.Of` is the same for all methods, so work that has passed one is not reviewed by another at the landing. Work that failed is not reviewed again either when a person has accepted it since: theirs is the last word. Work that automation has accepted is. When the work is put on newer commits without a conflict, its files are others and the review still counts (`Store.ReviewMoved`); `Since` has how many commits of others it did not see.

`GET …/tasks/{id}/hooks/{run}/verdict` has the verdict, which is stored as `hooks/<run>.json` beside the output. The run itself has the outcome, the method, the turn, model and outcome of each vote, and how many faults stand (`Problems`), so that a list of tasks needs nothing more. The agent of the task is told the faults of all votes in words (`Verdict.String`).

## The Runs

`Runner.keepHook` stores a `HookRun` on the task before the hook starts, and its end after it. A task keeps the last run of each hook in each folder, at most 40, and a hook keeps its place in the list when it runs again. What it printed is `hooks/<run>.log` in the folder of the task, see [Data and Storage](data-and-storage.md). A run in which agents answer has one entry in `Answers` for each, and one file.

`GET …/tasks/{id}/hooks/{run}/output` answers with it, with `?answer=` for one of several agents. While the run is under way it follows what is printed (`Runner.HookReader`).

**After the server has stopped in the middle**, a run is `stopped`. Those at `done` run again for a task that waits for nothing else (`hooksRan` in `recovery.go`, `Runner.KeepHooks`): its agents have finished, so it goes on with the hooks and without a new turn.

`Trees` has the files that the hook ran on, as a tree of git. **What passed on the same files is not run again**, at whatever moment it passed (`Task.HasPassed`): before a landing when nothing else came in since `done`, after a landing that failed at a later step, or for a commit that changes no file. `HookRun.Of` tells hooks apart by command and folder and not by name, so a new name does not run it again.

## Before an Agent Works

The hooks of `made` get a working copy ready, which is `making.run` in `made.go`. Three places call it, and it does nothing where the copy has had its hooks:

| Who | When | When a hook does not pass |
|---|---|---|
| `taskRun.makeReady` | At the start of each run, after the working copy is there | See below |
| `Runner.MakeReady` | Before a [preview](preview.md#the-copy-and-the-folder) starts | The preview ends with the output |
| `landing.makeReady` | Before the hooks of `landing`, because a commit that came in can ask for other packages. Without such hooks nothing needs the packages, and it is left out | As with a hook of `landing` |

**What a copy has had is kept in the copy**, in the note that `place.Copy` keeps (`SetNote`), which is a file in its git folder, by `Hook.Of` with a sum over the files of `Again` (`Hook.Seen`). So it goes with the copy, and whoever writes the files of a copy again removes it: a copy that was put away comes back without what git ignores. An entry is removed before its hook runs again, because one that ends halfway can leave less than there was.

**One at a time in a task, as many on the computer as `max_checks` allows.** A lock for each task lets a run and a preview that begin together wait for each other, and the second finds it done. `hooking.place` is the limit for all tasks and all moments but the landing, because installing packages takes the whole computer. A landing does not count, since the line waits for it.

**What it changes in tracked files is taken back** (`takeBack`, with `place.Copy.TakeBack`), because it would be in the diff of the task. New files stay, since a hook can be there to make them, and the history names both. A preview takes nothing back: the agent or the person can change the files at the same time.

After a hook that did not pass:

| How it ended | Before the first turn | Later in the task |
|---|---|---|
| `failed` | The task fails with the category `hook` and the end of the output | The agents of the run get the output in their prompt, and go on |
| `impossible` | The same | The task fails, and its result stays. No agent can install a program |
| `stopped` | The run ends as with a stopped agent | The same |

`hook` is not [retried](task-lifecycle.md#auto-retry) by itself: the same command would fail again.

## When the Agent Is Done

`taskRun.atDone` runs the hooks after the workflow of a task has ended with work that is finished. It leaves them out after an error, when the agent asks something or waits for another task, and when a message is there that it has not read: the work goes on then, and would be checked twice.

**They run in the folders that the task has changed** (`hooksOf`): agents that may change files, then the commands of each folder, then agents that only read, so that the last ones see the files as they stay. An instruction is followed once, on all of the work, also when several folders have it.

**All run, also after one has failed**, so that the agent hears everything at once. Only a hook that a person stops ends them, and the task then waits. Before the first one the hooks of `made` run again whose files the agent has changed.

What a hook changes at this moment stays, and the history names the files. What the agent of the task has [shown](task-lifecycle.md#evidence) is old only after another agent has changed the files, and not after a command such as a formatter. The agent of the task is then asked for it again, after the agents that may change files and before the commands (`othersChanged`, `askForEvidence`).

| What has happened | What follows |
|---|---|
| All have passed | The task waits, or lands if it was accepted before |
| One has failed | The agent gets one message with all failures, and goes on (`EndHooksFailed`). The third time in a row the task waits instead, with the message unread. `Task.HookRounds` counts, and a word from the person starts it again |
| One was impossible | The task waits. No agent hears of it |

**What is known is not run again.** A hook that has passed on the same files is left out, and so is one that failed on them, unless the agent was told: it can have put right something that is not among the files.

A task that waits with a hook that has not passed is for its person. The automation does not accept it (`isLeftToPerson`), and an acceptance from before the turn is given up. The person can run one again with `POST …/tasks/{id}/hooks/{run}/again`, which works on the hooks alone (`Runner.RunHooks`) and has the same consequences as after a turn.

As many commands run at the same time as `max_checks` allows. Agents count among the agents.

## Before Work Lands

**Agents come first**, those with an instruction and then the review, on the work as it was accepted and committed, before it stands on the newest commits (`landing_instruction.go`). Work that is in pull requests already is reviewed again only when somebody has accepted it anew. An agent takes minutes, so the task steps aside in its line meanwhile (`line.yield`), and others land. What it says is about the work of the task, and the commands check what will be published.

The commands of `landing` run one after the other in the step `check` of the [commit pipeline](git-worktrees.md#commit-pipeline), on exactly the commit that is published next. Until all have passed nothing is published, in no repository of the task. What a hook changes in the copy is dropped, because nobody has accepted it.

After one that failed the agent of the task gets a message with the command, its folder, the end of the output and the path of the whole output in the [folder of the task](task-lifecycle.md#the-folder-of-a-task). After one that was impossible, the task waits for its person.

## Once Work Is with Others

`landing.hasLanded` finds what comes after a landing (`Runner.follows`) and stores it together with the state `done` (`Store.Landed`): the runs that are about to begin, or that the person has to answer to a file first. So a server that stops in between has every run on record. With a pull request this happens when Wallfacer learns that the host has merged it, and on the commit of the host. `Runner.Released` does the same after `MakeRelease`, on the commit of the tag, because the command of a release can make one of its own.

**Commands run in a new copy of that commit** (`copyForAfter`), in `worktrees/after-<repository>` that goes when they have ended, and of which a start removes what is left. Nothing that they change is kept.

**One landing after the other in each repository** (`afterwards.queue`), in the order of the landings, so that the later of two deployments is that of the later commit. A run that has no turn yet is `Queued`. The first command that does not pass is the last one of its list, and those behind it are forgotten (`DropHooks`).

**The task stays done** whatever they come to, and no agent hears of it. What the person is told of and has in the Inbox (`Board.failedAfterwards`) is the last run of a hook in a repository: once the same hook works for a later landing, nothing is left to do. One after a release has no task that could be archived, so it is a need for one day.

**Nothing repeats by itself.** Runs without an end are `stopped` at the start of the server, and not begun again as those at `done`, because deploying twice can do harm. `POST …/tasks/{id}/hooks/{run}/again` and `POST …/shipping/hooks/{run}/again` run one on the same commit, as long as the same hook is still set.

**An instruction becomes a task** (`Runner.taskAfter`, `App.MakeTaskAfter`), because its changes have to land too. It is one task for all repositories in which the work has landed. `Task.FromHook` marks it, and its own landing starts no other task, since two could go on for ever.

The runs after a release are in `released.json` in the data of the workspace, the last 50, and what they printed is in the folder `released` beside it (`store.Released`).
