# Automation

Wallfacer can take over the steps between the backlog and the pushed commit, one by one or all of them. This page explains the switches, how a result is checked, and what stops the automation when something goes wrong.

## The switches

The button with the bolt in the bar over the [board](board.md) opens its switches; a dot on it says that at least one is on. The same switches are under Settings › Execution, where the limits are too. They belong to the workspace, and all are off at first. A switch is only there when it can do something, so what needs GitHub appears once it is [connected](configuration.md#github).

| Switch | What Wallfacer does by itself |
|---|---|
| **Issues** | With [GitHub](configuration.md#github) or [Linear](configuration.md#linear): puts each open issue with a label that you choose into the backlog. |
| **Errors** | With a [source of errors](shipping.md#in-production): puts each new error in production into the backlog. |
| **Start** | Starts the tasks of the backlog, as many as may run at the same time. |
| **Test** | An agent checks what another one did. |
| **Review** | Agents argue about it, in place of the test. |
| **Merge** | Merges the work of finished tasks, or opens their pull requests. When results are tested or reviewed, only those that passed. |
| **Fix** | With a repository on GitHub: sends the agent what failed, conflicts of its pull request, and reviews of people who may write to the repository. |
| **Release** | With [releases by tag](shipping.md#releasing): makes the next one after each merge, daily or weekly, once the checks have passed. |

Each workspace follows its own switches, also while you look at another one and after a restart.

### Issues

Enter a label. Each open issue with it becomes one task, as if you had chosen it [in the form](board.md#a-task-from-an-issue). Issues that are assigned to somebody else are left out.

Set the label only on issues that you have read. On GitHub it counts when somebody who may write to the repository has set it. If a stranger changes the issue after that, set the label again.

### Errors

Each new error becomes one task with a link to it, and at most ten tasks are created in 24 hours. Older errors stay on the page [Shipping](shipping.md#in-production).

The text of an error can contain what a stranger has typed. When **Start** is on too, an agent reads it before you do.

### Start

A task starts when there is room, the tasks that it waits for are merged, and its date has come. The one that most others wait for goes first, then the one that stands higher in the backlog.

Settings › Execution has the number of tasks that run at the same time, and each [workspace](workspaces.md) can have its own. In all workspaces together it is eight, which `WALLFACER_MAX_AGENTS` changes; 0 takes the limit away.

A task whose test failed goes back to its agent with the report. After three failed tests in a row it waits for you.

### Test

Every waiting task that has not been tested gets a test, once its working copy is up to date with the base branch. Tests are counted apart from the other tasks and have a limit of their own. The number for all workspaces together counts both.

### Review

Every waiting task with a session of its agent gets a review, two at the same time at most. The review takes the place of the test for these tasks; one without a session is tested instead, if **Test** is on. See [How a review works](#how-a-review-works). Reviews do not run on Windows yet, so **Review** cannot be switched on there.

### Merge

A waiting task is [merged](board.md#merging) when its agent has finished and its test or review passed, if one is on. It waits for you when

- a [requirement](board.md#checks) was not checked, or the agent has changed files and shown nothing for it. The card has "Not checked"
- a [hook](workspaces.md#when-the-agent-is-done) has not passed
- its work has a conflict that nobody has solved, or could not be merged before

When the branch has moved on, the work is synced with it first, and the [hooks](workspaces.md#hooks) before the merge check the result.

#### Files that need your review

Some changes should never be merged without you, such as those to a database. Enter their files under **Files a person must review**, in the settings of the workspace, one path in each line as in a `.gitignore` file: `migrations/`, `*.sql`.

A task that changes one of them is tested and reviewed as usual, but not merged by itself. Its card says how many files wait for you. When you press **Merge**, you see these changes first and say that you have looked at them. If the work has to be changed before it is merged, for example after a conflict, you are asked again.

An [organization](rules.md) can name such files too. Those of both count. A change of [`neutron.yaml`](workspaces.md#hooks-in-the-repository) always needs you, because it decides what runs on your computer.

### Fix

The agent of a task gets the checks that failed in its pull request, a conflict with the branch, and the reviews that ask for something. When the branch itself fails because of tasks, the switch does what **Fix it** on the page [Shipping](shipping.md#when-the-branch-fails) does. What the agent changes goes into the pull request that you have created.

- An agent that has had its [turns without you](board.md#messages-between-tasks) stops. Its card has "Paused after 5 turns", and your next message lets it go on.
- Reviews of people who may not write to the repository are not sent, because their text could tell the agent to do anything. Read them, then press **Send to agent**.

### Release

The next version is made when something new has passed its checks: with each merge, or a day or a week after the last release. It has the version that **Release…** offers first, and is made in the [same way](shipping.md#releasing). Nothing is released while the branch fails, and the first release is always yours.

When a release fails, you are [notified](configuration.md#notifications) and the page [Shipping](shipping.md) has the reason. It is not tried again until the next merge.

## What the switches leave alone

What a [rule of your organization](rules.md) does not allow is not done, also when its switch is on. The switch says so.

When a task goes no further without you, you can be [told](configuration.md#notifications) while you look at something else.

A task whose agent has asked another task something is not finished. Until the answer is there, it is not tested, reviewed or merged by itself.

## How a review works

One agent defends the change, and one or more critics attack it over several rounds. Whatever the defender cannot answer stays open.

- The defender is the agent that wrote the change. It knows what it was asked and what it did, and it cannot edit anything during the review.
- The critics use the account that did the work. If that is Claude and OpenAI is ready as well, every second critic uses OpenAI.
- A review in which nothing stays open lets the task be merged. If something stays open, the task waits for you: close it yourself, or write to the agent, which discards the verdict and leads to a new review. When you write while a review runs, that review does not count either, and the changed work is reviewed once it has ended.
- A review that ends early, because its tokens are used up or an agent failed, is **incomplete**. It merges nothing and is not repeated by itself. Start it again on the task.
- **Checks**, in the overview of the task, shows what the review found and what was said about it. The cost is part of the cost of the task.

Settings › Execution has three numbers for it, which the environment can set too:

| Setting | Variable | At first | Meaning |
|---|---|---|---|
| **Critics** | `WALLFACER_REVIEW_FORKS` | 1 | How many critics look at the change, each on its own. |
| **Maximum rounds** | `WALLFACER_REVIEW_ROUNDS` | 3 | An attack, an answer and a second look are three rounds. With fewer, the critic never sees the answer. |
| **Token limit** | `WALLFACER_REVIEW_COST_CAP` | 50000 | The review stops soon after it used this many. Tokens from the cache do not count. |

These are the lowest useful values. More critics and rounds find more and cost more.

## When a task fails

Some failures pass by themselves. Such a task is started again by itself, whether or not a switch is on, but three times at most:

| What the card says | Kind | Tried again |
|---|---|---|
| The agent stopped unexpectedly | `container_crash` | twice |
| Sync with the base branch failed | `sync_error` | twice |
| The working copy could not be set up | `worktree_setup` | once |
| A hook failed | `hook` | no; correct the [hook](workspaces.md#after-checkout) first |
| The changes could not be committed | `commit_error` | no |
| The agent did not respond | `silent` | no; the task waits for you |
| Stopped | `stopped` | no; you stopped the agent, and the task waits for you |
| The agent reported an error | `agent_error` | no |
| No access to the model | `model_credential_missing` | no |
| Unknown reason | `unknown` | no |

**Retry** gives the task all its tries back. If agents keep stopping unexpectedly, `wallfacer doctor` checks the accounts and the programs that run their models. A task whose agent reported an error usually needs a clearer text or a smaller scope.

## What stops the automation

**A step that keeps failing rests.** In each workspace, the switches above and the retries count their own errors. After an error the step pauses for 30 seconds, then for twice as long each time, up to five minutes. One success ends the pause. The other steps go on, and everything you do by hand works. During the pause, the dot on the button of the automation is amber, and the step says that it has stopped. Rest the pointer on the sentence to read the error.

**Agents that cannot be started stop everything new.** When five starts in a row have failed, no task is started and no crash is retried for 30 seconds. `WALLFACER_CONTAINER_CB_THRESHOLD` and `WALLFACER_CONTAINER_CB_OPEN_SECONDS` change the two numbers.

**After an answer that was cut off, no more tasks are started.** If an agent stops because it reached the longest answer its model can give, going on would mostly spend money, and **Start** is switched off. This is for the workspace of that task only, and the task itself goes on. Split it if it is too large, then switch it on again.

**Long output is cut.** Of each turn, 8 MB are kept; `WALLFACER_MAX_TURN_OUTPUT_BYTES` changes that. The task says where something is missing.

## See also

- [Board](board.md): the states of a task and what you can do by hand
- [Routines](routines.md): tasks that start again and again
- [Oversight](oversight.md): what the agents did, and what it cost
- [Configuration](configuration.md): all settings and variables
- [Automation internals](../internals/automation.md): how the steps are built
