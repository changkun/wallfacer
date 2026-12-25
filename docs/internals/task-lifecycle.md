# Task Lifecycle

This page follows one task from the moment it is created until it is done, failed or cancelled. You learn which states it can be in, what one run of its agent consists of, what a person or the automation can do with it, and what happens when something goes wrong.

The states are defined in `internal/store/models.go`, a run is carried out by `internal/runner`, and the actions of a person arrive in `internal/handler/tasks.go`, `tasks_update.go` and `execute.go`. To follow a run in the code, start at `Run` in `internal/runner/execute.go`.

## State Machine

```mermaid
stateDiagram-v2
    [*] --> backlog
    backlog --> in_progress : start
    in_progress --> waiting : the agent has finished, or a limit is reached
    in_progress --> failed : error or timeout
    waiting --> in_progress : message, resume, test, sync
    waiting --> committing : done
    committing --> done : the work is in your branch
    committing --> failed : it could not be merged
    failed --> in_progress : message, resume, sync
    failed --> backlog : retry
```

The drawing leaves out cancelling and retrying, which the table has.

| State | Meaning | Leaves it by |
|---|---|---|
| `backlog` | nobody works on it; a message is read with the prompt | start, cancel |
| `in_progress` | an agent works on it, or its working copy is being updated | the end of the run, cancel |
| `waiting` | the agent has stopped and a person has to decide | a message, resume, test, sync, done, retry, cancel |
| `committing` | its changes are being committed and merged | the end of the commit |
| `done` | the work is in the branch of the user | retry |
| `failed` | the run or the commit failed; the changes are kept | a message, resume, sync, retry, cancel |
| `cancelled` | stopped by a person; the changes are gone, the record stays | retry |

`TaskMachine` in the store lists the moves that `UpdateTaskStatus` accepts and refuses all others. A few moves are made with `ForceUpdateTaskStatus` or a store method of their own, because they depend on more than the two states:

