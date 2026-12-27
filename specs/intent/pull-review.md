---
title: "Reviews: An Agent Reads a Pull Request, a Person Answers It"
status: drafted
depends_on:
  - specs/intent/github.md
  - specs/intent/shipping.md
affects:
  - internal/github/
  - internal/pullreview/
  - internal/handler/
  - internal/runner/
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
happened at GitHub, without help. Now an agent reads the pull request first and writes a draft: what it does, and what it
found, each with its place. The person strikes out what is wrong, adds what is missing, and posts it in their own name.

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
out of the repository at the commit of the pull request (`git show`, `git grep`), and asks again with all of it. Git reads no file outside of the
repository and follows no link, so nothing else of the computer can be reached. After six rounds, or
400 KB, the agent has to answer.

This works in the same way with every program, because it needs nothing but a prompt and an answer.

| Considered | Why not |
|---|---|
| The agent in a worktree of the pull request, as for the [reviews of tasks](../.archive/local/review-adversarial-verification.md) | It would run what the stranger's branch says at the start of the program |
| The same, with tools that only read | The settings in the folder are read before any tool is |
| Only the diff | Whether a change is wrong is often in the code that calls it |

## Two readings

1. **Find.** What the change does, in a few sentences, and at most ten findings, the worst first. Each has a file, a line, a title, what goes
   wrong, and how one gets there. No praise, no matters of taste.
2. **Check.** Another agent, on another account when there is one, gets the findings without the reasons that led to them, and says for each
   whether the code bears it out. What it refutes is dropped. The draft says how many were.

A file or line that is not in the change is moved to the text of the review.

## The page

**Review** on a pull request of others opens a page of its own. For one of a task there is
[another review](../.archive/local/review-adversarial-verification.md) already.

- **Before:** the title, the author, the number of lines, and the button that starts. While the agent reads, a line says
  what it does.
- **The draft:** the summary, then the findings. Each shows the lines it is about. Its text can be changed, and it can be
  left out. Below is a field for a text of the person's own, a choice between *Comment*, *Approve* and *Ask for changes*, and **Post**.
- **The change** itself, file by file.

Nothing is chosen and nothing is posted by itself. The choice begins with *Comment*. On a pull request of one's own GitHub takes
nothing else, and the others are not offered.

What the person has changed is kept, also over a restart. When there are new commits since, the page says so and
offers to review again; posting the old draft still works, because GitHub shows such comments as outdated. After posting
the draft is gone, and the review is at GitHub.

## Data

`internal/pullreview` knows git, a prompt and an answer, and neither the board nor GitHub:

```go
// A Draft is what an agent has found in a pull request, and what the person made of it.
type Draft struct {
	Head     string    // the commit that was read
	State    State     // reading, checking, done, failed
	Summary  string
	Findings []Finding // the worst first
	Refuted  int       // that did not stand
	Text     string    // of the person
	Verdict  Verdict   // comment, approve, changes
}
```

It lies in the data of the workspace, one file for each pull request, and is removed when the pull request is
closed. What the agents have used is counted for the workspace.

## Out of scope

- Starting by itself when a review is asked for, and posting without a person.
- Taking up a conversation: who answers a comment does so at GitHub.
- Hosts other than GitHub. The reading needs only git and a commit, so a second host needs what is in
  `internal/github` and nothing else.
