---
title: "Budgets That an Agent Knows, and That Stop Nothing"
status: complete
depends_on: []
affects:
  - internal/store/
  - internal/runner/
  - internal/harness/
  - internal/handler/
  - internal/rules/
  - internal/edge/
  - internal/server/directory/
  - frontend/src/board/
  - frontend/src/rules/
  - frontend/src/server/
  - frontend/src/task/
  - docs/
effort: medium
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Budgets That an Agent Knows, and That Stop Nothing

A task can have a budget of time, cost and tokens. The agent knows it and what it has used, also in the middle
of a turn, and plans with it. Nothing is stopped when it is used up.

## Problem

A task had limits: 60 minutes for a run, and a cost and a number of tokens that a person could set. An organization
could limit what a task and a member's month cost. Each of them ended work in the middle:

- A run that is cut leaves half a change. What it cost is spent, and the next run pays again to find out where it was.
- The agent never knew of the limit. It would have chosen a smaller step, or finished what it had begun.
- The 60 minutes held for a task on which nobody had set anything.

This was built in December 2026. How the code does it is in
[Task Lifecycle](../../docs/internals/task-lifecycle.md#the-budget).

## Decisions

1. **A budget is information.** It stops neither a run nor a task, and no task waits because of it.
2. **There is no budget unless a person sets one.** The 60 minutes are gone.
3. **An organization limits no money.** Its rules on the cost of a task and of a month go, with their exceptions. What each
   member spends is still counted and shown.
4. **A person can always stop a task.** That is the only stop which is a decision.
5. **One guard stays, against an agent that hangs.** A process that has printed nothing for two hours is ended, and the task
   waits for its person and says so. This is no budget: it measures silence and not work. A chat has no such guard, because
   its person sits in front of it.
6. **Limits that are not on the work of a task stay**: those of a command or of git while work lands, those of the helpers
   that write a title or a commit message, and the tokens of a review. None of them stops a task.

## What the agent knows

An agent that is new to the task reads after its prompt, when there is a budget:

> This task has a budget of about 45 minutes and $5.00. It is a guide, and nothing stops you when it is used up. How much is used stands in
> `<folder>/budget.md`, which is kept up to date while you work. Look there before you begin something large. When little is
> left, finish what you have begun so that it can be kept, and say what is left to do.

`budget.md` is in the folder of the task, beside [the messages](../shared/messages-between-tasks.md), so it works with every
program that can read a file. The server writes it anew while the agent works:

```
time: 31 of 45 minutes
cost: $3.10 of $5.00
tokens: 1.2 million, without this turn
```

- **Time** is that in which agents worked on the task, all turns and tests together. Agents that work at once count once. It is
  kept with the task and booked each minute, so it stays right over a restart, and a retry does not set it back.
- **Cost and tokens** are those that the console shows for the task, so the title, the summary and a review are in them, and
  those of the running turn as far as its program reports them while it works. When it does not, the file says "without this
  turn". Claude Code reports its tokens in a turn and its cost only at the end, Grok Build too, Codex neither.
- Each further turn begins with one line that says what is used. When the budget is used up, the line says that
  too, and that the agent brings the work to an end that can be kept.
- **A test is told nothing.** It judges the work and plans none, and should not judge less because little is left. What it uses
  counts.

## What a person sees

The form of a task has **Budget** with time and cost, both empty. The task shows what is used beside it, as in "31 of 45
min". One that is over its budget is shown in the color of a warning on the card and in the task, and no question is
asked. A number of tokens can be set over the API; the form keeps it, and the task shows it.

The dialog that raised a limit is gone, with the state in which a task waited for it. The budget of a task that has begun
can be changed over the API, and has no field in the console.

## Data

`timeout`, `max_cost_usd` and `max_input_tokens` of a task become

```go
// A Budget is what a task may take, as its person thinks. Nothing is stopped by it.
type Budget struct {
	Minutes int     `json:"minutes,omitzero"`
	CostUSD float64 `json:"cost_usd,omitzero"`
	Tokens  int     `json:"tokens,omitzero"` // all input tokens
}
```

A task of an earlier version keeps the cost and the tokens that a person has set. Its 60 minutes are dropped, because
nobody chose them; any other time is kept. A task that waits because of a limit can be sent on as any other
that waits. The time that agents worked on it before is not known, so it counts from now on (`worked_ms`).

The rules that an organization stored with limits on money are read, and the limits are ignored.

## Out of scope

Telling the agent what is used without its asking. Some programs can be given a text between two steps, others cannot; a
file works for all of them.
