# API & Transport

This document covers the HTTP API surface, request processing pipeline, real-time event delivery (SSE), host execution, metrics, and supporting infrastructure for the Wallfacer server.

## HTTP API

Each route has one method of `Handler` in `internal/handler`. A run of a task is always handed to a goroutine, so the request that starts it answers at once. A few requests wait for what they ask for, such as a push, a sync with the remote, or the check of a harness.

The REST routes are canonically defined in `internal/apicontract/routes.go`. `BuildMux` (`internal/cli/routes.go`) mounts each one with its entry in the table of `internal/cli/endpoints.go`, which holds the handler and what a request needs to reach it. A route without an entry and an entry without a route both stop the server and the tests. A few endpoints are deliberately not in the contract (metrics, sandbox trust-plane proxy); they are listed in [Routes outside the contract](#routes-outside-the-contract).

### Routes

| Method + Path | Handler action |
|---|---|
| **Debug & monitoring** | |
| `GET /api/debug/health` | Operational health check: goroutine count, task counts, uptime |
| `GET /api/debug/spans` | Aggregate span timing statistics across all tasks; optional `?days=N` |
| `GET /api/debug/runtime` | Live server internals: background work that has not ended (of the agents and of the server itself), memory, task states, running processes |
| `GET /api/debug/board` | Board manifest as seen by a hypothetical new task (no self-task, no worktree mounts) |
| `GET /api/tasks/{id}/board` | Board manifest as it appeared to a specific task (is_self=true, MountWorktrees applied) |
| **File listing** | |
| `GET /api/files` | File listing for @ mention autocomplete |
| **Server configuration** | |
| `GET /api/config` | Get server configuration (`version`, workspaces, autoimplement flags, harness list, payload limits). `max_parallel` is how many tasks may run at the same time in the open workspace, 0 without a workspace or without a limit. `review_supported` is false where reviews do not run, which is on Windows |
| `PUT /api/config` | Update server configuration (autoimplement, autotest, autosubmit, harness assignments). `review: true` answers 501 `review_unsupported` on Windows |
| **Workspace management** | |
| `GET /api/workspaces/browse` | List child directories for an absolute host path |
| `POST /api/workspaces/pick-folder` | Open the native OS folder picker and return the chosen path |
| `POST /api/workspaces/mkdir` | Create a new directory under an absolute host path |
| `POST /api/workspaces/rename` | Rename a file or directory at an absolute host path |
| `GET /api/workspaces` | List workspace records (stable ID, name, folders, dormant flag, per-workspace limits) |
| `POST /api/workspaces` | Create a workspace (random DataKey; not activated) |
| `PUT /api/workspaces/{id}` | Update a workspace's name, folders, or per-workspace settings; identity and DataKey unchanged |
| `DELETE /api/workspaces/{id}` | Delete a workspace record; 409 for the active workspace |
| `POST /api/workspaces/{id}/activate` | Switch the scoped task board to this workspace |
| **Routines** | |
| `GET /api/routines` | List routine cards with their schedules and next-run times |
| `POST /api/routines` | Create a routine: prompt, interval, flow and tags, and what its tasks are given (`title`, `criteria`, `model`, `sandbox`, `timeout`, `max_cost_usd`, `max_input_tokens`) |
| `PATCH /api/routines/{id}` | Change the prompt or what the tasks are given; fields that are left out stay as they are |
| `PATCH /api/routines/{id}/schedule` | Update a routine's interval or enabled flag; unset fields left unchanged |
| `POST /api/routines/{id}/trigger` | Fire a routine immediately, bypassing the schedule; the scheduled cycle continues |
| **Agents** (sub-agent catalog) | |
| `GET /api/agents` | List all registered sub-agent roles (built-in catalog plus user-authored) |
| `GET /api/agents/{slug}` | Get one agent's full descriptor including its prompt template body |
| `POST /api/agents` | Create a user-authored agent (rejects slugs that shadow a built-in) |
| `PUT /api/agents/{slug}` | Update a user-authored agent; 409 for built-in slugs |
| `DELETE /api/agents/{slug}` | Delete a user-authored agent; 409 for built-in slugs and for an agent that a flow uses (`agent_in_use`, with the flows in `details.flows`) |
| **Flows** (flow catalog) | |
| `GET /api/flows` | List all registered flows (built-in catalog plus user-authored) |
| `GET /api/flows/{slug}` | Get one flow's full descriptor including its step chain and agent names |
| `POST /api/flows` | Create a user-authored flow (rejects slugs that shadow a built-in) |
| `PUT /api/flows/{slug}` | Update a user-authored flow; 409 for built-in slugs |
| `DELETE /api/flows/{slug}` | Delete a user-authored flow; 409 for built-in slugs |
| `GET /api/definitions/problems` | List the agent and flow files that could not be used, each with `kind`, `file` and `reason` |
| **Environment configuration** | |
| `GET /api/env` | Get environment configuration (tokens masked) |
| `PUT /api/env` | Update environment file; omitted/empty token fields are preserved |
| `POST /api/env/test` | Ask the agent of a harness a short question with the sent or saved credentials; no task is made |
| **System prompt templates** | |
| `GET /api/system-prompts` | List all built-in system prompt templates with override status and content |
| `GET /api/system-prompts/{name}` | Get a single built-in system prompt template by name |
| `PUT /api/system-prompts/{name}` | Write a user override for a built-in system prompt template; validates before writing |
| `DELETE /api/system-prompts/{name}` | Remove user override, restoring the embedded default |
| **Git workspace operations** | |
| `GET /api/git/status` | Git status for all mounted workspaces |
| `GET /api/git/stream` | SSE stream of git status updates for all workspaces |
| `POST /api/git/push` | Push a workspace to its remote |
| `POST /api/git/sync` | Fetch and rebase a workspace onto its upstream branch |
| `POST /api/git/rebase-on-main` | Fetch origin/<main> and rebase the current branch on top |
| `GET /api/git/branches` | List branches for a workspace |
| `POST /api/git/checkout` | Switch a workspace to a different branch |
| `POST /api/git/create-branch` | Create and check out a new branch in a workspace |
| `POST /api/git/open-folder` | Open a workspace directory in the OS file manager |
| **Usage & statistics** | |
| `GET /api/usage` | Tokens and cost by status and by sub-agent. `?days=N` (default 7) |
| `GET /api/stats` | Tokens and cost by status, activity, workspace folder and day, the top tasks, and an `agent_sessions` section keyed by workspace. Optional `?workspace=<path>` keeps the tasks that worked in one folder; optional `?days=N` |
| | The three requests above and `GET /api/debug/spans` share `internal/analytics`: `days` counts whole local days up to and including today and `0` is all time; rows add up to the totals, with the rest under the key `unattributed`. |
| **Task collection (no {id})** | |
| `GET /api/tasks` | List all tasks (optionally including archived) |
| `GET /api/tasks/stream` | SSE: the live tasks of the open workspace, then each change; follows a switch of the workspace |
| `POST /api/tasks` | Create a task in the backlog with all of its settings: prompt, criteria, flow, tags, schedule, `depends_on`, `sandbox`, `sandbox_by_activity`, model, limits and test patterns. A value that cannot be used is refused and nothing is created. |
| `POST /api/tasks/batch` | Create up to 50 tasks, all or none. Each takes what `POST /api/tasks` takes, and may name others of the batch in `depends_on_refs`. |
| `POST /api/tasks/generate-titles` | Bulk-generate titles for tasks that lack one |
| `POST /api/tasks/generate-oversight` | Bulk-generate oversight summaries for eligible tasks |
| `GET /api/tasks/behind` | `{"behind": {"<task id>": n}}`: how many commits the base branches of each waiting or failed task have that it has not, over all its repositories. Tasks that are up to date are left out |
| `GET /api/tasks/pulls` | `{"pulls": {"<task id>": <pull request>}}`: the open pull requests of all live tasks with a branch, in the form of `/api/tasks/{id}/pr` without their text. One list is read per GitHub repository. Empty when GitHub is not connected |
| `GET /api/tasks/search` | Search tasks, archived ones included; see [Task Search](#task-search) |
| `POST /api/tasks/archive-done` | Archive finished tasks: all of them, or with `{"ids": […]}` those among the named ones. Answers `{"archived": [ids]}` |
| `POST /api/tasks/unarchive` | Take the tasks named in `{"ids": […]}` out of the archive. Answers `{"unarchived": [ids]}` |
| `GET /api/tasks/summaries` | List immutable task summaries for completed tasks (cost dashboard) |
| `GET /api/tasks/deleted` | List deleted tasks, the last deleted first, with `deleted_at` and `purge_at` |
| `GET /api/tasks/{id}` | One task, whether it is live, archived (`archived`) or deleted (`deleted_at`, `purge_at`) |
| `POST /api/tasks/{id}/move` | Put a backlog task right after the one in `{"after": "<id>"}`, or first with `null`. The whole backlog is numbered anew as one change |
| **Task instance operations ({id})** | |
| `PATCH /api/tasks/{id}` | Update task fields: status, prompt, timeout, harness, dependencies, fresh_start. Also absorbs the pure transitions: `status=cancelled` (kills the worker, discards worktrees, cascades to routine children), `archived=true`/`false` (archive/unarchive a done or cancelled task), and `deleted=false` (restore a soft-deleted task). Prompt, criteria, harness, model, patterns and schedule can be changed only in the backlog, the limits (`timeout`, `max_cost_usd`, `max_input_tokens`) also while the task waits or has failed; anything else answers 409 `task_not_in_backlog` and changes nothing. |
| `DELETE /api/tasks/{id}` | Soft-delete a task (tombstone); data retained within retention window. A running task is cancelled first; one in `committing` answers 409 `task_committing` |
| `GET /api/tasks/{id}/events` | Task event timeline; supports cursor pagination (`after`, `limit`) and type filtering (`types`) |
| `POST /api/tasks/{id}/feedback` | Submit a feedback message to a waiting task. In another state 409 `task_not_waiting`, as for `done`, `test` and `review` |
| `POST /api/tasks/{id}/done` | Mark a waiting task as done and trigger commit-and-push |
| `POST /api/tasks/{id}/resume` | Resume a failed or waiting task using its existing session. 409 `task_budget_spent` while what it has spent is at or over a limit, with `cost_usd`, `max_cost_usd`, `input_tokens` (with those from and into the cache) and `max_input_tokens` in `details` |
| `POST /api/tasks/{id}/sync` | Rebase the worktrees of a waiting or failed task onto the latest default branch; 409 `task_not_stopped` otherwise |
| `POST /api/tasks/{id}/test` | Trigger the test agent for a task |
| `GET /api/tasks/{id}/commits` | Task commits and patches kept across feedback turns and retries |
| `GET /api/tasks/{id}/diff` | Git diff of task worktrees versus the default branch |
| `GET /api/tasks/{id}/logs` | Live log stream for a running task (`text/plain`, not SSE; see [Live Task Logs](#live-task-logs-get-apitasksidlogs)) |
| `GET /api/tasks/{id}/outputs/{filename}` | Raw Claude Code output file for a single agent turn |
| `GET /api/tasks/{id}/turn-usage` | Per-turn token usage breakdown for a task |
| `GET /api/tasks/{id}/spans` | Span timing statistics for a task |
| `GET /api/tasks/{id}/oversight` | Oversight summary for a task; `?phase=impl` (default) or `?phase=test` selects the implementation- or test-agent summary |
| `POST /api/tasks/{id}/review` | Trigger an adversarial review verification run for a waiting task; 501 `review_unsupported` on Windows |
| `GET /api/tasks/{id}/review/transcript` | Transcript of the newest review of a task. A task without a review answers an empty `session_id` and no `forks`. `truncated: true` when the transcript file could not be read to its end (an I/O error, or a record over the line cap `maxReviewTranscriptLineBytes` in `internal/handler/review_transcript.go`); `forks` then holds the rounds before that point, and the server logs the error with the session directory |
| `GET /api/tasks/{id}/trace` | Agent trace graph recorded by an agentic (topos) run |
| `GET /api/tasks/{id}/pr` | `{"repository": "owner/name", "branch": "…", "branch_on_github": true, "pull_request": {…} \| null}`: the open pull request of the task's branch, and whether GitHub has the branch. `repository` is empty when there can be none, because the task has no branch or no folder from github.com |
| `POST /api/tasks/{id}/pr` | Create a pull request from the task branch (brokered GitHub credential). The branch has to be on GitHub: 409 `task_branch_not_pushed` otherwise |
| `POST /api/tasks/{id}/pr/comment` | Comment on the task's pull request |
| **File Explorer** | |
| `GET /api/explorer/tree` | List one level of a workspace directory |
| `GET /api/explorer/stream` | SSE stream of file tree change notifications |
| `GET /api/explorer/file` | Text of a file of the workspace as it is, with its version in `ETag`; for a file that is no text the header `X-File-Binary` and `{binary, size}` |
| `PUT /api/explorer/file` | Save the text of a file. `If-Match` names the version the text started from; 409 `file_changed` when the file has changed since. Without the header the file is replaced |
| `GET /api/explorer/file/stream` | SSE stream of change notifications for a single file |
| `GET /api/explorer/task-prompts` | List backlog (and optionally waiting) tasks as virtual entries for the explorer Task Prompts section |
| **OAuth authentication** (agent CLI sign-in) | |
| `POST /api/auth/{provider}/start` | Start OAuth flow; returns `{authorize_url}` |
| `GET /api/auth/{provider}/status` | Poll flow status; returns `{state, error?}` |
| `POST /api/auth/{provider}/cancel` | Cancel an in-progress flow |
| **Admin** | |
| `POST /api/admin/rebuild-index` | Rebuild the in-memory search index from disk |
| **Spec tree & graph** | |
| `GET /api/specs/tree` | Full spec tree: per spec its folder, header, progress, whether it can be dispatched and what blocks it |
| `GET /api/specs/stream` | SSE: spec tree change notifications |
| `GET /api/graph` | Unified spec+task dependency graph (nodes, typed edges, critical path, blocked set) for Mission Control |
| `GET /api/specs/stale-candidates` | List complete specs whose files changed after the spec was last updated |
| `POST /api/specs/dismiss-stale-candidates` | Dismiss all pending stale-candidate flags |
| `POST /api/specs/transition` | Spec lifecycle transition. Body `{action, workspace?, ...}`: dispatch and undispatch take `paths[]` (dispatch also `run`) and return the specs with their tasks, and those left out with a code and a message; every other action takes one `path` and returns `{path, status}` |
| **Spec comments & coordination** | |
| `GET /api/spec-comments` | List inline spec comment threads |
| `POST /api/spec-comments` | Forward a spec-comment op (create/reply/resolve/reopen) up the coordination connection; the coordinator is authoritative and echoes the result over SSE |
| `GET /api/spec-comments/stream` | SSE: spec comment updates |
| `GET /api/coordination/status` | Report whether the coordination opt-in is enabled (and available) |
| `POST /api/coordination/opt-in` | Flip the coordination opt-in (the data-boundary gate). Body `{enabled}` |
| **Artifacts** | |
| `GET /api/artifacts` | List the web files under `artifacts/` in the workspace, each with the address that opens it for some hours (see [Artifacts](#artifacts)) |
| **Documentation** (embedded in the binary; no workspace needed) | |
| `GET /api/docs` | List the pages (`{slug, title, category, section, order}`) in reading order |
| `GET /api/docs/{slug...}` | Serve one page as `text/markdown` |
| `GET /api/docs-search` | Search titles and text for `?q=`, at most 20 hits; backs the command palette |
| `GET /api/docs-asset/{path...}` | Serve a picture that a page refers to; other files are 404 |
| **Whiteboard** | |
| `GET /api/whiteboard` | Read the whiteboard of the workspace, with its version in `ETag` |
| `PUT /api/whiteboard` | Save the whiteboard (it has a body limit of its own); `If-Match` as for a file, 409 `whiteboard_changed` |
| **Agent session** | |
| `GET /api/agent` | Agent session status (running or not) |
| `POST /api/agent` | Start the agent session (idempotent) |
| `DELETE /api/agent` | Stop the agent session. Refused with 409 `chat_agent_elsewhere` while the reply is in a session about a task that the caller may not see. |
| `GET /api/agent/messages` | Retrieve conversation history. `?thread=<id>` selects the session; defaults to the active session. |
| `POST /api/agent/messages` | Send user message (triggers agent execution). Body `thread` field (or `?thread=`) selects the session. Refused with 409 while another turn runs (`chat_busy`, with `details.thread_id` unless that session is about a task the caller may not see), when the session is about a task and the message about a spec or the other way round (`chat_about_task`, `chat_about_specs`), and when the task the session refines has started or is gone (`chat_task_started`, `chat_task_gone`). A refused message is not stored. |
| `DELETE /api/agent/messages` | Clear a session's conversation history and resume state (`?thread=<id>`). |
| `GET /api/agent/messages/stream` | Stream agent response tokens for the in-flight session. Returns 204 when `?thread=<id>` does not match the session that owns the exec. |
| `POST /api/agent/messages/interrupt` | Interrupt current agent turn. `?thread=<id>` must match the in-flight session, else 409 `chat_not_running`. |
| `POST /api/agent/undo` | Undo the caller session's most recent planning round via a forward `git revert` commit (original commit stays in history; revert commit carries `Plan-Thread: <id>` and an incremented `Plan-Round`). `?thread=<id>` selects the caller's session. Task-mode sessions rewind via events instead of git. Cancels dispatched board tasks whose linkage was added by the reverted commit. 409 with `chat_undo_conflict` when later changes are in the way and nothing was undone, `chat_undo_edits_stashed` when the round is undone and the uncommitted edits stay in the git stash, and `chat_nothing_to_undo`; the first two carry `details.workspace` and `details.round`. |
| `GET /api/agent/commands` | List available slash commands |
| `POST /api/agent/tool/update_task_prompt` | Change a task's prompt in the name of a task-mode agent session, for scripts; the chat itself changes it through the reply of the agent |
| **Agent sessions** | |
| `GET /api/agent/sessions` | List non-archived sessions; `?includeArchived=true` includes archived ones. Returns `{threads, active_id, busy_thread_id}`. |
| `POST /api/agent/sessions` | Create a new session. Body `{name?, focused_task?}`; an omitted name becomes `Chat N`, a task makes it a session about that task. |
| `PATCH /api/agent/sessions/{id}` | Mutate a session. Body `{name}` renames; `{state}` transitions it; `archived` hides it from the tab bar (409 `chat_busy` if in-flight), `visible` restores it, `active` records the UI's active session (409 `chat_archived` for an archived one). |
| `DELETE /api/agent/sessions/{id}` | Delete an archived session and its stored conversation; 409 `chat_not_archived` for a visible one |
| **Principal & sign-in** (available by default against `auth.latere.ai`; `WALLFACER_CLOUD=true` only forces login, anonymous local use stays first-class) | |
| `GET /login` | Begin the hosted sign-in flow. Answers 503 with the error `redirect_sign_in_unavailable` on an instance bound to a port its default redirect URL does not name; the org switch below answers the same error there, before clearing the session |
| `GET /callback` | OAuth2 authorization-code callback; sets the session cookie |
| `GET /logout` | Clear the session cookie and redirect to the sign-in page |
| `GET /logout/notify` | Front-channel logout: clear the local cookie when the user signs out centrally |
| `GET /api/me` | Return the current principal (user + active org), or 204 when unauthenticated |
| `GET /api/auth/orgs` | List the user's organizations; 204 when there is none or nobody is signed in |
| `PATCH /api/auth/me` | Mutate the signed-in principal (currently only `org_id`); clears the session and redirects to `/login?org_id=<target>` to switch the active organization |
| `POST /api/me/switch-org` | Switch the active organization (latere-ui session convention); validates membership, clears the session, returns `{redirect}` to `/login?org_id=<target>` |
| **Local device-code sign-in** (RFC 8628; local mode) | |
| `POST /api/auth/device/start` | Start a device-code flow; returns the user code and verification URI |
| `GET /api/auth/device/poll` | Poll the in-flight flow; returns `{status: idle\|pending\|done\|denied\|expired}`. The `done` response also sets the session cookie (minted from the issued token via `oidc.SessionFromToken`), so a subsequent `/api/me` reflects the sign-in. |
| `POST /api/auth/device/cancel` | Cancel the in-flight device-code flow |
| **GitHub** (brokered through the signed-in latere.ai account's GitHub App connection) | |
| `GET /api/github/auth/status` | Connection status: available/connected, login, account, permissions, expiry, manage URL |
| `POST /api/github/auth/connect` | Return the install URL on the auth service to connect GitHub; no wallfacer-side OAuth dance |
| `POST /api/github/auth/disconnect` | Drop the stored brokered token for the calling principal |
| `POST /api/github/pulls` | Create a pull request |
| `POST /api/github/comments` | Create an issue/PR comment |

### Triggering Task Execution

When a `PATCH /api/tasks/{id}` request moves a task to `in_progress`, the handler:

1. Checks the limit of parallel tasks and changes the status in the store. At the limit the request is refused.
2. Calls `h.runner.RunBackground`, which starts the run in a goroutine of its own. The agent goes on with its earlier session if the task has one and does not ask for a fresh start.
3. Returns `200 OK` with the task; the client does not wait for the run.

Feedback, resuming, testing and committing work in the same way.

### Routes outside the contract

`BuildMux` mounts a few endpoints that are intentionally absent from `internal/apicontract/routes.go`, since they do not follow the browser-client REST contract:

| Method + Path | Purpose |
|---|---|
| `GET /artifact/{ticket}/{path...}` | One file of the artifacts, opened by the ticket in the address (see [Artifacts](#artifacts)) |
| `GET /metrics` | Prometheus text exposition (see [Metrics Reference](#metrics-reference)). Outside the contract because its routes need the server key, which a scraper cannot present |
| `/internal/sandbox-proxy/llm/anthropic/` | Trust-plane LLM proxy (Anthropic). Forwards only `POST /v1/messages` and `POST /v1/messages/count_tokens`; every other path 404s |
| `/internal/sandbox-proxy/llm/openai/` | Trust-plane LLM proxy (OpenAI). Forwards only `POST /v1/chat/completions`, `POST /v1/responses`, `POST /v1/embeddings`, `GET /v1/models`; every other path 404s |
| `/api/` | Any address under it that no route has: 404 with the code `unknown_endpoint`, or 405 with `method_not_allowed` for a known address with another method (`MountUnknownAPI`, `internal/handler/unknown_api.go`). `wallfacer web` does the same |
| `GET /` | Serves the embedded SPA: a file of the build (`assets/` and `fonts/` with a long-lived `Cache-Control`), the index page for an address without a file extension, so client-side routes survive a hard load, and 404 for a missing file |

The `/internal/sandbox-proxy/*` endpoints are server-to-server calls the sandbox credential sidecar makes, not part of the browser contract. They are wired unconditionally. `BearerAuth` lets them through, because their token is not the server key. They respond 503 when `SandboxProxyConfig.Enabled` is false (local runs with no provider key). When `SANDBOX_PROXY_AUTH_URL` is set, requests are validated against the JWKS built from `SANDBOX_PROXY_AUTH_JWKS_URL` and `SANDBOX_PROXY_AUTH_ISSUER`. When it is unset no validator is built, and `requireClaims` fails closed: an enabled proxy rejects every trust-plane request with 503 rather than treating the caller as anonymous-but-authorized.

## Request Middleware Chain

The HTTP server wraps the `ServeMux` in a layered middleware chain. Each request passes through these layers in order:

```mermaid
flowchart TD
    Request --> Trace["otel.Handler<br/>(latere.ai/x/pkg/otel)"]
    Trace --> Logging["loggingMiddleware<br/>(cli/middleware.go)"]
    Logging --> CSRF["CSRFMiddleware<br/>(handler/middleware.go)"]
    CSRF --> Bridge["sessionTokenBridge<br/>(cli/coordination.go)"]
    Bridge --> Cookie["CookieAuth<br/>(internal/auth)"]
    Cookie --> Optional["OptionalAuth<br/>(internal/auth)"]
    Optional --> Bearer["BearerAuthMiddleware<br/>(handler/middleware.go)"]
    Bearer --> Force["ForceLogin<br/>(handler/force_login.go)"]
    Force --> Mux["ServeMux route matching"]
    Mux --> Principal["RequirePrincipalMiddleware<br/>(per-route,<br/>handler/handler.go)"]
    Principal --> FolderGuard["RequireFolderMiddleware<br/>(per-route,<br/>handler/handler.go)"]
    FolderGuard --> BodyLimit["MaxBytesMiddleware<br/>(per-route,<br/>handler/middleware.go)"]
    BodyLimit --> Admin["RequireSuperadmin<br/>(per-route,<br/>handler/handler.go)"]
    Admin --> Handler["Handler method"]
```

The chain is assembled in `withMiddleware` (`internal/cli/middleware.go`), and the checks of a single route in `endpoint.guarded` (`internal/cli/endpoints.go`). `CSRFMiddleware` is unconditional. `ForceLogin` is only inserted in cloud mode.

### What each middleware does

| Layer | Location | Behavior |
|---|---|---|
| **Logging** | `cli/middleware.go` `loggingMiddleware()` | Wraps the response writer to capture status codes. Logs every API request with method, path, status, and duration. Records `wallfacer_http_requests_total` counter and `wallfacer_http_request_duration_seconds` histogram. Uses `r.Pattern` for route labels; unmatched requests (404, empty `r.Pattern`) collapse to a single `route="<unmatched>"` series to bound label cardinality. |
| **CSRF** | `handler/middleware.go` `CSRFMiddleware()` | Unconditional. For mutating methods (POST, PUT, PATCH, DELETE), validates that the `Origin` or `Referer` header matches the server's host:port. GET/HEAD/OPTIONS pass through. Requests with no Origin/Referer also pass (for CLI/API clients). |
| **Session token bridge** | `cli/coordination.go` `sessionTokenBridge` | Writes the tokens of a signed-in browser session to the token file of the machine, so that signing in through the console signs in the server's own calls to latere.ai as well. Does nothing in cloud mode, where a session is used only for the request it came with. |
| **CookieAuth** | `internal/auth` `CookieAuth(authClient, next)` | Resolves the session cookie into a principal (user + org claims) and injects it into the request context. No-op when the request has no cookie. Takes the auth client and the next handler (no JWT validator). |
| **OptionalAuth** | `internal/auth` `OptionalAuth(jwtValidator, next)` | If a `Bearer` JWT is present, validates it against the configured JWKS and puts the caller (`*authkit.Identity`) into the request context. JWT wins over the cookie when both are present; missing tokens pass through. |
| **BearerAuth** | `handler/middleware.go` `BearerAuthMiddleware()` | Requires `Authorization: Bearer <key>` on all requests except: the console, which is every `GET`/`HEAD` that no route takes and that is not under `/api/` or `/internal/` (see `openMatcher`), `GET /metrics`, the files of the artifacts, which a ticket opens (see [Artifacts](#artifacts)), the sandbox proxy, which checks its callers itself, the two requests of the redirect sign-in (`GET /login`, `GET /callback`) when the TCP peer is loopback or in cloud mode, `/logout` and `/logout/notify` in cloud mode, and routes marked `KeyInURL` in `internal/apicontract/routes.go` (streams, the terminal, pictures of the docs, raw outputs), which also accept the key as `?token=<key>`, because a browser opens them without a way to set a header. An identity already populated by CookieAuth or OptionalAuth stands in for the key in two cases only: in cloud mode, from any peer, so cookie-only browser requests succeed alongside script clients; and outside cloud mode, from a loopback TCP peer, which the index page hands the key to anyway. Outside cloud mode a peer on another host needs the key whatever identity it presents. Outside cloud mode `/logout` and `/logout/notify` are not exempt: a signed-in browser on this machine reaches `/logout` through its session. Without a key the layer lets everything through outside cloud mode; in cloud mode it asks for an identity, and leaves `GET /api/debug/health` open. |
| **ForceLogin** | `handler/force_login.go` `ForceLogin()` | Cloud-mode only: redirects unauthenticated browser requests for the app shell to `/login`. It lets the files of the artifacts through, which come without a session. It leaves API routes alone: a request to one with neither an identity nor the key gets 401 from **BearerAuth**. Not inserted in local mode. |
| **Body limits** | `handler/middleware.go` `MaxBytesMiddleware()` | On every route: 1 MiB, or the `bodyLimit` of its entry in `endpoints` (`cli/endpoints.go`). Feedback: 512 KiB. Saving a file: 13 MiB. Whiteboard: 32 MiB. Wraps `r.Body` with `http.MaxBytesReader` to reject oversized payloads. |
| **Folder guard** | `handler/handler.go` `RequireFolderMiddleware()` | The routes whose entry in `endpoints` says `needsFolder`: creating tasks and routines, running a routine, and feedback, resume, sync, test and review of a task. Returns 503 with the code `no_workspace` while no workspace is open. `UpdateTask` asks the same when it starts a task. A server without a workspace has a store too, so every other route answers, with an empty board. |
| **Principal guard** | `handler/handler.go` `RequirePrincipalMiddleware()` | The routes whose entry in `endpoints` says `principal`. Where sign-in is configured, which it is by default in a local run too, `ListSpecComments`, `SubmitSpecComment` and `StreamSpecComments` require a signed-in principal. `SubmitFeedback` requires one in cloud mode only. It is asked before the folder guard. |
| **Administrator guard** | `handler/handler.go` `RequireSuperadmin()` | The routes whose entry in `endpoints` says `superadmin`: rebuilding the search index. It is asked last. |

## What a page may do

### The console and the website

`webserver.WritePage` sends every page with a `Content-Security-Policy` (`internal/webserver/policy.go`). Scripts come from the server only, and a script in the page itself is allowed by the hash of its text: the one that sets the theme, and the one with the configuration of the console. Text of an agent that ever got into the page as HTML could therefore not run. The policy also keeps the page out of any frame. The comment in the file says what is allowed beyond the server and for what.

`Referrer-Policy: same-origin` keeps the address of the console, which can hold the key, from other websites. Answers of the API carry `X-Content-Type-Options: nosniff`, so that a file of the workspace is never taken for a script of the server.

Three things in the libraries do not fit the policy, and `frontend/vite.config.ts` changes them in the build: text that is run as a script to find the global object, the address of esm.sh for the fonts of Excalidraw, which the build carries in `/fonts/`, and the worker in which Excalidraw cuts the fonts of an exported drawing. `make ui-test` fails when the browser refuses something.

### Artifacts

A page in `artifacts/` was written by an agent, so it gets no rights in the console:

- Its address has a ticket in the path, `/artifact/<ticket>/report/index.html`, and no key. `GET /api/artifacts` gives the addresses, and only to a caller who has the key or, in cloud mode, is signed in and may see the workspace. The files themselves cannot ask for a session, because the browser sends none for this page: whoever has an address can read the folder until the ticket ends, also after a sign-out. A ticket reads one folder of artifacts and nothing else (`internal/handler/artifact_tickets.go`). It is valid for 12 hours and is replaced in the list after 6, so an address works for at least 6 hours. Tickets are in memory and end with the server.
- Every answer carries the policy `sandbox` without `allow-same-origin`, and the frame of the console has the same sandbox. The page therefore has no origin, in the frame and in a tab of its own. It cannot read an answer of the API or the console around it, `CSRFMiddleware` refuses what it sends, and the terminal refuses its connection.
- Because the ticket is in the path, relative addresses in the page lead to its own files with the same ticket. A page without an origin asks for modules, fonts and data as a stranger, so the answers allow every origin to read them.
- `Referrer-Policy: no-referrer` keeps the ticket from other websites. The address is neither logged nor traced.

A cookie on the path `/artifact/` would not do. A browser takes what a page without an origin loads for a request of another site and sends no cookie with it. With an origin the page could read the key in the page of the console.

## SSE Live Updates

The task stream sends every change of a task as it happens:

```mermaid
sequenceDiagram
    participant UI
    participant Handler
    participant Store

    UI->>Handler: GET /api/tasks/stream (SSE)
    Handler->>Handler: Register subscriber channel

    Handler->>Store: ListTasksAndSeq()
    Handler-->>UI: snapshot, all tasks
    Store->>Store: save a change
    Store->>Handler: notify() (non-blocking)
    Handler-->>UI: task-updated or task-deleted, one task

    Note over Handler: Buffered channel (size 256)
    Note over Handler: Incremental deltas sent,
    Note over Handler: with replay buffer for reconnection
```

`notify()` uses buffered channels of size 256 (`pubsub.DefaultChannelSize`). Each state change produces a `pubsub.Sequenced[TaskDelta]` that is fanned out to all subscribers. A replay buffer (up to 512 entries, `pubsub.DefaultReplayCapacity`) enables reconnecting clients to catch up on missed deltas.

The streams of git, the files and the specs have no such source: they look at fixed intervals and send what changed, without numbers and replay.

Live task logs use a different mechanism: `GET /api/tasks/{id}/logs` streams the running agent process's live-log reader (`runner.TaskLogReader`) line-by-line. See [Live Task Logs](#live-task-logs-get-apitasksidlogs).

### Task Stream (`GET /api/tasks/stream`)

Implemented in `Handler.StreamTasks()` (`internal/handler/stream.go`).

The stream follows the workspace that is open. It subscribes to the store of that workspace **before** it reads the tasks, so that no change falls in between, and to the workspace manager. When another workspace is opened, the handler leaves the old store and goes on with the new one over the same connection. Without an open workspace it stays connected and waits.

#### Event Types

| SSE `event:` | When | `data:` payload |
|---|---|---|
| `snapshot` | On connecting, after `workspace`, or when the changes since the last event are not known | JSON array of the live tasks; with `include_archived=true` the archived ones too |
| `task-updated` | Task created, changed, archived, taken out of the archive or restored | The whole `Task` |
| `task-deleted` | Task deleted | `{"id": "<uuid>"}` |
| `workspace` | Another workspace was opened, or none is open any more | `{"id": "<workspace id>"}`, empty for none |
| `active_groups` | After the snapshot or the replay, and after each change | Task counts of every workspace with an open store |
| `heartbeat` | Every 15 seconds | `{}` |

#### Reconnection and Replay

Every `snapshot`, `task-updated` and `task-deleted` frame has an `id:` of the form `<workspace key>:<opening of the store>:<sequence number>`. The numbers of a store start again whenever it is opened, so a number is only replayed against the opening it came from. Clients pass the id back unread, in `?last_event_id` or the `Last-Event-ID` header:

- **The changes since are known** (the replay buffer holds the last 512, `pubsub.DefaultReplayCapacity`): they are sent as `task-updated` and `task-deleted`, without a snapshot.
- **They are not**, because the gap is too long, the store was opened again or the id cannot be read: the client gets a `snapshot`.
- **The id belongs to another workspace**: the client gets `workspace` and then a `snapshot`.

`ListTasksAndSeq()` reads the tasks and the current number under one lock, so that the snapshot and the changes after it fit together.

#### Backpressure and Dropped Events

`notify()` uses a non-blocking send to each subscriber channel:

```go
select {
case ch <- Sequenced[T]{Seq: seq, Value: h.cloneValue(value)}:
default: // channel full: close it and evict this subscriber
	close(ch)
	overflowed = append(overflowed, id)
}
```

If a subscriber's buffer (256 slots) is full, its channel is closed and the
subscriber is evicted, so one slow consumer cannot block every publisher. The
client sees the stream end and reconnects, where the replay buffer provides
catch-up. All deltas sent to subscribers are deep clones of the task state,
preventing data races.

#### Connection Cleanup

When the client disconnects, `r.Context().Done()` fires in the SSE loop. The deferred `store.Unsubscribe` removes the channel from the subscribers map and drains any buffered deltas to free memory. The channel is **not** closed; `StreamTasks` is always the caller of `Unsubscribe`, so there is no blocked receiver to wake.

### Wake-Only Subscribers

In addition to the full-delta channel, the store provides a lightweight `SubscribeWake()` mechanism: a `chan struct{}` with capacity 1. Rapid bursts of notifications coalesce; once the channel is full, subsequent sends are no-ops. This is used by watchers (auto-promoter, auto-retrier, etc.) that only need a "something changed" signal, not the full delta payload.

### Git Status Stream (`GET /api/git/stream`)

Implemented in `Handler.GitStatusStream()` (`internal/handler/git.go`). Unlike the task stream, git status uses a **polling ticker** (every 5 seconds) rather than store-driven pub/sub. On each tick, the handler collects `git status` for all workspaces, JSON-marshals the result, compares it byte-for-byte with the previous emission, and only sends an SSE frame if the data has changed.

### Explorer Stream (`GET /api/explorer/stream`)

Implemented in `Handler.ExplorerStream()` (`internal/handler/explorer_stream.go`). Every 3 seconds it compares the names, types, sizes and modification times in each watched folder with those of the last time: the folders of the workspace, and the ones that `?paths=` names because they are open in the list.

**Events:** `connected` (on first connect), `refresh` (with `{"paths": [...]}`, the folders that changed), `heartbeat` (every 15 seconds).

### File Stream (`GET /api/explorer/file/stream`)

Implemented in `Handler.ExplorerFileStream()` (`internal/handler/explorer_stream.go`). Tells the browser when one file has changed, from the file events of the system; a comparison every 3 seconds finds the changes that the system does not report.

**Events:** `connected` (on first connect), `changed` (with `{"path": "..."}`), `heartbeat` (every 15 seconds).

### Spec Tree Stream (`GET /api/specs/stream`)

Implemented in `Handler.SpecTreeStream()` (`internal/handler/specs.go`). Uses a **polling ticker** (every 3 seconds) to rebuild the spec tree and compare it byte-for-byte with the previous emission. Sends a `snapshot` event with the full tree data only when the content has changed.

**Events:** `snapshot` (initial and on change, with full tree JSON), `heartbeat` (every 15 seconds).

### Live Task Logs (`GET /api/tasks/{id}/logs`)

Implemented in `Handler.StreamLogs()` (`internal/handler/stream_logs.go`). The answer is `text/plain`, not SSE: the stored turns of the task first, then, while a turn is running, what its agent writes (`h.runner.TaskLogReader(id)`). `?phase=impl` and `?phase=test` select the turns before and after the start of the test. While nothing arrives, a newline keeps the connection open and detects a client that left; it is sent only between lines, never inside one. With `?format=normalized` each line is one event, and a task without output gets one that says so.

## WebSocket Terminal

`GET /api/terminal/ws` is the project's only WebSocket endpoint. It provides an interactive host shell via a PTY relay. It is a route of the contract like the others.

The handler (`internal/handler/terminal.go`) manages multiple concurrent shell sessions per WebSocket connection via a `sessionRegistry`. On connect, one session is auto-created. The relay dispatcher routes PTY output from the active session to the client and directs client input to the active session's PTY. Session switching re-resolves the active session without reconnecting.

Every session is a shell on the host. It starts in the folder that `?cwd=` names, if that lies in a folder of the workspace, and otherwise in the first folder of the workspace.

The feature is gated on `WALLFACER_TERMINAL_ENABLED` (default `true`; set to `false` to disable). The server key is accepted as `?token=` as well as in the `Authorization` header, as on every route marked `KeyInURL` in `internal/apicontract/routes.go`, since the browser `WebSocket` constructor cannot set custom headers. The upgrade also enforces a same-host `Origin` check: the origin must match the request `Host`, or both must be loopback aliases (`localhost`, `127.0.0.1`, `::1`) on the same port. A foreign origin gets 403, so a web page open in the same browser cannot dial the local shell. Requests without an `Origin` header (non-browser clients) pass.

### Message Protocol

**Client → Server (JSON text frames):**

| Type | Fields | Description |
|------|--------|-------------|
| `input` | `data` (base64) | Terminal input bytes |
| `resize` | `cols`, `rows` | Resize the active session's PTY |
| `ping` | none | Keep-alive; server responds with `pong` |
| `create_session` | none | Spawn a new host shell session |
| `switch_session` | `session` (ID) | Switch the active session |
| `close_session` | `session` (ID) | Close and remove a session |

**Server → Client (JSON text frames):**

| Type | Fields | Description |
|------|--------|-------------|
| `pong` | none | Keep-alive response |
| `sessions` | `sessions` (array of `{id, active}`) | Every shell in the order it was opened, and the one whose output follows; sent on connect and after any change |
| `session_created` | `session` (ID) | New session spawned |
| `session_switched` | `session` (ID) | Active session changed |
| `session_closed` | `session` (ID) | Session removed |
| `session_exited` | `session` (ID) | Session's shell process exited |
| `error` | `data` (string) | Error message (e.g., invalid session ID) |

**Server → Client (binary frames):** Raw PTY output from the active session.

### Architecture

- **`sessionRegistry`** (`terminal.go`): holds the shells of one connection in the order they were opened, and which of them is active. A `switchCh` channel tells the relay when the active one changes.
- **Relay goroutines** (started in `HandleTerminalWS`): the PTY→WS goroutine re-resolves the active session on each switch signal. The WS→PTY goroutine resolves `activeSession()` per message.
- **`monitorSession`**: one goroutine per shell that waits for it to end, then calls `handleSessionExit`. That removes the shell and sends `session_exited`; when it was the active one, its neighbor takes over, and the `sessions` list that names it goes out before its output. The connection ends with its last shell.
- **Frontend**: `frontend/src/terminal/connection.ts` speaks the protocol and keeps the last 100 KB of output of every shell; it reconnects by itself and keeps the text on screen meanwhile. `TerminalPanel.vue` draws the tabs and the xterm, and writes the kept output again when another shell is shown.

## Host Execution

Each task runs as a host process: the runner builds a launch spec and the host backend (`internal/executor`) execs the selected agent CLI (`claude`, `codex`, `cursor-agent`, `opencode`, or `pi`, chosen by the agent the flow step references) directly, with the task's git worktree as the working directory. There is no container daemon, image pull, or bind-mount; cancellation is `SIGTERM` then `SIGKILL` on the host process. The `topos` harness is the exception: it runs in-process through `internal/agentgraph`, with no subprocess at all.

### Process Tracking

Each launch spec is tagged with task metadata:

```
wallfacer.task.id=<uuid>
wallfacer.task.prompt=<first 80 chars>
```

These labels are set by the runner (`internal/runner/agent.go`). The host backend keeps the task's id for each running process and reports it in `Process.TaskID` on `List()`, which `Runner.ListProcesses()` passes on.

## Metrics Reference

All metrics are served at `GET /metrics` in Prometheus text exposition format via `metrics.Registry.WritePrometheus()`.

### Counters

| Metric | Labels | Description |
|---|---|---|
| `wallfacer_http_requests_total` | `method`, `route`, `status` | Total HTTP requests. Route uses `r.Pattern` (Go 1.22+) to collapse parameterised paths. |
| `wallfacer_autoimplement_actions_total` | `watcher`, `outcome` | Autonomous actions taken by autoimplement watchers (e.g. promote, retry, test, submit). |
| `wallfacer_autoimplement_phase2_miss_total` | `watcher` | Times a watcher found a task to act on, and the second look before acting found that it no longer qualified. |
| `wallfacer_worktree_restorations_total` |, | Working copies that were damaged or missing and were restored. |

### Histograms

| Metric | Labels | Buckets | Description |
|---|---|---|---|
| `wallfacer_http_request_duration_seconds` | `method`, `route` | 5ms, 10ms, 25ms, 50ms, 100ms, 250ms, 500ms, 1s, 2.5s, 5s, 10s | HTTP request latency distribution. |

### Gauges (scrape-time)

These are computed on each `/metrics` scrape via registered collector functions:

| Metric | Labels | Description |
|---|---|---|
| `wallfacer_tasks_total` | `status`, `archived` | Number of tasks grouped by status and archived flag. |
| `wallfacer_running_containers` |, | Number of running task processes currently tracked (legacy metric name; the value counts host processes). |
| `wallfacer_background_goroutines` |, | Number of outstanding background goroutines tracked by the runner's `trackedwg.WaitGroup`. |
| `wallfacer_store_subscribers` |, | Number of active SSE subscribers listening for task state changes. |
| `wallfacer_failed_tasks_by_category` | `category` | Number of currently-failed (non-archived) tasks grouped by failure category. |
| `wallfacer_circuit_breaker_open` |, | 1 when the launch circuit breaker is open (executor unavailable), 0 when closed. |

## Token Tracking & Cost

Per-turn usage is extracted from the agent JSON output and accumulated on the `Task`:

```
TaskUsage {
  InputTokens              int
  OutputTokens             int
  CacheReadInputTokens     int
  CacheCreationTokens      int
  CostUSD                  float64
}
```

The cost is displayed on task cards, and the total of the finished tasks in the Done column header. It persists in `task.json` across server restarts.

In addition to the aggregate `TaskUsage`, each task records:

- `UsageBreakdown`, one `TaskUsage` for each [activity](data-and-storage.md#activities), so that the page of the task can show what each kind of work has cost.
- Per-turn `TurnUsageRecord` entries accessible via `GET /api/tasks/{id}/turn-usage`, providing detailed per-turn token consumption, stop reasons, and sub-agent labels.

## Task Search

`GET /api/tasks/search?q=<text>` and the `q` of `GET /api/tasks?archived=true` read a text the same way as the filter over the board in the console (`frontend/src/board/taskFilter.ts`); on the server it is `taskFilter` in `internal/store/task_filter.go`:

- `#bug` and `#"needs review"` name tags. The task has to have each of them, as a whole and whatever the case.
- Every other word has to be in the title, the prompt, the tags or the oversight, or begin the id.

The search answers `TaskSearchResult` objects, the last changed first and at most 50, with the field in which the first word was found and a snippet around it.

The search index is maintained in-memory and updated on task changes. Use `POST /api/admin/rebuild-index` to manually rebuild if needed.

## Span Instrumentation

Key execution phases are instrumented with `span_start` / `span_end` trace events. Each span carries a `SpanData` payload with a `Phase` (e.g. `worktree_setup`, `agent_turn`, `commit`) and an optional `Label` to differentiate multiple spans of the same phase.

- `GET /api/tasks/{id}/spans` returns all span events for a task, useful for profiling turn latency
- `GET /api/debug/spans`: aggregate span timing statistics across all tasks

## Event Pagination

`GET /api/tasks/{id}/events` supports two modes:

**No query params (backward-compatible)**: returns the full event list as a plain JSON array:

```json
[{"id": 1, "event_type": "state_change", ...}, ...]
```

**With any of `after`, `limit`, or `types` present**: returns a paginated envelope:

```json
{
  "events": [...],
  "next_after": 42,
  "has_more": true,
  "total_filtered": 150
}
```

### Query Params

| Param | Type | Default | Description |
|---|---|---|---|
| `after` | int64 | `0` | Exclusive event ID cursor. Only events with `id > after` are returned. Use `next_after` from the previous response to advance the cursor. |
| `limit` | int | `200` | Maximum events per page. Must be >= 1; values > 1000 are silently capped to 1000. |
| `types` | string | (all) | Comma-separated list of event types to include. Unknown types return 400. Valid values: `state_change`, `output`, `error`, `system`, `feedback`, `span_start`, `span_end`, `prompt_round`, `prompt_round_revert`. |

### Response Fields

| Field | Description |
|---|---|
| `events` | The current page of events, ordered by ascending ID. |
| `next_after` | The ID of the last event in this page; pass as `after` to get the next page. `0` when the page is empty. |
| `has_more` | `true` if there are additional events beyond this page. |
| `total_filtered` | Total number of events matching the query (respecting `after` and `types` but ignoring `limit`). Useful for progress display. |

### Pagination Walk Example

```
GET /api/tasks/{id}/events?limit=100&types=output
-> { events: [...100 items], next_after: 347, has_more: true, total_filtered: 250 }

GET /api/tasks/{id}/events?after=347&limit=100&types=output
-> { events: [...100 items], next_after: 503, has_more: true, total_filtered: 250 }

GET /api/tasks/{id}/events?after=503&limit=100&types=output
-> { events: [...50 items], next_after: 553, has_more: false, total_filtered: 250 }
```

### Validation

The handler returns 400 for:
- `after` that is not a non-negative integer
- `limit` that is not a positive integer (including 0)
- Any unrecognised value in `types`

## Store Concurrency

`store.go` manages an in-memory `map[uuid.UUID]*Task` behind a `sync.RWMutex`:

- Reads (`ListTasks`, `GetTask`) acquire a read lock
- Writes (`CreateTaskWithOptions`, the `UpdateTask*` family, `UpdateTaskStatus`) acquire a write lock, change a copy of the task, write it to disk atomically (temp file + `os.Rename`), and only then put it into memory
- After every write, `notify()` is called to tell the subscribers, with the lock still held

Event traces are append-only. Each event is written as a separate file (`traces/NNNN.json`) using the same atomic write pattern. Files are never modified after creation.

## Graceful Shutdown

The server handles `SIGTERM` and `SIGINT` via `signal.NotifyContext`, which creates a cancellable context shared by all background goroutines and the HTTP server's `BaseContext`.

```mermaid
sequenceDiagram
    participant OS as OS Signal
    participant Ctx as signal.NotifyContext
    participant Srv as http.Server
    participant Watchers as Automation Watchers
    participant Runner as Runner

    OS->>Ctx: SIGTERM / SIGINT
    Ctx->>Ctx: cancel context
    Note over Ctx: All SSE handlers exit<br/>(request contexts derived from base)
    Note over Ctx: All automation watchers exit<br/>(select on ctx.Done())

    Ctx->>Srv: srv.Shutdown(5s timeout)
    Note over Srv: Stop accepting new connections<br/>Wait up to 5s for in-flight requests

    Note over Srv: Stop the agent of the chat

    Srv->>Runner: r.Shutdown()
    Note over Runner: 1. Cancel shutdownCtx, which ends the agents<br/>2. Wait for backgroundWg<br/>   (logs pending labels every 3s)

    Note over Srv: "shutdown complete" logged
```

### Shutdown sequence in detail

1. **Signal received**. `signal.NotifyContext` cancels the base context. All SSE handlers and automation watchers detect `ctx.Done()` and exit their loops.

2. **HTTP server shutdown**. `srv.Shutdown()` is called with a 5-second timeout. This stops accepting new connections and waits for in-flight requests to complete. SSE handlers exit promptly because their request contexts (derived from `BaseContext`) are already cancelled.

3. **Chat**. The agent of the chat is stopped.

4. **Runner shutdown**. `r.Shutdown()` performs:
   - Cancels `shutdownCtx` via `shutdownCancel()`, which ends the processes of all running agents.
   - Waits for all tracked background goroutines via `backgroundWg.Wait()`, without a time limit, logging pending labels every 3 seconds so operators can see what is still running.

5. **Interrupted tasks keep their status**. A task whose agent was ended stays `in_progress` on disk, and the next start decides what becomes of it, see [Crash Recovery](task-lifecycle.md#crash-recovery).

6. **Telemetry**. The traces, metrics and log records that are still held back are sent.

## See Also

- [Architecture](architecture.md): the parts of the program, the way of a task through them, and the locks
- [Automation](automation.md): what the server does with tasks by itself, and what makes it stop
- [Task Lifecycle](task-lifecycle.md): the states of a task, and what happens in a run
- [Working Copies and Git](git-worktrees.md): the working copy of a task, and how its work is committed and merged
