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
and unbuilt, or built in part, and the row says which; it does not mean
scheduled. `Stale` means that premises of the design do not fit the code, and
the spec says which.

In a route, `…` stands for the address of a workspace,
`/api/o/{org}/w/{workspace}`, so `…/tasks` is its tasks.

## Status Quo

What has shipped vs what remains. ✅ = complete, ◐ = in progress, ○ = not started, ◌ = dormant (partly shipped, remainder gated), ⊘ = archived.

```
Foundations - 7/7 complete (see Archive)

Identity - sign-in and isolation shipped; collaboration waits on a hosted board
  ✅ Authentication                ✅ Auth by Default + Console
  ✅ Local Device-Code Sign-In (UI re-home)
  ✅ Local Per-Account/Org Isolation (signed-in scopes projects/tasks)
  ※ Multi-User Collaboration (stale; waits on a hosted board)
  ○ Remote Control (→ cloud plane)  ○ Third-Party OIDC (vague)
  ⊘ RBAC Matrix (built on permissions in tokens, which have none)

Spec Coordination - complete (its own track; spec tree, planning, dispatch)
  ✅ Document Model                ✅ Spec Archival
  ✅ Planning UX                   ✅ Chat-First Mode
  ✅ Planning Chat Threads         ✅ Spec State Control Plane

Local Product - shipped work, 4 designed and 1 vague
  ⊘ Desktop App (code removed)     ✅ Terminal Sessions
  ⊘ Container Exec (no containers) ✅ OAuth Token Setup
  ⊘ Pixel Agent Avatars (removed)  ✅ Routine Tasks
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
  ✅ Files and Pictures for a Task ✅ Preview of a Change (Live Serve)
  ✅ Backup and Restore            ✅ Budgets (known to the agent, stop nothing)

  Agent graph (in use)
    ✅ Topos Runtime Integration M1-M5  ✅ Topos Live Agent Events
    ✅ Unified Agent Graph UI (one page; Agents and Flows pages deleted)
    ⊘ Workflows Graph UX (its page was deleted)
    ⊘ Agent Graph E2E Design (withdrawn)
    ✅ First Run (it begins with a chat; tasks out of an answer)

  Designed, not scheduled (Internal Consolidation is built in part)
    ○ Commands in Tasks            ○ Host Path References
    ○ Terminal UI (TUI mode)       ◐ Internal Consolidation

  ⊘ superseded by the Vue/host rewrite: File Attachments,
    File Panel Viewer, Inline Diff Feedback (old), Spatial Canvas

Shared Design
  ✅ Agent Abstraction             ✅ Host Exec Mode
  ✅ Host as Only Backend          ✅ Harness Abstraction (5 command line harnesses)
  ⊘ Token & Cost Optimization      ⊘ Extensible Prompts
  ✅ Agent Session Vocabulary      ⊘ Overlay Snapshots (obsolete under host exec)
  ○ A Person Chooses a Model (no screen names the program that runs it)
  ○ Sessions That Spawn and Fork (vague; decides what a hosted board hosts)
  ⊘ Platform-Native Wallfacer, Retire Agent Fleets, Topos as the Only Harness
    (decided in October 2026 and dropped in December)
  ✅ Visual Identity Rebrand (tokens · animated site · docs rewrite)
  ✅ Selectable Color Themes (clay default + 5 palettes, Appearance tab)
  ✅ Spec Workflow Plugin (spec@latere-ai; no copy in this repository)
  ✅ Console Redesign (how the console looks and what every screen promises)
  ○ Comments on Any Artifact (sent to an agent; three systems become one)
  ○ Organizations, Workspaces, Projects and Roles (one model, open for the maintainer's word)
  ✅ Messages Between Tasks (for every harness; faster adapters are left for later)

Cloud Platform - two axes over one Latere platform (api.latere.ai)
  ✅ Local Edge and Server (sign-in, organizations and joined computers)
    ✅ The Board of a Team (looking, and writing to each other about a task)
    ✅ One Board for a Team (shared, with a reporter and an owner for each task)
    ✅ Proof of Access for the Comments on Specs (as the boards have it)
    ○ Running a Server (one that stands by, and a backup)
  ✅ Governing (what an organization requires, and a record of who accepted what)
  ○ Latere Platform Integration (umbrella; one client of the Agents capability)
  Axis A: Coordination plane (Cloud v1, lead; local stays source of truth)
    ◐ Coordination Plane (anchor)  ◐ Connection (built) + Presence (not)
    ○ Metadata Projection          ✅ Spec Comments
    ○ Remote Control (see Identity) ◐ Data Boundary (switch built)
  Axis B: Remote execution (Cloud v2+, demand-gated)
    ○ Hosted Agents Executor (a task runs as a platform agent session)
    ※ Hosted Board Deployment (stale; `wallfacer run` has no cloud mode)
  archived: Multi-Tenant, Billing Idempotency, Cella Runtime, Shared Cella
    Client, Tenant Filesystem, Tenant API (the platform owns the concern);
    Claude Managed Agents, Antigravity (third-party executors, outdated)

Git Workflow - local git, and GitHub as a place to land
  ✅ Intent-Driven Commits              ✅ Take Back the Work of a Task
  ✅ Landing Queue (merge in order, on this computer or the remote)
  ✅ Shipping (how work lands and is released, for each workspace; one page)
  ✅ GitHub (pull requests, merge queue, build status, reviews)
  ✅ Production (errors after a release, with their release and their task)
  ✅ Issues (a task starts from one of GitHub or Linear, closed when it lands)
  ○ Reviews (an agent reads a pull request of others, a person posts the review)
  ⊘ GitHub Integration, Brokered Token, Pull Requests on Tasks,
    Repo Selection, Read Surface, Cloud Remote Fix

Before the Prompt - what comes before a task, and leads to one
  ✅ Schedule (calendars, own events, routines, what happens at an event)
  ✅ Notes (typed, pasted or recorded; written up, with proposals)
```

