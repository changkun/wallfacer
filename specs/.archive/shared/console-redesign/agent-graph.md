---
title: Agents and Fleets
status: archived
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/agents/
effort: medium
created: 2026-09-05
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Agents and Fleets

Replaced by [Agents and Workflows](../../../shared/agents-and-workflows.md).

## Overview

One page has the agents, the fleets, and the editors of both. A person sees what
a fleet does when a task runs with it, changes it as a list of steps, and never
meets a short name where there is a title.

## The page

`AgentGraphPage.vue` is a `PageFrame` of full width. A column of 280px has the
fleets and the agents; the rest is the selected fleet or its editor. Below 860px
they stand under each other: fleets, the selected one, agents.

The fleet that is shown is in the address as `?fleet=`. An address of a fleet
that is gone says so. Agents and fleets are loaded together, since a fleet
without its agents cannot be judged; a failure is an error with a button to try
again. `DefinitionProblems.vue` lists the files that the server left out, from
`GET /api/definitions/problems`.

| Part | Holds |
|---|---|
| `FleetList.vue`, `AgentList.vue` | the lists, and the search of agents |
| `FleetView.vue` | what a fleet does, its drawing, and one of its runs |
| `FleetEditor.vue`, `FleetSteps.vue` | the form of a fleet and the list of its steps |
| `FleetDrawing.vue` | the drawing |
| `AgentDialog.vue` | a built-in agent to read, or one's own to change |
| `flowDraft.ts`, `agentForm.ts` | a fleet and an agent as they are edited, and their requests |
| `fleetLayout.ts` | the places and lines of the drawing |
| `fleetText.ts` | what a fleet does, in words |
| `shortName.ts` | the short name, made from the title |

## A fleet as stages

The server lists steps, each with the others it runs beside. The console holds
stages: lists of agents that work at the same time, one stage after the other.
`stagesOf` groups as the server does, where naming a neighbor counts from both
sides and through a third step. A fleet that is saved without a change to its
steps keeps what each step gets, whether it may fail, and what runs beside it.

A fixed order is saved with `agentic` off, because that field alone decides
whether a fleet runs inside the server, where nothing waits for review.

## The editor

The list of steps is the editor, and the drawing follows it. Every change is a
button or an entry of a menu, so it works by touch and keyboard; dragging an
agent from the list is a second way to add one. The editor asks before a change
is lost, whether through Cancel, another fleet, another page or a closed tab. It
names what keeps a fleet from being saved, such as a step whose agent is gone.

An agent has one choice about files, whether it gets the folders of the task,
because that is what its capabilities decide. Other capabilities of an existing
agent are kept as they are.

## The drawing

`draw` takes the stages and the width, and gives boxes, lines and a height. The
drawing is never wider than its place. A fixed order goes from left to right,
or downwards where the boxes would be narrower than their names. Where agents
share out the work themselves, the first one stands between the task and the
result, and the others stand below it. There the person can drag them, and the
places are kept in the browser; places that do not fit the width are not used.

The agents in the drawing are buttons that open them. A selected run writes
under each how it ended.

## Testing Strategy

- `flowDraft.test.ts`, `fleetLayout.test.ts` and `shortName.test.ts` cover the
  modules without a page. The layout is checked for overlaps and for its width
  with fleets of many shapes.
- `AgentGraphPage.test.ts` drives the page: lists, failures, the address, making,
  changing and deleting agents and fleets, refusals, and a run on the drawing.
- `checks.mjs` opens the scenes `agents`, `agent-built-in`, `agent-new`,
  `fleet-new`, `fleet-edit`, `fleet-hands-on` and `fleet-gone` in three widths
  and both themes.
