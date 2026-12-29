---
title: "A Person Chooses a Model, and Wallfacer the Program"
status: complete
depends_on: []
affects:
  - internal/harness/
  - internal/executor/
  - internal/adversarial/
  - internal/agentgraph/
  - internal/cli/doctor.go
  - internal/envconfig/
  - internal/runner/
  - internal/agentsession/
  - internal/handler/
  - internal/store/
  - internal/agents/
  - frontend/src/models/
  - frontend/src/steps/
  - frontend/src/settings/
  - frontend/src/task/
  - frontend/src/chat/
  - frontend/src/agents/
  - frontend/src/board/
  - docs/
effort: xlarge
created: 2026-12-26
updated: 2026-12-26
author: changkun
dispatched_task_id: null
---

# A Person Chooses a Model, and Wallfacer the Program

An agent of Wallfacer is a model that is run by a program: Claude Code, Codex, Cursor, OpenCode,
Pi, or Topos inside wallfacer itself. The code calls the program a *harness*. The console asked for
it in five places and showed it on every card, although nobody has a reason to care: a person
wants a good result, at a price, on an account that they pay for. That is the model and the account.

The maintainer decided on 2026-12-26: *no screen makes people aware of the harness. Several of them
may stay, as long as they share one base that is easy to maintain.*

This replaces the plan of October 2026 to keep Topos only and to drop fleets
([why](../ideas.md#not-one-harness-for-everything)). Agents and fleets stay.
*Since then workflows have replaced the fleets, see [Agents and Workflows](agents-and-workflows.md).*

## What a person sees

| Where | Until now | From now on |
|---|---|---|
| New task, chat, agent | Two fields: harness and model | One: **Model** |
| Card, details, conversation | "Claude Code", with its logo | The model as plain text, and after a run the one that did the work |
| Settings | **Harnesses**, one card for each program | **Models**, one row for each account |
| The default | A default harness, and a model for some of them | One model for work, one for tests and one for small things such as titles |
| What a program lacks | A sentence about the harness | It is not chosen for that |

**The program has a name in two places**, because there it cannot be left out: where it has to be
installed or signed in to on this computer, and in `wallfacer doctor`.

### Choosing a model

One field in every place (`frontend/src/models/ModelField.vue`), with a list that is searched by typing:

- **No choice** is the first row, with the model that it means now.
- **Each account** has a row for its default model, and then the newest of each kind and certain versions.
- **An account that is not ready** is there, grey, with the reason.
- **Any other name** can be typed, also as `provider/model`, so that a model that came out yesterday does not wait
  for a release of wallfacer.

The list is in the server (`internal/harness/models.go`) and nowhere else. An account that uses an address of
its own has other models; then only its default is offered, and any name can be typed.

### Settings, Models

The default model, and a row for each account: **Claude**, **OpenAI**, **Cursor** and **Other providers**. A press
on a row that is not ready shows the one thing that is missing. When that is the program, it has the command that installs it, to
copy, or the page that says how.

**Test** asks an agent a short question with what is typed, and says whether an answer came.

A choice for tests is of its own, because a second model that looks at the work of the first one is a reason to have two.

## Which program runs a model

`harness.Computer.For(choice, need)` answers it. `need` is what the work asks of the program: that it is known for work on
code, that a conversation goes on, that it has no tools, that a small model will do.

1. Each account has its programs in an order, the one of its maker first. For Claude these are Claude Code, Topos and Pi,
   for OpenAI Codex and Pi, for the others OpenCode and Pi.
2. The first is taken that is on this computer, can use the account and can do what is needed.
3. Without one, a task or message for which somebody has *chosen* this model is refused, in the words of the settings. Without
   a choice the work starts with the program of the maker, which then says what is missing.

OpenCode is not among those for Claude: it would need a sign-in of its own that wallfacer cannot see, so the account
would look ready and not be.

**What a person can count on is the same with every program**, since they do not know which one it is. A task
stops for them before it lands, can be tested, ends when it is cancelled, has its limits, its steps, its use and its summary.
A run on Topos did none of this: its work was merged at once. It now takes turns like every other one. It still gets a task
only when somebody has named it, because its agents have fewer tools than the
programs: they cannot search the web, and have no MCP servers.

**A session belongs to the program that began it.** So a task that waits stays on its program, also when the settings change
meanwhile (`Computer.Stay`). It moves when somebody chooses another model for it, or when the program cannot be used any more.
A chat moves with the model, and the new agent is told what was said.

**A review** works with every account. The critics are of the account that did the work, and every second one is of the account
that takes over for it at a limit, if that is ready. The author answers in a copy of its session where the program can make
one, and otherwise is told the work and the debate.

Data that names a harness stays valid: `sandbox` of a task, `harness:` of an agent,
`WALLFACER_DEFAULT_SANDBOX`. A harness without a model reads as "the default of its account". The console writes models
only.

## One base for all of them

Six programs are bearable only if each is small, and if nothing outside of it knows it by name. 20
places in the runner, the executor and the handlers asked "is it Claude?" or "is it Codex?". Each of
them is now a question about what the program can do, in one interface:

```go
type Harness interface {
	ID() ID
	Program() Program                  // the command, how it is installed, where it may be instead
	Can() Abilities                    // go on with a session, copy one, have no tools, work on code
	Launch(Request) (Command, error)   // arguments, input, and how a result is gathered that is not printed
	Events(line []byte) []Event        // one line of its output
}
```

- **One form of events.** The output of a program is converted where it is read, and stored in both forms. The steps, the
  summary, the chat and the console read events only, so none of them has a reader for each program.
- **A test holds all to the same contract** (`TestPrograms`): each reads its recorded output, and the answer, the session, the
  use and the events are compared.
- **A test forbids names elsewhere** (`TestNames`): no package outside `internal/harness` mentions `harness.Claude` and the
  others.
- **What a program costs us** is one file and its recordings. A program that needs changes
  outside of its file is a reason to change the base, or to drop the program. Dropping one is a decision of the maintainer and not
  part of this.

## Assumptions

- A model is good enough known by its name. That two programs give different results with one model is true, and
  seldom worth a question to the person.
- The accounts are few and set up once.
- Somebody who wants a certain program can still say so: in the file of an agent, or with the variable. It is in the
  guide under Configuration and on no screen.
- One account is enough. No program is required, and `wallfacer run` starts without any.

## Constraints

- No task, chat or agent that exists changes what it runs on.
- An account is used only by programs that its provider allows. A sign-in with a Claude subscription works with
  Claude Code only; the others need an API key.
- The names in the API that are stored (`sandbox`) stay. New fields are called `model`.

## Not checked

The output of Cursor, OpenCode and Pi is recorded by hand from their documentation and from earlier runs, and Topos
was run with prepared answers. No test starts a real agent.

## Left out

- Choosing by effort, speed or price in place of a model. It can come on top of this list.
- **The models of the Latere platform** as an account. It is one more card and one more group, when the platform
  offers them to a program that runs here.
- Installing programs. The command is shown; what runs on a person's computer is theirs to start.
