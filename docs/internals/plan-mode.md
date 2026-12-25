# Plan Mode

Plan Mode is the specification-coordination subsystem that turns free-form design discussions into structured, validated specs, and turns validated specs into board tasks. It is built around three components: the `internal/spec` package (the document model), the `internal/agentsession` package (the long-lived agent-session sandbox and per-session chat persistence), and a set of `internal/handler` endpoints that wire them together and surface them through the UI.

## System Overview

```mermaid
flowchart TB
  subgraph UI["Browser UI"]
    ModePlan["PlanPage.vue"]
    Explorer["SpecTreePanel.vue"]
    Minimap["MapPage.vue"]
    Chat["AgentChatPanel.vue"]
  end
  subgraph Server
    SpecsH["handler/specs.go<br/>handler/specs_dispatch.go"]
    PlanH["handler/agentsession*.go"]
    Spec["internal/spec"]
    Runtime["internal/agentsession"]
  end
  subgraph FS["Filesystem"]
    specsDir["workspace/specs/*.md"]
    threadsDir["~/.wallfacer/agent-sessions/&lt;fp&gt;/threads/&lt;id&gt;/"]
  end
  subgraph Sandbox
    Box["Agent session<br/>(host process per turn)"]
  end

  UI -->|HTTP / SSE| SpecsH
  UI -->|HTTP / SSE| PlanH
  SpecsH --> Spec
  Spec --> specsDir
  PlanH --> Runtime
  Runtime --> Box
  Runtime --> threadsDir
  Box -->|reads/writes| specsDir
```

Plan Mode layers strictly on top of the task board. The agent-session sandbox writes only to `specs/` in the active workspace; task dispatch is the hand-off point at which a validated spec becomes a first-class board task with its own worktree. Everything upstream of dispatch is the responsibility of this subsystem.

## Package: internal/spec

### Document Model

`internal/spec/model.go` defines the on-disk shape of a spec document. Every spec is a markdown file with YAML frontmatter and a markdown body:

```go
type Spec struct {
    Title            string
    Status           Status    // vague | drafted | validated | testing | complete | stale | archived
    DependsOn        []string
    Affects          []string
    Effort           Effort    // small | medium | large | xlarge
    Created, Updated Date
    Author           string
    DispatchedTaskID *string

    // Set while a spec sits in testing, cleared when the verdict lands.
    ImplementationCommit *string  // the task's base..tip commit range
    TestingPending       *string  // drift-tester failure reason, if any

    // Derived fields (not from YAML).
    Path         string
    Track        string
    Body         string  // excluded from API responses
    PhysicalPath string  // on-disk location when it differs from Path
    Doc          bool    // frontmatter-less markdown node; no lifecycle
}
```

`Status` enumerates the seven lifecycle states; `Effort` enumerates the four size buckets. Both sets are exposed via `ValidStatuses()` and `ValidEfforts()`. The `Date` type marshals from `YYYY-MM-DD` YAML scalars and serializes to the same shape in JSON. `Path` and `Track` are filled by the tree builder (they are not user-authored frontmatter). `Body` is kept in the Go struct but omitted from JSON responses because specs can be kilobytes long and the frontend renders bodies lazily through the file explorer endpoints.

### Lifecycle State Machine

`internal/spec/lifecycle.go` defines the allowed transitions:

```mermaid
stateDiagram-v2
    [*] --> vague
    vague --> drafted
    vague --> archived
    drafted --> validated
    drafted --> stale
    drafted --> archived
    validated --> testing
    validated --> stale
    testing --> complete
    testing --> stale
    testing --> archived
    complete --> stale
    complete --> archived
    stale --> drafted
    stale --> validated
    stale --> archived
    archived --> drafted
```

| From      | Allowed Targets                      |
|-----------|--------------------------------------|
| vague     | drafted, archived                    |
| drafted   | validated, stale, archived           |
| validated | testing, stale                       |
| testing   | complete, stale, archived            |
| complete  | stale, archived                      |
| stale     | drafted, validated, archived         |
| archived  | drafted                              |

`validated → complete` is deliberately absent: completion runs through `testing`, where the drift pipeline compares the landed implementation against the spec and renders the verdict. `validated → stale` stays legal so `FanOutStale` can mark validated dependents stale when an upstream spec changes.

