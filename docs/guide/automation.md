# Automation

Wallfacer can take over the steps between the backlog and the pushed commit, one by one or all of them. This page explains the switches, how a result is checked, and what stops the automation when something goes wrong.

## The switches

The button with the bolt in the bar over the [board](board.md) opens its switches; a dot on it says that at least one is on. The same switches are under Settings › Execution, where the limits are too. They belong to the workspace, and all are off at first. A switch is only there when it can do something, so what needs GitHub appears once it is [connected](configuration.md#github).

| Switch | What Wallfacer does by itself |
|---|---|
| **Create tasks from issues** | With [GitHub](configuration.md#github) or [Linear](configuration.md#linear): puts each open issue with a label that you choose into the backlog. |
| **Create tasks from errors** | With a [source of errors](shipping.md#in-production): puts each new error in production into the backlog. |
| **Start tasks** | As many as may run at the same time. |
| **Test each result** | An agent checks what another one did. |
| **Review each result** | Agents argue about it, in place of the test. |
| **Merge finished work** | Merges the work of finished tasks, or opens their pull requests. When results are tested or reviewed, only those that passed. |
| **Fix failed checks** | With a repository on GitHub: sends the agent what failed, conflicts of its pull request, and reviews of people who may write to the repository. |

Each workspace follows its own switches, also while you look at another one or at none, and again after a restart of the server. Look at the numbers in the menu of the [workspaces](workspaces.md) to see where something runs or waits for you.

### Creating tasks from issues

Switch it on and enter a label. Each open issue with this label becomes one task, as if you had chosen it [in the form](board.md#a-task-from-an-issue). Issues that are assigned to somebody else are left out.

Set the label only on issues that you have read. On GitHub it counts when it was set by somebody who may write to the repository. If a stranger changes the issue after that, set the label again.

### Creating tasks from errors

A new error becomes a task in the backlog, with a link to the error. Each error gets one task, and at most ten are created in 24 hours. Errors from before you switched this on and addresses that are down stay on the page [Shipping](shipping.md#in-production).

The text of an error can contain what a stranger has typed. When **Start tasks** is on too, an agent reads it before you do.

### Starting tasks

A task is started when all of this holds:

- Fewer tasks run than the number allows, which is set under Settings › Execution and can differ for each [workspace](workspaces.md).
- Fewer than eight tasks and tests run in all workspaces together. `WALLFACER_MAX_AGENTS` changes this number, and 0 takes it away.
- The work of every task that it waits for is merged.
- Its date, if it has one, has come. A task with a date starts then without this switch as well.
- No agent is just changing its text.

Of several such tasks, the one that most others wait for goes first, then the one that stands higher in the backlog. Routines are never started this way; they have a [clock of their own](routines.md).

Tasks that go on because [another task has written to them](board.md#messages-between-tasks) come before new ones. They do so without this switch as well.

A task whose test failed goes back to its agent with the report of the test. After three failed tests in a row it waits for you.

### Testing

Every waiting task that has not been tested gets a test, once its working copy is up to date with the base branch. Tests are counted apart from the other tasks and have a limit of their own. The number for all workspaces together counts both.

### Reviewing

Every waiting task with a session of its agent gets a review, two at the same time at most. The review takes the place of the test for these tasks; one without a session is tested instead, if **Test each result** is on. See [How a review works](#how-a-review-works). Reviews do not run on Windows yet, so **Review each result** cannot be switched on there.

### Merging

A waiting task is [merged](board.md#merging) when it passed its test, or its review if **Review each result** is on. When neither is on, it is enough that the agent finished in the usual way. In every case the working copy has to be free of conflicts. When the branch has moved on, the work is synced with it on its way there, and the [hooks](workspaces.md#hooks) before the merge check the result. A task whose test failed is never merged by itself, and neither is one whose work could not be merged and waits for you.

A task with a [requirement](board.md#checks) that is **Not checked**, or was checked **Before the last change**, waits for you as well, also when its test passed. Its card has "1 not checked". So does a task whose agent has changed files and shown nothing for it; its card has "Not checked". Merge the work yourself, or have the agent check the rest. If the agent has changed no files, there is nothing to check, and the automation goes on.

The same is asked again before the merge if the agent had to change the work after that, for example to solve a conflict.

So does a task with a [hook](workspaces.md#when-the-agent-is-done) that has not passed when its agent was done. It is not tested or reviewed by itself either.

#### Files that a person always looks at

Some changes should never be merged without you, such as those to a database. Enter their files under **Files a person must review**, in the settings of the workspace, one path in each line as in a `.gitignore` file: `migrations/`, `*.sql`.

A task that changes one of them is tested and reviewed as usual, but not merged by itself. Its card says how many files wait for you. When you press **Merge**, you see these changes first and say that you have looked at them. If the work has to be changed before it is merged, for example after a conflict, you are asked again.

An [organization](rules.md) can name such files too. Those of both count. A change of [`neutron.yaml`](workspaces.md#hooks-in-the-repository) always needs you, because it decides what runs on your computer.

### Fixing failed checks

This needs the [connection to GitHub](configuration.md#github), and looks every two minutes. The agent of a task gets the checks that failed in its pull request, a conflict with the branch, and the reviews that ask for something. When the branch itself fails because of tasks, the switch does what **Fix it** on the page [Shipping](shipping.md#when-the-branch-fails) does.

- Everything is sent once. If the branch still fails after a repair, the next step is yours.
- An agent that has had its [turns without you](board.md#messages-between-tasks) stops, and its card has "Paused after 5 turns". What failed then waits for your next message.
- Reviews of people who may not write to the repository are never sent by themselves, because their text could tell the agent to do anything. Read them, then press **Send to agent**.
- Once you have created the pull request, what the agent changes goes into the same pull request by itself. Before that it waits for you, as always.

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

**After an answer that was cut off, no more tasks are started.** If an agent stops because it reached the longest answer its model can give, going on would mostly spend money, and **Start tasks** is switched off. This is for the workspace of that task only, and the task itself goes on. Split it if it is too large, then switch it on again.

**Long output is cut.** Of each turn, 8 MB are kept; `WALLFACER_MAX_TURN_OUTPUT_BYTES` changes that. The task says where something is missing.

## See also

- [Board](board.md): the states of a task and what you can do by hand
- [Routines](routines.md): tasks that start again and again
- [Oversight](oversight.md): what the agents did, and what it cost
- [Configuration](configuration.md): all settings and variables
- [Automation internals](../internals/automation.md): how the steps are built
