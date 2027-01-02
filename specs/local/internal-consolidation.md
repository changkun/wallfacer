---
title: Internal consolidation — extract shared helpers and fix layer boundaries
status: drafted
depends_on: []
affects:
  - internal/prompts/
  - internal/workspace/
effort: small
created: 2026-07-21
updated: 2027-01-02
author: changkun
dispatched_task_id: null
---

# Internal consolidation — extract shared helpers and fix layer boundaries

This spec has two refactors that change no behavior. The names of the prompt
templates are written down four times, so a change to one place can silently
diverge from the others. The key that names the data folder of a workspace is made
in the package of the prompts, where no prompt uses it. Both change shared
structure and therefore need review before implementation.

Confirm that each one preserves behavior with the existing package tests plus a
focused test on the new helper.

## One table of prompt names

The set of template names is encoded four times in `internal/prompts/prompts.go`:
`embeddedToAPI`, `apiToEmbedded`, `knownNames` and the switch in `mockContextFor`.
Define one canonical `[]struct{Embedded, API string}` table and derive the maps,
the set of known names and the switch for the mock context from it. Add a
round-trip completeness test. Risk: medium.

## The key of a workspace belongs to the workspace

`NewDataKey` (`internal/prompts/instructions.go`) makes the storage identity of a
new workspace and lives in the package of the prompt templates. Its one caller is
`newWorkspace` (`internal/workspace/manager_crud.go`), and the workspace package
imports prompts for nothing else, which is an inverted dependency. Move it with its
tests into `internal/workspace` (or a small storage-identity package). Risk: medium.

## Out of scope (tracked separately)

- StorageBackend abstraction leak in usage I/O (`internal/store/turn_usage.go`,
  `internal/store/agent_session_usage.go`): turn usage and agent-session usage
  hardcode filesystem paths, bypassing the StorageBackend abstraction, so a
  non-filesystem backend would lose usage data. Needs a decision on whether usage is
  intentionally filesystem-pinned before refactoring; kept out of this spec.

## Acceptance criteria

- The table of prompt names and the function that makes the key each have a single
  definition and a focused unit test.
- No behavior change: the affected packages' existing test suites pass
  unchanged, apart from the tests that move with `NewDataKey`, and `make build` and
  `make check` stay green.
- `internal/workspace` does not import `internal/prompts`.
- The prompts template-name table has a round-trip test that fails if a template
  is added to only one derived structure.