The machine is built atop `latere.ai/x/pkg/statemachine.New`; handlers validate transitions through `spec.StatusMachine.Validate(from, to)` and convert `ErrInvalidTransition` errors into HTTP 422 responses.

### Tree Builder

`internal/spec/tree.go` produces the in-memory `Tree` that backs the explorer and the dispatch pipeline. `BuildTree(specsDir)` walks each track directory under `specs/` and parses every `.md` file into a `Spec`. A spec named `foo.md` claims a companion directory `foo/` for its children: `specs/local/foo.md` is the parent of any `.md` files under `specs/local/foo/`.

Parse errors are collected in `Tree.Errs` rather than aborting the build. This matters because the UI must keep rendering when a single spec has broken frontmatter, the corresponding node is simply skipped.

After a subtree scan, `reorderChildren` rewrites the parent's `Children` slice so children appear in the order their markdown links are cited in the parent's body (via the regexp `\[[^\]]*\]\(([^)]+\.md)\)`). Unreferenced children keep their alphabetical order and are appended after referenced ones.

Orphan directories (a `foo/` with no `foo.md` sibling) are still scanned; their children are reparented to the orphan's parent key so no spec falls out of the tree. `checkOrphanDirectories` surfaces these as validation warnings for human attention.

### Validation

`internal/spec/validate.go` runs two tiers of rules. Per-spec rules (`validateSpec`):

- **required-fields**, `title`, `status`, `effort`, `created`, `updated`, `author` must all be non-empty.
- **valid-status / valid-effort**, enum check against `ValidStatuses` and `ValidEfforts`.
- **date-ordering**, `updated` must not precede `created`.
- **no-self-dependency**, a spec path cannot appear in its own `depends_on`.
- **dispatch-consistency**, non-leaf specs must not have `dispatched_task_id`.
- **depends-on-exist**, every `depends_on` path must resolve under `repoRoot`.
- **affects-exist**, every `affects` path must resolve (warning, not error; skipped for archived specs).
- **body-not-empty**, warning for specs beyond `vague`/`archived` with empty bodies.

Cross-spec rules (`ValidateTree`):

- **dag-acyclic**, `checkDAGAcyclic` delegates to `latere.ai/x/pkg/dag.DetectCycles(Adjacency(tree))`.
- **no-orphan-directories**, companion directories without parent `.md` files.
- **status-consistency**, `complete` non-leaf specs whose subtree still has incomplete leaves.
- **stale-propagation**, validated specs that depend on stale ones.
- **dependency-is-archived**, live specs that depend on archived specs.
- **unique-dispatches**, two specs cannot share the same `dispatched_task_id`.

Archived subtrees are universally treated as "below glass": they contribute no edges to the live DAG (`Adjacency` strips archived nodes and archived targets) and no incomplete leaves to progress or status-consistency checks.

### Scaffold

`internal/spec/scaffold.go` is the single source of truth for creating a new spec file. Both the `wallfacer spec new` CLI and the server-side `/spec-new` directive scanner call `spec.Scaffold(opts)`; the agent never composes frontmatter itself.

`ScaffoldOptions.Path` must pass `ValidateSpecPath`, it has to end in `.md` and live under `specs/<track>/`. Missing fields fall back to sensible defaults: `Title` is derived from the filename via `TitleFromFilename`, `Status` defaults to `vague`, `Effort` to `medium`, `Author` to `git config user.name` (or `"unknown"` when git is unavailable), `Now` to `time.Now()`.

The write path uses `os.OpenFile(..., O_CREATE|O_EXCL|O_WRONLY, 0o644)` by default so two concurrent scaffolds of the same path fail atomically, the kernel rejects the second open with `os.ErrExist` rather than letting both callers silently clobber each other. `Force=true` falls back to `os.WriteFile` for the documented "overwrite" case (used by tests and `wallfacer spec new -force`).

`RenderSkeleton` emits the frontmatter plus a minimal three-section body skeleton (`## Problem`, `## Design`, `## Acceptance`) and is exposed for dry-run callers.

### Progress Tracking