In October 2026 it was decided to remove fleets and to run every agent on Topos. In December
both were dropped: agents and fleets stay, and several programs may run agents, as long as they
share one base and [no screen asks a person about them](shared/models-not-programs.md). What each
spec had found out is in the archive.

Spec Coordination and Foundations are complete. In Cloud Platform, the
coordination connection and spec comments are built; the rest is drafted and
waits for demand.

---

## Identity

Everything about principals, sessions, delegation, and what data crosses the machine boundary. Authentication is the anchor; the rest build on the principal context it establishes. `wallfacer run` offers a sign-in only where one is set up, and the server takes any provider ([local-edge-and-server](cloud/local-edge-and-server.md)); remaining work is remote control, and other providers for `wallfacer run` itself.

| Spec | Status | Delivers |
|------|--------|----------|
| [local-account-isolation.md](.archive/identity/local-account-isolation.md) | **Complete** | A signed-in `wallfacer run` shows the workspaces and tasks of the active account or organization. Records without an owner stay visible in the personal account. |
| [local-device-signin.md](.archive/identity/local-device-signin.md) | **Complete** | Sign-in on a local instance with a code that the person confirms in a browser (RFC 8628), offered in the account menu. |
| [authentication.md](.archive/identity/authentication.md) | **Complete** | Sign-in through latere.ai (OpenID Connect), sessions, checked tokens, and the person and organization behind each request. |
| [multi-user-collaboration.md](identity/multi-user-collaboration.md) | Stale | Members of one organization on one board, with names on what they did, roles, an audit log and private chats. The fields for who did what exist; the rest is unbuilt, three of its premises do not fit the code, and a refresh waits on whether a hosted board ships. |
| ↳ [rbac-matrix.md](.archive/identity/multi-user-collaboration/rbac-matrix.md) | **Archived** | Three roles mapped onto permissions in the token. Archived because identities carry roles in an organization (`owner`, `admin`, `member`) and no such permissions; the matrix in the parent spec is to be written against those roles. |
| [third-party-oidc.md](identity/third-party-oidc.md) | Vague | Sign-in to a self-hosted instance through another identity provider, such as Keycloak, Entra ID or Okta. An idea with open questions; what needs latere.ai, such as shared comments, would not work under such a provider. |
| [remote-control.md](identity/remote-control.md) | Drafted | Watching and operating one's own local instances from latere.ai or a phone, over the connection that the [coordination plane](cloud/latere-integration/coordination-plane.md) has. Unbuilt. |
| [agent-token-exchange.md](.archive/identity/agent-token-exchange.md) | **Archived** | A token of its own for each task, to call latere.ai services for the person who started it. Archived because the sign-in service no longer issues such tokens; a task that calls a service uses the person's own token. |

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

Multi-user collaboration is the gate for cloud *team* hosting (org-scoped shared boards).

---

## Spec Coordination

Recursive spec tree model, planning UX, dispatch workflow, and lifecycle automation. The whole tree is archived under `specs/.archive/local/spec-coordination/`. All four subtrees are implemented, including the drift pipeline's agent-backed tester (gated behind `WALLFACER_DRIFT_TESTER`, off by default).

| Spec | Status | Delivers |
|------|--------|----------|
| [spec-coordination.md](.archive/local/spec-coordination/spec-coordination.md) | **Complete** | Umbrella: specs as a tree, handing them to the board as tasks, and keeping their state. All parts are built, except the two named in the spec as left over. |
| ↳ [spec-document-model.md](.archive/local/spec-coordination/spec-coordination/spec-document-model.md) | **Complete** | The header of a spec, the tree read from the folders, the dependencies between specs, their states, and the checks over all of them. |
| ↳ [spec-archival.md](.archive/local/spec-coordination/spec-coordination/spec-archival.md) | **Complete** | The state `archived`: hidden at first, read-only, and left out of progress and checks. Archiving takes the specs below along and can be undone. |
| ↳ [spec-planning-ux.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux.md) | **Complete** | Reading specs beside a chat that changes them, handing them to the board, undo, and the cost of the chat. |
| ↳↳ [chat-first-mode.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/chat-first-mode.md) | **Complete** | The page is named Plan, starts as a chat while there are no specs, and `/create` writes the first one. |
| ↳↳ [planning-chat-threads.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/planning-chat-threads.md) | **Complete** | Several chats beside each other, each with its own session and history, a name, an archive, and an undo that concerns only that chat. |
| ↳↳ [dedicated-chat-ui.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/dedicated-chat-ui.md) | **Complete** | A page for chats and a chat window over the other pages, both on the same conversations. |
| ↳↳ [session-persistence.md](.archive/local/spec-coordination/spec-coordination/spec-planning-ux/planning-chat-agent/session-persistence.md) | **Archived** | Going on with a chat in full after its session is lost. Not built: the agent gets a shortened history instead. |
| ↳ [spec-state-control-plane.md](.archive/local/spec-coordination/spec-coordination/spec-state-control-plane.md) | **Complete** | The server changes the state of a spec and checks each step, tells which specs may be out of date, and can compare a finished task with its spec. That comparison by an agent is off unless `WALLFACER_DRIFT_TESTER` is set. |

---

## Local Product

Desktop experience and developer workflow improvements. No cloud dependency. Ships value to single-user deployments.

