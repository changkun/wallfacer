# Agents, Fleets and Harnesses

This page explains how the server turns "do this task" into running agents: where agents and fleets are defined, how the program behind an agent is started and read, how the agents of a fleet follow each other, and how agents can run inside the server itself. What a task goes through around these runs is in [Task Lifecycle](task-lifecycle.md). The words on the screen are explained in the guide [Agent Graph](../guide/agent-graph.md).

Three things work together:

- An **agent** is a definition: what it is for, the text that goes before its work, and what it needs. The code calls it `agents.Role`.
- A **fleet** is a list of agents and the way they work together. The code, the files and the API call it a **flow** (`flow.Flow`, `/api/flows`).
- A **harness** is the program that does an agent's work, such as Claude Code. A person never chooses one: they choose a model, and the server finds the harness that runs it. How is in [Choosing What an Agent Runs On](workspaces-and-config.md#choosing-what-an-agent-runs-on).

## Where the definitions are

Agents and fleets are built into the server (`internal/agents/builtins.go`, `internal/flow/builtins.go`), and a user adds more as YAML files, one for each, in `~/.wallfacer/agents` and `~/.wallfacer/flows`. The console writes the same files. The server watches both folders and reads them again when something changes.

- A name (`slug`) is unique. A file cannot replace a built-in agent or fleet, and of two files with the same name the first counts.
- A broken file defines nothing and harms no other. `GET /api/definitions/problems` lists such files with the reason.
- If a folder cannot be read, the server keeps what it had.
- An agent has at most one step in a fleet, because results are found by the agent's name. An agent that a fleet uses cannot be deleted through the API.
- A task that names a deleted fleet runs with `implement`, the usual one.

A definition says nothing about how the runner treats it. That is in a table of its own, `agentBindings` in `internal/runner/agent_bindings.go`: the time limit of a helper, whether the agent works in the task's folders, how its answer is read, and which settings for models apply. An agent of the user is treated like the implementation agent. It gets the task's folders if it asks for `workspace.read` or `workspace.write`, and an empty folder otherwise. These two words limit nothing beyond that, so an agent with `workspace.read` can still write.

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
| `cursor` | `cursor-agent` | yes | no | no | no |
| `opencode` | `opencode` | yes | no | no | yes |
| `pi` | `pi` | yes | no | yes | no |
| `topos` | none, runs inside the server | no | no | yes | no |

A harness without sessions gets the whole request again in place of a short follow-up.

A request says in `Permission` what the agent may do: everything, only reading, or nothing (`PermissionNone`), which is for a prompt with text of strangers. Claude Code gets no tools and no MCP servers then, Pi gets `--no-tools`, and Topos is given none. Codex has only its read-only sandbox, Cursor its mode `ask` and OpenCode its agent `plan`; `Abilities.Toolless` is false for these three. Such a prompt can be long, so it goes to the program on its input and not as an argument.

### One form of events

The programs print lines of JSON, each in a form of its own that changes without notice. `Events` turns a line into the common form, `harness.Event`: a run begins, the agent says or thinks something, a tool starts or ends, the run is over or has failed. A command in a shell is the tool `Bash` for every program. A line that is not known has no event and harms nothing.

This happens once, where the output is read (`harness.Listener`). From the events come the answer, the session, the use, and why a run failed (`Output.Reason`: the account is at its limit, or the session is lost). They are stored beside the raw output of the turn, and the steps on the screen, the summary and the chat read only them. So the console has one reader for all programs, in `frontend/src/steps`. What a tool returned is not in the events; the raw output has it. An output that was stored by an earlier version has no events beside it and is converted when it is read.

### Starting one

`runOn` in `internal/runner/agent.go` does one run on one harness, and every agent of the server is started there. `HostBackend` in `internal/executor/host.go` starts the program:

