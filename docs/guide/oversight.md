# Oversight and Usage

Wallfacer keeps a record of everything its agents do. This page shows where to look: at one task, at what the workspace has cost, and from another program.

## One task

Open the task on the [board](board.md). The tabs answer different questions:

| Question | Tab |
|---|---|
| What came out, and what is left to do? | **Overview** |
| What has happened, and what did the agent do? | **Activity** |
| Where did the time go, and what was it spent on? | **Activity**, *Timeline* |
| What did it change? | **Changes** |

### The activity

**Activity** tells what has happened to the task, the first thing first: what you asked for and wrote later, what the agent did and what it answered, and each start, check and merge with its time. Everything that the agent did stands under headings, which are the phases of its work. A heading has how long the phase took, and opens to what was done and to its steps. The **⋯** menu has **Expand**, which opens every heading, and **Filter**, **Raw** and **Download log**. Until there is a summary, the headings are the turns of the agent.

Attempts that failed before are folded at the beginning.

### The summary

The phases come from a summary. When an agent stops and the task waits for you, another agent reads its output and writes in a sentence or two what was done in each phase of the work.

- Older and failed tasks without a summary, and tasks without a title, get theirs when the workspace is opened: up to ten each time, the newest first.
- What the summarizing agent is told can be changed under Settings › **Instructions** › **Summary**.

![An open task](images/task-detail.png)

### The steps

While a task runs, the last line says what the agent does at this moment, since when, and how many tokens the task has used so far. What comes from the cache of the model is not counted, as it costs a tenth. Between the words of the agent is what it did: three or more steps in a row are one line, which opens on a press. A step opens to show the command and what it printed, the change, or the file. A thought has the number of its tokens and, if the program of the agent tells it, a summary.

The filter finds steps wherever they stand. **Raw** shows what the program of the agent wrote, unchanged, and the button beside it downloads that as a file. Of each turn 8 MB are kept, and the steps say where something is missing.

### The changes

**Changes** shows the commits and all changes against the base branch. A press on the number of a line lets you write a [comment](comments.md) there. The agent gets it at once, or with your next message if you take the tick at **Send to agent** away, and answers it where you wrote it. If the task has a pull request, [what others wrote on GitHub](shipping.md#what-others-write-on-github) is there too.

![The files that a waiting task has changed, with a comment on one line](images/task-changes.png)

### The timeline

In **Timeline**, each step of the work has a bar on an axis of working time, with how long it took and what it cost. The time in which the task waited for you is left out, so that one night does not hide the work. What follows when you merge the work is one bar, such as **Commit and merge**, or **Check for changes** when the task has changed nothing.

Below the bars is a table of what the work was spent on: writing the change, reviewing, summarizing, finding a title, and so on.

## What runs now

**Running** at the foot of the sidebar, on a phone under **More**, lists every agent that works in the open workspace. Below the name of a task is what its agent does at this moment, as on its card. A press on a row opens the place of its work. An agent leaves the list when it ends, and what it made is in that place.

| Row | What the agent does |
|---|---|
| A task | It does the work, or it names, reviews or sums up the task |
| **Chat** | It answers, names the chat or writes the message of a commit |
| A note | It writes the summary or the briefing |
| A pull request | It reviews it |
| **New agent** | It drafts an agent that you have described |
| An account | It tests the connection |

While the board shows the tasks at work, the list leaves them out. When agents sum up several tasks at once, these share one row.

## The workspace

**Usage** adds up the open workspace. It is in the menu at the bottom of the sidebar, which also shows what was spent lately, and among the pages of [Settings](configuration.md#usage). The period at the top holds for the whole page and is part of the address, so a view can be kept as a bookmark.

![Costs of the last weeks](images/analytics.png)

At the top is what was spent, and for how many tasks. Below it is what became of these tasks, each with its number and its cost:

| Word | What it counts |
|---|---|
| **Merged** | The work is in your branch. It stays so when the task goes on afterwards |
| **Waiting** | The task waits for you, or for a pull request |
| **In progress** | An agent works on it, or it is being merged |
| **Failed**, **Cancelled** | The money brought nothing |
| **Other** | Chats with their titles and commit messages, notes, the titles of tasks that have not started, and tasks that ended without a change |

The bars of **Daily cost** are made of the same parts. They show what has become of the work until now, so the bar of a day changes when its task is merged later. **No result** names the tasks that cost the most and failed or were cancelled.

**Details** has the rest: the tokens by kind of work, by status and by folder, the most expensive tasks, why tasks failed, the chats, and how long tasks took.

- A cost belongs to the day of the turn that caused it, in the time zone of the computer Wallfacer runs on. Seven days are today and the six days before.
- Input and tokens from the cache are listed apart.
- The rows of a table add up to its total. What belongs to no row, for example a chat in the table of statuses, has a row of its own.
- A task that works in several folders counts for the first of them.

The times show how many tasks were done each day, how often they succeeded, and how long they and their steps take: the usual time, and the time that 95 of 100 stay below.

## From another program

What belongs to a workspace has an address that begins with `/api/o/local/w/{workspace}`. `GET /api/workspaces` lists the workspaces: put in the `id` of the one you want. In the table, `…` stands for this beginning.

| Address | What it gives |
|---|---|
| `GET …/tasks/{id}/events` | The history of a task; `after`, `limit` and `types` choose a part |
| `GET …/tasks/{id}/turn-usage` | Tokens, cost, program and stop reason of every turn |
| `GET …/tasks/summaries` | Cost, duration and turns of each finished task |
| `GET …/stats?days=30` | The figures behind **Usage**, but for the times |
| `GET /metrics` | The state of the server for Prometheus, for all workspaces together |

```bash
server=http://localhost:8080
key="Authorization: Bearer $(cat ~/.latere/server-api-key)"
workspace=$(curl -s -H "$key" $server/api/workspaces | jq -r '.workspaces[0].id')
curl -s -H "$key" "$server/api/o/local/w/$workspace/tasks/summaries"
```

`/metrics` has these series:

| Series | Type | Labels |
|---|---|---|
| `wallfacer_tasks_total` | gauge | `status`, `archived` |
| `wallfacer_failed_tasks_by_category` | gauge | `category` |
| `wallfacer_running_containers`: agents at work | gauge | |
| `wallfacer_circuit_breaker_open`: 1 while no agent can be started | gauge | |
| `wallfacer_store_subscribers`: open pages that follow the tasks | gauge | |
| `wallfacer_background_goroutines` | gauge | |
| `wallfacer_autoimplement_actions_total`: steps of the automation | counter | `watcher`, `outcome` |
| `wallfacer_http_requests_total` | counter | `method`, `route`, `status` |
| `wallfacer_http_request_duration_seconds` | histogram | `method`, `route` |

## See also

- [Board](board.md): the states of a task and the open task
- [Automation](automation.md): what goes on by itself, and retries
- [Configuration](configuration.md): settings and variables
- [API and transport](../internals/api-and-transport.md): how a program uses the server, with the list of all addresses
