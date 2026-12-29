---
title: Agents and Workflows
status: complete
depends_on:
  - specs/shared/one-purpose-per-page.md
  - specs/shared/models-not-programs.md
affects:
  - internal/agents/
  - internal/flow/
  - internal/runner/
  - internal/inprocess/
  - internal/store/
  - internal/handler/agents.go
  - internal/handler/flows.go
  - frontend/src/agents/
  - frontend/src/task/
  - docs/guide/agent-graph.md
effort: xlarge
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Agents and Workflows

A person makes agents, joins them to a workflow, tries it at once, and gives tasks to it.
What the drawing of a workflow shows is what runs.

## Why

The page Agents was not understood, and for good reasons. This is what the code did in
December 2026:

| What the page shows | What runs |
|---|---|
| Implement has five agents | One. The runner looks at its name and never at its steps |
| A copy of Implement is the same | It tests every time, and each message of the person begins with new conversations |
| Title, Oversight and Commit message can be steps | They start nothing. Every task gets their work anyway |
| Agents can hand on work | Another runtime does it, inside the server. It needs an API key, and ignores the model of an agent and whether it gets files |
| An agent gets "the task" or "the answer of" another | With an answer, it does not learn what the task is |
| An agent that reads the files | It can change them too |
| A run can be shown | Only for the second runtime, and only after it has succeeded |

So there were three engines behind one drawing. A person who made an agent saw a form that was
saved and nothing else: no way to try it, and no word on where it was used.

## The model

- An **agent** has instructions, a model, and one of three choices about files: it changes
  them, only reads them, or gets none.
- A **workflow** is a list of steps, each with one agent. "Fleet" goes from every screen and
  from the guide. The code and the files keep `flow`, because tasks and routines store it.
- An agent alone is a workflow with one step. A task can name one as `agent/<short name>`.
- **Implement** is the workflow whose only step is the agent Implementation. No code asks for
  its name except the one that picks a workflow for a task that names none.
- **Implement and check** is a second built-in one: Implementation, then Testing, which sends
  the work back at most 3 times. It shows what a workflow can do, and is there to be copied.
- Title, Oversight and Commit message are no steps. The list of agents has them in a group of
  their own, *For every task*. A file that names one as a step is read without that step.

## One engine

`flow.Execute` runs every workflow, and the runner is its crew. What it promises:

1. **Order.** Steps run in the order of the list. Those that name each other run at the same
   time.
2. **What an agent gets.** Its instructions, the task, and the answers of the agents before
   it, each under the name of the agent. `input_from` limits the answers to one, `task_only` to none.
3. **Conversations.** An agent has one conversation in a task. When the run comes to it again,
   it goes on there and is told only what is new. That is so after a message of the person,
   after work was sent back, and after a retry with the conversation kept. A program without
   conversations gets everything again. Testing begins anew each time, because it judges the
   work and must not remember what it wanted to see.
4. **Messages.** What is said to the task goes to the first step, and the run goes through the
   steps from there. A question of another task is answered by the first step alone, unless it
   changes files: then the others have to see that.
5. **The end.** The task waits with the answer of the last step that has one.

### Sending back

A step can judge the work before it:

```yaml
steps:
  - agent_slug: writer
  - agent_slug: reviewer
    back_to: writer
    at_most: 3
```

- The agent is told to end with a line that says only `PASS` or `FAIL`. The line is read as in
  a test. An answer without one counts as `FAIL`, so that nothing goes on by mistake.
- With `FAIL`, the run goes back to `back_to`, whose agent gets the answer of the judge. All
  steps from there run again.
- After `at_most` times, 3 if nothing is said and 10 at the most, the run ends. The later
  steps do not start, and the task waits for its person, who reads what is still wrong.
- `back_to` names a step before this one. Of several judges side by side that say `FAIL`, the
  work goes back to the earliest step that one of them names, with the answers of all of them.
- A verdict of the agent Testing is also the test result of the task, so the automation that
  submits tested work treats it like that of any test.

### Handing on

[Workflows that agents make](workflows-by-agents.md) is to replace this: the first agent then hands out parts that
run at the same time, and no other agent hands on. Until that is built, what follows holds.

With `dynamic`, only the first step starts by itself. It is told who the others are and what
they do, and hands on work by a message: a file in the outbox, or lines at the end of its
answer, as for [other tasks](messages-between-tasks.md), with the short name of an agent after
`to:`. When its turn ends, the agents it wrote to work one after the other, and their answers
start its next turn. It is done when a turn ends without such a message.