`internal/spec/progress.go` computes completion ratios for non-leaf specs. A node is a **leaf** when it has no children in the tree; `spec.IsLeafPath(absPath)` is the filesystem-only predicate used by the dispatch pipeline (which runs before a full `BuildTree`).

`NodeProgress(node)` returns `Progress{Complete, Total}`:

- Leaves count as `{1, 1}` when `Status == complete`, `{0, 1}` otherwise.
- Archived leaves contribute `{0, 0}`, invisible to progress.
- Archived non-leaves mask their entire subtree.
- Non-leaves sum their children.

`TreeProgress(tree)` returns a map keyed by spec path for all non-leaf nodes. Used by the explorer to render per-track progress bars.

### Dependency Graph

`internal/spec/adjacency.go` builds the forward `depends_on` graph. `Adjacency(tree)` maps each spec path to its dependency targets with archived specs stripped from both ends, so validation (cycle detection, dangling targets) and status propagation see only the live graph.

### Roadmap Index

`internal/spec/index.go` surfaces the top-level `specs/README.md` as a pinned entry in the explorer. `ResolveIndex(workspaces)` walks the workspace slice in order and returns the first workspace that contains a readable `specs/README.md`, along with its first-H1 title (fallback `"Roadmap"`) and mtime. Per-workspace stat or scan errors are logged and skipped rather than aborting resolution, so a misconfigured mount on workspace A cannot hide a valid roadmap in workspace B.

`internal/spec/readme.go` keeps the roadmap fresh when new specs are scaffolded. `EnsureReadme(workspace, meta)` appends a row to the correct track table (creating the section when absent, or writing a minimal template when the file does not yet exist). Writes are atomic, the updated content is rendered to a sibling tempfile, fsynced, and renamed into place. User-authored prose outside track tables is preserved byte-for-byte.

## Package: internal/agentsession

### Runtime

`internal/agentsession/runtime.go` manages a singleton runtime per workspace group, keyed by the workspace **fingerprint** (sha256 of the sorted workspace paths, truncated to 12 chars in the spec name as `wallfacer-agent-<fp>`). Each chat message execs a fresh agent process via the host backend (`Turn.Run`); continuity across messages comes from persisted session history and session resume, not a reused process. A fixed synthetic task ID, `agentSessionTaskID = "agent-session"`, tags these execs via the `wallfacer.task.id` label.

Key lifecycle methods:

| Method                                      | Role                                                                                   |
|---------------------------------------------|----------------------------------------------------------------------------------------|
| `Start(ctx)`                                | Mark the runtime active. A process is launched by the next turn.                      |
| `Stop()`                                    | Kill the current process handle and mark the runtime inactive.                         |
| `Begin(threadID)`                           | Claim the runtime for one turn, in one step; reports false while another turn has it.   |
| `Turn.Run(ctx, cmd, harness)`               | Run the agent once as a fresh host process and return its output and exit code.         |
| `Turn.End()`                                | Free the runtime for the next turn and end the live output.                             |
| `IsBusy / BusyThreadID / LogReader`         | Which session has the turn, and a reader of its live output for SSE consumers.          |
| `Interrupt()`                               | Kill the handle, close the live log, but keep the session ID so the next message `--resume`s. |
| `UpdateWorkspaces(paths, fingerprint)`      | Stop the current process and re-open a `Manager` rooted at the new fingerprint. |

### Conversation Store

`internal/agentsession/conversation.go` persists chat history to `~/.wallfacer/agent-sessions/<fingerprint>/threads/<thread-id>/`:

- `messages.jsonl`, append-only newline-delimited JSON of `Message{Role, Content, Timestamp, FocusedSpec, FocusedTask, RawOutput, PlanRound}` records. `FocusedSpec` records the spec path a turn ran against (spec-mode); `FocusedTask` records the task ID (task-mode). The scanner buffer is bumped to 32 MiB because a single assistant round's raw NDJSON easily exceeds `bufio.Scanner`'s default; oversized records are skipped with a warning so one pathological round cannot bury the whole session.
- `session.json`, the `ResumeInfo{SessionID, LastActive, FocusedSpec, FocusedTask}` blob, written atomically via `atomicfile.WriteJSON`. `SaveSession` / `LoadSession` drive the `--resume` argument of the next turn. A non-empty `FocusedTask` marks the session as **task-mode** (task-pinned); see the note below.

