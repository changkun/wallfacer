---
title: First-Run Onboarding & Agent-Graph Discoverability
status: vague
depends_on: []
affects:
  - frontend/src/shell/FirstRunPage.vue
  - frontend/src/board/EmptyBoard.vue
  - frontend/src/plan/PlanStart.vue
  - frontend/src/chat/ChatStart.vue
  - docs/guide/getting-started.md
effort: large
created: 2026-06-28
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Feature: First-Run Onboarding & Agent-Graph Discoverability

## Goal

A brand-new user can understand what Wallfacer is and get to a first useful action
without prior knowledge.

"A fresh user lands in the app with no clue how to get started" was the founding
concern of the agent-platform work. The work on the runtime that runs agents inside
the server came first, and it has shipped, so nothing upstream blocks this spec.

## What a new user sees today

- **No workspace.** `FirstRunPage.vue` stands in for every page that needs a
  workspace. It asks "Which folder should the agents work in?", says that the chosen
  folder becomes a workspace with its own board, and holds the form that creates it.
  Where workspaces exist and none is open, it lists them first.
- **An empty Board.** `EmptyBoard.vue` asks what the user wants to work on and has a
  field for the first task.
- **An empty Plan.** `PlanStart.vue` says what a spec is for and holds the chat that
  writes the first one.
- **A new Chat.** `ChatStart.vue` offers to draft a spec and, once the workspace has
  specs, to break one down or to dispatch one to the board.

Each page explains itself. None of them says how chat, spec, task and code follow from
each other, and no page leads from one to the next.

## Open decision

**The first useful action.** A new user can start from the Board (a task), from Plan (a
spec), or from Chat. A guided first run needs one of them chosen as the path, or a
statement that there is none and the work is copy only. The decision blocks a refresh
to `drafted`, and it is the maintainer's. It is best taken after the harness migration,
when a first run also means signing in and choosing a model.

## Decisions

**Agents and fleets are not part of a first run.** A fleet is a saved arrangement of
several agents that work on one task; the agent-graph page is where fleets are edited.
That page is to be removed
([retire-agent-fleets](../shared/platform-native/retire-agent-fleets.md)), so teaching
it to a newcomer has no subject.

## Scope (to be designed)

- First-run experience: what a user sees with no workspace and no tasks, and a guided
  path to a first useful action.
- Empty-state and explanatory copy across Board, Plan and Mission Control that teaches
  the model (chat → spec → task → code) instead of assuming it.

## Out of Scope

- The runtime that runs the agents.
- The agent-graph page, for the reason above.
