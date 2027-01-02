# Agents, Workflows and Harnesses

This page explains how the server turns "do this task" into running agents: where agents and workflows are defined, how the program behind an agent is started and read, how the agents of a workflow follow each other, and how Wallfacer itself is an agent for whoever has only a key. What a task goes through around these runs is in [Task Lifecycle](task-lifecycle.md). The words on the screen are explained in the guide [Agents and workflows](../guide/agent-graph.md).

Three things work together:

- An **agent** is a definition: what it is for, the text that goes before its work, and what it needs. The code calls it `agents.Role`.
- A **workflow** is a list of steps, each with one agent, and the way they work together. The code, the files and the API call it a **flow** (`flow.Flow`, `/api/flows`).
- A **harness** is the program that does an agent's work, such as Claude Code. A person chooses a model, and the server finds the harness that runs it, unless they have chosen that as well. How is in [Choosing What an Agent Runs On](workspaces-and-config.md#choosing-what-an-agent-runs-on).

## Where the definitions are

Agents and workflows are built into the server (`internal/agents/builtins.go`, `internal/flow/builtins.go`), and a user adds more as YAML files, one for each, in `~/.latere/agents` and `~/.latere/flows`. The console writes the same files. The server watches both folders and reads them again when something changes.

- A name (`slug`) is unique. A file cannot replace a built-in agent or workflow, and of two files with the same name the first counts.
- A broken file defines nothing and harms no other. `GET /api/definitions/problems` lists such files with the reason.
- If a folder cannot be read, the server keeps what it had.
- An agent has at most one step in a workflow, because answers and conversations are found by the agent's name. An agent that a workflow uses cannot be deleted through the API.
- `back_to` names a step before the one that has it.
- The agents for the title, the summary and the commit message are no steps. A file that names one is read without that step.
- `GET /api/agents` has the built-in agents too, with `builtin`, because a step takes its name and its icon from there. The console does not list them: `impl` is the agent without a definition, which has the model of the task and the instructions of the repository, and shows these where it is a step (`WorkSource.vue`). The others have [instructions](../guide/configuration.md#instructions) and share a model in the settings.
- `agentic` in a file is read and means nothing.

`agent/<slug>` is accepted wherever a workflow is named, and is the workflow whose only step is that agent (`flow.Registry.Get`). A task names its workflow in `FlowID`. It is filled in when the task is made (`Board.MakeTasks`), with the one that the workspace has chosen (`Group.Workflow`) or else `implement`, so a later choice does not change planned work. A task whose workflow is gone runs with `implement`. A routine that names none keeps it empty, and its tasks get what the workspace has at that time.

A definition says nothing about how the runner treats it. That is in a table of its own, `agentBindings` in `internal/runner/agent_bindings.go`: the time limit of a helper, whether the agent works in the task's folders, how its answer is read, and which settings for models apply. An agent of the user is treated like the implementation agent, with a choice about files:

| In the file | What happens |
|---|---|
| `workspace.write` | It works in the task's folders and may change them. |
| only `workspace.read` | It works in the same folders and is started with the permission to read. What that prevents depends on its program; a command that it runs can still write. |
| neither | It works in an empty folder. |

`POST …/agents/draft` has an agent write a definition from one sentence. It returns the draft and stores nothing.

## Harnesses

`internal/harness` holds everything that is known about the programs, one file for each. Nothing outside it asks which harness it deals with; `names_test.go` fails when another package names one. A file implements `harness.Harness`:

| Method | What it says |
|---|---|
| `Program` | the command, how it is installed, and the variable that names another place for it |
| `Can` | what a caller can count on (`Abilities`) |
| `Launch` | the arguments and the input for a request |
| `Events` | what a line of the output means |

| Harness | Program | Goes on with a session | Answers in a copy of one | Has no tool when told so | Reports cost |
|---|---|---|---|---|---|
| `claude` | `claude` | yes | yes | yes | yes |
| `codex` | `codex` | no | no | no | no |
| `grok` | `grok` | yes | yes | no | yes |
| `opencode` | `opencode` | yes | no | no | yes |
| `pi` | `pi` | yes | no | yes | no |
| `topos` | `wallfacer` itself, as `wallfacer agent` | yes | no | yes | where the price of the model is known |

A harness without sessions gets the whole request again in place of a short follow-up.

A request says in `Permission` what the agent may do: everything, only reading, only reading in a folder that was made for it (`PermissionLook`, for [long material](workspaces-and-config.md#long-material)), or nothing (`PermissionNone`). The last is for a prompt with text of strangers, and for one that has all it needs, such as the prompt for a title or a commit message: the description of the tools is many times as long as these. Such an agent starts in an empty folder, so it reads no instructions of a repository either. Claude Code gets no tools and no MCP servers then, Pi gets `--no-tools`, and the [agent of Wallfacer](#the-agent-of-wallfacer-itself) is given none. Codex has only its read-only sandbox, Grok Build its three tools that read, because an empty list means all of them to it, and OpenCode its agent `plan`; `Abilities.Toolless` is false for these three. With `PermissionLook`, Claude Code gets `Read`, `Grep` and `Glob` alone and Pi gets `Read`; the others are started as with `PermissionNone`. Such a prompt can be long, so it goes to the program on its input and not as an argument. Grok Build reads nothing from its input: `Command.File` has the prompt, and whoever starts the program writes it into a file that only this user can read and removes that when the program has ended.

### One form of events

The programs print lines of JSON, each in a form of its own that changes without notice. `Events` turns a line into the common form, `harness.Event`: a run begins, the agent says or thinks something, a tool starts or ends, so much is used by now, the run is over or has failed. A command in a shell is the tool `Bash` for every program. A line that is not known has no event and harms nothing.

This happens once, where the output is read (`harness.Listener`). From the events come the answer, the session, the use, and why a run failed (`Output.Reason`: the account is at its limit, or the session is lost). They are stored beside the raw output of the turn, and the steps on the screen, the summary and the chat read only them. So the console has one reader for all programs, in `frontend/src/steps`. What a tool returned is not in the events; the raw output has it. An output that was stored by an earlier version has no events beside it and is converted when it is read.

### Starting one

Whoever needs an agent asks the [place](architecture.md#the-border-to-the-code) where the code is: `runOn` in `internal/runner/agent.go` for tasks, titles, summaries and reviews, and `Turn.Run` in `internal/agentsession` for chats. `Ask` of the place returns when the agent has ended. Meanwhile the caller is told that the agent has begun, what it does, and what its program prints (`place.Told`). Which model it gets, what a failure means and whether another agent tries is decided by the caller. An error with `place.NotStarted` in it says that no agent has worked.

On this computer `HostBackend` in `internal/executor/host.go` starts the program:

- It runs as an ordinary process of the user, in the working copy of the first folder of the workspace. The programs are started with the options that let them act without asking, since nobody is there to answer. Wallfacer does not lock them in. Codex is started with a sandbox of its own, which it enforces itself: it writes only in the working copy and in the [folder of the task](task-lifecycle.md#the-folder-of-a-task), or for a chat in the other folders of the workspace.
- Its environment is that of the server, then the `.env` file as it is now or the settings that a person is trying, then what the runner sets for this run. Later values win. The [secrets of the server itself](auth-and-identity.md#two-credentials) are left out, and the keys of the model providers are not.
- It has a lower priority than other programs (`WALLFACER_AGENT_NICE`), and no more than `WALLFACER_MAX_AGENTS` run at once in the whole server, see [Parallel Tasks](automation.md#parallel-tasks). A run over the limit waits.
- It starts in a process group of its own. To stop it, the group gets a request to end, and is killed five seconds later. When its context ends, as with the server, the group is killed at once.
- An agent that gets no tools works in an empty folder, which is removed when it has ended.
- When it has ended, its output is read for two more seconds at most, because a program it left behind can hold the output open for good. Then what is left of its group is ended in the same way, before the run counts as over, so that nothing changes the working copy while it is committed. The terminal and a [preview](preview.md) start their programs in other groups, and these stay.
- While something of the group runs, a file in `~/.latere/processes` says so (`record` in `record.go`). It has the mark of the agent and that of the server. A mark (`procgroup.Mark`) is the process ID with what tells the process from a later one that has the same ID: its start time, its session, and on Linux the ID of the start of the system. A new server ends the groups whose server is gone (`EndLeftovers`), before it opens any workspace. It leaves the others alone, because a server with tasks of its own can share the folder.

An agent whose file cannot be written is not started. A server that is killed in the few milliseconds between the start of an agent and its file leaves an agent that no other server finds. The same is true of a program that has left the group of its agent, for instance with `setsid`. Only the agent itself can end one, and it has the time for that when it alone is stopped, but not when the server ends, which kills its agents at once. Windows has no marks yet: there an agent goes on when its server is killed.

A program that is missing makes that run fail, with a sentence that names it and says where to look (`NotInstalledError.Advice`). The server starts without any of them.

When the account of Claude is at its usage limit and that of OpenAI is ready, the same work is given to OpenAI once (`withRelief`, and `relief` in `models.go`). Repeated failures to start agents at all stop all starts for a while, see [Circuit Breakers](automation.md#circuit-breakers).

### Adding one

Implement the interface in a new file of `internal/harness` and register it in that file's `init`. Then name it in `providers` in `models.go`, as one of the ways to run the models of an account: when it can use the account, and how it calls a model. The variable for the path of its program is taken from `Program`. The tests of the other harnesses in the same package show what to check. `TestPrograms` runs every harness over an output recorded in `testdata`, so it needs one of the new program.

A new account is an entry in `providers` and one in `internal/account`. The console gets the accounts and their models from `GET /api/config`; `frontend/src/settings/accountFields.ts` says what can be entered for each.

## Workflows

`flow.Execute` in `internal/flow/engine.go` runs every workflow, also one with a single agent. It decides who works next and what each step starts from (`flow.Input`), and knows nothing of tasks, prompts or programs. The runner does the steps: `taskRun.step` in `internal/runner/execute.go` finds the agent, writes its prompt (`briefing.go`) and has it work until it has an answer (`workers.go`). No code asks for the name `implement` except the one that picks a workflow for a task without one.

### In order

Steps run in the order of the list. Those that name each other in `run_in_parallel_with` form one stage and run at the same time.

- A step gets the task and the answers of all steps before it, each under the name of its agent. `input_from` limits them to one, and `task_only` leaves them all out.
- A step that fails ends the run and stops the others of its stage, unless it is `optional`. An agent that was silent for too long, a stop by a person and the end of the server end the run in any case (`flow.ErrEnd`).
- New commits are recorded after each turn.
- The answer of the last step that has one is the result of the task.

### Conversations

An agent has one conversation in a task (`Task.Conversations`, by the short name of the agent) and goes on there whenever the run comes to it again: after a message, after work was sent back, and after a retry that keeps what was said. It is then told only what it does not know yet; `worker` in `workers.go` remembers that for the length of a run. So every prompt is written twice, as what is new and as everything. The second is for a conversation that does not exist or that the harness has lost, and for harnesses without conversations.

### Judging, and sending back

An agent whose step has `back_to` is told to end its answer with a line that says only `PASS` or `FAIL`, and an answer without one counts as `FAIL`. After a `FAIL`, the run goes on at the step in `back_to`, which gets the answer of the judge, and all steps from there run again. When several judges of a stage send the work back, it goes to the earliest step that one of them names, with all their answers.

After `at_most` rounds, 3 when it is 0 and 10 at the most, `Execute` returns a `NotPassedError`. The task then waits with the answer of the judge, and automation does not land it.

The [review](hooks.md#how-a-review-runs) before the landing is no step of a workflow, and holds for every task whatever its workflow is.

### Handing on

With `dynamic`, only the first step begins by itself. Without others, it can have agents do [parts](task-lifecycle.md#parts) of the task, each in a copy of its own. Otherwise it is told who the others are, and writes to them as to [other tasks](task-lifecycle.md#messages-between-tasks): a file in the outbox, or lines at the end of its answer, with the short name of an agent after `to:`. When its turn ends, those agents work one after the other, and their answers start its next turn. It is done when a turn ends without such a message.

- With the topology `mesh`, every agent can hand on work, to a depth of `max_handoff_depth`, 3 when it is 0. Without it, only the first one can.
- A run has at most 20 handovers. After that, the agents are offered nobody, and a message to an agent is answered with the reason.
- An agent never gets work from one that waits for it, so there is no circle.
- When an agent fails, the one that asked is told why and decides what to do.

They do not work at the same time, because they share one working copy.

### Messages

What is said to a task goes to the first step, and the run goes through all steps from there. A question of another task is answered by the first step alone, unless it has changed files by that: then the others have to see the work as it is now (`looksAgain`).

### Evidence

Whoever changes files in a workflow shows how the work was checked, each agent for what it knows. All write the same file, so the next one finds what the last one has shown and brings it up to date. See [Evidence](task-lifecycle.md#evidence).

### What is recorded

`Task.Steps` has a `StepRun` for each turn in the present attempt: the agent, the number of the turn, when it began and ended, how it ended, and who gave it the work. It is written when a turn begins and when it ends, so a screen that shows the task follows the run. A task keeps the last 200. Time and cost are in the records that every turn has, by its number.

The console shows a workflow from its definition, as a list and as a drawing, and puts these entries on it (`frontend/src/agents/run.ts`).

## Who works now

`internal/atwork` has the list of all agents that work, which the console shows as **Running**. `runOn` puts an agent on it when it begins, not while it waits for a free place, and takes it off when it ends. A chat starts its program by itself, so `askAgent` in `internal/core/agentsession_turn.go` does it for the answers.

An entry names the piece of work and not the agent: a task, a chat, a note, a pull request, the draft of an agent or an account, and the workspace that it belongs to. An agent for something that is no task gets this from its `runner.Job`, together with `Book`, which takes what each try has used. So none can be started without being seen and booked. Only the test of an account has no workspace: every workspace lists it, and nobody books it.

The list is in memory alone, because the agents end with their server.

### What an agent does at this moment

An agent that works on a task has an `action` on the list: the tool that it uses, what it uses it on, and since when. An action without a tool says that it thinks. No action means that nothing is known, before the first event of the agent and after its last. Agents beside the task, such as the one that writes the title, and those of a chat have none.

`runOn` gets the action from the events of the agent that its `harness.Listener` tells, so it is the same for every program (`follow` in `internal/runner/doing.go`). When several tools are in use, it is the one that began last. The tool of a helper counts, and the tool that has started the helper does not.

Others see the list, so an action has less than the output of the agent has:

| Tool on | What the action says |
|---|---|
| A file | The path from the working copy on. Of a file elsewhere only its name. |
| A command | Its first line, without the path of the working copy and without keys. |
| An address | What stands before the `?`. |
| A pattern or words | The text, without keys. |
| Anything else, such as a message to a helper | Nothing. |

It has 200 letters at most, and of a longer path it is the end. Nothing of an action is written to the disk.

An action stays for a second at least (`actionLasts` in `internal/atwork`), so the list changes at most about once in a second for each agent. An agent that uses many tools in that time shows the last of them, and a thought between two tools is left out when it is shorter. The end of the agent is told at once.

The action is on this list and not on the task for two reasons. A console that connects again gets the whole list, while of a task it gets only the changes that were stored, so an action there could stay after its end. And what listens for changes of tasks, such as the automation, the notifications and the search, is not woken.

## The agent of Wallfacer itself

An agent can work with a key and no other program. For the harness `topos` the server starts its own program again, as `wallfacer agent`, which nobody types. It is started, stopped and counted by the same code as every other program, and only a few things are its own:

- **The request** is JSON on its input: the `harness.Request`, with the prompt, the folder, the model and what the agent may do.
- **Its output** is one `harness.Event` on each line. `harness.Topos` also reads the output of versions up to 0.8, where such an agent ran inside the server.
- **Its program** is the one that runs now. `main` tells it to the harness (`harness.IAm`), so a test, which is another program, never starts itself.

`builtin.Main` in `internal/builtin` does the work, on the library Topos (`latere.ai/x/topos`): it asks the model, runs the tools and keeps the conversation. No other package may import the library (`TestOnlyThisPackageKnowsTheAgents`), and nothing of it is in what the agent prints. Its tools are those to read, search, edit and write files, to run a command, to read a page of the web and to keep a list of what is to do. It has no MCP servers and no search in the web. For Claude and OpenAI it is therefore the last one, and works on a task only when that names it (`Need.takes`).

### Its models

`providers` in `internal/harness/models.go` has it for Claude, OpenAI and Latere, with their keys and addresses in the settings. A model has its account in front of its name, as in `anthropic/claude-opus-5-6` or `latere/anthropic/claude-opus-5.6`. The address of Latere has the models of many makers. `connect` asks it in which form each of them is to be asked, and which ones the key may use.

The server shows this list in the console. `internal/core/offers.go` asks for it at most every ten minutes, and waits two seconds at the most, because the settings of the console come with the same answer. `harness.NewestOf` takes the newest of each kind.

The commands that the agent runs do not get the keys (`withoutKeys`).

### The agent at latere.ai

With a sign-in at latere.ai and without a key, the same program is a client of the agent that Latere publishes for everybody. That agent thinks at latere.ai and uses its tools here, through the [connection of this computer](https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md), which Wallfacer, a `latere` command of the person or Latere Studio keeps. It has three levels in the place of models, `latere/quick`, `latere/thorough` and `latere/sustained` (`internal/harness/hosted.go`), and `builtin.Main` goes to `runHosted` for them.

- **Whether it can work** is asked by `internal/atlatere`: who is signed in, for themself and not for an organization, whether the computer is connected, and whether the folder of the work is shared. It reads this from the socket of the connection and changes nothing. The edge hands the answer to the runner, for the folder with the working copies; the run asks again for its own folder. What is missing is a sentence for the person, with a command where one helps.
- **Wallfacer can keep the connection** (`internal/atlatere/connection`). `PUT /api/latere/connection` starts `latere devices serve`, answers with the terms of the connection, and begins once the person has sent back their `consent`. `WALLFACER_CONNECT_LATERE` keeps that for the next start. The command is started again when it ends, later each time, and never while nobody is signed in or another program has the connection. It gets no keys of Wallfacer, and it is among the programs that the next start ends if a server was killed.
- **An agent waits for the connection** after a start, for 15 seconds (`atlatere.Reached`), because tasks go on before the computer is connected.
- **It is chosen last.** `Computer.Account` takes any other account that is ready first, so a sign-in changes nothing for whoever has one.
- **It works for the person alone.** `Computer.OfOrganization` says that the workspace belongs to an organization. The person would pay for its work there, and its code would be in their log, so `Computer.Allows` refuses it, which whoever starts an agent asks first. A workspace whose owner cannot be read counts as one of an organization.
- **It gets no text that anybody can have written.** Work that needs an agent without tools (`Need.Toolless`), or one away from the work (`Need.Apart`), goes to another account, because this agent can read what the person has connected at latere.ai, and nothing here can take that from it. Without another account such work fails with `errNotHosted`.
- **A run is one turn of a session there.** The session ID is that of the harness, so a task goes on with it. A session that has ended, that is gone or that has another folder is `SessionLost`.
- **What it asks for is answered at once** (`note` and `answer` in `hosted.go`): a tool for files or commands on this computer is allowed as far as the permission of the run goes, and everything else is refused.
- **Its folder is that of the whole task** (`Request.Room`), because the commands get no variables and can write in no other place. `circumstances` tells it so in the first message, with the paths that the variables would have. In a working copy it cannot use git, whose files are outside of that folder; Wallfacer commits.
- **When the run is stopped, the session is told to stop.** A program that is killed cannot do that. The next run of the task then stops what is left before it says something; until then the agent goes on.

`internal/builtin/platform_test.go` stands in for latere.ai, and `internal/atlatere/atlateretest` for the connection.

### Its conversations

Those of the models that it asks itself are in `~/.latere/topos`, which the server names in the request (`Request.Sessions`). Every entry is written as it happens, so an agent that was killed goes on with all that it has done. When a conversation becomes too long for the model, its older part is replaced by a summary, and an event says so. `tidy` removes those that nobody has used for 30 days. They are not in a [backup](../guide/backup.md): without its conversation, an agent is told the work again.

Topos could keep each state of the files as a commit in the repository of the person. That is switched off, because Wallfacer makes the commits of a task itself.

### How it ends

Only an agent that has come to its end by itself has a result. Everything else is an error with a reason (`account.end` in `events.go`), so work that is half done is never taken for done:

- Without a key, the task has the category `model_credential_missing` and is not tried again.
- A key that is out of money or at its rate limit, and a provider that does not answer after some tries, count as the limit of the account. Another account can then take over.
- A conversation that is gone is `SessionLost`, and the agent gets all of the work again.
- An answer that was cut off at the limit of the model has the reason `max_tokens`. The runner has the agent go on.

The tests need no key and no network: `internal/builtin/modeltest` stands in for the address of a provider.
