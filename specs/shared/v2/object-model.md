---
title: "v2 Object Model: Kinds, Relations, and Who Owns Each Fact"
status: drafted
depends_on: []
affects:
  - internal/store/
  - internal/workspace/
  - internal/agentsession/
  - internal/agents/
  - internal/spec/
  - internal/runner/
  - internal/handler/
  - docs/internals/data-and-storage.md
effort: large
created: 2026-12-06
updated: 2026-12-06
author: changkun
dispatched_task_id: null
---

# v2 Object Model: Kinds, Relations, and Who Owns Each Fact

## Overview

The data model every v2 surface reads and every v2 operation writes. It names
fifteen kinds, the relations between them, and for each fact the one place
that owns it. It is deliberately the first v2 spec: the board, the spec tree,
the whiteboard, project threads and ambient agents are views over these kinds,
and v1 shows what happens when each view brings its own state instead.

The depth here is kinds, fields, enums and relations. Transition tables, policy
rules and the operations API belong to the specs listed under
[What this spec leaves to others](#what-this-spec-leaves-to-others).

## Current State

v1 has three stores that do not know about each other.

- **Tasks.** `Task` in `internal/store/models.go` is one record per card,
  written to `~/.wallfacer/data/<data-key>/<uuid>/task.json`. It holds the
  instructions (`Prompt`, `Title`), the lifecycle (`Status`), the state of the
  latest execution (`SessionID`, `Turns`, `Result`, `StopReason`, `Usage`,
  `Environment`), and the git state (`WorktreePaths`, `BranchName`,
  `CommitHashes`, `BaseCommitHashes`, `SnapshotDiffs`), the last four as maps
  keyed by host repo path. A retry overwrites the execution fields and folds
  the previous attempt into a `RetryRecord` whose result is cut to 2000
  characters. Fields of
  removed features stay on the record so old files load: `FlowID`, `Kind`,
  `SandboxByActivity`, `Model`, `RefineSessions`.
- **Events.** `TaskEvent` is a per-task trail under `traces/`. One stream mixes
  state changes, agent output and timing spans. Nothing outside a task has a
  trail.
- **Conversations.** `SessionMeta` and `Message` in `internal/agentsession/`
  live under `~/.wallfacer/agent-sessions/<fingerprint>/`. A conversation
  relates to a spec or a task only through `FocusedSpec` and `FocusedTask` on
  each message.
- **Specs.** Markdown files in the repo, parsed by `internal/spec/`. A leaf
  links to its task through frontmatter `dispatched_task_id`; the task links
  back through `SpecSourcePath`, a relative path.
- **Workspaces.** `Workspace` in `internal/workspace/groups.go` is one folder
  with a stable `ID` and `DataKey`. A task belongs to a workspace only by the
  directory its file sits in.

## Lessons carried from v1

Each row is a feature that returns in v2, the reason the archive records for
its removal or revision, and what the model does differently. Where the
archive records only that the feature was asked to go, the row says so.

| Returning | Recorded in the archive | What the model does |
|---|---|---|
| Pull requests | No pull request was stored; it was looked up by branch name on every call, so a merged or closed one vanished from its task. Nothing pushed the task branch. Whether the board or GitHub owned the merge stayed an open question (`specs/.archive/intent/github-integration/pull-request.md`). | A [change](#change) stores the pull request's number and URL and says through `landing` which side merges. |
| Several repos | Workspace identity was a hash of the folder set, so editing the set orphaned history; an inventory found 26 data directories behind 9 workspaces (`specs/.archive/local/workspace-model.md`). Relative spec paths were ambiguous across folders. | A [repo](#repo) has an id no field derives. A task targets one repo, so no field is a map keyed by path. A spec is addressed by repo and path together. |
| Task dependencies | No reason recorded beyond the removal request. Pitfalls recorded: a dependency on a spec not yet dispatched was dropped silently, and dependencies were invisible on the board (`specs/.archive/local/spec-coordination/spec-coordination/spec-planning-ux/dispatch-workflow/dispatch-api.md`, `specs/.archive/local/spatial-canvas.md`). | `depends_on` holds ids of tasks that exist. Dispatching a subtree creates every leaf's task in one operation so no edge is dropped. "Blocked" is derived and shown on the card. |
| Scheduled agents | No pain recorded beyond the removal request. Pitfalls recorded: a routine was a task with `Kind: routine`, so every automatic path had to filter it out (`specs/.archive/local/routine-tasks/task-kind-and-fields.md`), and a firing moved its task straight to in progress and started it (`specs/.archive/local/routine-tasks/engine-integration.md`). | A [trigger](#trigger) is its own kind. A firing creates a [run](#run) through the same admission as every other run. |
| Agent definitions | User-authored agents and flows were retired on 2026-10-02. The archive records four execution paths with four worktree and commit contracts, four names for one concept, and that a pipeline of steps was the wrong mental model (`specs/.archive/local/agent-graph-e2e-design.md`, `specs/.archive/local/unified-agent-graph-ui.md`). | An [agent](#agent) is a definition. There is no flow, step or graph kind. Every run follows one contract, and delegation is an agent creating tasks. |
| Automatic runs | The automatic review launched a duplicate run on every tick, because "should this launch?" read a field that was written only when a run finished (`specs/.archive/local/review-adversarial-verification.md`, revision of 2026-06-26). | A run is stored as `queued` before any process starts. "Is something already running for this subject?" is a query over runs. |
| Whiteboard | The scene was an opaque Excalidraw blob the server never parsed, with one writer assumed; no conversion to a spec or a task was ever specified (`specs/.archive/local/excalidraw-whiteboard.md`). | A [whiteboard](#whiteboard) scene has its own schema with a stable id per node, so a node can be the origin of a spec or a task. Writes carry a version. |
| Conversations | The rename from "planning thread" to "agent session" left the word "session" with one meaning and the harness resume id renamed to `ResumeInfo` (`specs/.archive/shared/agent-session-vocabulary.md`). | See [Vocabulary](#vocabulary): v2 keeps one meaning per word and moves the resume id onto the run. |

Three more constraints come from the same files and apply across kinds:

- Agent scratch state stays outside any tree that gets committed.
- Layout travels with the object it describes; node positions kept in browser
  storage did not survive.
- Running work is protected by a stored snapshot of its definition, which v1
  planned and never shipped.

## Principles

1. **Identity is an id.** Every stored object has an `id` that no other field
   derives. A path, a branch name and a title are attributes that can change.
2. **One owner per fact.** Each fact is stored in one place or derived from
   stored facts. The tables below mark every field `stored`, `derived` or
   `cached`. A cached field has an owner outside the store (git, the provider)
   and a refresh time. The one exception is the link between a leaf spec and
   its task, which is written on both sides because the spec file is a contract
   other tools read; one operation writes both and a test holds them equal.
3. **Intent, execution and result are three kinds.** A [task](#task) says what
   is wanted, a [run](#run) is one attempt by one agent, a [change](#change) is
   the git result. v1 held all three in one record.
4. **One actor per mutation.** Every mutation names who did it: the user, an
   agent inside a run, or the system. The same named operation serves the
   console and an agent.
5. **One log.** Every mutation appends at least one [event](#event) in the
   same atomic write. The inbox, live updates and event triggers read that log
   and nothing else.
6. **No special task kinds.** A template, a schedule and a conversation are
   not tasks. A kind that needs a `Kind` filter in every reader is a missing
   kind.

## Vocabulary

One word per concept across storage, API and console.

| Word | Meaning | Replaces in v1 |
|---|---|---|
| Project | The unit a person works in: threads, whiteboards, tasks, triggers, and links to repos | Workspace, as a noun in the console |
| Repo | One git repository on disk | A workspace's folder |
| Thread | A stored conversation between the user and one agent | `AgentSession`, `SessionMeta` |
| Run | One activation of one agent: from being given input until it stops | A task's execution, a chat round, a sub-agent call |
| Turn | One harness launch inside a run. Not a stored object; a segment of the run's transcript | Same meaning |
| Resume token | The id a harness accepts to continue a conversation. A field of a run | `SessionID`, `ResumeInfo.SessionID` |
| Change | The git result of a task: one branch in one repo, its commits, and its pull request | The worktree fields of `Task` |
| Agent | A stored definition: role, harness, model, instructions | `agents.Role` |
| Fleet | Not a kind. A project's agents and their active runs, as a view | "Fleet", "flow", "agent graph" |
| Trigger | A schedule or an event filter that fires an agent | A routine card |
| Inbox | The queue of items that need a person | The `waiting` column and the failed column |

"Session" is not used in v2. It named a conversation in v1's Go types and a
harness id in v1's stored tasks (`Task.SessionID`), and the rename that
settled the first never reached the second.

## Architecture

```mermaid
erDiagram
    PROJECT ||--o{ THREAD : owns
    PROJECT ||--o{ WHITEBOARD : owns
    PROJECT ||--o{ TASK : owns
    PROJECT ||--o{ TRIGGER : owns
    PROJECT ||--o{ INBOX_ITEM : owns
    PROJECT }o--o{ REPO : links
    REPO ||--o{ SPEC : contains
    SPEC |o--o| TASK : "leaf dispatches"
    TASK }o--o| REPO : targets
    TASK }o--o{ TASK : "depends on"
    TASK ||--o{ CHANGE : produces
    CHANGE ||--o{ REVIEW : receives
    THREAD ||--o{ MESSAGE : holds
    AGENT ||--o{ RUN : performs
    AGENT ||--o{ TRIGGER : "is fired by"
    RUN }o--o| TASK : "works on"
    RUN }o--o| THREAD : "answers in"
    POLICY ||--o{ AGENT : bounds
```

Containment has three roots. A **project** owns threads, whiteboards, tasks,
triggers and inbox items. A **repo** is global and contains spec files; a
project links repos and does not own them, so two projects can share one. The
**event log** is global and append-only. Agents and policies are global or
scoped to one project.

Two value types appear in many kinds:

- **Ref** `{kind, id, anchor}` points at any object. `anchor` is optional and
  addresses a part: a whiteboard node, a heading in a spec, a line in a diff.
  Its text form is `kind:id#anchor`.
- **Actor** `{type, agent, run}` where `type` is `user`, `agent` or `system`.
  `agent` and `run` are set when `type` is `agent`. v1's `Trigger` enum
  (`user`, `feedback`, `recovery`, `system`) is the same idea without the
  agent.

Every stored kind except the event carries the same header:

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `id` | UUIDv7 | stored | Identity. Time-ordered so a listing by id is a listing by creation. |
| `created_at`, `updated_at` | time | stored | |
| `created_by` | Actor | stored | Who created it. |
| `origin` | []Ref | stored | What it was made from: the whiteboard nodes behind a spec, the spec behind a task, the message behind either. Empty for an object a person made from nothing. |

`origin` is the whole of lineage. There is no generic edge table and no graph
kind: relations the system acts on are named fields, and "where did this come
from" is one field per object.

## Components

### Project

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `name` | string | stored | |
| `key` | string | stored | Two to five capitals, unique. The prefix of the project's task numbers (`HB-42`). |
| `orchestrator` | Agent id | stored | The agent that answers a new thread by default. |
| `policy` | Policy id | stored | The project-level policy. |
| `repos` | [](Repo id, default flag, landing) | stored | The linked repos. Exactly one is the default for a new task. `landing` is how a change in that repo lands unless its task says otherwise. |
| `next_task_number` | int | stored | |
| `paused_at` | time | stored | While set, admission starts no run in the project. The stop control writes it. |
| `archived_at` | time | stored | |

### Repo

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `name` | string | stored | Display name; starts as the directory name. |
| `path` | string | stored | Absolute path of the checkout. An attribute: re-pointing it keeps the id and everything that refers to it. |
| `specs_dir` | string | stored | Where spec files sit, `specs` by default. |
| `default_branch` | string | cached from git | |
| `remote` | `{provider, owner, name}` | cached from git `origin` | `provider` is `github` or `none`. |

A repo is a git repository. v1's snapshot path for folders without git does
not carry over.

### Spec

A spec stays a markdown file with YAML frontmatter, parsed by `internal/spec/`.
The frontmatter is a contract read by `wallfacer spec validate`, the spec
skills under `.claude/skills/` and the gate's spec lint, so v2 changes none of
it.

| Fact | Owner | Meaning |
|---|---|---|
| `title`, `status`, `depends_on`, `affects`, `effort`, `created`, `updated`, `author` | the file | Unchanged from v1. |
| `dispatched_task_id` | the file | The id of the leaf's one task. Unchanged. |
| Identity | derived | `(repo, logical path)`. The logical path is the one `Spec.Path` already keeps stable when a file moves under `.archive/`. |
| Index row: `repo`, `path`, `title`, `status`, `parent`, content hash | derived from the file | Rebuilt by scanning. Lets the board and the inbox read a spec's title and status without parsing files. |
| `origin` | stored, keyed by `(repo, path)` | The one thing the file does not say. |

Cardinality stays as v1 settled it: a leaf spec has at most one task, a
non-leaf has none, and the link is two-sided (`dispatched_task_id` in the file,
`spec` on the task). "Breaking a spec into tasks" is therefore two steps that
already exist: break the spec into leaves, then dispatch each leaf. The archive
records that dispatching a non-leaf was tried and reverted because it broke
progress tracking, drift propagation and impact analysis.

A leaf's task targets the repo the spec file sits in unless dispatch names
another repo the project links. A spec that needs changes in two repos is
broken into one leaf per repo.

### Task

What is wanted. A task holds no execution state and no git state.

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `project` | Project id | stored | |
| `number` | int | stored | Per-project sequence. Shown with the project key. |
| `title` | string | stored | |
| `prompt` | string | stored | The instructions an agent receives. |
| `acceptance` | string | stored | Optional free-form criteria a review reads. Not a gate. |
| `status` | enum | stored | `backlog`, `ready`, `in_progress`, `review`, `done`, `cancelled`. |
| `repo` | Repo id | stored | The one repo it changes. Null for a task that changes no code. Fixed once the task has a change. |
| `spec` | `(repo, path)` | stored | The leaf it was dispatched from, if any. |
| `depends_on` | []Task id | stored | Tasks in the same project that must be `done` first. Acyclic. Changed only while the task is `backlog` or `ready`, where it still decides whether a run may start. |
| `assignee` | Agent id | stored | The worker that runs it. |
| `landing` | enum | stored | Optional: how the task's next change lands, `merge` or `pull_request`. Empty means the value on the project's link to the repo. Read once, when a change is created. |
| `position` | int | stored | Order inside its column. |
| `archived_at` | time | stored | |
| `blocked` | bool | derived | Some task in `depends_on` is not `done`. |
| `activity` | enum | derived | `idle`, `queued`, `running`, `needs_input`, `failed`: read from the latest run on the task or on its change, and from its open inbox items. `needs_input` and `failed` hold only while the question or the failure item is open, so a task moved back to `backlog` is `idle`. |
| `usage` | Usage | derived | Sum over the runs on the task and on its changes, so a review counts toward what the task cost. |
| `change` | Change id | derived | The task's change that is neither landed nor abandoned. |

`status` is the stage a person cares about and it changes only through an
operation. It has no `running`, `waiting`, `failed` or `committing` value:
those are facts about a run or a change, and storing them a second time on the
task is how v1 came to decide launches from a stale field.

`ready` is new. `backlog` to `ready` is the statement that the task may be
worked on, which gives the autonomy policy one place to stand: an agent may be
allowed to create tasks and not to schedule them.

### Change

The git result of a task: one branch in the task's repo.

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `task` | Task id | stored | |
| `repo` | Repo id | stored | Equal to the task's repo. |
| `branch` | string | stored | Chosen when the change is created. Never recomputed from an id. |
| `base_branch`, `base_commit` | string | stored | What the branch was cut from. |
| `worktree` | string | stored | Path of the checkout while it exists; null after cleanup. |
| `commits` | []`{hash, subject, authored_at, run}` | stored | Recorded before any cleanup, so history survives the worktree. |
| `state` | enum | stored | `open`, `landing`, `landed`, `abandoned`. |
| `landing` | enum | stored | `merge`: wallfacer rebases and merges into the base branch, as v1 does. `pull_request`: the provider merges and wallfacer observes. Set when the change is created, from the task's `landing` or the project's link to the repo. The user may change it until the task enters `review` with this change, which is when a `pull_request` change is pushed. |
| `pull_request` | `{number, url}` | stored | Set once the pull request exists. |
| `pull_request.state`, `.review_decision`, `.synced_at` | | cached from the provider | `state` is `draft`, `open`, `merged` or `closed`. |
| `checks` | []`{name, source, status, commit, url}` | stored for `source: local`, cached for `source: provider` | `status` is `pending`, `passed` or `failed`. |
| `landed_commit` | string | stored | |

A task has any number of changes over time and at most one that is `open` or
`landing`. A change has at most one pull request. A task becomes `done` in the
same operation that moves its change to `landed`; a task with no repo becomes
`done` directly.

### Review

A verdict on a change at one commit.

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `change` | Change id | stored | |
| `commit` | string | stored | The head that was reviewed. |
| `author` | Actor | stored | The user, or a reviewer agent inside a run. |
| `verdict` | enum | stored | `approve`, `request_changes`, `comment`. |
| `body` | string | stored | |
| `comments` | []`{path, side, line, body}` | stored | Anchored to diff lines. |

A `request_changes` review is the cause of the next run on the task. This
replaces v1's separate feedback channel and the batching of inline diff
comments into it.

A review is not modified once written. A changed mind is a second review.

### Run

One activation of one agent, from being given input until it stops.

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `project` | Project id | stored | |
| `agent` | Agent id | stored | |
| `agent_snapshot` | object | stored | The agent's harness, model and instructions as admitted. |
| `policy_snapshot` | object | stored | The effective policy as admitted. |
| `cause` | Ref | stored | What started it: a message, a task, a trigger, a review, an inbox item, or an event. |
| `subject` | Ref | stored | What it works on: a task, a thread, a change, a spec, or nothing. |
| `status` | enum | stored | `queued`, `running`, `completed`, `needs_input`, `failed`, `cancelled`. |
| `failure` | enum | stored | When failed: `timeout`, `budget`, `harness`, `workspace`, `unknown`. v1's `FailureCategory` without the container value. |
| `continues` | Run id | stored | The earlier run whose conversation this one resumes. |
| `resume_token` | string | stored | The harness's id for the conversation. Empty for a harness that has none. |
| `workdir` | string | stored | A change's worktree, a scratch directory, or empty. |
| `turns` | int | stored | |
| `usage` | Usage | stored | Input, output and cache tokens and cost, as `TaskUsage` holds them today. Accumulated before output is parsed, so a parse failure is still charged. |
| `result` | string | stored | The agent's closing text. |
| `queued_at`, `started_at`, `ended_at` | time | stored | |

A run is written as `queued` before any process starts, and a run that has
ended is never modified. Retrying a task, resuming it with feedback and
answering a message each create a new run: a retry has no `continues`, a
resume has one. This replaces `RetryRecord`, `ExecutionAttempt`, `FreshStart`
and the per-activity usage map.

The transcript of a run (per-turn output, as `outputs/turn-NNNN.json` today)
is a set of files beside the store keyed by run id. It is not in the store and
not in the event log, and it is never inside a worktree.

A harness that has no resume token still produces a run. Nothing in the model
is keyed on the token, which is what excluded non-Claude tasks from v1's
automatic review.

### Thread and message

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `thread.project` | Project id | stored | |
| `thread.title` | string | stored | |
| `thread.agent` | Agent id | stored | Who answers. Defaults to the project's orchestrator. |
| `thread.subject` | Ref | stored | Optional: the task, spec, whiteboard or change the thread is about. |
| `thread.archived_at` | time | stored | |
| `message.thread`, `message.seq` | | stored | |
| `message.author` | Actor | stored | |
| `message.body` | markdown | stored | |
| `message.refs` | []Ref | stored | Objects the message names or attaches. |
| `message.run` | Run id | stored | For an agent's message, the run that wrote it. |

A user message causes one run of the thread's agent; the run's `continues`
points at the previous run in the thread. Tool calls and raw output are the
run's transcript, not message fields: v1's `RawOutput` on `Message` goes.

A message is not modified once written: the run it caused has read it. A
correction is a new message.

`FocusedSpec` and `FocusedTask` go too. A thread about one object says so in
`subject`; a message that mentions objects lists them in `refs`.

### Whiteboard

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `project` | Project id | stored | |
| `title` | string | stored | |
| `version` | int | stored | Incremented by each accepted write. A write names the version it read. |
| `nodes` | []Node | stored | `{id, type, x, y, w, h, text, color, parent, ref, created_by}`. `type` is `note`, `text`, `frame`, `image` or `card`. `parent` is a frame. |
| `edges` | []`{id, from, to, label}` | stored | Connectors between nodes. |

A node id is stable for the life of the whiteboard, so
`whiteboard:<id>#<node>` is a valid Ref. Converting a selection creates the
spec or the tasks with those Refs as `origin` and sets `ref` on each converted
node, which is what lets the canvas show what a note became. A `card` node is
a live reference to a task or a spec.

Positions are part of the scene. The viewport is a preference of the browser
and is not stored here.

### Agent

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `name`, `slug` | string | stored | |
| `role` | enum | stored | `orchestrator`, `worker`, `reviewer`, `utility`. |
| `harness` | enum | stored | `claude`, `codex`, `cursor`, `opencode`, `pi`. |
| `model` | string | stored | Empty for the harness default. |
| `instructions` | string | stored | |
| `scope` | `global` or Project id | stored | |
| `policy` | Policy id | stored | Optional narrowing of the project's policy. |
| `builtin` | bool | stored | A built-in is read-only and can be copied. |
| `enabled` | bool | stored | |

The role fixes what a run of the agent is given:

| Role | Working directory | Acts through |
|---|---|---|
| `orchestrator` | None; reads the project's repos | Operations on tasks, specs, whiteboards and threads |
| `worker` | The worktree of one change, writable | Files and git in that worktree |
| `reviewer` | A throwaway checkout of one change | A review |
| `utility` | None | A single reply, such as a commit message |

A project names one orchestrator. Other agents with that role exist to be
fired by triggers. There is no "ambient" role: an ambient agent is an agent
that has a trigger.

### Trigger

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `project` | Project id | stored | |
| `agent` | Agent id | stored | |
| `name` | string | stored | |
| `kind` | enum | stored | `schedule` or `event`. |
| `schedule` | `{expr, timezone}` | stored | An interval or a cron expression. |
| `missed` | enum | stored | `skip` or `fire_once`: what happens to firings missed while the process was stopped. |
| `event` | `{type, filter}` | stored | An event type and conditions on its subject. |
| `prompt` | string | stored | What the agent is asked each time. |
| `policy` | Policy id | stored | Optional narrowing. |
| `enabled` | bool | stored | |
| `last_fired_at` | time | derived | From the log. |
| `next_fire_at` | time | derived | From `schedule`. |

A firing appends an event and admits a run whose `cause` is the trigger. A
trigger has at most one active run; a firing that finds one is recorded as
skipped and starts nothing.

Automatic review is a trigger like any other: an event trigger on a change
gaining commits, whose agent has the `reviewer` role. It has no code path of
its own, which is what v1's automatic review had and what let it launch
unbounded.

### Policy

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `rules` | map of action class to verdict | stored | Verdict is `allow`, `ask` or `deny`. |
| `budget` | `{max_cost_per_run, max_cost_per_day, max_run_minutes, max_concurrent_runs}` | stored | Zero means unlimited, as in v1. |
| `confinement` | `{filesystem, network}` | stored | `filesystem` is `worktree`, `repo` or `host`; `network` is `open`, `allowlist` or `off`. |

Action classes, first cut: `read`, `edit_spec`, `edit_whiteboard`,
`create_task`, `schedule_task`, `run_code`, `push`, `open_pull_request`,
`land`, `configure`.

A policy attaches at four levels: one global default, a project, an agent, a
trigger. The effective policy of a run is the most restrictive value at each
key across the levels that apply, so a narrower level can tighten and cannot
widen. It is resolved when the run is admitted and stored on the run.

An `ask` verdict opens an inbox item that carries the operation; the operation
runs when the item is approved. Rules bind agents. The user's own actions are
not subject to them.

### Inbox item

| Field | Type | Owner | Meaning |
|---|---|---|---|
| `project` | Project id | stored | |
| `kind` | enum | stored | `approval`, `question`, `review`, `failure`, `notice`. |
| `subject` | Ref | stored | What it is about. |
| `run` | Run id | stored | The run that led to it, if any. |
| `title`, `body` | string | stored | |
| `operations` | []`{name, args}` | stored | For an approval: what runs on approve. The user may change the `args` of an open item before approving it; what runs is what the item holds then. |
| `state` | enum | stored | `open`, `resolved`, `dismissed`. |
| `resolution` | `{by, at, choice, message}` | stored | |

Items are opened and resolved by one reactor that reads the event log. A
review item opens when a task enters `review` and resolves when it leaves. A
question item opens when a run enters `needs_input` and resolves when it is
answered or the run is cancelled. A failure item opens when a run fails and
resolves when a later run for the same subject is queued, or when the task
leaves `in_progress`. It resolves on the queued run and not on the started
one, so an item that has been acted on does not offer the action a second
time. Because the same reactor closes what it opened, an item cannot outlive
its cause.

Changing the arguments of an open approval is an event of its own with the
user as actor. The operation that later runs still has the agent as actor and
the approval as cause, so the log has to show which arguments the agent asked
for and which the user set.

An approval covers both an agent stopped by an `ask` rule and an ambient agent
proposing work: the two differ only in whether a run is waiting on the answer.

### Event

| Field | Type | Meaning |
|---|---|---|
| `seq` | int | Total order across the store. |
| `id`, `at` | | |
| `project` | Project id | Empty for a global event. |
| `type` | string | `<kind>.<verb>`: `task.created`, `run.failed`, `change.landed`, `trigger.fired`. |
| `actor` | Actor | |
| `subject` | Ref | |
| `cause` | event `seq` or Ref | What led to this event. |
| `data` | object | Typed per `type`. |

The stored objects are the source of truth and the log is written with them,
not instead of them. A mutation and its events are one atomic write.

Run output and timing spans are not events. v1's `output`, `span_start` and
`span_end` event types move to the run's transcript files.

## Stored and derived

The facts most likely to be stored twice, and their one owner:

| Fact | Owner | Read by |
|---|---|---|
| A task is running | `run.status` | The card's activity badge |
| A project is paused | `project.paused_at` | Admission, the rail's stop control |
| A task failed | `run.status`, `run.failure` | The card, the inbox |
| A task waits on a person | An open inbox item | The card, the inbox |
| A task is blocked | `task.depends_on` and the status of each | The card |
| What a task cost | `run.usage` | Task detail, budgets |
| A pull request is open and green | `change.pull_request`, `change.checks` | The card, task detail |
| A change is being merged | `change.state` | Task detail |
| How a change lands | `change.landing`, set at creation from `task.landing` or the project's link to the repo | Task detail, the card |
| The conversation can be resumed | `run.resume_token` of the thread's last run | The runtime |
| A spec's title and status | The spec file | The spec tree, the board, the inbox |
| A leaf has a task | Frontmatter `dispatched_task_id` and `task.spec`, kept equal by the dispatch operation | The spec tree, the card |
| A trigger's next firing | `trigger.schedule` | The agents screen |

## Data Flow

Five walk-throughs. Each step names the object, the actor and the event. The
fixture is one project, Harbor (`HB`), that links two repos, `server` and
`web`. The console mockup uses the same fixture.

### A whiteboard becomes a landed change

1. The user selects four notes on a whiteboard and asks for a spec in the
   project's thread. *Message, user, `message.created`.*
2. A run of the orchestrator is queued with the message as cause and the
   thread as subject. *Run, system, `run.queued`, `run.started`.*
3. The run creates `specs/search/saved-searches.md` in `server` with status
   `drafted`. The index row's `origin` is the four node Refs and each node
   gets a `ref` to the spec. *Spec and whiteboard, agent, `spec.created`,
   `whiteboard.updated`.*
4. The user validates the spec. *Spec, user, `spec.status_changed`.*
5. A second run breaks it into three leaves and dispatches them. Three tasks
   are created in `backlog`: HB-41 (storage, `server`), HB-42 (API, `server`,
   depends on HB-41) and HB-43 (UI, `web`, depends on HB-42). Each task's
   `origin` is its leaf. The run asks to move the three to `ready`; the
   project's policy says `ask` for `schedule_task`, so an approval item opens.
   *Task and inbox item, agent, `task.created` three times, `inbox.opened`.*
6. The user approves and the three move to `ready`, with the agent as actor
   and the approval as cause. *Task, agent, `task.status_changed`,
   `inbox.resolved`.*
7. Admission starts a worker run on HB-41. A change is created with a branch,
   a base commit, a worktree and the `landing` its task or the project's link
   to the repo names, and the task moves to `in_progress`. HB-42
   and HB-43 stay `ready` and derive `blocked`. *Change and run, system,
   `change.created`, `run.started`, `task.status_changed`.*
8. The run completes and its commits are recorded on the change. The change's
   `landing` is `pull_request` and the policy allows `push` and
   `open_pull_request`, so the branch is pushed and a pull request opened
   before anyone reviews: the provider's checks need both. The task moves to
   `review` and the reactor opens a review item. *Run, change and inbox item,
   agent then system, `run.completed`, `change.pull_request_opened`,
   `task.status_changed`, `inbox.opened`.*
9. The provider's checks arrive and are cached on the change. The user reads
   the diff and approves. *Review, user, `review.created`.*
10. The provider reports the pull request merged. The change moves to
    `landed`, the task to `done`, the review item resolves, and HB-42 stops
    deriving `blocked`. *Change and task, system, `change.landed`,
    `task.status_changed`, `inbox.resolved`.*

A change whose `landing` is `merge` skips the push: the task enters `review`
with local checks only, and approving it is what lands it.

### A run fails and is retried

1. A worker run on HB-42 ends `failed` with `failure: timeout`. The task stays
   `in_progress`; its derived activity is `failed`. *Run, system, `run.failed`.*
2. The reactor opens a failure item whose subject is the task. *Inbox item,
   system, `inbox.opened`.*
3. The user retries from the item. A new run is queued with the inbox item as
   cause and no `continues`, and the reactor resolves the failure item. The
   failed run is not modified. *Run and inbox item, user then system,
   `run.queued`, `inbox.resolved`.*
4. Admission starts the new run. *Run, system, `run.started`.*

### The orchestrator delegates

1. The user asks in a thread for a flaky test to be fixed. *Message, user.*
2. The orchestrator's run creates HB-47 in `backlog`; the project's policy
   allows `create_task`. *Task, agent, `task.created`.*
3. The run requests that HB-47 move to `ready`. The policy says `ask` for
   `schedule_task`, so an approval item opens carrying that operation, and the
   run ends `completed` after saying so in the thread. *Inbox item and
   message, agent, `inbox.opened`, `message.created`.*
4. The user approves. The operation runs with the agent as actor and the
   approval as cause. *Task, agent, `task.status_changed`, `inbox.resolved`.*
5. Admission starts a worker run on HB-47 with the task as cause. *Run,
   system.*
6. When the task reaches `review`, the event causes a new orchestrator run in
   the thread that created the task, found through the task's `origin`. It
   continues the thread's last run and posts a status message. *Run and
   message, agent.*

The orchestrator never starts a worker directly. It changes tasks, and
admission starts runs for tasks that are `ready`, unblocked and within budget.
That is the one execution contract.

### A trigger fires into the inbox

1. "Drift watch" has a schedule trigger, daily at 09:00, `missed: fire_once`.
   The process was stopped at 09:00 and starts at 10:20; the trigger fires
   once. *Trigger, system, `trigger.fired`.*
2. A run is admitted with the trigger as cause, after the budget is checked
   and no active run for the trigger is found. *Run, system, `run.queued`.*
3. The run finds that `specs/search/ranking.md` no longer matches the code. It
   requests two operations: mark the spec stale, and create a task. The
   trigger's policy says `ask` for both. *Inbox item, agent, `inbox.opened`.*
4. The run ends `completed`. Nothing has changed in the repo or on the board.
5. The user approves. Both operations run. *Spec and task, agent,
   `spec.status_changed`, `task.created`, `inbox.resolved`.*

### A feature spans two repos

HB-42 targets `server` and HB-43 targets `web`. Each has its own change, its
own branch and its own pull request. HB-43 derives `blocked` until HB-42 is
`done`. No object holds a map keyed by repo, and nothing opens "one pull
request for the first repository in sorted order", which is what v1 did.

## Storage

The model is logical. It requires of an engine:

1. A mutation of several objects and the append of its events are atomic.
2. Queries across kinds: open inbox items by project, runs by subject and
   status, tasks by project and status, events after a sequence number.
3. Uniqueness that is enforced: a project key, a task number within a project,
   one non-final change per task, one active run per trigger.
4. Large blobs stay outside: run transcripts, whiteboard images, attachments.

v1's `FilesystemBackend` (one JSON file per task, written by rename, mirrored
in memory) meets 2 at today's scale and does not meet 1 or 3: each file is
replaced atomically, and nothing makes the write of a task file and of its
trail one step. The two candidates are a single embedded database file, or the filesystem with the
event log as a write-ahead record that is replayed at start. The choice is
open and is the first decision of the operations and event log spec.

Whatever the engine, v2 data sits under a new root beside v1's `data/`, and
v1's files stay on disk unread.

## Reuse

| Package | Use in v2 |
|---|---|
| `latere.ai/x/pkg/statemachine` | The status enums above, as v1's `TaskMachine` and the spec lifecycle already do. |
| `latere.ai/x/pkg/dag` | Acyclicity of `task.depends_on`, as for spec `depends_on`. |
| `latere.ai/x/pkg/pubsub` | Live fan-out to the console. The hub's replay buffer covers a reconnect; an older cursor is served from the stored log by `seq`. |
| `latere.ai/x/pkg/routine` | One timer per schedule trigger. Its `Schedule` interface has `FixedInterval` today; a cron schedule is added there. |
| `latere.ai/x/pkg/hostsandbox` | Enforcing `policy.confinement`, which pure-local deferred. |
| `latere.ai/x/pkg/audit` | Not used. Its envelope is the shape platform services export: it carries an organization, a replica and an OIDC subject, has no sequence number or cause, and its actor types have no agent. |

## From v1

| v1 | v2 |
|---|---|
| `Workspace` | Project and repo. |
| `Task`: prompt, title, status, position, tags | Task. |
| `Task`: session, turns, result, usage, environment, retry history | Run. |
| `Task`: worktree paths, branch, commit hashes, commit message | Change. |
| `Task.SpecSourcePath` | `task.spec`, with the repo. |
| `Task.Kind`, `FlowID`, `SandboxByActivity`, refinement fields | Gone. |
| `TaskEvent` state changes | Event. |
| `TaskEvent` output and spans | Run transcript. |
| `SessionMeta`, `Message` | Thread, message. |
| `agents.Role` and the activity constants | Agent, with a role. |
| The `waiting` and `failed` columns | Task `review`, run status, inbox items. |
| `committing` | `change.state: landing`. |
| Routine card | Trigger. |

## What this spec leaves to others

- Transition tables for task, change and run status: the board spec and the
  agent runtime spec.
- The full list of action classes, the resolution of budgets, and what
  confinement enforces: the autonomy policy spec.
- The list of operations, their arguments, and how an agent calls them: the
  operations and event log spec. So is the storage engine.
- The list of event types and each one's `data`: the same spec.
- Which events open and resolve which inbox items: the inbox spec.
- The whiteboard's rendering and editing: the whiteboard spec.
- Syncing pull requests and checks from the provider: the review and
  acceptance spec.

## Open questions

1. Whether `ready` earns its column. It is the one human gate between "an
   agent wrote this task" and "an agent is running it". Without it that gate
   has to be an approval item for every task.
2. Whether a whiteboard should also be exportable to a file in a repo, as a
   spec is. The model stores it with the project.
3. Whether a cancelled dependency blocks or releases its dependents. The model
   says a dependency is satisfied only by `done`.
4. Whether `task.acceptance` should be a list of checkable items. v1's
   criteria were one free-form field and deliberately not a gate.
5. Whether the orchestrator's follow-up run in a thread (the last step of the
   delegation walk-through) is automatic or a per-thread setting.
6. What approving a change with `landing: pull_request` does beyond recording
   the review: nothing, a merge requested from the provider, or the provider's
   auto-merge. The walk-through leaves the merge to the provider.
7. What happens to `dispatched_task_id` in spec files that carry over. The
   store starts empty, so every such id names a task the store does not hold
   and the two-sided link fails on the first read. The candidates are clearing
   the field when a repo is first linked, or treating an id the store does not
   know as "no task" on a spec that is `complete` or `archived`.

## Testing Strategy

The model is checked before any surface is built on it.

- **Invariants as store tests.** One test per rule: an id is never derived; a
  change's repo equals its task's; one non-final change per task; one pull
  request per change; a leaf's two-sided link agrees; a run exists as `queued`
  before its process and is immutable once ended; a message and a review are
  immutable once written; a task's repo does not change once it has a change;
  `depends_on` is acyclic and changes only in `backlog` and `ready`; a
  change's `landing` does not change once its task has been in `review` with
  it; every mutation has one actor and at least one event in the same write.
- **Derived facts.** A test builds runs and inbox items and asserts a task's
  `blocked`, `activity` and `usage`; no test may set them.
- **Walk-throughs as scenario tests.** The five flows above run against the
  store through the operations layer and assert the event sequence. The Harbor
  fixture is shared with the console mockup so the screens and the model
  cannot drift apart.
- **Crash consistency.** A test stops a mutation between its parts and asserts
  that after a restart either both the objects and the events are present or
  neither is.
- **Field ownership.** A test reads the table of stored fields per kind and
  fails when a struct gains a field this spec does not list, the way
  `internal/apicontract` holds the HTTP surface today.