Helpers `ExtractSessionID`, `ExtractResultText`, `IsStaleSessionError`, and `IsErrorResult` parse the Claude Code NDJSON stream so the handler can distinguish a successful round, a stale session (retry with `BuildHistoryContext()` prepended), and a generic error (skip the assistant append).

### Sessions

`internal/agentsession/sessions.go` introduces multi-session chat. The `Manager` owns:

- `threads.json`, ordered manifest of `SessionMeta{ID, Name, Created, Updated, Archived}`.
- `active.json`, the UI's current active-session ID.
- `threads/<id>/`, each session's `ConversationStore`.

Session IDs are UUIDv7 so they sort chronologically on disk.

On first open of a legacy single-session layout (`messages.jsonl`/`session.json` sitting directly in the fingerprint root), the manager migrates the files into a new "Chat 1" session using a crash-safe copy → write-manifest → delete sequence. The manifest write is the commit point; if a crash interrupts the process, the original files are preserved and the migration reruns idempotently on the next load.

Operations:

| Method                              | Notes                                                                                  |
|-------------------------------------|----------------------------------------------------------------------------------------|
| `List(includeArchived)`             | Returns sessions sorted by `Created`.                                                  |
| `Create(name)`                      | Empty name defaults to `"Chat N"` using the highest existing `Chat <n>` + 1.          |
| `Rename(id, name)` / `Touch(id)`    | Mutate the manifest and bump `Updated`.                                               |
| `Archive(id)` / `Unarchive(id)`     | Toggle the `Archived` flag; archiving the active session picks the first non-archived as the new active. Files are retained. |
| `SetActiveID(id)`                   | Rejects archived or unknown IDs.                                                      |
| `Store(id)`                         | Lazy-opens a per-session `ConversationStore`; returns `ErrThreadNotFound` for unknown IDs. |

The runtime enforces a **global FIFO**: `IsBusy` is a single boolean guarding the entire runtime, so only one session can run an exec at any time. The UI can freely switch tabs while a turn is in flight, polling endpoints consult `BusyThreadID` to decide whether the caller's SSE stream gets the raw stdout or a `204 No Content`.

### Task-Mode Sessions

A session is either **spec-mode** (pinned to a spec path via `FocusedSpec`) or **task-mode** (pinned to a board task via `FocusedTask`). Task-mode is the replacement for the old prompt-refinement flow: instead of dedicated `/api/tasks/{id}/refine*` routes, the user iterates a backlog task's prompt by chatting in a task-pinned session, and the agent calls back into the server to write the prompt (see `POST /api/agent/tool/update_task_prompt` under Handler Plumbing).

`Manager.CascadeArchiveForTask(taskID)` auto-archives every non-archived task-mode session pinned to a task once that task moves past backlog, stamping `AutoArchivedByTaskLifecycle` on the meta so the tool endpoint can return a precise error rather than a generic 404. The inverse, `CascadeUnarchiveForTask(taskID)`, unarchives those sessions if the task returns to backlog.

### Slash Commands

`internal/agentsession/commands.go` registers twelve built-in commands. Each command has a name, description, usage string, and a Go text/template in `internal/agentsession/commands_templates/`:

| Command            | Template                  | Purpose                                                      |
|--------------------|---------------------------|--------------------------------------------------------------|
| `/summarize`       | `summarize.tmpl`          | Produce a structured summary of the focused spec             |
| `/create`          | `create.tmpl`             | Create a new spec file with proper frontmatter               |
| `/refine`          | `refine.tmpl`             | Update the spec against the current codebase state           |
| `/validate`        | `validate.tmpl`           | Check the focused spec against document model rules          |
| `/impact`          | `impact.tmpl`             | Analyze what code and specs would be affected                |
| `/status`          | `status.tmpl`             | Update the focused spec's status                             |
| `/break-down`      | `breakdown.tmpl`          | Decompose into sub-specs or tasks                            |
| `/review-breakdown`| `review-breakdown.tmpl`   | Validate a task breakdown for correctness                    |
| `/dispatch`        | `dispatch.tmpl`           | Dispatch the focused spec to the task board                  |
| `/review-impl`     | `review-impl.tmpl`        | Review implementation against the spec's criteria            |
| `/diff`            | `diff.tmpl`               | Compare completed implementation against spec                |
| `/wrapup`          | `wrapup.tmpl`             | Finalize a completed spec with outcome and status            |