| Spec | Status | Delivers |
|------|--------|----------|
| [chat-model-transparency.md](.archive/local/chat-model-transparency.md) | **Complete** | The chat shows which model answered, and a task records the model that ran. Only Claude reports it. |
| [task-prompt-attachments.md](local/task-prompt-attachments.md) | **Complete** | Files and pictures that a person gives with a task, a message or a chat: kept with the task, never in its working copy, and named in the prompt. |
| [inline-file-panel.md](.archive/local/inline-file-panel.md) | Complete | Files open as tabs above the board, in an editor with a preview tab. |
| [inline-diff-feedback.md](.archive/local/inline-diff-feedback.md) | **Complete** | Comments on lines of a task's changes, sent to the agent as one feedback message. |
| [map-mission-control.md](.archive/local/map-mission-control.md) | **Complete** | The map of specs and tasks as one graph from the server (`GET …/graph`), with actions on its nodes. |
| [mission-control.md](.archive/local/mission-control.md) | **Complete** | The map became Mission Control (`/mission`): every step of a spec can be taken from the graph, and running tasks move on it. |
| [workspace-model.md](.archive/local/workspace-model.md) | **Complete** | A workspace has an id of its own and a list of folders that can change, and belongs to a person or an organization. Its data stays in place when the folders change. |
| [dockable-panel-workspace.md](.archive/local/dockable-panel-workspace.md) | **Complete** | The terminal can be docked at any edge, by its buttons or by dragging, and can fill the page; the arrangement is remembered. |
| [test-criteria.md](.archive/local/test-criteria.md) | **Complete** | What has to hold for a task to be good, written by the person who makes it and given to its test and its review. |
| [static-artifacts.md](.archive/local/static-artifacts.md) | **Complete** | HTML files in the folder `artifacts/` of a workspace are listed and shown at `/artifacts`. The smaller relative of [live-serve](local/live-serve.md); serving them from the same address is fine on one's own machine and has to change before a hosted board does it. |
| [review-adversarial-verification.md](.archive/local/review-adversarial-verification.md) | **Complete** | After a run, agents look for faults in the result and the agent that wrote it answers, for a limited number of rounds. Off by default. |
| [visual-verification.md](.archive/local/visual-verification.md) | **Complete** | Browser checks of every screen (`frontend/scripts/ui-shots/`, `make ui-test`) against rules instead of pictures. Runs in CI. |
| [unified-transcript-rendering.md](.archive/local/unified-transcript-rendering.md) | **Complete** | The Activity tab shows the output of every harness as readable steps, with the raw output one press away. |
| [internal-consolidation.md](local/internal-consolidation.md) | Drafted | Refactors that change no behavior: one place each for logic that was copied. More than half of what it asks for is in the code; the spec says under each item what is left. |
| [commands-in-tasks.md](local/commands-in-tasks.md) | Complete | `/` in the field of a task puts a text into it that people write often, which the person then changes. |
| [budgets.md](local/budgets.md) | Complete | What a task may take is told to its agent, which can look at any time how much is used. Nothing is stopped by it, and no organization limits money. |
| [host-mounts.md](local/host-mounts.md) | Drafted | Paths on the machine that a task may read, named in its first prompt. Nothing is copied, and read-only is a request to the agent. Unbuilt. |
| [live-serve.md](local/live-serve.md) | **Complete** | A preview starts the app from the working copy of a task and shows it beside the changes. Several run at once, each on a port of its own; the programs are a choice of the workspace, proposed from what the repository says. |
| [agent-resource-governance.md](.archive/local/agent-resource-governance.md) | **Complete** | Agents run at low priority, their number can be limited (`WALLFACER_MAX_AGENTS`), and the cost of a review is bounded in Settings, so that tests and reviews leave the machine usable. |
| [backup.md](local/backup.md) | **Complete** | One file with everything that cannot be made again, by command, by a button or once a day, without keys unless one asks for them. A restore replaces only what a backup holds and deletes nothing. |
| [terminal-ui.md](local/terminal-ui.md) | Drafted | The board, the logs and the steps of a task in a terminal program over the same HTTP API. Unbuilt. |
| [archive-active-task-guard.md](.archive/local/archive-active-task-guard.md) | **Complete** | A spec cannot be archived while its task is active. A task that has ended, or is gone, does not stand in the way. |
| [excalidraw-whiteboard.md](.archive/local/excalidraw-whiteboard.md) | **Complete** | A page to draw on, one drawing for each workspace, kept by the server. Excalidraw is loaded only when the page is opened. |
| [free-form-specs.md](.archive/local/free-form-specs.md) | **Complete** | Markdown files without a header are shown in Plan, read-only, with an offer to add the header. |
| [refinement-into-plan.md](.archive/local/refinement-into-plan.md) | **Complete** | The prompt of a task is improved in a chat on Plan; the separate refinement step is gone. Each change is an event of the task and can be undone. |
| [backend-redundancy-cleanup.md](.archive/local/backend-redundancy-cleanup.md) | **Complete** | Umbrella for cleanups of the server after June 2026: routes for single verbs were joined, and the feature that proposed ideas was removed. |
| [rebrand-module-path.md](.archive/local/rebrand-module-path.md) | **Complete** | The Go module path is `latere.ai/x/wallfacer`, where it had been `changkun.de/x/wallfacer`. |
| [routine-tasks.md](.archive/local/routine-tasks.md) | **Complete** | Tasks that start again and again on a schedule. A routine is made once, and each run is a new task on the board. |
| [agents-and-flows.md](.archive/local/agents-and-flows.md) | **Complete** | Agents and the order in which they work became things that a user can make and choose for a task. Their page is now the one of [unified-agent-graph-ui](.archive/local/unified-agent-graph-ui.md). |
| [topos-runtime-integration.md](.archive/local/topos-runtime-integration.md) | **Complete** | The Topos agent runtime embedded in the server: tasks can run inside it, with the course of the run recorded and shown. The version in use is older than the rebuilt Topos; moving to that is described in [an archived spec](.archive/shared/topos-native-harness.md). |
| [topos-live-agent-events.md](.archive/local/topos-live-agent-events.md) | **Complete** | What the agents of a Topos run say and do appears on the task's timeline while the run goes on. |
| [unified-agent-graph-ui.md](.archive/local/unified-agent-graph-ui.md) | **Complete** | One page, `/agent-graph`, for agents and fleets, in place of two. A fleet is a group of agents that work on a task, and a run can be looked at on its drawing. |
| [agent-graph-e2e-design.md](.archive/local/agent-graph-e2e-design.md) | **Archived** | Withdrawn with the decision to retire fleets. It records how the four ways to run a task worked on 2026-10-02, and what the removal is based on. |
| [workflows-graph-ux.md](.archive/local/workflows-graph-ux.md) | **Archived** | Drew a flow as a picture that could only be looked at. Archived when the page of agents and fleets took its place. |
| [remove-idea-agent-subsystem.md](.archive/local/remove-idea-agent-subsystem.md) | **Complete** | Removed the agent that proposed ideas for tasks, on the server and in the console. |
| [first-run-onboarding.md](local/first-run-onboarding.md) | Complete | A new person comes to a chat that knows their project: it offers up to four things to begin with, and an answer can propose tasks that one press starts. |
| [agents-and-flows/refinements.md](.archive/local/agents-and-flows/refinements.md) | **Archived** | Follow-ups to agents and flows: the look of the page, own instructions for an agent, and the guide [`docs/guide/agent-graph.md`](../docs/guide/agent-graph.md). |

