---
title: Task Prompt File and Image Attachments
status: drafted
depends_on: []
affects:
  - internal/store/models.go
  - internal/store/io.go
  - internal/store/store.go
  - internal/handler/tasks_events.go
  - internal/apicontract/routes.go
  - internal/edge/endpoints.go
  - internal/runner/execute.go
  - internal/runner/worktree.go
  - internal/handler/execute.go
  - frontend/src/task/TaskForm.vue
  - frontend/src/task/newTask.ts
  - frontend/src/task/open/OverviewTab.vue
  - frontend/src/task/open/ReplyForm.vue
effort: medium
created: 2026-06-14
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Task Prompt File and Image Attachments

## Problem

The form in which a task is written (`frontend/src/task/TaskForm.vue`) accepts plain Markdown text only. There is no way to attach screenshots, diagrams, reference PDFs, or small data files for the agent to use as context. Users describe visual artifacts in prose (lossy) or paste text inline. The reply to a waiting task (`frontend/src/task/open/ReplyForm.vue`, sent to `SubmitFeedback` in `internal/handler/execute.go`) has the same gap.

## Goal

Let users drag-and-drop or click-select files and images onto the form of a task and onto the reply to a waiting one. Files are staged with the task, copied into the agent's worktree under `.attachments/`, and listed in the first-turn prompt so Claude Code's `Read` tool (native PNG/JPG/GIF/WebP and PDF support) can inspect them. No container, no `-v` mount, no base64, no CLI flag changes: the agent runs with its worktree as CWD and reads the files in place.

## Current State

- **Writing a task**: `frontend/src/task/TaskForm.vue` holds the prompt field, the flow, tags, limits and the choice of when the task begins. `NewTaskDialog.vue` shows it for a new task and `EditTaskDialog.vue` for one in the backlog. The text lives in the `newTask` store (`frontend/src/task/newTask.ts`), whose `add()` sends one request. No file input.
- **Reading a task**: the open task (`frontend/src/task/open/TaskDialog.vue` and its tabs) has no attachment surface.
- **Task model**: `internal/store/models.go`, `Task` struct. Every optional field uses `omitempty`, so adding a slice field needs no migration.
- **Per-task blob storage**: a blob is a named byte payload of one task. `Store.ReadBlob(taskID, key)` and `Store.ListBlobs(taskID, prefix)` (`internal/store/store.go`) read them; `backend.SaveBlob(taskID, key, data)` writes them (used by `internal/store/io.go` `SaveTurnOutput` for `outputs/turn-NNNN.json`, and by `oversight.json`, `summary.json`, `tombstone.json`). Keys are slash-namespaced paths under the task data dir.
- **Blob serving precedent**: `internal/handler/tasks_events.go` `ServeOutput` serves `outputs/<filename>` via `ReadBlob`, and refuses a file name with `/` or `..` in it. It is wired in `internal/edge/endpoints.go` (the `ServeOutput` entry pulls the `{id}` and `{filename}` path values). The route is declared in `internal/apicontract/routes.go` as `GET /api/tasks/{id}/outputs/{filename}`. The body limit of a route is set in the same entry of `endpoints.go`.
- **Worktree staging**: `prepareWorktrees` in `internal/runner/execute.go` calls `ensureTaskWorktrees` (`internal/runner/worktree.go`), which gives the task a worktree for every folder of its workspace, `<worktrees dir>/<taskID>/<basename>`. `workDir` in `internal/runner/home.go` picks the agent's working directory: the worktree of the first folder. The prompt is the `prompt` of the `taskRun` in `execute.go`, which `launch` hands to the agent.

## Design

### Data model

`internal/store/models.go`, new struct and one `Task` field:

```go
// Attachment is a small file staged with a task and copied into the agent
// worktree under .attachments/ for the Read tool to inspect.
type Attachment struct {
    Name        string    `json:"name"`         // sanitized basename, unique within the task
    Size        int64     `json:"size"`         // bytes
    ContentType string    `json:"content_type"` // sniffed MIME type
    UploadedAt  time.Time `json:"uploaded_at"`
}
```

```go
Attachments []Attachment `json:"attachments,omitempty"`
```

`omitempty` keeps existing `task.json` records loading cleanly (nil slice).

### Storage (store layer)

Attachments are blobs keyed `attachments/<name>`, reusing the existing backend. Add Store methods (in `internal/store/io.go` or a new `attachments.go`):

- `SaveAttachment(taskID, name, contentType string, data []byte) (*Attachment, error)`: sanitize `name` (basename only, reject `/` and `..`, normalize to a safe charset, dedupe with `-2`, `-3` suffixes against existing entries), enforce limits (10 MB per file, 100 MB total, 20 files per task), `SaveBlob(taskID, "attachments/"+name, data)`, append the `Attachment` entry to `task.Attachments`, and persist under the task write lock.
- `DeleteAttachment(taskID, name string) error`: remove the blob and the slice entry (backlog/waiting only, enforced by the handler).
- Listing reuses `ListBlobs(taskID, "attachments/")` / metadata reads `task.Attachments`.

### HTTP API

Three routes in `internal/apicontract/routes.go`, mirroring the `ServeOutput` shape, wired in `internal/edge/endpoints.go`:

- `POST /api/tasks/{id}/attachments` (`UploadAttachment`): `multipart/form-data`, field `file`, one file per request (the frontend loops). Allowed only when the task is `backlog` or `waiting`. Validate content type / extension against an allowlist (images PNG/JPEG/GIF/WebP, PDF, common text and code types), sniff MIME with `http.DetectContentType`, enforce the size cap, call `SaveAttachment`, return `201` with the `Attachment` JSON.
- `GET /api/tasks/{id}/attachments/{filename}` (`ServeAttachment`): same traversal guard as `ServeOutput`, `ReadBlob(id, "attachments/"+filename)`, `Content-Disposition: inline` so images preview in the detail view.
- `DELETE /api/tasks/{id}/attachments/{filename}` (`DeleteAttachment`): `backlog` only, `204`.

Handlers live alongside `ServeOutput` in `internal/handler/tasks_events.go` (or a new `attachments.go`).

### Worktree staging and prompt augmentation

When a task has attachments, stage them into the agent's worktree so the `Read` tool can reach them at a stable relative path.

- In `internal/runner/execute.go`, after `prepareWorktrees`, if `task.Attachments` is non-empty, write each blob into `<primaryWorktree>/.attachments/<name>` (the primary worktree is the working directory chosen by `workDir`). Add the dir to `.git/info/exclude` (or rely on it being ignored) so staged attachments never pollute the task's diff/commit. A small helper in `internal/runner/worktree.go`, e.g. `stageAttachments(worktreeDir string, atts []store.Attachment, read func(name string) ([]byte, error)) error`, owns the copy.
- On turn 1 only, append a stanza to the prompt before `launch`:

```
---
## Attached Files

These files are available in the working directory under .attachments/:

| File | Type | Size |
|------|------|------|
| screenshot.png | image/png | 45.2 KB |
| spec.pdf | application/pdf | 220 KB |

Use the Read tool on .attachments/<name> to inspect any file relevant to the task.
---
```

Subsequent auto-continue turns send an empty prompt and are unchanged. Feedback turns re-emit the full list (simplest correct behavior; refine later only if redundancy matters).

### Frontend (Vue)

- **TaskForm.vue**: add a drop zone plus a hidden `<input type="file" multiple>` below the prompt textarea, and a `pendingFiles` ref rendered as removable chips (filename, size, image thumbnail via object URL). Client-side validate extension and size before staging. `add()` in `newTask.ts` creates the task, then loops `pendingFiles` issuing one `multipart/form-data` `fetch` per file to `POST /api/tasks/{id}/attachments` (the JSON `api` client cannot send multipart), then clears state.
- **OverviewTab.vue** (the first tab of the open task): when `task.attachments` is non-empty, render a section listing each attachment with a thumbnail/icon, size, and a link to `GET /api/tasks/{id}/attachments/{filename}`. Backlog tasks get a per-file delete control calling `DELETE` and refreshing.
- **ReplyForm.vue**: the reply to a waiting task gets the same drop zone; on submit, upload files first, then post the feedback message.

### Harnesses and execution targets

The mechanism is a file in the working directory plus a prompt stanza, so it
does not depend on which harness runs the task. Every harness wallfacer
launches (the five CLI harnesses and the in-process native one) runs with the
primary worktree as its working directory and has a file-read tool. Image and
PDF understanding is the model's, so the stanza names each file's type and
leaves the choice of tool to the agent. The wording in the stanza above says
"Read tool" because that is its name in most harnesses; a harness with a
different name for it still finds the files by path.

A task whose execution target is hosted
([topos-remote-executor](../cloud/latere-integration/topos-remote-executor.md))
is out of scope here. Its session clones a pushed branch, and `.attachments/`
is excluded from git on purpose, so staged files never reach it. Sending
attachments to a hosted session is that spec's concern.

## Phasing and Acceptance Criteria

1. **Store**: `Attachment` struct and `Task.Attachments` field; `SaveAttachment` / `DeleteAttachment`; unit tests cover sanitize, dedupe, and the size/count caps.
2. **API**: upload / serve / delete handlers and routes; tests assert `backlog`/`waiting` gating, allowlist rejection, traversal-guard 400, and round-trip serve.
3. **Runner**: worktree staging plus first-turn prompt stanza; tests assert files land at `<worktree>/.attachments/<name>`, the stanza appears only on turn 1, and attachments are excluded from the task diff.
4. **Frontend**: drop zone in the task form, chips, sequential upload on create; list in the open task and delete in the backlog; drop zone in the reply.

Each phase is a self-contained commit with tests. A bug fix (per AGENTS.md) ships with a regression test that fails without the fix.

## Non-Goals

- No `claude` / `codex` CLI flag, stdin-pipe, or base64 changes: staging plus the `Read` tool is the entire mechanism.
- No large-file or dataset support: that is the in-place host-path approach in [host-mounts.md](host-mounts.md), a separate feature. This spec is small files copied into the worktree.
- No read-write attachment surface and no agent-authored attachments: attachments are immutable once uploaded.
- No attachment edits on `in_progress` / `done` / archived tasks beyond read-only display.
- No cross-task or workspace-level shared attachment library.