`CommandRegistry.Expand(input, focusedSpec)` splits `/name args`, looks the command up, and executes the template with `expandData{FocusedSpec, Args, WordLimit, Title, State}`. Templates can call the exported `slugify` function (also exposed at package level as `Slugify`) which produces a URL-safe filename stem capped at 48 chars at a word boundary.

`/spec-new` is NOT in this registry. It is a directive the agent emits, parsed server-side by `handler.DirectiveScanner` (see below). `/create` expands into a prompt that ends with a `/spec-new ...` line, which the handler intercepts and turns into a real `spec.Scaffold` call.

## Handler Plumbing

### Spec Tree SSE

`internal/handler/specs.go`:

- `GET /api/specs/tree` answers `specTree()`: the tree of every folder of the workspace, merged and once more per folder in `groups`. Each node names its folder in `workspace`, because two folders can have a spec at the same path. `dispatchable` and `blocked_by` say whether the spec can go to the board and which open dependencies have no task yet; dispatch follows the same rule (`Tree.CheckDispatch`).
- `GET /api/specs/stream`, SSE. Emits one `event: snapshot` immediately, then reads the tree every 3 seconds and emits a new snapshot only when the JSON differs from the previous one. Keepalive heartbeats fire every `constants.SSEKeepaliveInterval`. A change of the roadmap's title or time is part of the snapshot too.

### Spec Transitions

`internal/spec` owns what happens to a spec file; it knows nothing of requests and is tested without them. `spec.Find(folders, path)` returns a `File`, and its methods `SetStatus`, `Archive`, `Unarchive`, `Assess` and the others each make one change and commit it. `internal/handler/specs_transition.go` decodes `POST /api/specs/transition`, picks the action and turns an error of the package into the answer. The body can name the folder in `workspace`; without it the first folder that has the path is used.

### Dispatch Pipeline

`spec.PlanDispatch` and `internal/handler/specs_dispatch.go` turn a set of validated specs into board tasks. Either every spec is linked to a task or no spec is changed: the specs are written first, all or none, and put back as they were when a task cannot be created.

```mermaid
flowchart LR
    P1["PlanDispatch<br/>find and check the specs,<br/>a parent becomes its leaves,<br/>assign task IDs,<br/>resolve dependencies"] --> P2["Link<br/>write dispatched_task_id<br/>and status into every spec<br/>none is written on a failure"]
    P2 --> P3["store.CreateTasks<br/>all or none; on a failure<br/>the specs are put back"]
    P3 --> P4["Commit<br/>the specs that changed"]
    P4 --> P5["if run is set<br/>UpdateTaskStatus → in_progress<br/>runner.RunBackground"]
```

A path that cannot be dispatched is left out and listed under `errors` with a code and a message. When one of the paths is a parent, or no spec is left, nothing is dispatched and the list is in the `details` of the failure.

Every task carries `SpecSourcePath` so the completion hook can find its way back. `SpecCompletionHook(folders, tester)` returns the callback for `store.OnDone`. It takes the spec that names the task, in whichever folder, and calls `File.Complete`, or `File.Assess` when there is a drift tester.

Undispatch is the inverse: it cancels the linked task and stops its agent, clears `dispatched_task_id` and commits. A spec whose task cannot be cancelled keeps the link.

### Archive / Unarchive

`File.Archive` takes the spec and every spec below it that is not archived. The whole cascade is refused if one of them has an open task (409) or cannot become archived from its status (422). Every file moves below `specs/.archive/` with the status `archived`, and exactly the files that moved are in one commit with the subject `<path>: archive` or `<path>: archive (1 + N descendants)`. Unarchive looks for that subject.