- It runs as an ordinary process of the user, in the working copy of the first folder of the workspace. The programs are started with the options that let them act without asking, since nobody is there to answer. Wallfacer does not lock them in. Codex and Cursor are started with a sandbox of their own, which they enforce themselves: they write only in the working copy, and Codex also in the [folder of the task](task-lifecycle.md#the-folder-of-a-task).
- Its environment is that of the server, then the `.env` file, then what the runner sets for this run. Later values win.
- It has a lower priority than other programs (`WALLFACER_AGENT_NICE`), and no more than `WALLFACER_MAX_AGENTS` run at once in the whole server, see [Parallel Tasks](automation.md#parallel-tasks). A run over the limit waits.
- It starts in a process group of its own. To stop it, the group gets a request to end, and is killed five seconds later.
- When it has ended, its output is read for two more seconds at most, because a program it left behind can hold the output open for good.

A program that is missing makes that run fail, with a sentence that names it and says where to look (`NotInstalledError.Advice`). The server starts without any of them.

When the account of Claude is at its usage limit and that of OpenAI is ready, the same work is given to OpenAI once (`withRelief`, and `relief` in `models.go`). Repeated failures to start agents at all stop all starts for a while, see [Circuit Breakers](automation.md#circuit-breakers).

### Adding one

Implement the interface in a new file of `internal/harness` and register it in that file's `init`. Then name it in `providers` in `models.go`, as one of the ways to run the models of an account: when it can use the account, and how it calls a model. The variable for the path of its program is taken from `Program`. The tests of the other harnesses in the same package show what to check. `TestPrograms` runs every harness over an output recorded in `testdata`, so it needs one of the new program.

A new account is an entry in `providers` too. The console gets the accounts and their models from `GET /api/config`; `frontend/src/settings/accountFields.ts` says what can be entered for each.

## Fleets with a fixed order

`flow.Execute` in `internal/flow/engine.go` walks the steps of a fleet. Steps that name each other in `run_in_parallel_with` form one stage and run at the same time. What a step does is left to the runner, `internal/runner/steps.go`.

- A step gets the task's prompt, or the answer of the step in `input_from`. The built-in test agent is given what the agents before it said.
- A step that fails ends the run and stops the others of its stage, unless it is `optional`.
- After each stage the commits are recorded.
- Every step is told the [budget](task-lifecycle.md#the-budget) of the task, and all but the first what is used of it.
- The answer of the last step that has one becomes the result of the task.
- The built-in agents for the title, the summary and the commit message do nothing as steps. Every task gets their work anyway, at its own time.

The built-in fleet `implement` does not go through this code, although it lists steps. Its implementation agent takes turns until it has an answer, and a test is a run of its own.

## Agents inside the server

Topos (`latere.ai/x/topos`) is a library that runs agents in the server's own process and talks to the model directly. For the rest of the server it is one more harness: `runInProcess` in `internal/runner/agentic.go` is what `runOn` calls for it in place of starting a program. A run on it is a turn like every other one. Its work waits for the person, feedback starts another turn, and a test, the budget, the summary and the landing do not know the difference. This path is experimental, and a task gets it in two cases only: its fleet is marked `agentic`, or an older task or setting names the harness `topos`.

In an agentic fleet the first agent gets the task. Without `dynamic`, the others follow in the order of the list. With it, an agent hands work on by itself: only the first one may do so, or every agent when `topology` is `mesh`, to a depth of `max_handoff_depth` (3 when it is 0). `optional`, `run_in_parallel_with` and the model of an agent have no meaning here: all of them run on that of the task. The built-in agents have no text of their own on this path, so one of them in an agentic fleet gets only the prompt. The whole fleet is one turn. A test of its work is a single agent, which runs on what the settings say for tests.

What is different from the program of an account:

- It cannot go on with a session, so every turn gets the whole request again. A chat needs one and never runs here.
- Its agents have tools to read, to search and to write files and to run a command. There are no MCP servers and no search in the web. This is why work goes to a program when nobody has named Topos (`Abilities.Works`).
- Commands of the agents start with an empty environment. `tellVariables` writes what the runner sets for a run, such as the folder of the task, at the end of the prompt.
- An agent that works in no folder, such as the one for titles or for a [note](notes.md), gets no tools.

### The model

The run uses `ANTHROPIC_API_KEY` and `CLAUDE_DEFAULT_MODEL` from the `.env` file. With `ANTHROPIC_BASE_URL` set, the requests go to a gateway at that address, called Lux, without the trailing `/anthropic` that Claude Code needs. Other credentials, such as the sign-in of Claude Code, do not work.

Without a key the turn fails before any agent runs, in the category `model_credential_missing`. Topos has a model for tests built in, which must never answer a real task. So every way into `internal/agentgraph` refuses a request without a key, and one that does not say where the model is. Tests use a small gateway with prepared answers from `internal/agentgraph/graphtest`.

### What the user sees

The library tells what the agents do. `internal/agentgraph` writes each of these events on a line of JSON, with a first line for the model and a last one for the answer and what all agents have used. That is the output of the run: it is stored and shown like the output of a program, and `harness.Topos` reads the common events from it.

For a fleet the same events are also on the timeline of the task with `source: "agentgraph"`, where the graph takes them from. If they come faster than they can be stored, some are dropped there, because the agents must not wait for the disk. At the end the server stores who took part and who gave work to whom in `Task.Trace`. The store treats it as plain text. `GET …/tasks/{id}/trace`, with `…` for the [address of the workspace](api-and-transport.md#the-address-of-a-workspace), returns it as nodes and edges, both empty for any other task.

### The border to the library

`internal/agentgraph` is the only package that runs Topos. It has types of its own for results and events, so the rest of the code does not depend on the library. `internal/adversarial` is the only one that uses its debate engine, for the [review](automation.md#review). `internal/agentgraph/boundary_test.go` fails when another package imports an inner part of the library.