- `waiting` to `done`, for a task that has no working copy and so nothing to commit
- `committing` to `waiting`, when no commit message could be written or a working copy is missing
- `waiting` or `done` to `backlog`, for a retry
- the moves that settle a task after the server was stopped, see [Crash Recovery](#crash-recovery)

Every change of state is also an event with its cause, see [Events](data-and-storage.md#events).

A task that is done or cancelled can be archived. That is a mark (`Archived`) and no state. A routine is stored as a task as well, but no agent ever runs it. See [Automation](automation.md#routines).

## Creating and Changing a Task

A task is created by `POST …/tasks`, or several at once by `POST …/tasks/batch`, where `…` is the [address of the workspace](api-and-transport.md#the-address-of-a-workspace). Both, and every later change, use the same checks in `internal/handler/task_settings.go`. All checks run before anything is stored. A value that cannot be used is refused with a message, and never corrected silently. A request creates everything it asks for or nothing.

After a task is stored, an agent writes a short title for it in the background, unless it has one.

`PATCH …/tasks/{id}` changes a task. Its tags and dependencies can change at any time, and everything else while it is in the backlog. While it is waiting or has failed, its limits can change too: the time, the cost and the number of input tokens. The prompt can also be changed in a chat about the task while it is in the backlog or waiting, see [Task Prompts](plan-mode.md#chats-about-a-task).

Of the statuses, a request can set three: `in_progress` starts a task from the backlog, `backlog` retries one that has run, and `cancelled` cancels it. Every other status is refused, because only an agent or a commit brings a task there. If a request changes a task and starts it, the agent gets the task as changed.

### Dependencies

`DependsOn` lists tasks that must be done first. It holds back only the automatic start. A person can start a task before its dependencies are done.

- `AreDependenciesSatisfied` says yes only when every task in the list exists and is done. An ID that leads nowhere counts as not done.
- Cancelling or deleting a task removes it from the lists of the tasks that wait for it, so they are not blocked forever.
- A dependency that would make tasks wait for each other is refused.
- In a batch, `depends_on_refs` can name tasks of the same batch by their `ref`. The store creates them in an order in which each comes after those it depends on.

## A Run

A run starts when a task goes to `in_progress`. It ends in `waiting` or `failed`, or in `done` for a run in the server's own process. It never merges the work of an agent that runs as a separate program. That happens later, when a person marks the task as done or the automation submits it.

`Runner.Run` reads the task and chooses one of three ways:

| Way | When | What runs |
|---|---|---|
| `takeTurns` | the task uses the usual fleet, `implement`, and every test | one agent, turn after turn |
| `runSteps` | another fleet | the agents of the fleet in the order that the fleet gives |
| `runInProcess` | an agentic fleet, or the harness `topos` | agents inside the server's process, see [Agents, Fleets and Harnesses](agent-graph-runtime.md) |

The rest of this section is about the first two. The time limit of the task, 60 minutes unless it is set, is for one run. A run that is started later has the full time again.

### Before the Agent Starts

The runner makes sure that the task has a working copy, a git worktree, of every folder of its workspace. [Worktrees & Git](git-worktrees.md) explains how it is created and repaired. When that fails, the task fails with `worktree_setup`.

### One Turn

A turn is one start of the harness and its answer. `turn` in `execute.go` does this:

1. Write a fresh description of the board for the agent, see [Board Context](#board-context).
2. Take the [messages](#messages) that wait, and make the prompt of them.
3. Start the harness in the working copy, with this prompt and the session of the turn before.
4. Store what it printed in `outputs/` and add its tokens and cost to the task.
5. Store the answer, the session and any new commits, and take the answered messages off the task.
6. Decide what comes next, by the first line of this table that fits.

| The turn ended with | What happens |
|---|---|
| a session that the harness does not know any more, or no output in an earlier session | the agent starts again in a new session, with the task, how its last turn ended, and the messages |
| more cost or tokens than the task allows | `waiting`, with the category `budget_exceeded` |
| an error, a crash or the time limit | `failed`, with a category |
| `max_tokens` or `pause_turn` as the reason to stop | the next turn begins in the same session |
| any other answer, and messages came in the meantime | the next turn begins with them |
| any other answer | `waiting`, and a summary is written in the background |

An answer that was cut off at `max_tokens` also turns off the automatic start of tasks for this workspace until it is turned on again or the server restarts.

### A Run With Several Agents

In a fleet other than `implement`, the runner starts each agent in turn, and agents that the fleet runs together at the same time. Each start counts as a turn. An agent gets the task's prompt, or the answer of an earlier agent when the fleet names one. Steps that write a title, a summary or a commit message are skipped, because the runner does that itself. The task ends in `waiting`. A message or a retry begins with the first agent again.

### Messages

Everything that is said to the agent of a task is a `Message` on that task (`Inbox`): what a person writes, what a failed test found, and the files in conflict after a sync. There is one way to start a turn, and it takes what waits there. `internal/store/messages.go` has the rules and `internal/runner/messages.go` the words.

When a message is read depends on the state of the task:

| State | A message of a person | A message of Wallfacer |
|---|---|---|
| `backlog` | with the prompt, in the first turn | does not occur |
| `in_progress` | in the next turn, which begins when the present one ends | the same |
| `waiting`, `failed` | starts a turn | waits for the next turn |
| `committing` | after the commit, when it was refused | the same |
| `done`, `cancelled` | is refused with `task_reads_no_messages` | does not occur |

These hold for every message:

- **It is stored before it is confirmed.** `Post` writes the task, and only then the request is answered.
- **It is given once.** `GiveMessages` marks it with the turn, and `MessagesRead` takes it off the task when the agent has answered. A turn that ended without an answer leaves it there, and the next turn gives it again. After a restart, `StartWaitingTasks` has the tasks go on whose person wrote to them.
- **It is on the timeline** as an event `message`, from the turn on that it was given in. A message that was given twice is there twice with the same ID.
- **It can be taken back** until it is given, with `DELETE …/tasks/{id}/messages/{message}`.
- **Wallfacer has one message about each topic**, the test (`test`) and the conflict (`conflict`). A new one takes the place of the one that waits. It starts no turn by itself.

A message that starts a turn clears the test result and the review, because they were about the work as it was. A task that has used up its cost or tokens keeps its messages until the limit is raised.

`POST …/tasks/{id}/stop` ends the present turn. The agent then reads what waits, and without any message the task waits for its person.

## What a Person Can Do

| Action | Allowed from | What it does |
|---|---|---|
| start | `backlog` | Refused when the workspace already runs as many tasks as it may. |
| message | all but `done` and `cancelled` | See [Messages](#messages). |
| stop the turn | `in_progress` | The agent stops and reads the messages that wait. |
| resume | `failed`, `waiting` | The agent continues in its session. Refused without a session, or when the task has used up its cost or tokens. |
| test | `waiting` | See [Test Verification](#test-verification). |
| review | `waiting` | Other agents question the work, see [Automation](automation.md#review). |
| sync | `waiting`, `failed` | The newest changes of the main branch are brought into the working copy, see [Worktrees & Git](git-worktrees.md#sync). |
| done | `waiting` | The [commit pipeline](git-worktrees.md#commit-pipeline) starts. |
| retry | `done`, `failed`, `waiting`, `cancelled` | The task goes back to the backlog, see below. |
| cancel | `backlog`, `in_progress`, `waiting`, `failed` | See below. |
| delete | all but `committing` | A running task is cancelled first. It can be restored for some days, see [Deleting and Restoring](data-and-storage.md#deleting-and-restoring). |

A message, resume and sync do not wait for a free place. They work on something that has already begun.

**Cancel** stores the new state first and stops the agents afterwards. In this order a run that is between two turns sees the state and does not start another. Then the working copies and the branch of the task are removed. The events and outputs stay. Cancelling a routine cancels the tasks it has created that are still open, and turns it off.

**Retry** puts a record of the attempt into `RetryHistory`, clears the result and the test, and grants a new budget for automatic retries. The working copy and the session stay, so the next run finds the changes and the agent remembers them. A retry with `fresh_start` drops both, and the task begins again from the main branch.

### Session Continuity

The harness keeps a conversation and names it with a session ID. The next turn passes this ID on, so the agent remembers what it did. When the harness has lost the session, the agent starts a new one and is told the task, how its last turn ended and the messages. A test always has a session of its own, and the session of the work stays on the task.

## Failure Categories

A failed task has a category that says why. It decides whether a retry can help. `failTask` in `internal/runner/failures.go` is the only place where a run lets a task fail. It stores the reason before the state, because others react to the state. It does nothing when the task was cancelled in the meantime or the server is stopping.

| Category | Meaning |
|---|---|
| `timeout` | The run took longer than the task allows. |
| `budget_exceeded` | The cost or token limit is reached. The task is `waiting`, with this as the reason. |
| `worktree_setup` | No working copy could be made, or it was gone after a restart. |
| `container_crash` | The program of the agent ended with an error code or without output. |
| `agent_error` | The agent reported an error itself. |
| `sync_error` | The working copy could not be updated. |
| `commit_error` | The work could not be committed or merged. The error is on the timeline. |
| `model_credential_missing` | A run in the server's process had no API key. Nothing was started. |
| `unknown` | Anything else. |

### Auto-Retry

A failed task goes back to the backlog by itself when three things hold. Its category is `container_crash`, `sync_error` or `worktree_setup`. It has a retry left for this category: two for each of the first two and one for the third. And it has been retried by itself fewer than three times in all. After a crash, the launch breaker must also allow a new agent, see [Automation](automation.md#circuit-breakers).

`Store.AutoRetryTask` checks and spends a retry in one step. Only a retry by a person grants new ones. Automatic retries happen even when the switch for the automatic start is off. The task then stays in the backlog until someone starts it.

## Test Verification

A test is a second run of a waiting task with another agent, in a new session. It gets the prompt, the acceptance criteria, the answer of the first agent and the diff. During the test the task is `in_progress` with `IsTestRun` set. When it ends, the task is `waiting` again, and `LastTestResult` holds the verdict:

- **pass** or **fail** comes from the answer. The patterns that the user gave the task are tried first, those for a failure before those for a pass. Otherwise the last line that ends with PASS or FAIL counts. An answer without a verdict counts as a failure, so nothing is merged on the strength of it.
- **unknown** means that the test agent failed or was cut off by a limit. This says nothing about the work. No automation acts on it.

A failed test leaves its answer as a [message](#messages) for the agent and raises `TestFailCount`. When the automatic start is on, the agent of the task goes to work on it, until three tests in a row have failed. A message of a person sets the count back. Without the automatic start, the answer is read together with the next message of the person. A verdict that finished counts even when the test went over the limit of the task.

If the working copy changes after a test, for example because a sync had to resolve a conflict, the verdict is dropped.

## Board Context

Each agent is told what else is on the board, so that it does not work against another task. Before each turn the runner writes a file `board.json` to a temporary directory and passes its path in the variable `WALLFACER_BOARD_JSON`. The code is in `internal/runner/board.go`.

The file has every task that is not archived and shares a folder with this one. The task's own entry (`is_self`) is complete. Of the others it has the first 500 characters of the prompt and the first 1,000 of the result. Session IDs are left out, so that no agent can enter the session of another. A file above 64 KiB is still written, and the server logs a warning.

If the user allowed it for the task, the agent also learns where the working copies of these tasks are, see [Sibling Worktree Access](git-worktrees.md#sibling-worktree-access).

`GET …/tasks/{id}/board` returns the file as this task would get it.

## Crash Recovery

An agent is a child process of the server and ends with it. A task that was under way when the server stopped is settled the next time its workspace is opened, by `RecoverOrphanedTasks` in `internal/runner/recovery.go`.

| State before | Situation | State after |
|---|---|---|
| `in_progress` | the working copies are there | `waiting`, so that a person can look at what was done and continue |
| `in_progress` | a working copy is missing | `failed` with `worktree_setup` |
| `committing` | every repository has the work of the task | `done` |
| `committing` | otherwise | `failed`; an event names the repository, and the working copies stay |

A test that was interrupted ends without a verdict.

## See Also

- [Data & Storage](data-and-storage.md): the fields of a task and its files
- [Worktrees & Git](git-worktrees.md): the working copy, the commit and the sync
- [Automation](automation.md): what starts, tests, submits and retries tasks without a person
- [API & Transport](api-and-transport.md): the routes for each action
