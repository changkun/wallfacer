---
title: "A Person Chooses a Model, and Wallfacer the Program"
status: drafted
depends_on: []
affects:
  - internal/harness/
  - internal/executor/
  - internal/envconfig/
  - internal/runner/
  - internal/agentsession/
  - internal/handler/
  - internal/store/
  - internal/agents/
  - frontend/src/harness/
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
Pi, or Topos inside wallfacer itself. The code calls the program a *harness*. The console asks for
it in five places and shows it on every card, although nobody has a reason to care: a person
wants a good result, at a price, on an account that they pay for. That is the model and the account.

The maintainer decided on 2026-12-26: *no screen makes people aware of the harness. Several of them
may stay, as long as they share one base that is easy to maintain.*

This replaces the plan of October 2026 to keep Topos only and to drop fleets
([platform-native](../.archive/shared/platform-native.md)). Agents and fleets stay.

## What a person sees

| Where | Until now | From now on |
|---|---|---|
| New task, chat, agent | Two fields: harness and model | One: **Model** |
| Card, details, conversation | "Claude Code", with its logo | The model, in the details. Nothing on the card |
| Settings | **Harnesses**, one card for each program | **Models**, one card for each account |
| The default | A default harness, and a model for some of them | One default model, and one for small things such as titles |
| What a program lacks | A sentence about the harness | It is not chosen for that |

**The program has a name in two places**, because there it cannot be left out: where it has to be
installed or signed in to on this computer, and in `wallfacer doctor`.

### Choosing a model

One list with groups by who makes the models:

```
Default (Claude Opus)
Claude        Newest of each kind: Opus, Sonnet, Haiku     or a certain version
OpenAI        Its default                                  or a certain version
Cursor        Its default
Another…      provider/model
```

- **A group that has no account** is there, grey, with **Set up**.
- **Another…** takes any name, so that a model that came out yesterday does not wait for a release of
  wallfacer.
- The list is in the server (`internal/harness/models.go`) and nowhere else. An account that uses an address of
  its own has other models; then only its default and *Another* are offered.

### Settings, Models

A card for each account, with its state in words: **Ready**, or the one thing that is missing.

| Account | How it is connected |
|---|---|
| **Claude** | Sign in, or an API key |
| **OpenAI** | Sign in, or an API key |
| **Cursor** | A key, or its own sign-in on this computer |
| **Others** | A program that knows more providers: OpenCode or Pi |

When the program for an account is not on this computer, the card says so in one sentence with the command
that installs it, to copy.

**Test** stays: it asks a short question and says whether an answer came.

## Which program runs a model

`harness.For(model, need)` answers it. `need` is what the work asks of the program: that a session can be
continued, that it has no tools, that it writes.

1. The makers of the models have programs in an order, the one of the maker first: for Claude it is Claude
   Code, then Topos, OpenCode and Pi.
2. The first that is on this computer, has an account and can do what is needed is taken.
3. Without one the work does not start, and the refusal says what is missing, in the words of the settings.

**What a person can count on is the same with every program**, since they do not know which one it is. A task
stops for them before it lands, can be tested, ends when it is cancelled, and has its limits. A run on Topos does none of
this today: its work is merged at once, and it goes on after it was cancelled. So Topos is taken for a task only when
it does all four. Until then it writes titles, summaries and messages, and works on a task only where somebody has written
its name into the file of an agent or a fleet.

**A session belongs to the program that began it.** So the program of a task is settled at its first
start and kept with the task, as today. A choice of another model later begins a new session where the
program changes, which is what happens today as well.

Data that names a harness stays valid: `sandbox` of a task, `harness:` of an agent,
`WALLFACER_DEFAULT_SANDBOX`. A harness without a model reads as "the default of its maker". The console writes models
only.

## One base for all of them

Six programs are bearable only if each is small, and if nothing outside of it knows it by name. Today 20
places in the runner, the executor and the handlers ask "is it Claude?" or "is it Codex?". Each of
them moves behind the interface as a question about what the program can do:

```go
type Harness interface {
	ID() ID
	Can() Abilities                      // resume, work without tools, report its cost, …
	Ready(Machine) error                 // program and account, or the sentence that says what is missing
	Launch(Request) (Command, error)     // arguments, input, variables, files that it needs
	Read(line []byte) (Event, error)     // one line of its output
	Finish(Outcome) Result               // for programs that do not print a result
}
```

- **A test holds all to the same contract.** `harnesstest.Conforms` runs each one against recorded output: a first
  turn, a tool, a second turn in the same session, a refusal, a limit, an end without a result. A program that
  cannot pass is not offered.
- **A test forbids names elsewhere**: no package outside `internal/harness` mentions `harness.Claude` and the
  others.
- **What a program costs us** is one file of about 250 lines and its recordings. A program that needs changes
  outside of its file is a reason to change the base, or to drop the program. Dropping one is a decision of the maintainer and not
  part of this.

## Assumptions

- A model is good enough known by its name. That two programs give different results with one model is true, and
  seldom worth a question to the person.
- The accounts are few and set up once.
- Somebody who wants a certain program can still say so: in the file of an agent, or with the variable. It is in the
  guide under Configuration and on no screen.

## Constraints

- No task, chat or agent that exists changes what it runs on.
- An account is used only by programs that its provider allows. A sign-in with a Claude subscription works with
  Claude Code only; the others need an API key. `Ready` knows that.
- The names in the API that are stored (`sandbox`) stay. New fields are called `model`.

## Steps

1. The questions about names move behind the interface, one kind after the other. A run on Topos stops for the person and
   ends when it is cancelled. Nothing else changes for people. The test that forbids names is last.
2. `harnesstest`, with recordings of all.
3. `models.go` and `harness.For`; the API takes and gives models.
4. The console: one field, the settings, cards and details without a program.
5. Guide, website, changelog. The words *harness* and *sandbox* leave the user documentation, except under
   Configuration.

## Tests

- Which program runs a model: with one, several and none on the computer; with a key and with a sign-in; with a
  need that the first cannot meet.
- A task of today with `sandbox: codex` and no model goes on with Codex and shows "OpenAI, its default".
- A waiting task goes on in its session after the default has changed.
- Each program: a task waits for the person before it lands, and ends when it is cancelled.
- In the console: no screen has the name of a program, checked in the pages of the demo, apart from the two places above.

## Left out

- Choosing by effort, speed or price in place of a model. It can come on top of this list.
- **The models of the Latere platform** as an account. It is one more card and one more group, when the platform
  offers them to a program that runs here.
- Installing programs. The command is shown; what runs on a person's computer is theirs to start.
