# Task Lifecycle

This page follows one task from the moment it is created until it is done, failed or cancelled. You learn which states it can be in, what one run of its agent consists of, what a person or the automation can do with it, and what happens when something goes wrong.

The states are defined in `internal/store/models.go`, a run is carried out by `internal/runner`, and the actions of a person arrive in `internal/handler/tasks.go`, `tasks_update.go` and `execute.go`. What they ask for is in `internal/core`, which changes a task through `internal/work`, as the automation does. To follow a run in the code, start at `Run` in `internal/runner/execute.go`.

## State Machine

```mermaid
stateDiagram-v2
    [*] --> backlog
    backlog --> in_progress : start
    in_progress --> waiting : the agent has finished, or prints nothing any more
    in_progress --> failed : error
    waiting --> in_progress : message, resume, test, sync
    waiting --> committing : done
    committing --> done : the work is on its branch
    committing --> in_progress : conflict or failed check
    committing --> waiting : a person has to decide
    failed --> in_progress : message, resume, sync
    failed --> backlog : retry
    done --> in_progress : message
```

The drawing leaves out cancelling and retrying, which the table has.

| State | Meaning | Leaves it by |
|---|---|---|
| `backlog` | nobody works on it; a message is read with the prompt | start, cancel |
| `in_progress` | an agent works on it, or its working copy is being updated | the end of the run, cancel |
| `waiting` | the agent has stopped and a person has to decide | a message, resume, test, sync, done, retry, cancel |
| `committing` | its work was accepted and lands, or waits for its turn to | the end of the landing, take out |
| `done` | the work is in the branch of the user | a message of a person, retry |
| `failed` | the run failed; the changes are kept | a message, resume, sync, retry, cancel |
| `cancelled` | stopped by a person; the changes are gone, the record stays | retry |

`TaskMachine` in the store lists the moves that `UpdateTaskStatus` accepts and refuses all others. A few moves are made with `ForceUpdateTaskStatus` or a store method of their own, because they depend on more than the two states:

