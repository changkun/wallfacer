---
title: "An Agent of Its Own, for a Key and Nothing Else"
status: drafted
depends_on:
  - specs/shared/models-not-programs.md
affects:
  - internal/builtin/
  - internal/harness/
  - internal/executor/
  - internal/runner/
  - internal/account/
  - internal/envconfig/
  - internal/handler/
  - internal/backup/
  - frontend/src/models/
  - frontend/src/settings/
  - docs/
effort: large
created: 2026-12-30
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# An Agent of Its Own, for a Key and Nothing Else

## Problem

Wallfacer runs the programs of others: Claude Code, Codex, Grok Build, OpenCode and Pi. Somebody who
has an API key and none of these programs has to install one before anything happens. And the
models of the Latere platform, one address with the models of many makers, belong to no
program at all.

## What a person sees

- **A key of Latere is enough.** Agents work with it without another program. Nothing has to be
  installed, and nothing new is asked.
- **Latere is an account like the others**, with a key and an address in **Settings › Models**. It
  is the first in the list of accounts. Its models are those that the key may use, the newest of
  each kind first.
- **For Claude and OpenAI a program of the maker does the work, or Pi**, as before. The built-in
  agent also has a key for them, and works on a task when its name is written in front of the
  model: `topos:opus`. It writes titles and summaries where there is no program.
- A task on it is like any other: its steps are shown while it works, a message goes on in the same
  conversation, it can be stopped, and it has a reason when it fails.

Topos is the name of the agent in the list of `wallfacer doctor` and nowhere else. A name would be one more
thing to know about, and nothing follows from it for a person.

## Decision

The agent is Wallfacer's own binary, started once more. A hidden command, `wallfacer agent`, reads
one request on its input, works, and writes events on its output. The server starts it exactly as
it starts Claude Code.

```mermaid
flowchart LR
  subgraph server["wallfacer run"]
    runner["runner"] --> host["host backend<br/>starts, stops, limits"]
    listener["harness.Listener"] --> runner
  end
  host -->|"request on the input"| agent
  subgraph child["wallfacer agent"]
    agent["builtin.Main"] --> loop["Topos<br/>model, tools, summary"]
    loop --> talk[("conversations<br/>~/.wallfacer/topos")]
  end
  agent -->|"events, one per line"| listener
  loop -->|"key and address<br/>of the account"| models["Claude, OpenAI, Latere"]
  loop --> files["working copy<br/>of the task"]
```

| Way | What speaks for it | Why not |
|---|---|---|
| A library inside the server | No second process | Everything that holds for a program has to be written again: to stop it with all that it has started, to limit how many work, its priority, its environment, what is left after a crash. A fault in it ends the server. |
| The program `topos`, installed by the person | Nothing to maintain | One more program to install, which is what this is to avoid. Its version is whatever is there. |
| None at all | The least code | No agents for somebody who only has a key, and none for the models of Latere. |
| **Our own binary as a process** | One way to start, stop and read every agent | A library in the binary, 5 MB larger |

### One package knows the library

`internal/builtin` is the only package that imports `latere.ai/x/topos`, and a test holds it to
that. What it prints are events of Wallfacer (`harness.Event`), not of the library. So a new
version of the library changes one package, and output that was stored stays readable.

### A conversation is a folder

The conversations are in a folder of their own, `~/.wallfacer/topos`, which the server names in the
request. The agent never looks for it itself. Each entry is written as it happens, so an agent that
was killed goes on with all it had done. A conversation that nobody has used for 30 days is
removed. Backups leave them out: a task has its steps and answers, and an agent without its old
conversation is told the work again.

### The end is always said

An agent ends in one of two ways: with a result, or with an error and its reason. Only an agent
that has come to its end by itself has a result. A limit of steps, of time or of the
conversation is never taken for one. There is no limit of steps. An answer that is cut off by the
limit of the model has the reason `max_tokens`, and Wallfacer has the agent go on.

| What happened | What Wallfacer does |
|---|---|
| The key is refused, or there is none | The task fails with the sentence that leads to the settings. It is not tried again. |
| The money, the quota or the rate limit of the key is reached | The account is at its limit: another one takes over, where that is set up |
| The provider does not answer | It is asked again a few times, then as above |
| The conversation is gone | The agent gets the whole work again |
| The conversation becomes too long | Its older part becomes a summary, and the work goes on |

### What it may do

| Permission | Tools |
|---|---|
| Everything | read, write, edit, bash, grep, glob, web_fetch, todo |
| Read only, and look at one folder | read, grep, glob |
| Nothing | none |

The commands that it runs have the environment of the agent without the keys of the accounts. The
library could keep each state of the files in the repository of the person; that is off, because
Wallfacer makes the commits of a task itself.

### Models by name

A model is written with its account in front: `anthropic/claude-opus-5-6`, `openai/gpt-6.2-sol`,
`latere/anthropic/claude-opus-5.6`. A name without a version, such as
`latere/anthropic/claude-haiku`, is the newest of that kind. An address that has the models of
many makers says in its own document in which form each is asked, and its list says which of them
the key may use. The server asks for this list at most every ten minutes, and the settings do not wait
for it longer than two seconds.

## Constraints

- No account, model or program that is chosen today changes.
- Output of earlier versions stays readable, also that of the agent that ran inside the server.
- No test needs a key or a network. `internal/builtin/modeltest` stands in for the address of a
  provider.

## Out of scope

- MCP servers and a search in the web. A program of the maker has both.
- Agents that the agent starts itself. Wallfacer has workflows and parts for that.
- Signing in to Latere in place of a key.

## Not checked

- Windows: the tests run there, also with the paths and the shell of Windows. A person has not worked with it.
- Work with the model of a provider. Until now a stand-in has answered in the tests and in a trial of 30
  steps. The built-in agent takes tasks for Claude and OpenAI by itself once this is done.
