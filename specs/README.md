# Specs

Wallfacer roadmap, organized by track and connected by shared design foundations.

A spec that shipped or was retired lives under `specs/.archive/`, at the same
relative path, with `status: archived`. Its row stays in its track's table,
labeled **Complete** when it shipped and **Archived** when it was retired, and
the [Archive](#archive) section at the bottom lists the rest. One exception:
the console redesign tree stays in the active tree with `status: complete`,
because the frontend's tests and the screenshot suite cite and render it as the
design reference.

Statuses in this index mirror each spec's frontmatter. `Drafted` means designed
and unbuilt; it does not mean scheduled. `Stale` means the text is known to be
wrong against the code, and the spec says where.

## Status Quo

What has shipped vs what remains. ✅ = complete, ◐ = in progress, ○ = not started, ◌ = dormant (partly shipped, remainder gated), ⊘ = archived.

```
Foundations - 7/7 complete (see Archive)

Identity - sign-in and isolation shipped; collaboration waits on a hosted board
  ✅ Authentication                ✅ Auth by Default + Console
  ✅ Local Device-Code Sign-In (UI re-home)
  ✅ Local Per-Account/Org Isolation (signed-in scopes projects/tasks)
  ※ Multi-User Collaboration (premises overtaken; see the spec)
  ○ Remote Control (→ cloud plane)  ○ Third-Party OIDC (vague)
  ⊘ RBAC Matrix (scope mechanism removed)

Spec Coordination - complete (its own track; spec tree, planning, dispatch)
  ✅ Document Model                ✅ Spec Archival
  ✅ Planning UX                   ✅ Chat-First Mode
  ✅ Planning Chat Threads         ✅ Spec State Control Plane

Local Product - 30 shipped, 6 designed and unbuilt, 1 vague
  ⊘ Desktop App (code removed)     ✅ Terminal Sessions
  ✅ Container Exec                ✅ OAuth Token Setup
  ✅ Pixel Agent Avatars           ✅ Routine Tasks
  ✅ Agents & Flows                ✅ Refinement Into Plan
  ✅ Vue Frontend Migration        ✅ Rebrand Module Path
  ✅ Backend Redundancy Cleanup    ✅ Editor Tabs
  ✅ Diff Review Comments          ✅ Excalidraw Whiteboard
  ✅ Map Mission Control           ✅ Mission Control
  ✅ Free-Form Specs               ✅ Archive Active Task Guard
  ✅ Unified Transcript Render     ✅ Agent Resource Governance
  ✅ Remove Idea-Agent Subsystem   ✅ Chat Model Transparency
  ✅ Static Artifacts              ✅ Dockable Terminal (splits closed)
  ✅ Test Criteria                 ✅ Visual Verification (in CI)
  ✅ Adversarial Review            ✅ Workspace Model

  Agent graph (shipped; being retired, see Platform-native)
    ✅ Topos Runtime Integration M1-M5  ✅ Topos Live Agent Events
    ✅ Unified Agent Graph UI (one page; Agents and Flows pages deleted)
    ⊘ Workflows Graph UX (its page was deleted)
    ⊘ Agent Graph E2E Design (withdrawn)
    ○ First-Run Onboarding (vague; one decision left)

  Designed, unbuilt, not scheduled
    ○ Task Prompt Attachments      ○ Scoped Command Registry
    ○ Host Path References         ○ Live Serve
    ○ Terminal UI (TUI mode)       ○ Internal Consolidation

  ⊘ superseded by the Vue/host rewrite: File Attachments,
    File Panel Viewer, Inline Diff Feedback (old), Spatial Canvas

Shared Design - 9 complete, 1 part shipped, 3 retired
  ✅ Agent Abstraction             ✅ Host Exec Mode
  ✅ Host as Only Backend          ✅ Harness Abstraction (all 5 harnesses shipped)
  ⊘ Token & Cost Optimization      ⊘ Extensible Prompts
  ✅ Agent Session Vocabulary       ⊘ Overlay Snapshots (obsolete under host exec)
  ◐ Topos as the Only Harness (opt-in shipped; migration specified)
  ✅ Visual Identity Rebrand (tokens · animated site · docs rewrite)
  ✅ Selectable Color Themes (clay default + 4 palettes, Appearance tab)
  ✅ Spec Workflow Plugin (spec@latere-ai; mirrored here behind a drift gate)
  ✅ Console Redesign (replichai system: neutral canvas, clay accent, matte; 11/11 children shipped)

Cloud Platform - two axes over one Latere platform (api.latere.ai)
  ○ Latere Platform Integration (umbrella; one client of the Agents capability)
  Axis A: Coordination plane (Cloud v1, lead; local stays source of truth)
    ◐ Coordination Plane (anchor)  ◐ Connection + Presence
    ○ Metadata Projection          ✅ Spec Comments
    ○ Remote Control (re-homed)    ○ Data Boundary (widened)
  Axis B: Remote execution (Cloud v2+, demand-gated)
    ○ Hosted Agents Executor (a task runs as a platform agent session)
    ○ Hosted Board Deployment (blocked on a product decision)
  archived: Multi-Tenant, Billing Idempotency, Cella Runtime, Shared Cella
    Client, Tenant Filesystem, Tenant API (the platform owns the concern);
    Claude Managed Agents, Antigravity (third-party executors, outdated)

Git Workflow - local git; the GitHub half is retired
  ✅ Intent-Driven Commits              ○ Task Revert (unbuilt)
  ⊘ GitHub Integration, Brokered Token, Pull Requests on Tasks,
    Repo Selection, Read Surface, Cloud Remote Fix (retired 2026-10-02)

Platform-native - four decisions of 2026-10-02 (the active program)
  ○ Platform-Native Wallfacer (umbrella)
  ○ Retire Agent Fleets (removal)       ○ Remove GitHub Integration (removal)
  ◐ Topos as the Only Harness (opt-in shipped; migration specified in 4 phases)
  ○ Sessions That Spawn and Fork (vague; decides what a hosted board hosts)
```

Where things stand after the 2026-10-02 review. Every spec in the active tree
was checked against the code; what shipped moved to the archive with an
Outcome, what lost its premise moved there with a banner, and what remains is
either designed and unbuilt (`drafted`) or waiting on a decision.

Four decisions followed the review the same day, recorded in
[platform-native](shared/platform-native.md), and they are the active program:

1. **Retire fleets.** No user-authored agents or fleets; the page, the two
   engines only fleets reach, and the two CRUD APIs are removed
   ([retire-agent-fleets](shared/platform-native/retire-agent-fleets.md)).
2. **One harness.** Migrate to the rebuilt Topos module and make it the only
   harness, with platform models and a model switch; no CLI harnesses
   ([topos-native-harness](shared/topos-native-harness.md)).
3. **Rethink the board before hosting it.** Agents that spawn and fork at run
   time instead of isolated tasks
   ([sessions-that-spawn-and-fork](shared/platform-native/sessions-that-spawn-and-fork.md), vague).
4. **Remove GitHub.** No GitHub connection until the platform has a connector
   ([remove-github-integration](shared/platform-native/remove-github-integration.md)).

Also decided the same day: a signed-out instance has no platform feature;
sign-in with a model provider stays as a second source of model credentials
(with the constraint that a Claude subscription token cannot feed a
third-party harness, so the Claude path is an API key); and the two
third-party remote executor specs are archived.

Spec Coordination and Foundations are complete. Cloud Platform is drafted and
demand-gated, with the coordination connection and spec comments shipped.

---

## Platform-Native

The active program: four decisions of 2026-10-02 that make wallfacer an application on the Latere platform with one harness. Two are removals, one is a migration, one is a design question.

| Spec | Status | Delivers |
|------|--------|----------|
| [platform-native.md](shared/platform-native.md) | Drafted | **Umbrella.** The four decisions in the maintainer's words, the before and after, the order of work, what they reverse in older specs, and where a run's model credential comes from (a Latere sign-in or a provider sign-in, and the limits on the provider path), and the open questions (whether the rebuilt harness can use a provider credential directly; the sub-agent roles). |
| ↳ [retire-agent-fleets.md](shared/platform-native/retire-agent-fleets.md) | Drafted | Removal: the agent-graph page, the flow engine, delegating fleets on the embedded runtime, user-authored roles, and the `/api/flows` and `/api/agents` APIs. Every task runs the built-in pipeline; the native single-agent path, the run trace and Mission Control stay. User files are left on disk unread; record fields are kept and ignored. |
| ↳ [remove-github-integration.md](shared/platform-native/remove-github-integration.md) | Drafted | Removal: the token broker and its cache, the pull-request surface on tasks, the Settings tab, eight routes, `internal/github`. Plain git push is untouched. Cached tokens are deleted on first start. |
| ↳ [sessions-that-spawn-and-fork.md](shared/platform-native/sessions-that-spawn-and-fork.md) | Vague | Direction: an agent that spawns subagents and forks itself at run time, instead of isolated tasks on a board. Lists the eight questions a design has to answer (task or session as the unit, what a spawn is on the board, fork as a user action, shared context, git, limits, scale, planning). Decides what a hosted board would host. |

The migration itself is [topos-native-harness.md](shared/topos-native-harness.md) in Shared Design.

---

## Identity

Everything about principals, sessions, delegation, and what data crosses the machine boundary. Authentication is the anchor; the rest build on the principal context it establishes. The auth-by-default convergence (`wallfacer run` defaulting into the Latere account experience, latere-ui console shell) has shipped and is archived below; remaining work is collaboration and delegation.

| Spec | Status | Delivers |
|------|--------|----------|
| [local-account-isolation.md](.archive/identity/local-account-isolation.md) | **Complete** | Signed-in local `wallfacer run` now scopes projects (workspaces) and tasks to the active personal account / org, reversing the cloud-only-isolation design for signed-in local sessions. Shipped smaller than specced: the Layer-1 (workspace, `config.go`/`workspace_crud.go`) gates were dropped from `cloudMode` onto principal-presence so both layers share one rule (`bccd81bc`), the project list filters strictly while the active workspace drops only on a genuine cross-org carry-over (`6ed87396`), and device sign-in is re-enabled (`85e6ce6e`). The legacy owner-adoption migration and personal-coercion proved unnecessary (personal view already includes legacy no-owner records; a bare local token carries no org claim) and are deferred; multi-account legacy separation and redirect-free org switching remain follow-ups. |
| [local-device-signin.md](.archive/identity/local-device-signin.md) | **Complete** | Re-homed the built-but-unwired RFC 8628 device-code flow onto the Vue account menu for local `wallfacer run`: `DeviceAuth` wiring, session-cookie mint on the poll `done` branch, and a user-code modal (`useDeviceSignIn` + `DeviceSignInModal`) that falls back to `/login` on 503. The boot wiring was reverted (`794602ef`) while local sign-in lacked per-account isolation; it is re-enabled (`85e6ce6e`) now that [local-account-isolation](.archive/identity/local-account-isolation.md) has shipped that isolation. |
| [authentication.md](.archive/identity/authentication.md) | **Complete** | OAuth2/OIDC login, session management, user identity. Phase 1: `WALLFACER_CLOUD` flag, `latere.ai/x/pkg/authkit/oidc` integration, cloud-gated `/login`/`/callback`/`/logout`/`/api/auth/me` routes, status-bar sign-in badge. Phase 2: JWT middleware, principal context, `org_id`/`created_by` fields, forced login, superadmin/scope gating, org switching. Follow-up auth-unification (authkit.Identity, HTTP device-code login) shipped and is archived under `identity/authentication/`. |
| [multi-user-collaboration.md](identity/multi-user-collaboration.md) | Stale | Umbrella: members of one organization on one board with attribution, role-based permissions, an audit log, optimistic concurrency and private threads. Steps 1-2 (actor fields, org scoping) shipped. Its one-instance-per-organization tenant model, its scope-based authorization and its process-local presence are all overtaken, and a refresh waits on whether a hosted board ships. The spec opens with the list of what is false. |
| ↳ [rbac-matrix.md](.archive/identity/multi-user-collaboration/rbac-matrix.md) | **Archived** | Admin/editor/viewer mapped onto three token scopes and a `RequireScope` wrapper. Archived 2026-10-02: identities carry no scopes and the wrapper was removed; they carry organization roles (`owner`, `admin`, `member`) now, which the parent's matrix is to be rewritten against. |
| [third-party-oidc.md](identity/third-party-oidc.md) | Vague | Self-hosted non-latere.ai deployments sign in against Keycloak, Entra ID, Okta, Authelia, Dex, etc. by configuring or extending the platform `authkit/oidc` RP rather than forking a local package. Covers sign-in to the instance only: a third-party issuer mints no actor tokens, so the coordination plane and hosted execution stay latere.ai-only. |
| [remote-control.md](identity/remote-control.md) | Drafted | The command-router capability on the coordination connection: control UI contract, instance picker, offline handling, per-action authorization and audit, and an instance-side opt-out (a setting, not a token scope). Transport lives in [coordination-plane.md](cloud/latere-integration/coordination-plane.md). Unbuilt. |
| [agent-token-exchange.md](.archive/identity/agent-token-exchange.md) | **Archived** | Per-task agent credentials for calling latere.ai services on behalf of the dispatching user. Archived 2026-09-13: auth removed agent delegation on 2026-07-26, so the agent principal, the delegation row, `/internal/agent-runner-tokens` and the exchange this spec mints from are all gone. The trust plane it needed had already shipped as the `sandbox_proxy.go` server-side proxy and is unaffected. A task that calls a Latere service presents the dispatching user's own token, audienced to that service. |

### Identity dependencies

```mermaid
graph LR
  AUTH[Authentication ✅] --> ABD[Auth by Default ✅]
  AUTH --> TPO[Third-Party OIDC]
  AUTH --> RC[Remote Control]
  AUTH --> MUC[Multi-User Collaboration]
  MUC --> CH[Cloud team hosting]

  style AUTH fill:#d4edda,stroke:#28a745
  style ABD fill:#d4edda,stroke:#28a745
```

Auth-by-default has shipped (archived). Agent token exchange is archived: its trust plane shipped as the `sandbox_proxy.go` server-side proxy, and the mint path it was waiting on was removed from auth rather than built. Multi-user collaboration is the gate for cloud *team* hosting (org-scoped shared boards).

---

## Spec Coordination

Recursive spec tree model, planning UX, dispatch workflow, and lifecycle automation. Promoted to its own track: it is the largest self-contained body of work in the project, and the whole tree is now archived under `specs/.archive/local/spec-coordination/`. All four subtrees are implemented, including the drift pipeline's agent-backed tester (gated behind `WALLFACER_DRIFT_TESTER`, off by default).

| Spec | Status | Delivers |
|------|--------|----------|
| [spec-coordination.md](.archive/local/spec-coordination/spec-coordination.md) | **Complete** | Umbrella: recursive spec tree model, dispatch workflow, cross-task context, lifecycle automation. All four subtrees shipped; two residual stale leaves (lossy planning resume, codex compat re-scope) tracked as follow-ups. |
| ↳ [spec-document-model.md](.archive/local/spec-coordination/spec-coordination/spec-document-model.md) | **Complete** | Spec frontmatter schema, filesystem-derived tree, `depends_on` DAG, six-state lifecycle (including `archived`), per-spec and cross-spec validation, recursive progress tracking, impact analysis. Extracted `internal/pkg/dag/`, `internal/pkg/tree/`, `internal/pkg/statemachine/` |
| ↳ [spec-archival.md](.archive/local/spec-coordination/spec-coordination/spec-archival.md) | **Complete** | Sixth lifecycle state (`archived`), hidden by default, read-only, excluded from impact / progress / drift / stale-propagation. Cascades over non-leaf subtrees on archive; unarchive reverses via `git revert`. Muted rendering in explorer and minimap; archived banner with stacked undo toasts. |
| ↳ [spec-planning-ux.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux.md) | **Complete** | Three-pane spec mode (explorer, focused markdown view, chat stream), planning sandbox, chat-driven spec iteration, dispatch & board integration, undo snapshots, planning cost tracking. |
| ↳↳ [chat-first-mode.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/chat-first-mode.md) | **Complete** | Rename "Spec" to "Plan", collapse the layout when no specs exist, `/create` directive parser and bootstrap choreography. All 14 leaf tasks shipped. |
| ↳↳ [planning-chat-threads.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/planning-chat-threads.md) | **Complete** | Multi-tab planning chat: independent conversation threads sharing the single planner, per-thread session/history/unread, inline rename, archive-only deletion, `git revert` thread-scoped undo, crash-safe migration. Shipped (ThreadManager, `/api/planning/threads`, PlanningChatPanel.vue). |
| ↳↳ [dedicated-chat-ui.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/dedicated-chat-ui.md) | **Complete** | Chat promoted to a first-class Claude-style surface: sidebar leads with Chat/Plan/Board, a dedicated `/chat` view (`ChatPage.vue`) with a session sub-sidebar and entry screen (supersedes chat-first), and a floating draggable popup (`SpecChatPopup.vue`) in plan mode, now enabled. Frontend-only, reusing the thread model; one extracted chat core (`useChatSession`, `ChatMessageList`/`ChatComposer`/`SessionList`) mounted by both surfaces. |
| ↳↳ [session-persistence.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/planning-chat-agent/session-persistence.md) | **Archived** | Faithful planning-conversation resume. Not built: the lossy `BuildHistoryContext` fallback is still the live behavior. Archived with the tree; a faithful resume would be specced again against the host-process chat agent. |
| ↳ [spec-state-control-plane.md](.archive/local/spec-coordination/spec-coordination/spec-state-control-plane.md) | **Complete** | Server-managed lifecycle transitions: 7th `testing` state with completion gate, two-channel stale propagation, chat-edit fan-out, dispatch → `validated` + folder dispatch, explicit-validate/mark-stale/dismiss/force-complete actions, advisory staleness scan, and the task-done drift pipeline (`validated → testing → complete`/`stale` with fan-out, `testing_pending` on tester failure, per-workspace commit mutex). Agent-backed drift tester (`runner.AssessDrift` + `drift.tmpl`) wired through `NewRunnerDriftTester`, gated behind `WALLFACER_DRIFT_TESTER` (off by default — the hook preserves complete-on-done unless the flag is set). |

---

## Local Product

Desktop experience and developer workflow improvements. No cloud dependency. Ships value to single-user deployments.

| Spec | Status | Delivers |
|------|--------|----------|
| [chat-model-transparency.md](.archive/local/chat-model-transparency.md) | **Complete** | The observed harness model in the chat window: a header badge on all three chat surfaces, a per-turn chip on a turn whose model differs from the session's, and task provenance that records the model that actually ran. `harness.Event.Model` (Claude only). |
| [task-prompt-attachments.md](local/task-prompt-attachments.md) | Drafted | Drag-and-drop file and image attachments for task prompts and feedback: per-task blobs, staged into the worktree under `.attachments/` and listed in the first-turn prompt for the agent's file-read tool. Harness-neutral; local execution target only. Unbuilt. |
| [inline-file-panel.md](.archive/local/inline-file-panel.md) | Complete | VS Code-style file tabs in the board top bar: `editorTabs` store, `EditorTabStrip`, CodeMirror 6 editor, preview tabs, board task-status indicators; replaces the `ExplorerPanel` preview modal. Multi-modal preview + raw-content endpoint deferred to Future. Supersedes the archived file-panel-viewer. |
| [inline-diff-feedback.md](.archive/local/inline-diff-feedback.md) | **Complete** | Code-review-style inline comments anchored to Changes-tab diff lines, batched into the existing feedback channel, with the inline surface login-gated server-side like spec comments. Implemented directly (not dispatched); also fixed the `submitFeedback` `feedback`/`message` key bug. |
| [map-mission-control.md](.archive/local/map-mission-control.md) | **Complete** | Rebuilt the orphaned read-only Map into an actionable mission-control surface: a server-side unified spec+task graph (`GET /api/graph` + pure `internal/graph` builder), a clean hand-rolled-SVG renderer (no new dep; RAF-batched drag, curved edges) replacing the ~4,583-line vendored depgraph, and inline node actions (dispatch a validated spec, start a ready task, jump to Board/Plan) with operational "ready to act" highlighting. |
| [mission-control.md](.archive/local/mission-control.md) | **Complete** | Evolve the Map into **Mission Control**: rename the surface (`/mission`, redirect `/map`), drive the full spec-coordination lifecycle from the graph (server transitions via widened `available_actions` from the state machine; generative ops by focusing the node's spec and mounting the existing `SpecChatPopup`), and visualize running tasks live (SSE-driven in-place node animation + "you are here" on the critical path). Design = reuse, not a new engine. |
| [workspace-model.md](.archive/local/workspace-model.md) | **Complete** | **Foundation redesign.** Decoupled a workspace's identity (stable UUID + `DataKey` storage handle) from its membership (a mutable folder set), owned by a personal user or org. Retired the "identity = hash of sorted paths" model (`InstructionsKey`→`WorkspaceDataKey`) that orphaned scoped data (`data/<key>/`) on any folder edit. `MigrateToWorkspaces` rewrites `workspace-groups.json`→`workspaces.json` moving zero bytes (live groups keep their existing data-dir hash) and adopts orphaned task history as dormant workspaces (dry-run-validated on real data: 9 live + 11 dormant + 6 empty skipped). Manager by-id CRUD + safe `UpdateFolders`; HTTP CRUD + activate-by-id; Vue store/picker/editor. Renamed `Group`→`Workspace` across Go/API/Vue. Cloud workspace objects, multi-repo association, folder sandboxing, and a live-instance round-trip deferred (see Outcome). |
| [dockable-panel-workspace.md](.archive/local/dockable-panel-workspace.md) | **Complete** | The terminal docks to any edge, maximizes, and is dragged by its header onto a drop zone, with the layout persisted (`DockWorkspace`, dock store, pure reducers). Splits, tab groups and the explorer as a dock panel were not built and are closed with the spec; their unwired reducers were removed. |
| [test-criteria.md](.archive/local/test-criteria.md) | **Complete** | User-defined free-form test criteria persisted on a task (`Task.Criteria`), settable in the composer, and fed to the manual test trigger, the auto-tester and review. Supersedes the archived validation-barrier. |
| [static-artifacts.md](.archive/local/static-artifacts.md) | **Complete** | Static serving of self-contained HTML artifacts from `<workspace>/artifacts/`: `GET /artifact/{path...}` confined via `os.OpenRoot` with a web content-type allow-list, `GET /api/artifacts`, and a gallery at `/artifacts` with iframe preview and open-in-tab. The lightweight end of [live-serve](local/live-serve.md). Same-origin serving is acceptable locally and must change before a hosted board serves any. |
| [review-adversarial-verification.md](.archive/local/review-adversarial-verification.md) | **Complete** | Post-run adversarial multi-agent review: critics over all five harnesses, a session proposer on the fork-session path, and an auto-review step in the autoimplement loop behind a toggle (off by default). Shipped, then revised on 2026-06-26 after a review of v1 found runaway auto-runs; the revision in the spec is the design of record. |
| [visual-verification.md](.archive/local/visual-verification.md) | **Complete** | Browser-based UI regression checks (`frontend/scripts/ui-shots/checks.mjs`, `make ui-test`) that catch render crashes and broken layout with deterministic geometry assertions, not pixel-diffing. Runs in CI. |
| [unified-transcript-rendering.md](.archive/local/unified-transcript-rendering.md) | **Complete** | Activity tab gets a `Raw ↔ Rendered` transcript toggle (default Rendered) that works for all five harnesses. Hybrid normalization: Claude keeps the rich FE `prettyNdjson` parser; cursor/opencode/pi render from the backend canonical `harness.Event` via a new `?format=normalized` on the logs stream; codex's `item.*` gets enriched; additive `KindThinking`. Fixes the prose-only raw-JSON dump and renders the answer prose. Review gets only a raw toggle (no refactor). |
| [internal-consolidation.md](local/internal-consolidation.md) | Drafted | Behavior-preserving refactors surfaced by a codebase audit: a handler mutate-commit helper family, a runner `failTask` terminal-state helper, a shared one-shot LLM-call + NDJSON-parse path, one source of truth for the prompts template-name set, and workspace storage-identity out of the prompts package. Unbuilt; the audit's mechanical cleanups already landed. |
| [scoped-command-registry.md](local/scoped-command-registry.md) | Drafted | Promote the flat slash-command registry (`internal/agentsession/commands.go`, no scope field today, served at `GET /api/agent/commands`) to a surface-agnostic package with per-scope catalogs (planning, task_create, task_waiting) so the board composer gets its own `/` commands. Unbuilt. |
| [host-mounts.md](local/host-mounts.md) | Drafted | Per-task host path references surfaced to the agent in the first-turn prompt. Nothing is mounted or copied under host execution; read-only is advisory. Local execution target only. Unbuilt. |
| [live-serve.md](local/live-serve.md) | Drafted | Build and run developed software from within Wallfacer: a serve session per workspace or task, an agent that discovers the build and run commands, app secrets in a separate env file, opt-in rebuild on change, a log panel. Needs a raw-command launch seam on the executor backend. Unbuilt; [static-artifacts](.archive/local/static-artifacts.md) shipped the files-only end. |
| [agent-resource-governance.md](.archive/local/agent-resource-governance.md) | **Complete** | Stop Test/Review from pegging the machine: host agents run in their own process group throttled to background priority (macOS `PRIO_DARWIN_BG`, Linux nice), a global `WALLFACER_MAX_AGENTS` budget (opt-in), review defaulted to its floor (1 fork / 3 rounds), and forks/rounds/cost-cap/nice/budget surfaced in the Execution settings tab via `/api/env`. OQ-3 (darwin child-backgrounding permission) pending empirical confirmation. |
| [terminal-ui.md](local/terminal-ui.md) | Drafted | Full TUI mode over the same HTTP API: interactive terminal board, log streaming, task lifecycle via Bubble Tea (`internal/tui/`). Unbuilt. |
| [archive-active-task-guard.md](.archive/local/archive-active-task-guard.md) | **Complete** | Spec archive guard blocks only when a dispatched task is still active; terminal (done/failed/cancelled) or stale links no longer 409. Fixes a complete tree refusing to archive. |
| [excalidraw-whiteboard.md](.archive/local/excalidraw-whiteboard.md) | **Complete** | Whiteboard drawing/brainstorm canvas as a peer Vue view, backed by a per-workspace scene file (`GET`/`PUT /api/whiteboard`). Excalidraw runs in a lazily-loaded React island; the app entry chunk stays React-free. Cloud sync for signed-in users is future work. |
| [free-form-specs.md](.archive/local/free-form-specs.md) | **Complete** | Render frontmatter-less markdown specs read-only in spec mode (previously they silently collapsed the tree to empty), plus a non-blocking, dismissible suggestion to migrate them into wallfacer lifecycle-managed specs via opt-in frontmatter scaffolding. Shipped: `ErrMissingFrontmatter` sentinel + `BuildTree` doc nodes, `InjectFrontmatter`, `migrate` transition action, explorer doc-node rendering + adopt banner. |
| [refinement-into-plan.md](.archive/local/refinement-into-plan.md) | **Complete** | Retired the bespoke refine pipeline. Plan mode edits task prompts directly via a Task Prompts explorer section and a task-aware `update_task_prompt` tool. Rounds persist as task events; undo is event rewind for task mode, git revert for spec mode. |
| [backend-redundancy-cleanup.md](.archive/local/backend-redundancy-cleanup.md) | **Complete** | Umbrella for follow-ups to the June 2026 pass-1 cleanup. All children landed or retired: the 6 API-surface leaves collapsed verb-specific routes into PATCH/parameterised endpoints (123 → 113 routes). `ideate` archived; `transitionTask` helper deferred. |
| [rebrand-module-path.md](.archive/local/rebrand-module-path.md) | **Complete** | Migrated the module path from `changkun.de/x/wallfacer` to `latere.ai/x/wallfacer` (267 files, `ffce4807`). Two follow-ups (wallfacerd image rename, vanityOwners override) deferred, gated on the repo moving into the `latere-ai` GitHub org. |
| [routine-tasks.md](.archive/local/routine-tasks.md) | **Complete** | Routines as board cards (`Kind=routine`) with a schedule that spawn fresh instance tasks when they fire. Ideation migrated to a `system:ideation`-tagged routine. |
| [agents-and-flows.md](.archive/local/agents-and-flows.md) | **Complete** | Agent role + pipeline as first-class user primitives. Sidebar Agents and Flows tabs; the composer simplifies to "pick a Flow, write a prompt". Seeded built-in flows replace the old TaskKind + Agent-overrides surface. |
| [topos-runtime-integration.md](.archive/local/topos-runtime-integration.md) | **Complete** | The public `latere.ai/x/topos` runtime embedded as an in-process execution path (`agentic` flow kind) behind the `internal/agentgraph` seam and its import guard, with a real model through the gateway and the run's trace served and rendered. M1-M5 shipped; M6 (the unified surface) left for unified-agent-graph-ui. The pin predates the runtime's upstream rebuild; moving it is a migration of the seam. |
| [topos-live-agent-events.md](.archive/local/topos-live-agent-events.md) | **Complete** | Live agent events for topos runs. topos gained a root `Options.Observer` seam + `EventAssistantMessage` (per-turn text) + the entry session-id↔node-id join fix (topos `d8e51f8`); wallfacer's agentgraph seam forwards the run's events (assistant text, delegations, tool use) onto the task timeline via the existing `/api/tasks/stream` live path — the multi-agent transcript now appears as the run proceeds, no new endpoint or UI. Bespoke SSE + trace-node animation deferred as optional polish. Shipped: topos v0.0.5 tagged + pushed, go.mod bumped, verified building GOWORK=off. |
| [unified-agent-graph-ui.md](.archive/local/unified-agent-graph-ui.md) | **Complete** | One agent-graph page at `/agent-graph` (agent registry, fleet editor, run overlay) in place of the Agents and Flows pages, which were deleted. The pipeline gestures built along the way were dropped in the fleet rebuild. |
| [agent-graph-e2e-design.md](.archive/local/agent-graph-e2e-design.md) | **Archived** | Withdrawn 2026-10-02 with the decision to retire fleets. Its body is the accurate record of the four execution paths as they ran and of the two findings that motivated the removal (a fixed-sequence user fleet never commits; delegating fleets merge with no test step, no oversight and no stop in `waiting`). |
| [workflows-graph-ux.md](.archive/local/workflows-graph-ux.md) | **Archived** | Renamed Flows to Workflows and drew a read-only pipeline (2026-06-15). Retired when the agent-graph page replaced `FlowsPage` two weeks later, before its on-canvas editing was built. |
| [remove-idea-agent-subsystem.md](.archive/local/remove-idea-agent-subsystem.md) | **Complete** | Full teardown of the idea-agent (brainstorm) auto-ideation engine and the test-only flow: removed across runner/handler/flow/agents/store/envconfig/constants/apicontract/frontend/docs. Accepted feature loss; clears vestigial flow paths ahead of the agent-graph convergence. |
| [first-run-onboarding.md](local/first-run-onboarding.md) | Vague | Stub for a guided first run. Agents and fleets are out of it (decided 2026-10-02). One decision remains, which first action is the path, best taken after the harness migration, when a first run also means signing in and choosing a model. |
| [agents-and-flows/refinements.md](.archive/local/agents-and-flows/refinements.md) | **Archived** | Post-ship follow-ups: split-pane UI redesign, token-based CSS restyle, `Role.PromptTmpl` runtime wiring, a dedicated [`docs/guide/agent-graph.md`](../docs/guide/agent-graph.md) guide, and a cross-reference repair across 12 docs. |

Archived local specs (superseded or dropped) are listed in the [Archive](#local-archived-superseded-or-dropped) section below.

### Local product dependencies

```mermaid
graph LR
  FE[File Explorer ✅] --> SC[Spec Coordination ◐]
  FE --> TPA[Task Prompt Attachments]
  FE --> HPR[Host Path References]
  FE --> IFP[Editor Tabs]
  HT[Host Terminal ✅] --> TS[Terminal Sessions ✅] --> CE[Container Exec ✅]

  subgraph IND["No prerequisites"]
    direction LR
    EW[Excalidraw Whiteboard]
    DRC[Diff Review Comments]
    TC[Test Criteria]
    VV[Visual Verification]
    LS[Live Serve]
    OTS[OAuth Token Setup ✅]
    TUI[Terminal UI]
    PA[Pixel Agents ✅]
    VFM[Vue Frontend Migration ✅]
  end

  style FE fill:#d4edda,stroke:#28a745
  style HT fill:#d4edda,stroke:#28a745
  style TS fill:#d4edda,stroke:#28a745
  style CE fill:#d4edda,stroke:#28a745
  style OTS fill:#d4edda,stroke:#28a745
  style PA fill:#d4edda,stroke:#28a745
  style VFM fill:#d4edda,stroke:#28a745
  style SC fill:#fff3cd,stroke:#ffc107
```

---

## Shared Design

Specs that serve both tracks. These define interfaces and behaviors that local product and cloud platform both depend on.

| Spec | Status | Serves | Delivers |
|------|--------|--------|----------|
| [agent-abstraction.md](.archive/shared/agent-abstraction.md) | **Complete** | Both | `AgentRole` descriptor + `runAgent` primitive unify the seven sub-agent roles onto one launch path. Shipped Option A across 5 migration phases; Options C / D deferred. |
| [host-exec-mode.md](.archive/shared/host-exec-mode.md) | **Complete** | Local | `HostBackend` that execs host-installed `claude`/`codex` directly. No image pull, no container. Covers both agents, live NDJSON streaming, parallel-cap default, Settings UI warning, host-mode E2E harness. |
| [host-default.md](.archive/shared/host-default.md) | **Complete** | Local | Make host the only local backend: remove `LocalBackend`, the `--backend` flag, image pull plumbing, the Sandbox Images UI, and the agent `Dockerfile`. Cloud / Cella path unaffected. |
| [harness-abstraction.md](.archive/shared/harness-abstraction.md) | **Complete** | Both | `internal/harness/` with a `Harness` interface (BuildArgv / ParseEvent / AuthEnv / Capabilities). All five Tier-A harnesses (Claude, Codex, Cursor, OpenCode, Pi) **shipped** and selectable. Topos is a remote *executor*, not a harness. |
| ↳ [harness-abstraction/interface.md](.archive/shared/harness-abstraction/interface.md) | **Complete** | Both | Skeleton package: interface, value types, registry, fake harness for tests. |
| ↳ [harness-abstraction/claude-and-codex-migration.md](.archive/shared/harness-abstraction/claude-and-codex-migration.md) | **Complete** | Both | Move Claude / Codex argv + parse logic into `harness.Claude` / `harness.Codex`; delete `host_codex.go` and Codex's fake-Claude-result synthesis. |
| ↳ [harness-abstraction/cursor.md](.archive/shared/harness-abstraction/cursor.md) | **Complete** | Both | Cursor (`cursor-agent`) harness, first validation case. Shipped: `harness.Cursor` adapter, `launchCursor` host wiring (forces `--force --trust`), registry-driven `config.go` list, env/UI/doctor surfacing, docs, unit + build-tag-gated live e2e. Validation finding: registration needs the hardcoded `{claude,codex}` call sites generalized. |
| ↳ [harness-abstraction/opencode.md](.archive/shared/harness-abstraction/opencode.md) | **Complete** | Both | OpenCode (`opencode run`) harness, provider auth managed by the harness itself. Shipped: harness adapter, host-mode launcher (synthesizes the terminal result opencode omits), config/env wiring, docs, gated live e2e. |
| ↳ [harness-abstraction/pi.md](.archive/shared/harness-abstraction/pi.md) | **Complete** | Both | Pi (earendil-works coding agent) harness, JSON mode. Shipped: `harness.Pi` adapter, `launchPi` host wiring, config/UI surfacing, docs, unit + build-tag-gated e2e tests. |
| [token-cost-optimization.md](.archive/shared/token-cost-optimization.md) | **Archived** | Both | Cache observability, `--resume` correctness audit, host-side shell output compression, regression model, budgeting. Archived: baseline cost-visibility tiles shipped; the rest is premised on caching wallfacer doesn't control or is speculative polish. Sat drafted from April with 0/14 criteria built. |
| [extensible-prompts.md](.archive/shared/extensible-prompts.md) | **Archived** | Both | Discoverable, user-creatable prompt system replacing hardcoded `internal/prompts` templates with skill-like files discovered at runtime. Archived: superseded by the Topos agent-document model (the discoverable/composable unit is now the `topos.latere.ai/v1` agent document, with the `harness/skills` layer for capabilities); what remains in `internal/prompts/` is internal harness plumbing that benefits from staying typed and compiled. Was its prompt-provider for the archived `agent-abstraction`. |
| [agent-session-vocabulary.md](.archive/shared/agent-session-vocabulary.md) | **Complete** | Both | Generalized the "planning" chat machinery (`internal/planner/` -> `internal/agentsession/`, `PlanningThread` -> `AgentSession`, `usePlanningStore` -> `useAgentStore`, `/api/planning/*` -> `/api/agent/*`) onto one `AgentSession` vocabulary. Kept genuine spec-plan code ("Plan" tab, `commitPlanningRound`) and frozen `Plan-Round:` git trailers named "plan". Migrated routes, storage, env, and localStorage with a one-time shim. |
| [overlay-snapshots.md](.archive/shared/overlay-snapshots.md) | **Archived** | Both | Overlay snapshot + CRIU checkpoint/restore for warm container startup. Archived: the per-task container model it optimized was removed in favor of host execution. No replacement. |
| [topos-native-harness.md](shared/topos-native-harness.md) | Drafted | Both | **The migration.** Every agent wallfacer runs (implementation, test verification, title, commit message, oversight, chat, planning, review, as two models on one harness) moves onto the rebuilt Topos module, embedded behind one seam, with models from the Latere catalog or a provider sign-in and a model switch; then the five CLI adapters, the subprocess executor and the per-CLI plumbing are removed. Phases 0 to 3, starting after the fleet and GitHub removals; the adversarial review becomes two models on the one harness, with no separate review engine; the opt-in native harness on the current pin is its shipped base. |
| [visual-identity.md](.archive/shared/visual-identity.md) | **Complete** | Both | Umbrella: replace the Anthropic/Claude-like identity (cream `#f4f1ea`, terracotta `#c45a33`/`#d97757`, Instrument Serif) with an indigo-on-zinc system, rebuild the marketing site with animation/interactive graphics, and tear down + rewrite the drifted docs. Token names stay stable; three children below. |
| ↳ [visual-identity/design-tokens.md](.archive/shared/visual-identity/design-tokens.md) | **Complete** | Both | New palette + all-sans/mono type system in `tokens.css` (values only, names stable), base.css token-block reconciliation, Space Grotesk + bundled JetBrains Mono, in-repo `.wallfacer-brand` override, retheme of the four `data-theme`-observing components, full ui-shots light+dark sweep. |
| ↳ [visual-identity/marketing-site.md](.archive/shared/visual-identity/marketing-site.md) | **Complete** | Cloud | Animated marketing site: SVG hero simulation (self-playing board/agent-graph), scroll reveals (`useScrollReveal`), glow/aura helpers, interactive capability demos, animated stats. Hand-rolled, SSG-safe, reduced-motion gated. Depends on design-tokens. |
| ↳ [visual-identity/theme-system.md](.archive/shared/visual-identity/theme-system.md) | **Complete** | Both | Slack-style user-selectable color themes: clay (the original palette) restored as default, indigo/amber/rose/copper as presets in palettes.css via a data-palette axis, typed PaletteName roster in the prefs store, Settings > Appearance picker, Lato as the UI sans. |
| ↳ [visual-identity/docs-rewrite.md](.archive/shared/visual-identity/docs-rewrite.md) | **Complete** | Both | Docs teardown + re-architecture from the shipped surface: new 13-guide IA (agent-graph, mission control, whiteboard, GitHub, device sign-in documented; brainstorm/ideation/Agents+Flows drift removed), internals refresh + 2 new files, single-source nav (generator emits `data/docs.ts` from `usage.md` reading order), CLI usage fix, theme-refreshed screenshots. |
| [spec-workflow-plugin.md](.archive/shared/spec-workflow-plugin.md) | **Complete** | Both | Published the `wf-spec-*` lifecycle skills as the `spec` plugin in the public `latere-ai/claude-plugins` marketplace, installable into any repo. All 14 skills are unprefixed and namespaced (`/spec:create`), with `diff` renamed `drift` and `status` renamed `report` to clear name collisions. Wallfacer mirrors them into `.claude/skills/` for harness reach (`claude -p` does not install plugins, verified) behind a bidirectional `make skills-pull`/`skills-push`/`skills-check` gate; the three server-coupled skills invert to file-first with the transition API as an optional accelerator. |
| [console-redesign.md](shared/console-redesign.md) | **Complete** | Both | Umbrella: rebuild the signed-in console on the replichai visual system. Palette P2 (clay accent on a neutral canvas; cream demoted to a `paper` preset), matte material (`latere-ui/glass` dropped, no `backdrop-filter`), rail on the deep ground with the content as an inset 20px card, one topbar replacing the status bar, pill controls and a five-state semantic ramp. Token names stay stable. Eleven children below, one per surface, each gated by a `checks.mjs` scene and light+dark screenshots. |
| ↳ [console-redesign/tokens-and-primitives.md](shared/console-redesign/tokens-and-primitives.md) | **Complete** | Both | P2 values in `tokens.css`, `paper` preset, derived tint pairs, type and radii ladders, matte shadows, glass tokens pinned opaque, `primitives.css` (`.btn .icon-btn .pill .card .rows .row .seg .field .eyebrow`) with aliases for the old `.badge-*`/`.btn-*` classes, `designSystem.test.ts` guards. |
| ↳ [console-redesign/shell.md](shared/console-redesign/shell.md) | **Complete** | Both | Own `AppRail` (replaces latere-ui `ConsoleSidebar`), `WorkspaceChip` (switcher + connection dot + branch actions), inset `.app-main` card, 52px `Topbar` with a per-page crumb and actions slot; `StatusBar` and `content-header.css` deleted. |
| ↳ [console-redesign/board.md](shared/console-redesign/board.md) | **Complete** | Both | Eyebrow column headers, 14px cards with a two-pill badge budget and a mono meta line for tags, primary/ghost card actions, composer as a card, search as a field; `--tag-bg-N` slots deleted. |
| ↳ [console-redesign/task-detail.md](shared/console-redesign/task-detail.md) | **Complete** | Both | `TaskDetail` as a sheet (header row, underline tabs, main column, 340px aside of cards with rows), `modal.css` id selectors replaced, `diffs.css`/`syntax.css`/`AgentTrace` on the ramp, one primary button instead of three action tiles. |
| ↳ [console-redesign/chat.md](shared/console-redesign/chat.md) | **Complete** | Both | One message list, composer card, session rows and popup shared by `/chat`, Plan and the floating popup; tool calls read like agent-trace rows. |
| ↳ [console-redesign/plan.md](shared/console-redesign/plan.md) | **Complete** | Both | Spec tree on nav-row geometry with ramp status dots, focused view as a 76ch reading column with a frontmatter card and lifecycle buttons, comments layer on cards; 1,300 scoped lines rebuilt. |
| ↳ [console-redesign/settings.md](shared/console-redesign/settings.md) | **Complete** | Both | Underline tabs and one card per section with label/help/control rows; Appearance picks mode and the six-palette roster including `paper`; `settings-modal.css` and `forms.css` deleted. |
| ↳ [console-redesign/agent-graph.md](shared/console-redesign/agent-graph.md) | **Complete** | Both | Agent list rows, SVG nodes drawn to card geometry from tokens, 420px editor drawer with rows; zero hex literals. |
| ↳ [console-redesign/panels-and-overlays.md](shared/console-redesign/panels-and-overlays.md) | **Complete** | Both | Three shapes (`.pop`, `.dialog`, docked panel) for the command palette, workspace picker/editor, confirm, toasts, shortcuts, device sign-in, trash, dock, terminal, explorer, editor tabs and file editor; blur-free scrims. |
| ↳ [console-redesign/secondary-screens.md](shared/console-redesign/secondary-screens.md) | **Complete** | Both | Analytics boundary cards and a `chartPalette()` helper, routine rows, Mission Control canvas on the ramp (48 hex literals to zero), whiteboard frame, artifact grid, local docs on the shared prose column. |
| ↳ [console-redesign/verification-and-docs.md](shared/console-redesign/verification-and-docs.md) | **Complete** | Both | Delete the alias block, `make ui-test` in CI, seed and snapshot every surface light+dark via `regen.sh`, regenerate guide and README images, configuration guide roster and status-bar references updated. |

### Why these are shared

**Agent abstraction** refactors `internal/runner/`, the execution engine both tracks use. **Harness abstraction** lets both tracks add coding agents (Cursor, OpenCode, Pi, and beyond) behind one interface instead of branching on agent type throughout the runner.

---

## Cloud Platform

Integration track. Latere is one platform: one console (`platform.latere.ai`), one API origin (`https://api.latere.ai/v1/<capability>`), one issuer, one credential. Wallfacer is an application on it. In cloud mode it calls the platform's **Agents** capability and nothing beneath it: it creates no sandbox, stages no files, and holds no provider key for a remote run. Every seam is config-gated so local mode is unchanged.

The track has **two axes** (see the umbrella). **Axis A, the coordination plane (Cloud v1, lead)** has signed-in local instances hold one outbound connection to a coordinator role on wallfacerd (wf.latere.ai) for presence, remote control, an allow-listed metadata projection, and spec-comment collaboration; local stays source of truth (relay + projection, never mirror). It is wallfacer's own domain and not a platform capability. **Axis B, remote execution (Cloud v2+, demand-gated)** runs a task as a hosted agent session at `/v1/agents`: the task branch is pushed to the platform's git host, the session works on a branch of its own, and wallfacer fetches it back.

The earlier shape of this track, one thin client per Latere service (a sandbox runtime, a file data plane, a model gateway, a tool registry, each at its own host), was retired on 2026-10-02 when those services became capabilities of the one platform. Its leaf specs are in the [archive](#cloud-archived).

| Spec | Status | Delivers |
|------|--------|----------|
| [latere-integration.md](cloud/latere-integration.md) | Drafted | Umbrella: the one platform and its capabilities, the rule that cloud mode is one client of Agents, the two axes, credentials (one sign-in, an actor token per audience), and the table of retired seams. Read it first. |
| ↳ [latere-integration/coordination-plane.md](cloud/latere-integration/coordination-plane.md) | Drafted | **Axis A anchor (Cloud v1).** One outbound connection per signed-in instance to a coordinator role on wallfacerd; relay + projection never mirror; git-remote workspace identity; spec comments cloud-now / git-export-later. |
| ↳↳ [coordination-plane/repo-identity.md](cloud/latere-integration/coordination-plane/repo-identity.md) | Drafted | Foundation (canonical remote form and manifest remote built; verification tiers and the registry not): collaboration unit is the repo (host/owner/repo), not the folder-group. Server stores repo identities (never paths); ephemeral instance->repos in Valkey, durable org->repos + comments in Postgres. Verification layered (local credential proof default, org-registry fallback; the GitHub upgrade tier is struck); org boundary is the perimeter. |
| ↳↳ [coordination-plane/connection-and-presence.md](cloud/latere-integration/coordination-plane/connection-and-presence.md) | Drafted | Phase 1 lead: the outbound WSS, ephemeral registry, heartbeat, and org-wide presence re-homed from process-local to coordinator-aggregated. Multi-replica via Valkey (Directory seam); single-replica in-memory fallback. The connection is built for one replica; presence is not. |
| ↳↳↳ [connection-and-presence/connection.md](cloud/latere-integration/coordination-plane/connection-and-presence/connection.md) | Drafted | Leaf 1: the outbound connector and its opt-in gate, JWT-derived principal, manifest, persisted instance id, heartbeat, the registry. Built for one replica (criteria 1-6); the Valkey-backed directory and cross-replica fan-out (criteria 7-8) are not. |
| ↳↳↳ [connection-and-presence/presence.md](cloud/latere-integration/coordination-plane/connection-and-presence/presence.md) | Drafted | Leaf 2: org-wide presence aggregated by the coordinator across instances, with the avatar stack and focus hints. Unbuilt. |
| ↳↳ [coordination-plane/metadata-projection.md](cloud/latere-integration/coordination-plane/metadata-projection.md) | Drafted | Phase 2: tap `store.TaskEvent`, redact to an enumerated allow-list, push a derived org read-model for history/usage/team dashboards. |
| ↳↳ [coordination-plane/spec-comments.md](.archive/cloud/latere-integration/coordination-plane/spec-comments.md) | Complete | Phase 4: cloud-resident inline spec comments relayed in real time, ActorSub attribution, content-hash anchoring, export-friendly schema. Shipped v1; anchored text highlighted inline (`<mark>`). RBAC gate, outdated/re-place triage, comment edit deferred. |
| ↳↳ [coordination-plane/postgres-store.md](.archive/cloud/latere-integration/coordination-plane/postgres-store.md) | **Complete** | Shared Postgres store owning the pool and embedded versioned migrations; replaced the inline `IF NOT EXISTS` schema string so the next durable consumer adds a numbered migration. One shared pool, one linear sequence. |
| ↳ [latere-integration/topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md) | Drafted | **Axis B lead.** A task with the native harness and execution target `hosted` runs as an agent session at `https://api.latere.ai/v1/agents`: apply a manifest, start a session, follow its event stream onto the task timeline through the existing `driveToposRun` seam, fetch the session's branch. Per-task opt-in; re-attaches after a restart; personal contexts only until the platform runs an organization's agents. |
| [claude-managed-agents.md](.archive/cloud/claude-managed-agents.md) | **Archived** | Retired 2026-10-02 as outdated: dispatching a task to Anthropic's Managed Agents API. Wallfacer runs one harness, hosted on the Latere platform for a remote run. |
| [antigravity.md](.archive/cloud/antigravity.md) | **Archived** | Retired 2026-10-02 as outdated: dispatching a task to Google's Antigravity Interactions API. |
| [cloud-infrastructure.md](cloud/cloud-infrastructure.md) | Drafted | Hosted board deployment: a second workload beside the site and coordinator, running `wallfacer run` in cloud mode with hosted execution only and a volume for the store. **Blocked** on whether a hosted board ships and on how it reaches repositories with no user machine (server-side clones vs the Repos API). |
| [data-boundary-enforcement.md](cloud/data-boundary-enforcement.md) | Drafted | What may leave the machine: the SPA telemetry scrubber, the coordination-channel egress gate (opt-in, allow-listed), and the rule for hosted runs (per-task choice, named before it leaves). Owns the boundary rule and the gates; per-field allow-lists live in the projection/comments leaves. |

### Cloud platform dependencies

```mermaid
graph LR
  AUTH[Identity → Authentication ✅] --> LI[Latere Platform Integration]
  LI --> CP[Coordination Plane ◐]
  LI --> HE[Hosted Agents Executor]
  TRI[Topos Runtime Integration ✅] --> HE
  AG[Platform Agents API ext] --> HE
  HE --> HB[Hosted Board Deployment]
  CP --> DB[Data Boundary]
  HE --> DB

  style AUTH fill:#d4edda,stroke:#28a745
  style TRI fill:#d4edda,stroke:#28a745
  style CP fill:#fff3cd,stroke:#ffc107
  style AG fill:#e8daef,stroke:#8e44ad
```

### Deployment modes

Auth is opt-in at every mode (see [auth-by-default.md](.archive/identity/auth-by-default.md)):

1. **Local anonymous (today):** runs on the user's machine, no auth. Filesystem storage, host execution.
2. **Local authenticated (default-available):** same binary, signed in to latere.ai via the public client. Adds account linkage and (later) cloud metadata coordination; code and execution stay local.
3. **Hosted execution (Phase 3+, gated by demand):** a task the user sets to `hosted` runs as an agent session on the Latere platform ([topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md)). The repository travels by git; the session's workload, credentials, model access and budget are the platform's.
4. **Hosted board (undecided):** the board itself running as a hosted workload, with hosted execution only ([cloud-infrastructure.md](cloud/cloud-infrastructure.md)).

Why no wallfacer-owned sandbox or control plane? The platform composes sandbox lifetime, credential injection, repository delivery and budgets into one session. A second composition in wallfacer would need the same guarantees and a second audit trail.

---

## Git Workflow

Git workflow on tasks. It is local git: every surface (tasks, planning rounds, spec transitions, explorer edits) commits with trailers and undoes via `git revert`, and pushing a branch uses the user's own git credentials. The GitHub half of this track (a token borrowed from the signed-in account, a pull request per task) was retired on 2026-10-02; its specs are archived and its code is removed by [remove-github-integration](shared/platform-native/remove-github-integration.md). GitHub returns through a platform connector, not through wallfacer.

| Spec | Status | Delivers |
|------|--------|----------|
| [github-integration.md](.archive/intent/github-integration.md) | **Archived** | Retired 2026-10-02: wallfacer no longer connects to GitHub. Umbrella for GitHub as metadata on a task (a token borrowed from the signed-in account, a pull request per task). |
| ↳ [oauth-token-store.md](.archive/intent/github-integration/oauth-token-store.md) | **Archived** | Shipped, then retired with the whole integration on 2026-10-02. The brokered GitHub token: fetched through the identity service, cached per principal, shown in a Settings tab. |
| ↳ [repo-selection.md](.archive/intent/github-integration/repo-selection.md) | **Archived** | Retired: the repository list and picker were built and removed one day later. A pull request's repository is derived from the task's git origin. |
| ↳ [read-surface.md](.archive/intent/github-integration/read-surface.md) | **Archived** | Retired: PR and issue lists and detail were built and removed. What remains is one open-PR lookup per task and the shared API transport; issues have no replacement. |
| ↳ [pull-request.md](.archive/intent/github-integration/pull-request.md) | **Archived** | Retired 2026-10-02. Create, state and comment on a task's pull request had shipped; pushing the task branch, a generated title and body, and merged and closed states had not. |
| ↳ [cloud-remote-fix.md](.archive/intent/github-integration/cloud-remote-fix.md) | **Archived** | Retired 2026-10-02. Running an agent on a repository outside the platform's git host waits for a platform connector. |
| [task-revert.md](intent/task-revert.md) | Drafted | Not built. One-action revert of a done task's whole merged range (`BaseCommitHashes..CommitHashes`) per repository, in a temporary worktree fast-forwarded into the default branch, with an agent for conflicts, plus retry, cancel, events and usage. |
| [intent-commits.md](.archive/intent/intent-commits.md) | Complete | Task, planning, and explorer paths all auto-commit with attribution trailers and undo via `git revert`. |


Task revert is unbuilt and independent. Intent-commits is fully realized.

---

## Ordering Rationale

**Identity / platform convergence:**
- Auth-by-default and the latere-ui console shell have shipped; [auth-by-default.md](.archive/identity/auth-by-default.md) is archived as the system of record. Further console work lands by bumping the `latere-ui` pin.
- Multi-user collaboration is stale on purpose: its tenant model, its authorization mechanism and its presence design are all overtaken, and its lead child (rbac-matrix) is archived. It is refreshed when a hosted board is decided, against organization roles.
- Remote control is designed on the coordination connection and unbuilt; it follows presence and the metadata projection there.

**Within local product:**
- Spec coordination is complete (document model, planning UX, archival, chat-first mode, planning threads, and the state control plane / drift detection all shipped; the drift pipeline's agent-backed tester is wired but gated behind `WALLFACER_DRIFT_TESTER`, off by default).
- Editor tabs (inline-file-panel), inline-diff-feedback, test-criteria, chat-model-transparency, static-artifacts and the dockable terminal shipped.
- Five feature specs (task-prompt-attachments, scoped-command-registry, host-mounts, live-serve, terminal-ui) and one refactor spec (internal-consolidation) are designed, checked against the code on 2026-10-02, and unbuilt. None is scheduled; each is dispatchable after validation.
- The agent graph is being retired. The unified page shipped, the audit found that only the built-in turn loop carries the full guarantees, and the maintainer chose removal over completion.

**Within cloud platform:**
- [latere-integration.md](cloud/latere-integration.md) is the umbrella; read it first.
- Axis A continues on the shipped connection: presence, then the metadata projection, then remote control.
- The hosted executor is the only Latere remote executor. It builds on the shipped `driveToposRun` seam, and its first end-to-end run waits on the issuer letting wallfacer's sign-in client mint a token for `api.latere.ai`.
- The hosted board waits on a product decision and on the repository question in its spec.

**Cross-track:**
- Agent and harness abstraction reduce duplication before either track adds new agent roles.
- Sandbox runtime (scheduling, isolation, hardening) is the Latere platform's Environments capability. Wallfacer does not call it; a hosted agent session opens its own workload.
- The only hard cross-track dependency: the cloud integration track requires authentication (shipped).

---

## Archive

System of record for completed work. Stable, not under active development. Included for reference and dependency context only.

### Foundations

Abstraction interfaces that all tracks build on. All seven are shipped and stable.

| Spec | Delivers |
|------|----------|
| [sandbox-backends.md](.archive/foundations/sandbox-backends.md) | `sandbox.Backend` / `sandbox.Handle` + `LocalBackend` (since superseded by host-only `internal/executor`) |
| [storage-backends.md](.archive/foundations/storage-backends.md) | `StorageBackend` + `FilesystemBackend`; cloud backends (PG, S3) deferred to cloud track |
| [multi-workspace-groups.md](.archive/foundations/multi-workspace-groups.md) | Multi-store manager, runtime workspace switching |
| [container-reuse.md](.archive/foundations/container-reuse.md) | Per-task worker containers via `podman exec` (since superseded by host execution) |
| [file-explorer.md](.archive/foundations/file-explorer.md) | Browse + edit workspace files in the web UI |
| [host-terminal.md](.archive/foundations/host-terminal.md) | Interactive shell in the web UI (WebSocket + PTY) |
| [windows-support.md](.archive/foundations/windows-support.md) | Tier 2 Windows host support |

### Identity: completed

| Spec | Delivers |
|------|----------|
| [auth-by-default.md](.archive/identity/auth-by-default.md) | Zero-config browser sign-in in `wallfacer run` (secret-less public client via `resolveAuthConfig`, silent-available first run, anonymous still first-class), `authkit.Identity` on the principal path, headless RFC 8628 device-code login, and latere-ui console-shell adoption (`AccountMenu`, org switcher, `Sidebar`) via thin wrappers. Adoption spec; further console work lands by bumping the `latere-ui` pin. |

### Local: completed

| Spec | Delivers |
|------|----------|
| [provider-secret-store.md](.archive/local/provider-secret-store.md) | Provider credentials in the system keyring, explicit migration, safe temporary tests, and launch-time resolution without plaintext fallback. |
| [task-commit-history.md](.archive/local/task-commit-history.md) | Durable commit metadata and patches across feedback turns, retries, native execution, and worktree cleanup, with a live Changes list. |
| [desktop-app.md](.archive/local/desktop-app.md) | Wails native wrapper, archived, code removed 2026-06-14 |
| [terminal-sessions.md](.archive/local/terminal-sessions.md) | Multiple concurrent terminal sessions with tab bar |
| [terminal-container-exec.md](.archive/local/terminal-container-exec.md) | Attach to running task containers from the terminal panel |
| [oauth-token-setup.md](.archive/local/oauth-token-setup.md) | Browser-based OAuth sign-in for Claude and Codex credentials |
| [pixel-agents.md](.archive/local/pixel-agents.md) | Pixel art office view, animated characters representing task agents |
| [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md) | Converged the vanilla-JS `ui/` board and the Vue `frontend/` site into one Vue 3 + TypeScript SPA; legacy `ui/` and its build/CI pipeline removed, single embedded `frontend/dist` served by the Go server. Superseded typescript-migration and typed-dom-hooks. |
| [deferred-chat-creation.md](.archive/local/deferred-chat-creation.md) | A chat is created and named when its first message is sent, so "New chat" leaves no empty session behind |
| [review-supersede-test.md](.archive/local/review-supersede-test.md) | When review is enabled it takes the place of the test agent for tasks it can review; other tasks keep the test agent |
| [review-trajectory-streaming.md](.archive/local/review-trajectory-streaming.md) | The rounds of a running review, streamed into the task's Verification tab |
| [validation-barrier.md](.archive/local/validation-barrier.md) | Acceptance criteria stored on a task and given to the test agent. Shipped as the `criteria` field |

### Local: archived (superseded or dropped)

Specs that were never implemented and whose designs target architecture since removed (the vanilla-JS `ui/` frontend, the per-task container model, the Goal field). The still-wanted features were re-specced against the current Vue + host-backend architecture; the dropped one has no replacement.

| Spec | Why archived |
|------|--------------|
| [file-attachments.md](.archive/local/file-attachments.md) | Built on `ui/js/tasks.js` and container `-v` mounts (both removed). Replaced by [task-prompt-attachments.md](local/task-prompt-attachments.md). |
| [file-panel-viewer.md](.archive/local/file-panel-viewer.md) | Built on `ui/js/explorer.js` (removed). Replaced by [inline-file-panel.md](.archive/local/inline-file-panel.md). |
| [diff-review-comments.md](.archive/local/diff-review-comments.md) | Vue-targeted redraft of the diff-comment feature. Folded back into the revived [inline-diff-feedback.md](.archive/local/inline-diff-feedback.md), which adds login-gating and owns the key-bug fix. |
| [spatial-canvas.md](.archive/local/spatial-canvas.md) | Exploratory infinite-canvas view targeting `ui/js/` (removed). No replacement specced. |
| [typescript-migration.md](.archive/local/typescript-migration.md) | Typed the vanilla-JS `ui/` sources (removed). Replaced by [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md). |
| [typed-dom-hooks.md](.archive/local/typed-dom-hooks.md) | Typed element lookups for the vanilla-JS `ui/` (removed). Replaced by [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md). |

### Cloud: archived

Wallfacer build/deploy and infrastructure specs that are no longer active. Most propose infrastructure or a per-service integration that the Latere platform now owns (replaced by the integration track, [latere-integration.md](cloud/latere-integration.md)); one is a dropped deploy migration. Retained for context.

| Spec | Why archived |
|------|--------------|
| [multi-tenant.md](.archive/cloud/multi-tenant.md) | Control plane, per-user instance provisioning, routing, and hibernation are the Latere platform's (sandbox runtime and infrastructure); org/team scoping is Identity's. Wallfacer builds none of it. |
| [billing-idempotency.md](.archive/cloud/billing-idempotency.md) | Charge mechanics and idempotency are the Latere platform's billing. Closed 2026-10-02: wallfacer has no billing surface, planned or optional; the read-only subscription view this row once held open is dropped. Wallfacer shows cost as a figure on a task and nothing else. |
| [cella-runtime.md](.archive/cloud/latere-integration/cella-runtime.md) | Archived 2026-10-02. A `CellaBackend` creating sandboxes at a standalone sandbox host (`--executor cella`). In cloud mode wallfacer is a client of the platform's Agents capability only; the session opens its own workload. Replaced by [topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md). |
| [shared-cella-client.md](.archive/cloud/latere-integration/shared-cella-client.md) | Archived 2026-10-02. A sandbox wire client shared by `CellaBackend` and the agent runtime. No wallfacer caller remains; the sandbox project publishes its own Go client. |
| [tenant-filesystem.md](.archive/cloud/tenant-filesystem.md) | Archived 2026-10-02. Worktree staging through `fs.latere.ai`'s Workspace API. The file plane was withdrawn; a hosted session clones and pushes with git, so nothing is staged. |
| [tenant-api.md](.archive/cloud/tenant-api.md) | Archived 2026-10-02. A versioned external API with a wallfacer-issued key per tenant. The platform has one key for every capability and wallfacer keeps no key store; starting and following work from a script is the Agents API. Its keep-or-archive question stayed open from June. |
| [local-build-deploy.md](.archive/cloud/local-build-deploy.md) | Local `make release` / `make deploy` for the wallfacerd server image. Implemented then deliberately reverted in favor of GitHub Actions (`0ba7b225`). |
