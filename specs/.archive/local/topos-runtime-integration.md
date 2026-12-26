---
title: Topos Runtime Integration (Embed the Agent-Graph Runtime)
status: archived
depends_on: []
affects:
  - go.mod
  - internal/runner/
  - internal/flow/
  - internal/agents/
  - internal/graph/
  - internal/handler/
  - internal/store/
  - frontend/src/views/
  - frontend/src/components/map/
effort: xlarge
created: 2026-06-28
updated: 2026-10-02
author: changkun
dispatched_task_id: null
---

# Feature: Topos Runtime Integration (Embed the Agent-Graph Runtime)

## Goal

Embed the public embeddable runtime SDK `latere.ai/x/topos` into the wallfacer
backend as a new in-process execution path, and surface its deterministic trace
as a live agent graph. This is the foundation for merging the separate Agents and
Flows surfaces into one agent-graph model: a flow becomes a region of agents, a run
produces a trace graph, and the Map renders it live.

## Why now

The runtime is extracted, public, and stable (`latere.ai/x/topos` v0.0.4: pure SDK,
linted, covered). wallfacer already consumes sibling latere modules (`review`, `pkg`),
so the dependency pattern exists. The current Agents and Flows pages are two disjoint
surfaces; topos gives one model (agents, regions, topology, delegation, trace) that
unifies them and powers an actual multi-agent run, not just a static pipeline.

## Approach

Five layers, smallest first.

**1. Wiring + boundary.** Add `require latere.ai/x/topos v0.0.3` to go.mod. During
co-development use a `go.work` (wallfacer + ../topos). Add a consumer import guard (a
test that fails if wallfacer imports anything other than the root `latere.ai/x/topos`
package, not the engine subpackages) to keep the boundary the embeddable SDK intends.

**2. Execution seam.** Add a topos execution path in `internal/runner/execute.go`,
beside the existing brainstorm / flow-engine / implement branches. A new flow kind
(`agentic`, resolved by `Registry.ResolveForTask`) routes a task to a topos run:
build a `topos.Region` from the flow + the agents registry, call
`topos.NewRunner(opts).Run(ctx, region, task.Prompt)`, and map the `RunResult`
(final text + trace) back onto the task through the same
`in_progress -> waiting -> committing -> done` state machine. Non-topos flows are
unchanged.

**3. Flow/agents -> region adapter.** Map `flow.Flow.Steps` and `agents.Role`
(`internal/flow`, `internal/agents`) onto `topos.AgentSpec`/`Region`: a pinned flow
is a deterministic chain (`Autonomy: Pinned`); a flow marked dynamic exposes its
agents as a peer directory (`Autonomy: Dynamic`, `Topology` from a flow field).
`Role.PromptTmpl`/`Capabilities`/`Harness` map to `AgentSpec` system prompt, scopes,
and tools.

**4. Model + sandbox wiring.** Configure `topos.ModelOptions` from wallfacer's
existing credential/harness settings, routed through Lux. Provide a `topos.Sandbox`
(`Options.Sandbox`) either as the topos local sandbox or an adapter over wallfacer's
`executor.Backend`, so a topos run executes tools where wallfacer already runs work.

**5. Live trace in the Map.** Persist the `topos.Trace` (nodes: id/name/role/
status/grants/sandbox; edges: delegate/deliver/next) on the task (a new field or
`Task.Result`). Extend `internal/graph` + `GET /api/graph` (or a task-scoped endpoint)
to return it, and render it in `GraphCanvas` as a sub-graph under the task node, so a
running mesh handoff is visible live. The unified Agents/Flows UI builds on this:
editing the graph edits the underlying agents/flows YAML registries.

## Milestones

- **M1: wiring + guard. DONE** (`84be42bf`). `internal/agentgraph` is the single seam
  importing the root topos package; `go.mod` requires `topos v0.0.4`; a `go.work`
  (gitignored) uses local `../topos`; the import-guard test enforces the boundary.
- **M2: execution seam (headless). DONE** (`a8abfa3b`). A flow flagged
  `flow.Flow.Agentic` runs in-process via `agentgraph.RunFlow` and the topos fake
  model, persists the trace to a typed `Task.Trace` JSON field, and drives the
  existing `in_progress -> waiting -> committing -> done` state machine with zero
  container launches. The runner consumes a topos-free `Result` mirror, so only
  `internal/agentgraph` names a topos type. Existing flows unchanged; tested.
- **M3: flow/agents adapter (depth). DONE** (`6b4ce135`). The pinned `FromFlow`
  mapping landed in M2; M3 adds the **dynamic/mesh** path: `flow.Flow` gains
  `Dynamic`, a typed `Topology` (orchestrator-worker default | mesh), and
  `MaxHandoffDepth` (YAML, omitempty, unknown topology rejected on load). `FromFlow`
  maps a dynamic flow to a `topos.Dynamic` region with peers as the directory;
  `MaxHandoffDepth` threads into `topos.Options`. *Minor remaining:* a richer
  `Role -> AgentSpec` tool mapping (Harness/Capabilities -> tools).
