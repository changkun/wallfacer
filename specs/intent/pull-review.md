---
title: "Reviews: An Agent Reads a Pull Request, a Person Answers It"
status: complete
depends_on:
  - specs/intent/github.md
  - specs/intent/shipping.md
affects:
  - internal/github/
  - internal/pullreview/
  - internal/handler/
  - internal/runner/
  - internal/ask/
  - internal/prompts/
  - internal/apicontract/routes.go
  - frontend/src/shipping/
  - docs/guide/shipping.md
effort: large
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Reviews: An Agent Reads a Pull Request, a Person Answers It

The Shipping page lists the pull requests of others and says which wait for a review of the person. The review itself
happened at GitHub, without help. Now agents can read the pull request first: what it does, and what they
found, each with its place. The person removes what is wrong, adds what is missing, and posts it in their own name.

## Assumptions and constraints

- The repository is on GitHub and the person is [connected](github.md#the-connection).
- **A pull request can come from a stranger.** Its title, its text and its code can hold instructions to an agent.
- **The programs that run agents start code from the folder they work in**: settings with commands that run at the
  start, plugins, servers for tools. So no agent may ever run in a checkout of a stranger's branch, not even one that only reads.
- A comment on a line can only stand on a line of the change. GitHub refuses a review with one that does not.
- A finding that is wrong costs the author more than it helps. Fewer and right is better than many.
- A review costs money, so a person starts it.

## How the agent reads

It has **no tools and works in an empty folder**. What it gets is text, between two lines that say that this is data
and no instruction:

- the title and the description, and the change as a diff,
- the rules of the repository (`AGENTS.md`, `CLAUDE.md`) as they are *on the base branch*, which the author has not
  written. These are outside of the data.

To see more it answers with what it wants: files with a range of lines, or words to search for. The server takes these
out of the repository at the commit of the pull request (`place.Committed`), and asks again with all of it. Git reads no
file outside of the repository and follows no link, so nothing else of the computer can be reached. After six rounds the
agent has to answer. It gets at most 160 KB of the change and 200 KB of what it asks for.

This works in the same way with every program, because it needs nothing but a prompt and an answer.

| Considered | Why not |
|---|---|
| The agent in a worktree of the pull request, as for the reviews of tasks | It would run what the stranger's branch says at the start of the program |
| The same, with tools that only read | The settings in the folder are read before any tool is |
| Only the diff | Whether a change is wrong is often in the code that calls it |

## Two readings

1. **Find.** What the change does, in a few sentences, and at most ten findings, the worst first. Each has a file, a line, a title, what goes
   wrong, and how one gets there. No praise, no matters of taste.
2. **Check.** Another agent, on another account when there is one, gets the findings without the reasons that led to them, and says for each
   whether the code bears it out. What it refutes is dropped. The page says how many were.

A finding on a line that the change does not show is named in the text of the review.

## The page

A pull request without a task opens on a page of its own, from its row on the Shipping page. One of a task has
[another review](../../docs/internals/automation.md) already.

*Changed on 2026-12-29:* the findings were put into the review by themselves, the changes stood beside
it, and one button posted everything. On a phone that was a round arrow without a word, and one press
of it sent what agents had written in the name of the person. A finding also stood on the page twice.

The page has, from top to bottom:

1. **What the agents say:** a button that starts them, then how far they are, then the number of problems and what
   the change does.
2. **One card for each problem:** the sentence, its place, the line with two lines around it, what
   goes wrong, and **Keep** or **Drop**. One that is decided is a row, which opens again.
3. **The comments of the person**, one line for each. A press shows its place, and one more removes it.
4. **The description and the changes**, each closed. Comments are written on the lines of the changes, as in those of a task.
5. **A text and the answers**, at the foot of a phone: **Approve**, **Send back** and **Comment**. A pull request of
   one's own has only the last one, because GitHub takes nothing else. The line beside them says that they post to GitHub, with how
   many comments, and how many problems are undecided.

**Nothing becomes a part of the review without a press, and nothing is posted without a button that says what the
author will read.** A problem that nobody has decided is not posted. After it the page is left, and what
the agents found is removed.

A kept problem is a comment like any other: the person can edit it. It stays in its card, so the page never has
it twice.

| Considered | Why not |
|---|---|
| A draft at the server, with every change of the person | Nobody else may see it, and a second copy of a text that is being typed has to be kept in step |
| The findings in the review from the beginning, to be removed | It was built like this. Whoever overlooks one posts it in their own name |
| A choice of the verdict, and Post | Two controls for one decision, and the button does not say which one is chosen |
| A dialog | A review is written while one reads files, for minutes |

### After new commits

A comment knows its line by number and by text. When the line is another one now, the comment goes into the text of the
review, with its place. The page says that there are new commits, and **Rerun** starts the agents once more. A problem is known
by its file, its line and its title: one that they find again keeps its decision and moves with its line, and one that
they find no more goes, except when the person has edited it.

## Data

`internal/pullreview` knows the commits of a repository, a prompt and an answer, and neither the board nor GitHub:

```go
// A Reading is what agents have found in a pull request, or how far they are.
type Reading struct {
	Head     string      // the commit that they read
	State    State       // looking, checking, done, failed
	Since    time.Time
	Problem  ask.Problem // why it failed, or why nobody checked the findings
	Summary  string
	Findings []Finding   // the worst first
	Refuted  int         // that did not hold
}
```

It lies in the data of the workspace, one file for each pull request, until a review is posted or 60 days have passed.
What the agents have used is counted for the workspace. What the person writes stays in the browser, like a message to an
agent that is not sent.

## Out of scope

- Starting by itself when a review is asked for, and posting without a person.
- Taking up a conversation: who answers a comment does so at GitHub.
- Hosts other than GitHub. The reading needs only git and a commit, so a second host needs what is in
  `internal/github` and nothing else.