`File.Unarchive` finds the commit and reverts it with `gitcommit.Revert`, which brings back the status that every spec had. Uncommitted edits to the reverted files are put back on top; when they do not fit, the answer is 409 and they stay in the git stash. If there is no such commit (the spec was archived by hand) or the revert conflicts, the one spec moves back as `drafted`. The answer names the status that the spec has now.

### Commits of Specs

Every commit of specs the server makes goes through `internal/pkg/gitcommit` and names its files: what the user has staged stays staged, and what the user has edited elsewhere stays edited. `Files` commits the given files, `Take` and `Snapshot.Written` find the ones that changed since a moment, and `Revert` undoes a commit in a new one.

### Agent Session Chat

`internal/handler/agentsession.go` exposes the chat endpoints. Every turn goes through `assembleAgentPrompt(workspaces, focusedSpec, base)` which layers three system prompts:

```
[spec_system][archivedSpecGuard][base]
```

- `selectSpecSystemPrompt(workspaces)` picks the "empty" prompt when every workspace's `BuildTree` yields no non-archived parseable specs and the "nonempty" prompt otherwise. Evaluated per-turn so archiving the last spec takes effect on the very next message. I/O errors (permission denied, EIO) default to the **nonempty** variant on the principle that falsely signaling "no specs" would invite the agent to scaffold against an unknown tree.
- `archivedSpecGuard(workspaces, focusedSpec)` returns a guard prefix only when the focused spec's status is `archived`, instructing the agent to refuse writes. Empty string otherwise.

Accepting a message claims the turn with `Runtime.Begin` before anything is read or written; while another turn runs, the answer is 409. `runAgentTurn` in `agentsession_turn.go` does the rest. The assembled prompt is passed to `Turn.Run` with `--verbose --output-format stream-json`; an `--resume <session-id>` flag is appended when `LoadSession()` yields a non-empty session. If the round fails with `IsStaleSessionError`, the handler clears the session (keeping history) and asks again under the same rules with `BuildHistoryContext()` prepended. A turn belongs to the workspace group its message was sent in, also when the user switches to another one while the agent answers.

After a successful round, the handler:

1. Persists per-round usage via `persistAgentRoundUsage` (best-effort; errors logged).
2. Scans the assistant-authored text for `/spec-new` directives (see below).
3. Calls `commitPlanningRound` for each workspace, with the specs whose content changed since the turn began.
4. Appends the assistant message with `PlanRound = max(round)` so the UI can attach an "Undo" affordance.
5. Touches the session so recent-activity sort works.

Commits write scope-prefixed subjects `<primary-path>(plan): <imperative>` plus the `Plan-Round: N` and `Plan-Thread: <id>` trailers. `gitutil.GlobalIdentityOverrides` forces the host's global `user.name`/`user.email` so a sandbox-polluted repo-local config never poisons the author.

### Task Prompt Tool

`internal/handler/agentsession_tool.go` exposes `POST /api/agent/tool/update_task_prompt`, the HTTP bridge the agent session calls (in task-mode) to write a backlog task's prompt. It is the prompt-refinement path that replaced the removed `/api/tasks/{id}/refine*` routes.

The request body is `{task_id, prompt, thread_id}`. The handler validates the chain before touching the store:

- `task_id` must parse as a UUID (400 otherwise).
- `thread_id` must resolve to a live `ConversationStore` (404 otherwise).
- If the session was auto-archived by task lifecycle (`Archived && AutoArchivedByTaskLifecycle`), it returns **422** with "task has moved past backlog; start a new task to refine a new prompt."
- The session's resume state must be task-mode (`FocusedTask` non-empty) and its pinned task must equal `task_id`; either mismatch is **422**.

On success it counts existing `EventTypePromptRound` events to derive the next round number, calls `store.UpdateTaskPromptDirect` to overwrite `task.Prompt` (returning the previous prompt and a resume hint), and inserts a `prompt_round` event built by `store.NewPromptRoundEvent(threadID, round, prevPrompt, newPrompt, resumeHint)`. The response is `{prev_prompt, round}`.

### spec-new Directive Scanner

