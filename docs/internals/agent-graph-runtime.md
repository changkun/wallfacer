# Agents, Fleets and Harnesses

This page explains how the server turns "do this task" into running agents: where agents and fleets are defined, how the program behind an agent is started and read, how the agents of a fleet follow each other, and how agents can run inside the server itself. What a task goes through around these runs is in [Task Lifecycle](task-lifecycle.md). The words on the screen are explained in the guide [Agent Graph](../guide/agent-graph.md).

Three things work together:

- An **agent** is a definition: what it is for, the text that goes before its work, and what it needs. The code calls it `agents.Role`.
- A **fleet** is a list of agents and the way they work together. The code, the files and the API call it a **flow** (`flow.Flow`, `/api/flows`).
- A **harness** is the program that does an agent's work, such as Claude Code. Which one a run gets is in [Choosing a Harness](workspaces-and-config.md#choosing-a-harness).

## Where the definitions are

Agents and fleets are built into the server (`internal/agents/builtins.go`, `internal/flow/builtins.go`), and a user adds more as YAML files, one for each, in `~/.wallfacer/agents` and `~/.wallfacer/flows`. The console writes the same files. The server watches both folders and reads them again when something changes.

- A name (`slug`) is unique. A file cannot replace a built-in agent or fleet, and of two files with the same name the first counts.
- A broken file defines nothing and harms no other. `GET /api/definitions/problems` lists such files with the reason.
- If a folder cannot be read, the server keeps what it had.
- An agent has at most one step in a fleet, because results are found by the agent's name. An agent that a fleet uses cannot be deleted through the API.
- A task that names a deleted fleet runs with `implement`, the usual one.

A definition says nothing about how the runner treats it. That is in a table of its own, `agentBindings` in `internal/runner/agent_bindings.go`: the time limit, whether the agent works in the task's folders, how its answer is read, and which harness settings apply. An agent of the user is treated like the implementation agent. It gets the task's folders if it asks for `workspace.read` or `workspace.write`, and an empty folder otherwise. These two words limit nothing beyond that, so an agent with `workspace.read` can still write.

## Harnesses

`internal/harness` hides the differences between the programs. Each one implements `harness.Harness`: it builds the command line for a request and turns each line of the program's output into an `Event` of a common kind (text, thinking, a tool call, the result). A line it does not know becomes an event of an unknown kind and is kept, since these programs change their output without notice. The runner reads the answer, the session, the tokens and the cost from the events (`parseHarnessOutput` in `internal/runner/harness_parse.go`).

| Harness | Program | Continues a session | Reports cost |
|---|---|---|---|
| `claude` | `claude` | yes | yes |
| `codex` | `codex` | no | no |
| `cursor` | `cursor-agent` | yes | no |
| `opencode` | `opencode` | yes | no |
| `pi` | `pi` | yes | no |
| `topos` | none, runs inside the server | no | no |

A harness without sessions gets the whole request again in place of a short follow-up.

A request says in `Permission` what the agent may do: everything, only reading, or nothing (`PermissionNone`), which is for a prompt with text of strangers. Claude Code gets no tools and no MCP servers then, Pi gets `--no-tools`, and Topos is given none. Codex has only its read-only sandbox, Cursor its mode `ask` and OpenCode its agent `plan`; `Toolless` is false for these three. Such a prompt can be long, so it goes to the program on its input and not as an argument.

### Starting one

`runOn` in `internal/runner/agent.go` does one run on one harness, and every agent of the server is started there. `HostBackend` in `internal/executor/host.go` starts the program:

- It runs as an ordinary process of the user, in the working copy of the first folder of the workspace. The programs are started with the options that let them act without asking, since nobody is there to answer. Wallfacer does not lock them in. Codex and Cursor are started with a sandbox of their own, which they enforce themselves: they write only in the working copy, and Codex also in the [folder of the task](task-lifecycle.md#the-folder-of-a-task).
- Its environment is that of the server, then the `.env` file, then what the runner sets for this run. Later values win.
- It has a lower priority than other programs (`WALLFACER_AGENT_NICE`), and no more than `WALLFACER_MAX_AGENTS` run at once in the whole server, see [Parallel Tasks](automation.md#parallel-tasks). A run over the limit waits.
- It starts in a process group of its own. To stop it, the group gets a request to end, and is killed five seconds later.
- When it has ended, its output is read for two more seconds at most, because a program it left behind can hold the output open for good.

A program that is missing makes that run fail, with a message that names the program. The server itself refuses to start without `claude`.

When Claude Code reports that its usage limit is reached, the same work is given to Codex once. Repeated failures to start agents at all stop all starts for a while, see [Circuit Breakers](automation.md#circuit-breakers).

### Adding one

Implement the interface in a new file of `internal/harness`, register it in that file's `init`, and give it an entry in `commands` and in `NewHostBackend` in `internal/executor/host.go`. The variable for the path of its program is read in `internal/envconfig`. The console lists it in `frontend/src/settings/harnessFields.ts`. The tests of the other harnesses in the same package show what to check, with recorded output in `testdata`.

## Fleets with a fixed order

`flow.Execute` in `internal/flow/engine.go` walks the steps of a fleet. Steps that name each other in `run_in_parallel_with` form one stage and run at the same time. What a step does is left to the runner, `internal/runner/steps.go`.

- A step gets the task's prompt, or the answer of the step in `input_from`. The built-in test agent is given what the agents before it said.
- A step that fails ends the run and stops the others of its stage, unless it is `optional`.
- After each stage the commits are recorded and the budget is checked. A task over its budget stops there and waits.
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