Archived local specs (superseded or dropped) are listed in the [Archive](#local-archived-superseded-or-dropped) section below.

### Local product dependencies

```mermaid
graph LR
  FE[File Explorer ✅] --> SC[Spec Coordination ✅]
  FE --> TPA[Task Prompt Attachments ✅]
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
  style SC fill:#d4edda,stroke:#28a745
```

---

## Shared Design

Specs that serve both tracks. These define interfaces and behaviors that local product and cloud platform both depend on.

| Spec | Status | Serves | Delivers |
|------|--------|--------|----------|
| [agent-abstraction.md](.archive/shared/agent-abstraction.md) | **Complete** | Both | One description and one way to start for every agent that the runner uses: the work itself, tests, titles, commit messages and summaries. |
| [host-exec-mode.md](.archive/shared/host-exec-mode.md) | **Complete** | Local | Agents are started as programs on the machine, without an image or a container. |
| [host-default.md](.archive/shared/host-default.md) | **Complete** | Local | Starting agents on the machine became the only way on a local instance; containers, their images and their settings were removed. |
| [harness-abstraction.md](.archive/shared/harness-abstraction.md) | **Complete** | Both | One Go interface for every harness (`internal/harness/`), so that the runner does not ask which program it starts. Claude, Codex, Cursor, OpenCode and Pi are built on it. |
| ↳ [harness-abstraction/interface.md](.archive/shared/harness-abstraction/interface.md) | **Complete** | Both | The interface itself, its types, the list of harnesses, and a stand-in for tests. |
| ↳ [harness-abstraction/claude-and-codex-migration.md](.archive/shared/harness-abstraction/claude-and-codex-migration.md) | **Complete** | Both | Claude and Codex as the first two harnesses: their arguments and the reading of their output moved behind the interface. |
| ↳ [harness-abstraction/cursor.md](.archive/shared/harness-abstraction/cursor.md) | **Complete** | Both | Cursor (`cursor-agent`) as a harness, with sign-in, settings and docs. |
| ↳ [harness-abstraction/opencode.md](.archive/shared/harness-abstraction/opencode.md) | **Complete** | Both | OpenCode (`opencode run`) as a harness, which signs in to model providers by itself. |
| ↳ [harness-abstraction/pi.md](.archive/shared/harness-abstraction/pi.md) | **Complete** | Both | Pi as a harness, with settings and docs. |
| [token-cost-optimization.md](.archive/shared/token-cost-optimization.md) | **Archived** | Both | Ways to spend fewer tokens: cache figures, checks of resumed sessions, shorter shell output. Archived: the cost figures exist, and the rest depends on caching that Wallfacer does not control. |
| [extensible-prompts.md](.archive/shared/extensible-prompts.md) | **Archived** | Both | Prompts that a user can add as files. Archived: agents described by a document took over that role, and the prompts in `internal/prompts/` stay part of the program. |
| [agent-session-vocabulary.md](.archive/shared/agent-session-vocabulary.md) | **Complete** | Both | One name, agent session, for the chat in code and routes (`internal/agentsession/`, `…/agent/*`), where it had been called planning. The git trailer `Plan-Round:` keeps its name. |
| [overlay-snapshots.md](.archive/shared/overlay-snapshots.md) | **Archived** | Both | Faster starts of task containers. Archived because agents run on the host, without containers. |
| [models-not-programs.md](shared/models-not-programs.md) | **Complete** | Both | A person chooses a model, and Wallfacer the program that runs it. One field in place of two, accounts in place of harnesses in Settings, and one base under all programs, with a test that holds each to it. |
| [sessions-that-spawn-and-fork.md](shared/sessions-that-spawn-and-fork.md) | Vague | Both | A direction and a list of eight questions: an agent that starts other agents and copies itself while it works, in place of separate tasks on a board. The answers decide what a hosted board would hold. |
| [platform-native.md](.archive/shared/platform-native.md) | **Archived** | Both | The umbrella over the decisions of October 2026: no fleets, one harness, a new look at the board. Dropped before anything was done; the first two are answered by [models-not-programs](shared/models-not-programs.md). |
| ↳ [retire-agent-fleets.md](.archive/shared/platform-native/retire-agent-fleets.md) | **Archived** | Both | Would have removed agents and fleets made by users. Dropped. |
| ↳ [remove-github-integration.md](.archive/shared/platform-native/remove-github-integration.md) | **Archived** | Both | Would have removed the GitHub sign-in, the pull requests on tasks and `internal/github`. Dropped before it began: [GitHub](intent/github.md) is kept and goes deeper. |
| [topos-native-harness.md](.archive/shared/topos-native-harness.md) | **Archived** | Both | Would have moved every agent onto the rebuilt Topos and removed the five command line harnesses. Dropped; what it says about the rebuilt Topos holds for that one adapter. |
| [shared-notes-and-files.md](shared/shared-notes-and-files.md) | Complete | Both | The pictures of a task go to the team with its text, and a note does when its author shares it. |
| [comments-to-agents.md](shared/comments-to-agents.md) | Complete | Both | Comments on lines of a spec, of the changes of a task and of any file go to the agent that is responsible, and it answers each one at its line. One system in place of two. |
| [comments-on-artifacts.md](shared/comments-on-artifacts.md) | Drafted | Both | Adds comments on what is not lines of a file: a page, a drawing, and the console itself. Unbuilt and on hold; two questions are open. |
| [organizations-and-projects.md](shared/organizations-and-projects.md) | Validated | Both | An organization is one team, a workspace is where work lands, a project is one goal with all that is known about it. Two roles, one source for each right. Agents share what is in their project, and write to those of others. |
| [messages-between-tasks.md](shared/messages-between-tasks.md) | Complete | Both | Tasks that see what the others do and write to each other, and a person who can write to a task at any time. It uses only what every harness has. Adapters that bring a message to a harness during a turn are left for later. |
| [visual-identity.md](.archive/shared/visual-identity.md) | **Complete** | Both | Umbrella for a look of the console's own: new colors and type, an animated website, and the docs written anew. |
| ↳ [visual-identity/design-tokens.md](.archive/shared/visual-identity/design-tokens.md) | **Complete** | Both | The colors and typefaces of the new look, as values of the existing tokens. |
| ↳ [visual-identity/marketing-site.md](.archive/shared/visual-identity/marketing-site.md) | **Complete** | Cloud | The website with animated pictures of the board and the agents, still for people who ask for reduced motion. |
| ↳ [visual-identity/theme-system.md](.archive/shared/visual-identity/theme-system.md) | **Complete** | Both | Color palettes to choose from under Settings, Appearance, with clay as the default. |
| ↳ [visual-identity/docs-rewrite.md](.archive/shared/visual-identity/docs-rewrite.md) | **Complete** | Both | The guides and the internal pages written anew from what the program does, with one list that orders them. |
| [spec-workflow-plugin.md](.archive/shared/spec-workflow-plugin.md) | **Complete** | Both | The skills for writing and building specs, published as the plugin `spec` in the marketplace `latere-ai/claude-plugins`. This repository keeps no copy of them. |
| [console-redesign.md](shared/console-redesign.md) | **Complete** | Both | How the console looks, how its code is arranged, and what every screen promises: the parts, the page, loading and errors, layers, readable text. One spec for each screen below. |
| ↳ [console-redesign/tokens-and-primitives.md](shared/console-redesign/tokens-and-primitives.md) | **Complete** | Both | Colors of the default palette and what is derived from them, the limits for contrast, sizes and shadows, and the shared classes in `primitives.css`. |
| ↳ [console-redesign/shell.md](shared/console-redesign/shell.md) | **Complete** | Both | Rail, top bar, search, workspace, layers, requests and docked panels: everything around a page. |
| ↳ [console-redesign/board.md](shared/console-redesign/board.md) | **Complete** | Both | The columns, the card, the filter, the automation switches, and writing a task. |
| ↳ [console-redesign/task-detail.md](shared/console-redesign/task-detail.md) | **Complete** | Both | An open task: what it needs from a person, its activity, changes, verification, history and timeline. |
| ↳ [console-redesign/chat.md](shared/console-redesign/chat.md) | **Complete** | Both | A conversation with an agent, shown on the Chat page, in a window over other pages and on Plan. It says how messages wait for the agent, and how a message is tied to a spec, a task or the workspace. |
| ↳ [console-redesign/plan.md](shared/console-redesign/plan.md) | **Complete** | Both | The list of specs beside the page of one: how a spec is found and addressed, its next step, its comments, and what a narrow window shows. |
| ↳ [console-redesign/settings.md](shared/console-redesign/settings.md) | **Complete** | Both | One page with the tabs Execution, Harness, Appearance, GitHub and About: what each holds, and when a change is saved. |
| ↳ [console-redesign/agent-graph.md](shared/console-redesign/agent-graph.md) | **Complete** | Both | The page of agents and fleets: what a fleet does when a task runs with it, its drawing, and the editors of both. |
| ↳ [console-redesign/panels-and-overlays.md](shared/console-redesign/panels-and-overlays.md) | **Complete** | Both | What lies over a page or stands beside it: dialogs, menus, search, notices, the terminal, the files and the editor. |
| ↳ [console-redesign/text-fields.md](shared/console-redesign/text-fields.md) | Complete | Both | Every field in which Markdown is written shows it styled while it is typed, with a row of tools above the text. The stored text stays the Markdown as typed. |
| ↳ [console-redesign/secondary-screens.md](shared/console-redesign/secondary-screens.md) | **Complete** | Both | Analytics, Routines, Mission Control, Whiteboard, Artifacts and Docs: what each page shows and what can be done there. |
| ↳ [console-redesign/verification-and-docs.md](shared/console-redesign/verification-and-docs.md) | **Complete** | Both | Tests of the source, of components and in a browser; how the pictures and the guide stay true. |

### Why these are shared

**Agent abstraction** refactors `internal/runner/`, the execution engine both tracks use. **Harness abstraction** puts every coding agent behind one interface, so that the runner does not ask which one it starts.

---

## Cloud Platform

Integration track. Latere is one platform: one console (`platform.latere.ai`), one API origin (`https://api.latere.ai/v1/<capability>`), one issuer, one credential. Wallfacer is an application on it. For a run on the platform it calls the **Agents** capability and nothing beneath it: it creates no sandbox, stages no files, and holds no provider key for a remote run. Every seam is config-gated, so Wallfacer works without the platform.

The track has **two axes** (see the umbrella). **Axis A, the coordination plane (Cloud v1, lead)** has signed-in local instances hold one outbound connection to a coordinator (`wallfacer web`, run by the team itself) for presence, remote control, an allow-listed metadata projection, and spec-comment collaboration; local stays source of truth (relay + projection, never mirror). It is wallfacer's own domain and not a platform capability. **Axis B, remote execution (Cloud v2+, demand-gated)** runs a task as a hosted agent session at `/v1/agents`: the task branch is pushed to the platform's git host, the session works on a branch of its own, and wallfacer fetches it back.

Specs for one client per Latere service (sandboxes, files, models, tools, each at its own host) are in the [archive](#cloud-archived): those services are capabilities of the one platform.

| Spec | Status | Delivers |
|------|--------|----------|
| [latere-integration.md](cloud/latere-integration.md) | Drafted | Umbrella: which services of the Latere platform Wallfacer uses and how it signs in to them, in two parts, coordination between instances and runs on the platform. Read it first; the coordination connection is what exists. |
| ↳ [latere-integration/coordination-plane.md](cloud/latere-integration/coordination-plane.md) | Drafted | One connection from each signed-in instance to a coordinator at latere.ai, which passes on and never copies the local data. The connection and spec comments are built; presence, history for a team and remote control are not. |
| ↳↳ [coordination-plane/repo-identity.md](cloud/latere-integration/coordination-plane/repo-identity.md) | Drafted | People work together on a repository, known by host, owner and name, and paths never leave the machine. The name is formed and sent, once the host lets the computer read the repository; a proof that the server can check is unbuilt. |
| ↳↳ [coordination-plane/connection-and-presence.md](cloud/latere-integration/coordination-plane/connection-and-presence.md) | Drafted | The connection, and who of an organization is online on what. The connection is built for a coordinator of one process; presence is not built. |
| ↳↳↳ [connection-and-presence/connection.md](cloud/latere-integration/coordination-plane/connection-and-presence/connection.md) | Drafted | The connection from an instance: when it is opened, what it announces, and how it is kept alive. Built for one coordinator process; several at once are not. |
| ↳↳↳ [connection-and-presence/presence.md](cloud/latere-integration/coordination-plane/connection-and-presence/presence.md) | Drafted | Who is online in an organization, and what they look at, gathered over all instances. Unbuilt. |
| ↳↳ [coordination-plane/metadata-projection.md](cloud/latere-integration/coordination-plane/metadata-projection.md) | Drafted | A copy of chosen fields of tasks at latere.ai, for history and usage of a team; prompts and code are never among them. Unbuilt. |
| ↳↳ [coordination-plane/spec-comments.md](.archive/cloud/latere-integration/coordination-plane/spec-comments.md) | Complete | Comments on the lines of a spec, shared through latere.ai as they are written and tied to the text they are about. |
| ↳↳ [coordination-plane/postgres-store.md](.archive/cloud/latere-integration/coordination-plane/postgres-store.md) | **Complete** | One database connection pool and numbered migrations for everything the coordinator stores. |
| ↳ [latere-integration/topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md) | Drafted | A task that the person sends to the Latere platform runs there as an agent session; its events appear on the task, and its branch is fetched back. Unbuilt. |
| [claude-managed-agents.md](.archive/cloud/claude-managed-agents.md) | **Archived** | Sending a task to Anthropic's Managed Agents API. Archived because a run on another machine is to go to the Latere platform only. |
| [antigravity.md](.archive/cloud/antigravity.md) | **Archived** | Sending a task to Google's Antigravity Interactions API. Archived for the same reason. |
| [cloud-infrastructure.md](cloud/cloud-infrastructure.md) | Stale | The board itself hosted on the platform, with every agent running there too. Unbuilt. It takes the cloud mode of `wallfacer run` as the server, which is gone; whether a board is hosted at all is undecided. |
| [local-edge-and-server.md](cloud/local-edge-and-server.md) | Complete | One core with two parts around it: the edge, which runs agents on the code of one person, and the server, where a team meets. Sign-in through any provider, and organizations of wallfacer itself. Each workspace has a board and an address, and computers join a server. |
| ↳ [local-edge-and-server/team-board.md](cloud/local-edge-and-server/team-board.md) | Complete | One page on the server that shows what the members of an organization work on, live from their computers and kept nowhere else, and on which they write to each other about it. Only who can read the code sees it. |
| ↳ [local-edge-and-server/shared-board.md](cloud/local-edge-and-server/shared-board.md) | Complete | A team works on one board. A task has a reporter and an owner, whose computer runs it. The text is on the server; code and output are not. Who cannot read a repository sees nothing that is about it. |
| ↳ [local-edge-and-server/comment-keys.md](cloud/local-edge-and-server/comment-keys.md) | Complete | A key in the repository proves that somebody can read it, also for the comments on specs. Each thread is bound to the key that its author showed. |
| ↳ [local-edge-and-server/running-a-server.md](cloud/local-edge-and-server/running-a-server.md) | Complete | A second process of the server stands by and takes over when the first is gone or an update starts. The server writes all it keeps into a file, by command or once a day. |
| [governing.md](cloud/governing.md) | Complete | What an organization requires of the work in its repositories, in seven sentences, with what the host holds and what only Wallfacer does. Each landing says in its commit who accepted it and what was checked. Owners see what each member spends. |
| [data-boundary-enforcement.md](cloud/data-boundary-enforcement.md) | Drafted | What may leave the machine: what the coordination connection carries, and hosted runs. The switch for the connection is built; the tests are not. |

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

Signing in is optional in every mode on one's own machine (see [auth-by-default.md](.archive/identity/auth-by-default.md)):

1. **Local anonymous (today):** runs on the user's machine, no auth. Filesystem storage, host execution.
2. **Local authenticated (default-available):** same binary, signed in to latere.ai via the public client. Records belong to the account, and spec comments are shared through latere.ai; code and execution stay local.
3. **Hosted execution (Phase 3+, gated by demand):** a task the user sets to `hosted` runs as an agent session on the Latere platform ([topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md)). The repository travels by git; the session's workload, credentials, model access and budget are the platform's.
4. **Hosted board (undecided):** the board itself running as a hosted workload, with hosted execution only ([cloud-infrastructure.md](cloud/cloud-infrastructure.md)).

Why no wallfacer-owned sandbox or control plane? The platform composes sandbox lifetime, credential injection, repository delivery and budgets into one session. A second composition in wallfacer would need the same guarantees and a second audit trail.

---

## Git Workflow

Git workflow on tasks. It is local git: every surface (tasks, planning rounds, spec transitions, explorer edits) commits with trailers and can be taken back, and pushing a branch uses the user's own git credentials. GitHub has a connection of its own, and work can land through pull requests. [shipping.md](intent/shipping.md) and [github.md](intent/github.md) describe it; the specs of what came before are archived.

| Spec | Status | Delivers |
|------|--------|----------|
| [github-integration.md](.archive/intent/github-integration.md) | **Archived** | Umbrella for GitHub on a task: a token from the signed-in account and a pull request for each task. The pull request of a task is in the code; the connection was replaced by the one of [github.md](intent/github.md). |
| ↳ [oauth-token-store.md](.archive/intent/github-integration/oauth-token-store.md) | **Archived** | The GitHub token, fetched through the sign-in service and shown under Settings. Was built, and replaced by the connection of [github.md](intent/github.md). |
| ↳ [repo-selection.md](.archive/intent/github-integration/repo-selection.md) | **Archived** | A list of repositories to choose from. Removed: the repository of a pull request follows from the task's git remote. |
| ↳ [read-surface.md](.archive/intent/github-integration/read-surface.md) | **Archived** | Lists of pull requests and issues. They were built and removed; the pull requests of the tasks on the board are looked up. |
| ↳ [pull-request.md](.archive/intent/github-integration/pull-request.md) | **Archived** | Creating a task's pull request, its state, and comments on it. Built and in the code. Pushing the branch came with [github.md](intent/github.md). |
| ↳ [cloud-remote-fix.md](.archive/intent/github-integration/cloud-remote-fix.md) | **Archived** | An agent on the platform working on a repository of another git host. Retired; it waits for a connector of the platform. |
| [task-revert.md](intent/task-revert.md) | **Complete** | "Take back" undoes what a finished task has landed. It is a task of its own that git does and that lands through the line, with an agent only for conflicts. |
| [landing-queue.md](intent/landing-queue.md) | **Complete** | Accepted tasks wait in one visible line and land in order, on this computer or on the remote. A conflict goes back to the task and holds nobody up; accepted work never fails, and uncommitted changes of the person are left alone. |
| [shipping.md](intent/shipping.md) | **Complete** | A workspace makes two choices for all its repositories: how work lands (this computer, push, pull request, merge queue) and how it is released (not at all, each landing, a tag). A repository can differ. One page shows whether `main` is healthy, what is on its way there and what is not released yet. Works with any git remote. On a server an organization proposes how its work ships. |
| ↳ [github.md](intent/github.md) | **Complete** | The connection to a person's GitHub account, kept on their computer, and what it adds to shipping: pull requests, the merge queue, checks with their logs, reviews and deployments. Failed checks and reviews go back to the agent. The public app is not registered yet. |
| ↳ [production.md](intent/production.md) | **Complete** | What is wrong after a release: an address that is asked, the errors of Sentry, or what a command prints. Each names its release and the task that probably caused it, and becomes a task when the person presses. |
| ↳ [issues.md](intent/issues.md) | **Complete** | A person picks an issue of GitHub in the form for a new task and reads its text before an agent does. The issue is closed when the work lands. |
| ↳ [issue-trackers.md](intent/issue-trackers.md) | **Complete** | Issues come from any tracker behind one interface. Linear is the second after GitHub, and Wallfacer closes its issues when the work has landed. |
| ↳ [pull-review.md](intent/pull-review.md) | **Complete** | An agent without tools reads a pull request of others and a second one checks what it found. It becomes a part of the review that the person writes and posts. |
| [before-the-prompt.md](intent/before-the-prompt.md) | **Complete** | What comes before a prompt: calendars, meetings, notes and what became of them. Each step knows the one it came from, from a conversation to a release, and a person chooses how much happens by itself: remind, prepare, propose, do. |
| ↳ [schedule.md](intent/before-the-prompt/schedule.md) | **Complete** | One page for events, routines and tasks that start later. Routines get a time of day. Calendars are read by address, from the Mac and from Google, and each event can have something that should happen. |
| ↳ [notes.md](intent/before-the-prompt/notes.md) | **Complete** | Notes that are typed, pasted or recorded, written up by an agent without tools, with proposals that become tasks and specs. Agents of the workspace can read them. |
| [intent-commits.md](.archive/intent/intent-commits.md) | Complete | Tasks, chats about specs, and saved files each make a git commit that says where it came from and can be reverted. |

Shipping needs the landing queue and is the frame for GitHub and for production. Task revert uses the line of the landing queue for its commits.

---

## Ordering Rationale

**Identity / platform convergence:**
- Multi-user collaboration is stale on purpose: its tenant model, its permissions and its presence inside one process do not fit the code. It is refreshed when a hosted board is decided, against organization roles.
- Remote control is designed on the coordination connection and unbuilt; it follows presence and the metadata projection there.

**Within local product:**
- Two feature specs (host-mounts, terminal-ui) are designed and unbuilt. One refactor spec (internal-consolidation) is built in part. None is scheduled; each is dispatchable after validation.
- Agents and fleets are in use and stay. The work of fleets that share it out waits for the person since [models-not-programs](shared/models-not-programs.md).

**Within cloud platform:**
- [latere-integration.md](cloud/latere-integration.md) is the umbrella; read it first.
- Axis A continues on the connection that exists: presence, then the metadata projection, then remote control.
- The hosted executor is the only Latere remote executor. It builds on the way a Topos run is followed in the server (`runInProcess`, `internal/runner/agentic.go`), and its first end-to-end run waits on the issuer letting wallfacer's sign-in client mint a token for `api.latere.ai`.
- The hosted board waits on a product decision and on the repository question in its spec.

**Cross-track:**
- Sandbox runtime (scheduling, isolation, hardening) is the Latere platform's Environments capability. Wallfacer does not call it; a hosted agent session opens its own workload.
- The only hard cross-track dependency: the cloud integration track requires authentication (built).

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
| [auth-by-default.md](.archive/identity/auth-by-default.md) | Sign-in to latere.ai without configuration in `wallfacer run`, with the account menu of the shared console package. Working without an account stays possible. |

### Local: completed

| Spec | Delivers |
|------|----------|
| [provider-secret-store.md](.archive/local/provider-secret-store.md) | Provider credentials in the system keyring, explicit migration, safe temporary tests, and launch-time resolution without plaintext fallback. |
| [task-commit-history.md](.archive/local/task-commit-history.md) | Durable commit metadata and patches across feedback turns, retries, native execution, and worktree cleanup, with a live Changes list. |
| [desktop-app.md](.archive/local/desktop-app.md) | Wails native wrapper, archived, code removed 2026-06-14 |
| [terminal-sessions.md](.archive/local/terminal-sessions.md) | Multiple concurrent terminal sessions with tab bar |
| [terminal-container-exec.md](.archive/local/terminal-container-exec.md) | A shell inside the container of a running task, from the terminal panel. Gone with the containers: agents run on the host. |
| [oauth-token-setup.md](.archive/local/oauth-token-setup.md) | Browser-based OAuth sign-in for Claude and Codex credentials |
| [pixel-agents.md](.archive/local/pixel-agents.md) | A view of the board as an office with a figure for each task. Removed from the console. |
| [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md) | The board, written without a framework, and the website became one Vue application, served by the Go server. It replaced typescript-migration and typed-dom-hooks. |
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
| [diff-review-comments.md](.archive/local/diff-review-comments.md) | Another draft of comments on changes. Taken into [inline-diff-feedback.md](.archive/local/inline-diff-feedback.md). |
| [spatial-canvas.md](.archive/local/spatial-canvas.md) | Exploratory infinite-canvas view targeting `ui/js/` (removed). No replacement specced. |
| [typescript-migration.md](.archive/local/typescript-migration.md) | Typed the vanilla-JS `ui/` sources (removed). Replaced by [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md). |
| [typed-dom-hooks.md](.archive/local/typed-dom-hooks.md) | Typed element lookups for the vanilla-JS `ui/` (removed). Replaced by [vue-frontend-migration.md](.archive/local/vue-frontend-migration.md). |

### Cloud: archived

Wallfacer build/deploy and infrastructure specs that are no longer active. Most propose infrastructure or a per-service integration that the Latere platform now owns (replaced by the integration track, [latere-integration.md](cloud/latere-integration.md)); one is a dropped deploy migration. Retained for context.

| Spec | Why archived |
|------|--------------|
| [multi-tenant.md](.archive/cloud/multi-tenant.md) | Control plane, per-user instance provisioning, routing, and hibernation are the Latere platform's (sandbox runtime and infrastructure); org/team scoping is Identity's. Wallfacer builds none of it. |
| [billing-idempotency.md](.archive/cloud/billing-idempotency.md) | Billing belongs to the Latere platform. Wallfacer shows the cost of a task and bills nothing. |
| [cella-runtime.md](.archive/cloud/latere-integration/cella-runtime.md) | Running agents in sandboxes of a separate host. Archived because Wallfacer uses the platform's agent sessions only, and a session opens its own sandbox. Replaced by [topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md). |
| [shared-cella-client.md](.archive/cloud/latere-integration/shared-cella-client.md) | A sandbox wire client shared by `CellaBackend` and the agent runtime. No wallfacer caller remains; the sandbox project publishes its own Go client. |
| [tenant-filesystem.md](.archive/cloud/tenant-filesystem.md) | Worktree staging through `fs.latere.ai`'s Workspace API. The file plane was withdrawn; a hosted session clones and pushes with git, so nothing is staged. |
| [tenant-api.md](.archive/cloud/tenant-api.md) | An HTTP API for others, with a key from Wallfacer for each tenant. Archived because the platform has one key for all its services, and its Agents API starts and follows work from a script. |
| [local-build-deploy.md](.archive/cloud/local-build-deploy.md) | Local `make release` / `make deploy` for the wallfacerd server image. Implemented then deliberately reverted in favor of GitHub Actions (`0ba7b225`). |