`internal/handler/planning_directive.go` implements a line-oriented, fence-aware scanner. `DirectiveScanner.ScanLine(line)` tracks a `inFence` toggle on lines whose trimmed prefix is ```` ``` ````, and only fires a directive when the first non-whitespace token on a non-fenced line is `/spec-new`. This means code samples that quote the grammar never trigger spurious scaffolds.

Each directive captures:

- `Path`, required; validated against `spec.ValidateSpecPath`.
- `Title`, `Status`, `Effort`, optional `key=value` attributes; quoted values (`title="two words"`) survive tokenization.
- `Body`, every non-directive line emitted between this directive and the next (or the end of the turn) is appended as the spec's body.

`processDirectives` runs each captured directive through `scaffoldDirective`, which writes the spec with its body in one step and gives it a row in the workspace roadmap with `spec.EnsureReadme`. A path that is already taken is refused, and a `system`-role chat message says so. When only the roadmap could not be updated, the message says that the spec was created and that its row is missing. A successful scaffold emits no chat message, the agent's original text flows through untouched.

`applySlashSpecNew` is the symmetric case on the user side: when a slash-expanded prompt begins with `/spec-new ...`, the handler scaffolds the file server-side immediately, strips the directive line from the prompt the agent sees, and threads the scaffolded path through as `FocusedSpec`. This prevents the agent from echoing the directive and re-triggering the scanner.

### Planning Undo

`internal/handler/planning_undo.go` reverses a prior planning round via `git revert` rather than `git reset --hard` so concurrent session activity is preserved.

Every planning round carries three commit attributes:

- Subject: `<primary-path>(plan): <imperative>` (parsed by `planCommitSubject`).
- `Plan-Round: N` trailer (parsed by `planRoundTrailer`).
- `Plan-Thread: <id>` trailer (parsed by `planThreadTrailer`).

`findLatestThreadPlanCommit(ctx, ws, threadID)` greps commit bodies for `^Plan-Round:`, filters to matching `Plan-Thread:` entries, and uses a revert-aware walk (rounds toggled on/off by forward and revert commits) to pick the most recent commit of the caller's session that is still "applied". Critically, the caller's session is targeted even when another session committed after it, each session's rounds are independently revertible.

`gitcommit.Revert` undoes the commit. It stashes the user's uncommitted edits to the files of that commit, reverts them, commits with a subject of the form `planning(plan): revert round <N>` (so that `revertedRoundFromSubject` can identify reverts on future walks) and the trailers `Plan-Round: <next>` and `Plan-Thread: <id>`, and puts the edits back. On a conflict nothing changes and the handler returns **409**.

After the revert commits, `extractDispatchedTaskIDs(diff)` greps the reverted diff for added lines of the form `+dispatched_task_id: <uuid>`, and `cancelLinkedTask` cancels each one and stops its agent; missing and finished tasks are skipped. When the user's edits do not fit on the reverted files, the round is undone all the same, and the answer is 409 with the edits kept in the stash.

## Frontend

The Plan Mode UI lives in the Vue SPA under `frontend/src/`:

- `plan/PlanPage.vue` + `plan/SpecFocusedView.vue`, layout state machine. Toggles between the three-pane (tree + focused spec + chat) and chat-first layouts; preserves the focused spec across refresh via the `?spec=<path>` query string on the `/plan` route.
- `plan/SpecTreePanel.vue`, tree rendering. Groups roots by track, pins the roadmap entry when `TreeResponse.Index` is present, and draws status badges and per-spec progress indicators using `TreeResponse.Progress`.
- `mission/MapPage.vue`, dependency DAG map. Renders the `depends_on` graph using the adjacency data from `TreeResponse`.
- `chat/AgentChatPanel.vue`, chat pane. Streams `GET /api/agent/messages/stream` responses, handles slash-command autocomplete against `GET /api/agent/commands`, renders the session tab bar, queues user messages as chips while the agent is busy, and wires the interrupt and undo buttons to their respective endpoints.

These consume the two SSE streams (`/api/specs/stream` and `/api/agent/messages/stream`) and the session CRUD endpoints (`/api/agent/sessions`) to stay in sync with server-side state.

## See Also

- [Architecture](architecture.md)
- [Data & Storage](data-and-storage.md)
- [API & Transport](api-and-transport.md)
- [Plan](../guide/plan.md)
- [Chat](../guide/chat.md)