- With the topology `mesh` every agent can hand on, to a depth of `max_handoff_depth`, 3 if
  nothing is said. Without it, only the first one can.
- A run has at most 20 handovers. The agent is told when it has reached them, and finishes by
  itself.
- They work one after the other because they share one working copy. A person who wants two at
  the same time can say so in a fixed order.

So the agents run on their own models, with the sign-in of the person, and the runtime inside
the server loses its fleets. `agentic` in a file is read and means nothing.

### What is recorded

`Task.Steps` has an entry for each turn of an agent in the present attempt: the agent, the
turn, when it began and ended, how it ended (`done`, `passed`, `not_passed`, `failed`,
`stopped`), who gave it the work, and the conversation. It is written when the turn begins and
when it ends, so a screen that shows the task shows the workflow live. Time and cost come from
the records that a turn has already. `Task.Trace`, its route and its events go. A trace that a
task has becomes entries without a time.

## Files

`workspace.write` lets an agent change files and `workspace.read` only read them; without
either it gets an empty folder. Until now the first two were the same. An agent that only reads
is started with the permission `ReadOnly`, which every program has. It can still run commands,
such as tests, where its program lets it. That is no wall, and the guide says so.

## The page

A list at the left has the workflows, the agents, and the agents for every task. What is
selected is at the right and in the address (`/agents/workflow/<short name>`,
`/agents/agent/<short name>`, `/agents/new/…`). A page takes the place of the dialog of an agent,
because trying one needs room and a dialog opens no dialog.

**A workflow** has its name, its drawing, and its runs.

- The drawing shows the task, the agents in their order, the person at the end, and an arrow
  back with "at most 3 times". An agent that works, has ended, failed or sent work back says
  so in its box, with its turns, time and cost.
- **Runs** lists the tasks that ran with it, the newest first. A press puts one on the drawing
  and names the task, with the way to it.
- **Try it** asks what the agents should work on, makes a task of it and starts it. The drawing
  follows. It is a task like any other: it is on the board, it changes nothing until somebody
  accepts it, and it can be deleted.
- **Use as the default** makes it the one of the workspace, which the list marks with the word
  *Default*. A task that names no workflow gets
  it when it is made, so work that is planned does not change with the choice.

**Editing** happens in the drawing. **+** stands before, between and after the agents and
offers those that are not in it. A press on an agent selects it, and what can be said about it
stands under the drawing: whether it works beside the one before, which answers it gets, to
whom it sends work back and how often, whether the run goes on when it fails, one place earlier
or later, and out. The place under the drawing is there from the beginning, so nothing moves.

**An agent** has what it does, its instructions, its model and its files, the workflows that
use it, and **Try it**, which works as above. **New agent** first asks what the agent should be
good at. An agent writes the draft from that, with a name and instructions; the person changes
it and saves it. Filling in the form by hand is one press away.

**A task** can have its workflow chosen until it begins, also after it was made. The choice
lists the workflows and, under them, the agents, and begins with the default. A task whose workflow has several agents shows
the same drawing as the page, and names the agent in place of "Turn 3" where it lists turns.

## Order of the work

1. One engine: `Task.Steps`, what an agent gets, conversations, Implement without its name.
2. Sending back.
3. Handing on, and the end of fleets in the runtime inside the server. Its package runs single
   agents since then and is called `internal/inprocess`.
4. Files, one agent as a workflow, the workflow of the workspace, the draft of an agent.
5. The page, the task, the form of a task.
6. The guide, the internals, the changelog and the pictures.

## Decisions

- **Messages carry the handover**, not a tool of a program. A tool would have to be built for
  each program, and three of them cannot take one.
- **All earlier answers, not the last one.** It costs some tokens and removes a choice that
  nobody can make before the first run.
- **A judge that says nothing clear has said `FAIL`.** The other way round, a broken judge
  would wave everything through.
- **A try is a task.** A hidden run would need its own list, its own way to be deleted, and its
  own rules about files, and would show less.
- **The drawing is the editor.** A list beside a drawing says everything twice.
- **The drawing arranges itself.** The place of an agent says when it works, so a person cannot
  drag it somewhere else. An agent that judges stands last among those that work at the same time,
  so that its way back crosses no other.
- **The way of working is a sentence above the drawing** and not a setting under it, because it
  changes what the drawing means.
- **The way of a judge back to a stage, not to one agent of it.** All agents from there run again,
  since each of them may build on what the first one changes.

## Not in this spec

- Conditions other than a verdict, and steps that repeat without a judge.
- Agents and workflows that a team shares or that a repository brings along. The files are
  those of the person at this computer.
- Tools and connections for a single agent. They are those of its program.
