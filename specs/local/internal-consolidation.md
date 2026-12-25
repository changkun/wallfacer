---
title: Internal consolidation — extract shared helpers and fix layer boundaries
status: drafted
depends_on: []
affects:
  - internal/handler/
  - internal/runner/
  - internal/store/
  - internal/workspace/
  - internal/prompts/
  - internal/agentsession/
  - internal/executor/
effort: large
created: 2026-07-21
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Internal consolidation — extract shared helpers and fix layer boundaries

A codebase audit surfaced repeated logic and a few wrong-layer boundaries that
warrant coordinated refactoring rather than site-by-site edits. Each item below
is behavior-preserving by intent: the goal is a single source of truth for
logic that is copy-pasted, so a change to one site cannot silently
diverge from its siblings. This spec covers the changes that alter shared
structure and therefore need review before implementation. Under each item,
"In the code" says how things stand there.

Confirm each extraction preserves behavior with the
existing package tests plus a focused test on the new helper.

## Theme 1 — Handler mutate-commit helper family

The aim is one path for the shape
`decode -> mutate -> commit-under-workspace-lock -> emit-event`, which the
lifecycle of a spec and the change of a task's prompt from a chat share.

- One helper for the lifecycle handlers. The per-handler delta is the target
  state and validation predicate, which parameterize cleanly. Risk: medium.
  In the code: `POST /api/specs/transition` has one handler, `SpecTransition` in
  `internal/handler/specs_transition.go`, with a function per action in
  `specActions`.
- One function that commits a change of specs. Risk: medium.
  In the code: `File.Commit`, `Commit` and `CommitAll` in `internal/spec/file.go`.
- One helper for the prompt-round pipeline (count the rounds, change the prompt,
  record the round as an event); the only difference between its callers is the
  context source, which is a parameter. Risk: medium.
  In the code: `changeTaskPrompt` in `internal/handler/agentsession_taskprompt.go`,
  called for the tool request and for a prompt found in an answer
  (`agentsession_turn.go`).

## Theme 2 — Runner terminal-state transitions

- One `failTask` helper for the sequence that ends a task as failed: its failure
  category, its status, the error event and the state-change event. With one
  function a new fail site cannot forget the state-change event. Risk: medium.
  In the code: `failTask` in `internal/runner/failures.go`.
- One answer to the question whether work is pushed. Risk: medium.
  In the code: `ShippingFor` in `internal/workspace/shipping.go`, asked by the
  landing of a task and by the commit of a chat.

## Theme 3 — One-shot LLM-call + NDJSON-parse pipeline

NDJSON is one JSON object per line, the form in which an agent prints its output.

- Run the agent that names a chat (`GenerateAgentSessionTitle`,
  `internal/runner/title.go`) through the same launch and parse path as the other
  one-answer agents.
  In the code: `ask` in `internal/runner/agent.go`, which `runAgent` reaches as
  well.
- Replace the three hand-rolled backward result-line scans in
  `internal/agentsession/conversation.go` (`ExtractResultText`,
  `IsStaleSessionError`, `IsErrorResult`) with `ndjson.PreferResultLine` from
  `latere.ai/x/pkg`.
  In the code: the three scans are there; `internal/agentsession/usage.go` uses
  `PreferResultLine`.
- Fold the four `internal/executor/host_*_test.go` launch/drain helpers into one
  shared test helper.
  In the code: `launchCodexAndDrain`, `launchCursorAndDrain`,
  `launchOpenCodeAndDrain` and `launchPiAndDrain`.
  Net effect: removes duplication and adopts already-tested paths. Risk: medium.

## Theme 4 — Single source of truth and layer boundaries

- Prompts template-name set is encoded four times (`embeddedToAPI`,
  `apiToEmbedded`, `knownNames`, `mockContextFor` in
  `internal/prompts/prompts.go`). Define one canonical
  `[]struct{Embedded, API string}` table and derive the maps, known-names set,
  and mock-context switch from it; add a round-trip completeness test. Risk:
  medium.
- Wrong-layer boundary: `WorkspaceDataKey`/`NewDataKey`
  (`internal/prompts/instructions.go`) compute workspace storage identity but
  live in the prompts (agent-template) package; the workspace package imports
  prompts solely for these (an inverted dependency). Move them into
  `internal/workspace` (or a small storage-identity package). Risk: medium.
- One core shared by `UpdateTaskStatus` / `ForceUpdateTaskStatus`, so persistence
  stays single-sourced. Risk: medium (the state-machine guard is exactly what
  differs).
  In the code: `setStatus` in `internal/store/tasks_update.go`.
- Byte-identical functions to collapse (mechanical, low risk):
  `visibilityPrincipal` and `ownerPrincipal`
  (`internal/handler/workspace_crud.go`).
- One helper in `internal/agentsession` for "clear the active thread, then make the
  first one that is not archived active". Risk: low.
  In the code: `activateFirstVisible` in `sessions.go`.

## Out of scope (tracked separately)

- StorageBackend abstraction leak in usage I/O (`internal/store/turn_usage.go`):
  turn-usage and agent-session usage hardcode filesystem paths, bypassing the
  StorageBackend abstraction, so a non-filesystem backend would lose usage data.
  Needs a decision on whether usage is intentionally filesystem-pinned before
  refactoring; kept out of this spec.

## Acceptance criteria

- Each extracted helper has a single definition and a focused unit test.
- No behavior change: the affected packages' existing test suites pass
  unchanged, and `make build` / `make lint` stay green.
- The prompts template-name table has a round-trip test that fails if a template
  is added to only one derived structure.