- **M4: model + sandbox. DONE** (`2eafc03b`). An agentic flow uses a real model via
  Lux when wallfacer's `.env` configures one (`ANTHROPIC_API_KEY` + `ANTHROPIC_BASE_URL`
  -> `ModelLux`; bare key -> `ModelDirect`; none -> `ModelFake`), mapped inside the
  agentgraph seam. *Deferred:* OAuth/bearer credentials (a per-call `BearerSource`)
  and the `executor.Backend -> topos.Sandbox` adapter (OQ-1: local sandbox for now).
- **M5: serve + render the trace. DONE** (`c832fa8e`). `GET /api/tasks/{id}/trace`
  serves the parsed trace; a self-contained `AgentTrace.vue` renders nodes (by
  status) and edges (by kind) in the task detail. *Deferred:* rendering it as a
  sub-graph inside the Map's `GraphCanvas` (coordinate with the in-progress map work).
- **M6: unified Agents/Flows graph UI.** Merge the two pages into the agent-graph
  editor over the same YAML registries. (Pairs with the onboarding spec
  [first-run-onboarding.md](../../local/first-run-onboarding.md).)

## Test strategy

- M1: the import-guard test (compile-time boundary).
- M2-M4: backend tests using the topos `ModelFake` so runs are deterministic and need
  no network; assert task state transitions and the persisted trace.
- M5: graph endpoint returns the trace; a frontend test renders the sub-graph.
- No change to existing flow execution paths is allowed to regress (run the current
  runner/flow tests).

## Out of scope

- Changing wallfacer's existing flow/harness execution for non-topos flows.
- The first-run onboarding UX (its own spec).
- Cloud/hosted execution of topos runs (local in-process first).

## Open questions

- **OQ-1 RESOLVED** (M4, minimally): use the topos local sandbox (`Options.Sandbox`
  nil) for now. The `executor.Backend -> topos.Sandbox` adapter (so a topos run
  shares wallfacer's container/host execution) is deferred to a later milestone.
- **OQ-2 RESOLVED** (M2): trace is a typed `Task.Trace *string` JSON field (an
  opaque string so the store never imports topos), keeping `Task.Result` for the
  agent's final text. `omitempty` means non-agentic tasks serialize byte-identically.
- **OQ-3**: how a dynamic flow declares topology (orchestrator-worker vs mesh) and the
  handoff-depth bound in the flow YAML schema.

## Notes

Builds on the Topos embeddable agent-SDK mesh foundation.
The runtime is consumed only through the root `topos` package; the engine subpackages
stay an implementation detail behind the import guard.

## Outcome

Archived 2026-10-02 as complete. Milestones M1 to M5 shipped, each recorded
above with its commit: the `internal/agentgraph` seam and its import guard
(`84be42bf`), the in-process execution path for a flow flagged `Agentic`
(`a8abfa3b`), dynamic and mesh topologies from the flow file (`6b4ce135`), a
real model through the gateway or a direct key (`2eafc03b`), and the trace
endpoint with `AgentTrace.vue` (`c832fa8e`).

What came after on the same seam:

- A single-agent entry point, `agentgraph.RunAgent` (`bd5740cc`), and the
  runner path that sends a task pinned to the native harness through it,
  `runNativeTopos` (`df9df847`). Both run paths share `driveToposRun`, which
  also runs the commit pipeline.
- Live events on the task timeline, in
  [topos-live-agent-events](topos-live-agent-events.md).

What left this spec:

- **M6, the unified Agents and Flows graph surface**, shipped under
  [unified-agent-graph-ui](unified-agent-graph-ui.md): one page at
  `/agent-graph`, with the Agents and Flows pages deleted. What that surface
  and the execution paths behind it should become is the open decision in
  [agent-graph-e2e-design](agent-graph-e2e-design.md).
- **Hosted execution**, listed out of scope here, is specified in
  [topos-remote-executor](../../cloud/latere-integration/topos-remote-executor.md).

Not built: bearer-style model credentials (a per-call source; only a static
key is wired), an adapter from `executor.Backend` to the runtime's sandbox,
the trace as a sub-graph inside the Map canvas, and a richer mapping from a
role's capabilities to agent tools.

One constraint for any later work: `go.mod` pins the runtime at a release
that predates the project's rebuild into a different module shape, with no
root package. The embed keeps working on the pin. Moving the pin is a
migration of the seam, not a version bump.

Later: on 2026-10-02 it was decided to remove the fleet half of this integration (flows flagged `Agentic`, the dynamic and mesh topologies) and to make the single-agent half the only harness ([platform-native](../shared/platform-native.md)). Neither was done, and both were dropped on 2026-12-26.
