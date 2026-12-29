---
title: "First Run: It Begins With a Chat"
status: complete
depends_on: []
affects:
  - internal/agentsession/
  - internal/prompts/
  - internal/handler/
  - internal/store/
  - internal/apicontract/routes.go
  - frontend/src/shell/
  - frontend/src/chat/
  - frontend/src/task/
  - docs/guide/getting-started.md
effort: large
created: 2026-06-28
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# First Run: It Begins With a Chat

Somebody who opens Wallfacer for the first time talks to an agent about their project within a minute, gets an answer
that tells them something about it which they did not know, and turns it into a finished change with one press.

## Problem

A new person chooses a folder and comes to an empty board that asks for a task. To write a good one they
have to know what an agent can do and what in their project is worth doing. Who only wants to see what this
is has neither, so the first screen asks for the hardest thing.

A chat asks for nothing. But an empty chat offers "Draft a spec", which is the word for something that a new person has
never seen, and what an agent says in a chat stays there: to have it done, they copy it into a task.

## Assumptions and constraints

- The person knows their project and does not know Wallfacer. Often they have no idea what to ask.
- The first answer decides. It has to be right, about *this* project, and short enough to be read.
- An answer needs an account for a model. When none is ready, that comes before everything else.
- What is offered must cost nothing until it is pressed, so it is found out without an agent. A press that starts one says so.
- What helps a new person must help on every other day as well. There is no tour, no list to tick off, and nothing that is
  shown once.

## The way

1. **The folder.** The first page has the name of the product and the repository that Wallfacer was started in, with its
   branch. One button opens it, and a line says what comes then: an agent looks through it and proposes three tasks. So the first
   press can be the only one. There are no pages to choose from before there is a workspace.
2. **The chat.** The new workspace opens there, and the agent is at work on `/next`. After another folder, without code or without
   a model it asks what to work on, and offers up to four *starts* that fit this project.
3. **The answer.** The agent reads the project; its steps are seen while it does. At the end of the answer stand tasks that it
   proposes.
4. **The task.** A press on **Start** has it done, in a working copy of its own. The row in the chat shows how far it is, and
   opens the changes when they are ready.

The address without a page (`/`) leads to the chat until the person has been elsewhere.

## Starts

A start is a chat command with a name that a person understands. Which are offered follows from the folder, which
the server looks at when an empty chat opens:

| Start | Command | Offered when |
|---|---|---|
| Review changes | `/review` | There are changes that are not committed. It says how many files |
| Explain project | `/explain` | Nobody has chatted in this workspace yet |
| Find bug | `/find-bug` | There is code |
| Next steps | `/next` | There is code |
| New project | `/begin` | The folder has no code yet |
| Draft a spec | `/create` | Always, when there is room |

At most four are shown, in this order. In a chat that is about a spec, those for a spec are offered instead: break it down, and
dispatch it.

One press sends it. A message that is only a command is shown with the name of the command.

### What makes the answers good

Each command has a text for the agent that says what a good answer is. All of them ask for the same three things:

- **Look before you say.** Read the code that a claim is about. What was not checked is left out, or said to be a guess.
- **Name the place**, as a file and a line, which the console makes a link of.
- **Be short.** The first sentence is the answer. No list of what was read, no praise, no summary at the end.

| Command | The answer |
|---|---|
| `/explain` | What it does, in two sentences for somebody who has never seen it. One diagram of at most nine parts. How something goes through it, from the outside to the data. Where to begin when changing something. One thing that is surprising |
| `/find-bug` | One bug that is real: what goes wrong, for whom, and the input or the order of events that leads there. The agent tries to refute itself first, and runs what is needed to see it. When it finds none, it says so |
| `/next` | Three things that are worth doing, the best first, each with the reason in the code or in its history. Not what every project could do |
| `/review` | What is wrong in the changes that are not committed, the worst first, or that nothing is |
| `/begin` | At most three questions, each with answers to choose from, then a first version as a task |

## Tasks out of a chat

An agent can propose a task in any chat. It writes a block, which the console shows as a row:

~~~~
````task Reject an empty title when a spec is renamed
What to change, where, and how to tell that it is done.
````
~~~~

The row has the title, the text when it is opened, and **Start** and **Add to the board**. After that it shows the state of the
task and opens it. A block that is not finished yet is shown as "Writing a task…".

- The task remembers the chat and the proposal, by a hash of its title and text. So a second press makes no second one, and the task links back to the chat.
- The server makes a task of it only by a press. Nothing that an agent writes starts anything by itself.
- The chat tells the agent when to propose one: when the person wants something changed, or when the answer
  leads to it. One block for each change that can land by itself.

In a chat a person can still have a file changed directly, as before.

## When no model is ready

The empty chat says so in one sentence, with a button that opens the settings of the accounts, and the starts are not shown.
When one is connected, they appear.

## Decisions

- **Agents and workflows are not part of a first run.** A task needs neither.
- **No number of TODOs beside a start.** Most of them stand in code that was copied into a repository, so the number would
  say something wrong in the first line that a new person reads.
- **A review proposes no tasks.** A task begins with what is committed and would not have the changes that were reviewed, so
  the agent offers to repair them in the chat.
- **No text that explains the way from an idea to production.** The person goes it once, in the chat.
- **The commands for a spec stay as they are.** `/create` and the others are offered while typing `/`.

## Out of scope

Projects to try it out with, and an account that comes with Wallfacer.