- `waiting` to `done`, for a task that has no working copy and so nothing to commit
- the ways into and out of `committing`, which also change what is stored about the [landing](git-worktrees.md#when-work-does-not-land)
- `waiting` or `done` to `backlog`, for a retry
- the moves that settle a task after the server was stopped, see [Crash Recovery](#crash-recovery)

Every change of state is also an event with its cause, see [Events](data-and-storage.md#events).

A task that is done or cancelled can be archived. That is a mark (`Archived`) and no state. A routine is stored as a task as well, but no agent ever runs it. See [Automation](automation.md#routines).

## Creating and Changing a Task

A task is created by `POST …/tasks`, or several at once by `POST …/tasks/batch`, where `…` is the [address of the workspace](api-and-transport.md#the-address-of-a-workspace). Both, and every later change, use the same checks in `internal/core/task_settings.go`. All checks run before anything is stored. A value that cannot be used is refused with a message, and never corrected silently. A request creates everything it asks for or nothing. With `start`, an agent begins with each new task under the same lock, so the automation cannot start it in between; without room for one more, the task stays in the backlog, and its `status` in the answer says so.

After a task is stored, an agent writes a short title for it in the background, unless it has one.

`PATCH …/tasks/{id}` changes a task. Its tags and dependencies can change at any time, and everything else while it is in the backlog. While it is waiting or has failed, its `budget` can change too, always as a whole. `was` in the request has the `prompt` and the `criteria` that a new text was written for, as far as it changes them. The store compares both under its lock, and when the task has another text by now, the answer is 409 `task_text_changed` with the present text in `details`. Nothing is changed then, and the form of the console shows both texts. A request without `was` writes over what is there, and so does the prompt of a retry, because the one before it stays in the history of the task. The prompt can also be changed in a chat about the task while it is in the backlog or waiting, see [Task Prompts](plan-mode.md#chats-about-a-task).

Of the statuses, a request can set three: `in_progress` starts a task from the backlog, or runs one that is done, failed or cancelled again; `backlog` puts one that has run back there; and `cancelled` cancels it. Every other status is refused, because only an agent or a commit brings a task there. If a request changes a task and starts it, the agent gets the task as changed.

### Dependencies

`DependsOn` lists tasks whose work must have landed first. It holds back only the automatic start. A person can start a task earlier.

- `AreDependenciesSatisfied` says yes only when every task in the list exists and its work has landed, which stays so when that task [goes on](#after-the-landing). An ID that leads nowhere counts as not landed.
- Cancelling or deleting a task removes it from the lists of the tasks that wait for it, so they are not blocked forever.
- A dependency that would make tasks wait for each other is refused.
- In a batch, `depends_on_refs` can name tasks of the same batch by their `ref`. The store creates them in an order in which each comes after those it depends on.

## A Run

A run starts when a task goes to `in_progress`. It ends in `waiting` or `failed`, and never merges the work. That happens later, when a person marks the task as done or the automation submits it.

`Runner.Run` reads the task and has `flow.Execute` go through its [workflow](agents.md#workflows), agent by agent. A [review](hooks.md#how-a-review-runs) that a person asks for is a run of its own without an agent of the workflow (`Runner.ReviewBackground`).

A run has no limit of time, cost or tokens. Two things end the agents of a run from outside: a person, who cancels the task or stops the turn, and the guard against silence.

**The guard against silence** (`silence.go`) ends an agent that has written nothing to its output for two hours (`constants.AgentSilence`, given to the runner as `RunnerConfig.Silence`). Each write starts the two hours anew, so it does not measure how long the work takes. The task goes to `waiting` with the category `silent`; the session and the working copy stay. The whole run ends, also when the step of the agent is `optional`: an agent that hangs says nothing about whether the others can go on. The helpers that write a title, a summary or a commit message have short limits of their own, in `agentBindings`, and none of them ends a run. Chats have neither.

### Before the Agent Starts

The runner makes sure that the task has a working copy of every folder of its workspace. [Worktrees & Git](git-worktrees.md) explains how it is created and repaired. When that fails, the task fails with `worktree_setup`. The [hooks](hooks.md#before-an-agent-works) that get a working copy ready run where the copy has not had them, and the task fails with `hook` when they do not pass. Then it opens the [folder of the task](#the-folder-of-a-task), and a goroutine keeps that folder up to date as long as the run lasts (`mail` in `mail.go`).

### One Turn

A turn is one start of the harness and its answer. `turn` in `workers.go` does this:

1. Write a fresh description of the other tasks, see [The Folder of a Task](#the-folder-of-a-task).
2. Take the [messages](#messages) that wait, and make the prompt of them.
3. Start the harness in the working copy, with this prompt and the session of the turn before.
4. Store what it printed and what it did in `outputs/` and add its tokens and cost to the task.
5. Store the answer, the session and any new commits, send what the agent wrote to other tasks, and take the answered messages off the task.
6. Decide what comes next, by the first line of this table that fits.

| The turn ended with | What happens |
|---|---|
| a session that the harness does not know any more, or no output in an earlier session | the agent starts again in a new session, with the task, how its last turn ended, and the messages |
| nothing printed for two hours | the run ends: `waiting`, with the category `silent` |
| an error or a crash | the run ends: `failed`, with a category. If the step of the agent is `optional`, the next one works |
| `max_tokens` or `pause_turn` as the reason to stop | the next turn of the agent begins in the same session |
| any other answer | the next agent of the workflow works; after the last one, the run ends |

An answer that was cut off at `max_tokens` also turns off the automatic start of tasks for this workspace until somebody turns it on again.

Who works when, what each agent is told, and how work is sent back or handed on is in [Workflows](agents.md#workflows).

### The End of a Run

When the agents have come to an answer, what they have not [shown](#evidence) is asked for, and the [hooks](hooks.md#when-the-agent-is-done) for finished work run. Then the first line that fits decides:

| At the end | What happens |
|---|---|
| [parts](#parts) of the task are open | `waiting`; nothing looks at the work yet |
| an agent has sent the work back as often as it may | `waiting`, with what is wrong; accepted work does not land |
| a hook has failed | a new run begins with what it has printed, unless it was the third time in a row: then `waiting` |
| a hook could not run, or a person has stopped it | `waiting`; accepted work does not land |
| messages came in the meantime | a new run begins with them, unless the task has had its [turns without a person](#messages-between-tasks) |
| the work was accepted before, and no question of the task is open | `committing` |
| anything else | `waiting`, and a summary is written in the background |

### Messages

Everything that is said to the agent of a task is a `Message` on that task (`Inbox`): what a person writes, what another task writes, a conflict, and what a failed check or a review has found. There is one way to start a turn, and it takes what waits there. `internal/store/messages.go` has the rules and `internal/runner/messages.go` the words.

When a message is read depends on the state of the task:

| State | A message of a person | One of another task | One of Wallfacer |
|---|---|---|---|
| `backlog` | with the prompt, in the first turn | the same | does not occur |
| `in_progress` | in the next turn, which begins when the present one ends | the same | the same |
| `waiting` | starts a turn | a question or an answer starts a turn when there is room; anything else waits for the next turn | waits for the next turn |
| `failed` | starts a turn | nobody reads it; the sender is told | waits for the next turn |
| `committing` | when the work does not land, or starts a turn after it has | when the work does not land; after a landing the sender is told | when the work does not land |
| `done` | starts a turn, see [After the Landing](#after-the-landing) | the sender is told, with the commit | does not occur |
| `cancelled` | is refused with `task_reads_no_messages` | the sender is told | does not occur |

These hold for every message:

- **It is stored before it is confirmed.** `Post` writes the task, and only then the request is answered.
- **It is given once.** `GiveMessages` marks it with the turn, and `MessagesRead` takes it off the task when the agent has answered. A turn that ended without an answer leaves it there, and the next turn gives it again. After a restart, the watcher [messages](automation.md#messages) has the tasks go on that somebody wrote to.
- **It is on the timeline** as an event `message`, from the turn on that it was given in. A message that was given twice is there twice with the same ID.
- **It can be taken back** until it is given, with `DELETE …/tasks/{id}/messages/{message}`.
- **It can have files**, which are in the [folder of the task](data-and-storage.md#files-of-a-person). They are removed with a message that is taken back, and stay with one that was given.
- **Wallfacer has one message about each topic**: the conflict (`conflict`), the check (`check`) and files that another task changes too (`files`). A new one takes the place of the one that waits. Only one from a landing starts a turn by itself. One about `files` that comes during a turn does not add another one either: it waits for the next, because the agent can do nothing about it before that work is merged.

A message can be about something else than the work (`Aside`), such as a question of another task.

`POST …/tasks/{id}/stop` ends the present turn. The agent then reads what waits, and without any message the task waits for its person. With `{"wait": true}` it waits for them in any case: the category `stopped` is stored before the agent is ended, so that no other agent of the workflow begins, no message wakes the task, and the automation leaves the work alone. What waited is read when the person writes or resumes.

### Messages Between Tasks

An agent writes to another task with a file in its [folder](#the-folder-of-a-task), and `office` in `internal/runner/letters.go` sends it. While the agent works, the outbox is looked at every second, and a file is sent once it has been the same for two looks. At the end of the turn everything is sent. An agent that cannot write to the folder puts the same lines at the end of its answer, each after a line `--- message`. No code asks which harness runs.

`Store.Send` gives the message to the other task:

- **It arrives once.** Its ID is made from the sender and the content, so what is sent again after a restart changes nothing. The timeline of the sender has it as an event `letter`, which may be there twice with the same ID. A file that cannot be removed, because somebody has it open on Windows, is not sent again while the server runs (`stuckLetters`).
- **A question is open on the task that asked** (`Asked`) until the answer comes. The turn ends in the meantime, nothing waits inside one, so two tasks that ask each other do not block each other. A task with an open question is `waiting`. It is not submitted by itself (`WaitsForAnswer`), and accepted work does not land.
- **Every question is answered.** The task that was asked is given it in a turn. If it writes back, that is the answer; if it does not, the text that it ends the turn with is. When the turn was cut off, the question is given again. Such a turn does not replace the `Result` of the task.
- **A task that is over does not answer.** When it is done, has failed or was cancelled, Wallfacer tells the sender so, with the commit of the work that has landed. `SettleLetters` does the same for a task that ends with unread messages of others.
- **Only tasks of the same workspace reach each other.** An unknown receiver, a file without text and one that is too long come back to the sender as a message that says what is wrong.

Three limits keep this in bounds. A message has at most 16 KiB. An agent sends at most 20 in a turn. And a task takes at most `max_turns_alone` turns in a row that no person has started, 5 unless the workspace says otherwise. `Alone` counts them, and a message of a person sets it back. Over the limit, messages wait and the console says that the task has paused.

The first prompt says in a few lines what the folder is for (`tellOfOthers` in `internal/runner/messages.go`), and so does every prompt for an agent that does not continue its session. This is left out while there is no other open task. An agent that began alone learns of the others when one of them writes to it: each message says who sent it and what becomes of the answer.

### Parts

The agent of a task can have other agents do parts of its work ([the design](../../specs/shared/workflows-by-agents.md)). It is the *lead* then. A part is a task of its own, see [Data & Storage](data-and-storage.md#parts), and runs as any other: one engine, one form of turns, messages and evidence.

**Who can** (`maySplit` in `internal/runner/parts_plan.go`): a task whose workflow has `dynamic` and one agent, unless the rules of an organization let nothing start without a person. The first prompt tells such an agent how, by `parts.tmpl`. No other agent is told, and a plan that one of them writes all the same is refused.

**The plan** is the file `parts/plan.json` in the [folder of the task](#the-folder-of-a-task), or the same JSON after a line `--- plan` at the end of the answer. `split` takes it at the end of the turn, before anything looks at finished work:

1. `internal/parts` reads it and says everything that is wrong with it. Nothing of such a file is done. The agent is told and works again within the same run; after three in a row (`mostTries`), the task waits for its person.
2. What the lead has changed is committed, with the commit hooks of the person, because each part begins with this commit. When that is not possible, the agent is told why, and the plan stays until it has put that right. The commit is made at the end of every turn that leaves parts open, also without a plan.
3. `Store.SplitWork` makes, changes and cancels the parts in one change.

A turn that leaves parts open is not the end of the work: no evidence is asked for, no hook runs, no summary is written, and the automation does not submit the task. It is `waiting`, and `WaitsForParts` tells that from one that waits for its person. The console shows such a task as one at work (`asSeen` in `frontend/src/task/parts.ts`), and adds what the parts have used to its time and cost. It does so too between the end of the last part and the next turn of the lead, which can wait for a free place; `Store.StopTurn` accepts such a task as well. While a part is open the console offers nothing that is about the whole: no merge, review or sync.

The reasons of the lead come from `Plan` of the task, not from its events. The last one stands above the list of the parts, and `plansOf` in `frontend/src/task/open/events.ts` puts each at its time into *Activity*.

**A part** begins when the parts that it comes after are done and there is a free place, by the watcher [messages](automation.md#messages). It has a working copy of its own, made from the last commit in that of the lead. Its agent is told by `part.tmpl` what its lead has written and where it finds the whole task; nothing of other tasks, the notes or the budget. Of the hooks, only `made` runs, for a part that changes files. When the lead has changed the file with the hooks, the part waits for the person to allow it. The notice names the task, and the lead is not called for this. A part gets no title and no summary.

**A part has passed** (`passPart` in `internal/runner/parts_pass.go`) when its agent has ended its turn, has asked nothing and has shown what it was asked for:

- One that only reads is `done`. The answer of its last turn is the result, and its copy goes, with whatever has changed in it.
- One that changes files is committed, with the commit hooks of the person, and [reviewed](hooks.md#how-a-review-runs) in the same run by the method that its lead has chosen, or by one reviewer. This does not depend on the hooks of the workspace. When the commit is refused, or the review fails, its agent works again, three times at most. Then the part is `committing` until it is [merged](git-worktrees.md#merging-a-part) into the working copies of the task, and `done` after that.

A part whose work cannot be committed, does not pass or does not fit is `waiting`, and the lead is called with the reason (`whyBlocked` in `internal/store/parts_call.go`). `<name>/against.md` has all of it. It goes once nothing is against the part. What the lead writes to the part, or its person, starts the counts again.

**The whole is shown.** Parts pass one by one, and nobody has seen them together. So the lead has to hand in evidence at its last turn when parts have changed something, also when it has not changed a file itself (`hasMergedParts`).

**What the lead reads** is in `parts/`: `state.json` has all parts, how far each is, its time and its cost, and `<name>/` has the answer and the evidence of each. It is written before each turn of the lead and of a part, because not every harness goes on with a conversation, and no prompt relies on what an agent remembers.

**A name in place of an ID.** A part writes to `lead` and to nobody else, and the lead writes to a part by its name. Whatever the lead writes has the part go on, also one that has failed. A new `agent` for a part begins a conversation of its own in the copy of the first one, and is told what it takes over.

**The end.** `work.Stop`, cancelling and deleting do to the parts what they do to the task. For a part, `work.Stop` is the end: it is cancelled, its copy goes, and the lead is called. When the server stops in the middle of a turn, a part and a task with open parts go on by themselves afterwards, with a message that says what has happened.

### After the Landing

A task that is `done` goes on when its person writes to it. `Merges` keeps each landing with its time, commits, bases and pull requests, and the task gets a new branch and a new working copy, see [Worktrees & Git](git-worktrees.md#going-on-after-a-landing). The session stays. The next landing is an ordinary one.

`HasLanded` holds from the first landing on, whatever becomes of the task later. So tasks that depend on it do not wait again, and the spec that it was made from is not asked to change a second time.

## What a Person Can Do

| Action | Allowed from | What it does |
|---|---|---|
| start | `backlog` | Refused when the workspace already runs as many tasks as it may. |
| message | all but `cancelled` | See [Messages](#messages). |
| send a waiting message now | `in_progress` | The agent stops and reads the messages that wait. |
| stop | `in_progress` | The agent stops. The changes stay, and the task is `waiting` with the category `stopped`. |
| resume | `failed`, `waiting` | The agent continues in its session. Refused without a session. |
| review | `waiting` | Other agents judge the work, see [How a Review Runs](hooks.md#how-a-review-runs). |
| sync | `waiting`, `failed` | The newest changes of the main branch are brought into the working copy, see [Worktrees & Git](git-worktrees.md#sync). |
| done | `waiting` | The task enters the line, see [Commit Pipeline](git-worktrees.md#commit-pipeline). |
| take out | `committing` | The task waits again. Refused with `task_being_published` once others may have the work. |
| retry | `done`, `failed`, `cancelled` | The task goes back to the backlog and starts, see below. |
| move to the backlog | `done`, `failed`, `waiting`, `cancelled` | The same without the start. |
| cancel | `backlog`, `in_progress`, `waiting`, `failed` | See below. |
| delete | all but `committing` | A running task is cancelled first. It can be restored for some days, see [Deleting and Restoring](data-and-storage.md#deleting-and-restoring). |

A message of a person, resume and sync do not wait for a free place. They work on something that has already begun.

**Cancel** stores the new state first and stops the agents afterwards. In this order a run that is between two turns sees the state and does not start another. Then the working copies and the branch of the task are removed. That can wait for an agent that is still in one, and until it is done every other change of the task is refused with `task_changed`, or its agent would begin in a working copy that goes away. The same holds for a task that is deleted, and for one that goes back with `fresh_start`. The events and outputs stay. Cancelling a routine cancels the tasks it has created that are still open, and turns it off.

**A task that goes back** starts at once with a retry, under one lock, so that nothing else starts or changes it in between. When it cannot start, because as many tasks run as the workspace allows, it stays in the backlog and the answer says why.

Both put a record of the attempt into `RetryHistory`, clear the result, and grant a new budget for automatic retries. The working copy and the session stay, so the next run finds the changes and the agent remembers them. `backlog` with `fresh_start` drops both, and the task begins again from the main branch.

### Session Continuity

The harness keeps a conversation and names it with a session ID. The next turn passes this ID on, so the agent remembers what it did. When the harness has lost the session, the agent starts a new one and is told the task, how its last turn ended and the messages. An agent that judges the work of another always has a session of its own.

## Failure Categories

A failed task has a category that says why. It decides whether a retry can help. `failTask` in `internal/runner/failures.go` is the only place where a run lets a task fail. It stores the reason before the state, because others react to the state. It does nothing when the task was cancelled in the meantime or the server is stopping.

| Category | Meaning |
|---|---|
| `silent` | The agent printed nothing for two hours. The task is `waiting`, with this as the reason. |
| `interrupted` | The server ended while the agent worked. The task is `waiting`, with this as the reason, and **Resume** has the agent go on in its conversation. |
| `stopped` | A person has stopped the agent. The task is `waiting`, with this as the reason. |
| `worktree_setup` | No working copy could be made, or it was gone after a restart. |
| `hook` | A [hook](hooks.md#before-an-agent-works) could not get the working copy ready. |
| `container_crash` | The program of the agent ended with an error code or without output. |
| `agent_error` | The agent reported an error itself. |
| `sync_error` | The working copy could not be updated. |
| `commit_error` | From an earlier version, in which accepted work could fail. |
| `model_credential_missing` | A run in the server's process had no API key. Nothing was started. |
| `timeout`, `budget_exceeded` | From an earlier version, in which a task had limits. The task can be resumed. |
| `unknown` | Anything else. |

### Auto-Retry

A failed task goes back to the backlog by itself when three things hold. Its category is `container_crash`, `sync_error` or `worktree_setup`. It has a retry left for this category: two for each of the first two and one for the third. And it has been retried by itself fewer than three times in all. After a crash, the launch breaker must also allow a new agent, see [Automation](automation.md#circuit-breakers).

`Store.AutoRetryTask` checks and spends a retry in one step. Only a retry by a person grants new ones. Automatic retries happen even when the switch for the automatic start is off. The task then stays in the backlog until someone starts it.

## Evidence

An agent that changes files shows how it has checked each requirement: one thing that has to be true when the task is done. `internal/evidence` has the form of it and the rules, `internal/runner/evidence.go` what happens in a run. It is the word of the agent. The code sees to it that something was handed in, and never calls it passed.

- **What is given**: the lines of `Criteria`, and the list below a heading "Acceptance…" of the prompt, which is the text of the spec for a task that was made from one (`evidence.Given`). They have numbers, and none may be missing. The agent lists the rest itself when it is done.
- **What the agent is told** is `evidence.tmpl`, with the start commands of the [programs](preview.md) of the workspace. A conversation has it once; `Conversation.Told` keeps a hash of it, so that it is told again when the requirements or the programs have changed, or when an earlier version has told it nothing. Later turns end with one line that reminds it. An agent that changes no files is told nothing.
- **How it comes**: as `evidence/evidence.json` in the folder of the task, with the pictures beside it. An agent that can write only in its working copy ends its answer with the line `--- evidence` and the same JSON, and puts pictures into `.wallfacer-evidence` there. A rule in `info/exclude` of the copy hides that folder from git, and the runner moves the pictures out of it after each turn (`TakeFrom`), before anything is committed. In a folder without git nothing has recorded it by then. No code asks which program runs.
- **After each turn** `takeEvidence` reads it and keeps it with the task. An entry that lacks what its kind needs, or whose picture cannot be read, is `none` with the reason. So is a test whose output says that it fails, in the words of the usual programs (`internal/evidence/failing.go`): an agent that was asked for tests has handed in 20 that failed as the proof that they exist.
- **What is old** was checked before files changed, and counts as not checked. What an agent has written after its last change of a file is not: it has seen the work as it is, and to write each entry anew would cost a call each (`checkedLast` compares the times of the files). Otherwise an entry that is as it was after a turn that has changed files is `old`, and `markOld` writes that into the file of the agent, who takes the mark away from what it has checked again. Without the mark, a command that prints exactly the same twice could not be told from one that was not run. That commits of the target came in is no change of the work when they fit: a rebase by Wallfacer is no turn of an agent, and for one by the agent `haveChanged` merges the same commits into the earlier files and compares (`OnlyMerged` of `place.Work`). With a conflict, or with a git before 2.38 that cannot merge without a working copy, everything is old.
- **What is missing or old** is asked for once in a run, at its end and of the agent that worked last (`askForEvidence`), when files have changed, nobody has asked the person something and no message waits. This turn is not the result of the task, and a failure in it does not fail the run. If the agent changes files in it, because it has found a fault, it is a turn like any other.
- **A question** to the person, `{"question": "…"}` in place of the requirements, leaves what was shown before and asks for nothing.

A reviewer is told where the evidence is and that it is the word of the agent. It writes none.

## The Folder of a Task

Each task has a folder `.task` beside its working copies, whose path the agent gets in the variable `WALLFACER_TASK_DIR`. It is outside of the working copies, so nothing in it becomes part of the work, and it is removed with them. The names in it are in `internal/runner/taskfolder.go`. The runner opens no file there itself: it asks the [place](architecture.md#the-border-to-the-code) for the folder (`place.TaskFolder`). Agents can replace any file and folder in it with a link, and none leads the server out: what lies behind it is not read, written or removed.

| Name | What it holds |
|---|---|
| `board.json` | the tasks of its project, and the names of the others |
| `inbox/` | the messages to this task, one file each. One that is taken back before it is read goes |
| `outbox/` | what the agent writes to other tasks. A file goes when it is sent |
| `hooks/` | all that a [hook](hooks.md) has printed that failed, one file each. It is there when the agent hears of it |
| `parts/` | the plan of an agent that has others do [parts](#parts) of its work, and what each part has come to |
| `budget.md` | what is used of the [budget](#the-budget), when the task has one |
| `evidence/` | what the agent shows for its [requirements](#evidence), and what it has shown before. `requirements.md` in it has those that are given, when they are too long for a prompt |

A file in the outbox begins with a head, and its text follows:

```
to: a1b2c3d4
asks: yes

Do you still rename Store.Get? I am about to call it in internal/runner.
```

An agent is a program of the same user and could read and write more than this folder. The folder is an arrangement and no protection. Codex holds its agents back by a sandbox. It is started with this folder and that of the [pages](data-and-storage.md#pages) as ones that may be written too (`Request.Writable`). An agent that cannot write there puts messages and evidence at the end of its answer. The key of the server is not in the environment of an agent.

### The Budget

`Task.Budget` is what a person thinks that the task may take: minutes, dollars, input tokens, or some of them. It is information for the agent, and no code decides anything by it. The code is in `internal/runner/budget.go` and `meter.go`.

```
time: 31 of 45 minutes
cost: $3.10 of $5.00
tokens: 1.2 million, without this turn
```

- **An agent that is new to the task** finds a paragraph after its prompt, with the budget and the path of `budget.md`. Each further turn ends with a line of what is used, which also says when a part is used up. A test is told neither, because it judges the work and plans nothing. Without a budget there is no file and no word about it.
- **The time** is `Task.WorkedMS`: from the start of the process of an agent to its end, in all turns and tests. Agents that work at once count once, and the wait for a free place does not count. It is counted for every task, and booked whenever a minute of work is full, so a server that breaks off loses less than a minute. A retry does not set it back.
- **Cost and tokens** are `Task.Usage`, which has those of the helpers too, and of the running turn what the program has told so far (`harness.Output.SoFar`). Claude Code tells its tokens during a turn and its cost at the end, OpenCode and Pi tell both, Grok Build its tokens during a turn and its cost at the end when it knows it, the agent of Wallfacer both where the price of the model is known, Codex neither. What is not known is marked "without this turn".
- **The file** is written when one of its lines changes, by replacing it as a whole, so that an agent never reads half of it.

### The Board

`board.json` is written before each turn and again during a turn, at most once a second, when a task changes. Its path is also in `WALLFACER_BOARD_JSON`. The code is in `internal/runner/board.go`.

The file has every task of the same [project](workspaces-and-config.md#projects) that is not archived and shares a folder with this one. The task's own entry (`is_self`) is complete. Of the others it has the first 500 characters of the prompt and the first 1,000 of the result. Session IDs are left out, so that no agent can enter the session of another. A file above 64 KiB is still written, and the server logs a warning.

| Field | What it says |
|---|---|
| `waits_for` | the tasks that have to land first, and those that were asked something |
| `files`, `more_files` | the files that the task has changed and that have not landed, up to a limit, and how many more there are |
| `merged` | the last commit that landed in each folder |

The files come from git and not from the agent (`Work.Changed`, which `internal/runner/changedfiles.go` asks). For a task at work git is asked every 10 seconds at most, for others when the task has changed.

Of the other projects of the workspace, `other_projects` has the short ID, the title and the project of each open task, which is what an agent needs to write to one.

When two tasks at work change the same file, both get a message about it, once for each file, also when they are in different projects.

If the user allowed it for the task, the agent also learns where the working copies of these tasks are, see [Sibling Worktree Access](git-worktrees.md#sibling-worktree-access).

## Crash Recovery

An agent ends with the server when the server ends in [good order](api-and-transport.md#graceful-shutdown). An agent whose server was killed or has crashed works on, and the next server ends it before it opens any workspace, see [Starting one](agents.md#starting-one). So no second agent is put to work beside it. A task that was under way when the server stopped is settled the next time its workspace is opened, by `RecoverOrphanedTasks` in `internal/runner/recovery.go`.

| State before | Situation | State after |
|---|---|---|
| `in_progress` | the working copies are there, and an agent worked | `waiting`, so that a person can look at what was done and continue |
| `in_progress` | the same, of a [part](#parts) or a task whose parts are not over | `waiting` with a message, with which it goes on by itself |
| `in_progress` | the working copies are there, the agents had finished, and [hooks](hooks.md#the-runs) ran | `in_progress`; the hooks run again |
| `in_progress` | a working copy is missing | `failed` with `worktree_setup` |
| `committing` | in any case | `committing`; it lands from its first step on, in its old place |

After any run the evidence is marked as old, because nobody knows what has changed since it was written, and pictures are taken out of the copy.
