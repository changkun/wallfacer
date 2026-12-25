---
title: Data Boundary Enforcement
status: drafted
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - frontend/src/telemetry.ts
  - frontend/src/main.ts
  - internal/cli/web.go
effort: medium
created: 2026-04-12
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Data Boundary Enforcement

## Problem

Two paths can carry data off the user's machine, and this spec governs both:

- **Browser telemetry.** With wallfacer in cloud mode, the browser console
  records OpenTelemetry spans (how long page loads and requests take, "real
  user monitoring" or RUM). It posts them as OTLP/HTTP batches to a route of
  its own server (`POST /v1/telemetry/`), which forwards them to a collector
  in the cluster.
- **The coordination channel.** A signed-in local instance holds one outbound
  connection to wf.latere.ai (see "Coordination channel egress" and
  [coordination-plane](latere-integration/coordination-plane.md)).

A local instance that nobody signed in to, or whose user has switched
coordination off, sends nothing on either path.

The data boundary defines what telemetry may carry: span timings, service name,
HTTP method, and same-origin request URLs without the identifiers in them. It
must exclude source code, file contents, diffs, agent output, secrets, env vars,
and repo paths.

The browser instrumentations (document-load, fetch, XHR) attach attributes to
spans automatically. Without review, a `http.url` attribute can carry an
opaque-but-identifying value (a task ID, a chat ID) or, where a route has a path
or a filename in its URL, user content. For a privacy-focused product, an
unreviewed span attribute is a silent, hard-to-detect leak.

## What exists today

Built:

- The cloud-mode gate on browser telemetry: `frontend/src/main.ts` calls
  `initTelemetry` only when `import.meta.env.PROD` and
  `window.__WALLFACER__?.mode === 'cloud'`. In local mode no exporter is
  created.
- The telemetry proxy, mounted by `wallfacer web`, the server of the public
  site (`internal/cli/web.go`). The mode `cloud` is set by the other server,
  `wallfacer run` with `WALLFACER_CLOUD=true` (`internal/cli/console_page.go`),
  which mounts no proxy. So no span reaches the collector today. The two meet
  once a hosted board mounts the proxy.
- The coordination opt-in gate (`coordinationGate` in
  `internal/cli/coordination.go`), on by default for a signed-in instance and
  without effect for an anonymous one. The console can switch it on (under Plan,
  beside a spec's comments). Switching it off takes `WALLFACER_COORDINATION=0`
  or `POST /api/coordination/opt-in` with `{"enabled": false}`. What crosses the
  channel is the manifest (an instance ID, the version, the host, owner and name of each
  open repository's git remote, and a list of capabilities) and spec comments,
  each with the path of the spec in its repository, the headings above the place,
  the text it is about, and the commit it was made on.

Not built: the span attribute scrubber and allow-list in
`frontend/src/telemetry.ts`, both regression tests, and the metadata
projection the coordination allow-list governs. Hosted runs, and so their
controls, do not exist.

## Scope

Pin down and review what the SPA exports in cloud mode, and keep it reviewable
over time.

In scope:
- Inventory the SPA egress path: the SPA exporter
  (`frontend/src/telemetry.ts`), its cloud-mode gate
  (`frontend/src/main.ts`), and the proxy mount
  (`internal/cli/web.go`, `POST /v1/telemetry/`).
- Scrub identifiers from span attributes the browser exports, primarily
  `http.url`, so task IDs and chat IDs do not ride RUM spans.
- Govern the coordination channel egress: the opt-in gate (no opt-in, no
  connection, zero bytes) and the allow-list as the only thing that crosses.
- Frontend and coordination-channel tests that assert the gates, the scrubbing,
  and the allow-list hold, so a regression is caught in CI.

Out of scope:
- The proxy itself (`otel.TelemetryProxy` in `latere.ai/x/pkg/otel`) is a
  generic byte-forwarder from another repository (1 MiB body cap, forwards only
  `Content-Type`/`Content-Encoding`). It does not redact and cannot be made to
  from this repo. Redaction must happen in the SPA before export. Any
  proxy-side enforcement is an upstream `latere.ai/x/pkg/otel` change tracked
  separately.

## Design

### Egress inventory

The data path, end to end, in cloud mode:

1. `frontend/src/main.ts` gates RUM to cloud + prod + client.
2. `frontend/src/telemetry.ts` registers document-load, fetch, and XHR
   instrumentations and exports OTLP/HTTP to `/v1/telemetry/v1/traces` via a
   `BatchSpanProcessor`. It already sets `ignoreUrls: [/\/v1\/telemetry\//]`
   so the exporter does not instrument its own POSTs, and sets no
   `propagateTraceHeaderCorsUrls` so `traceparent` stays same-origin.
3. `internal/cli/web.go` mounts `otel.TelemetryProxy("/v1/telemetry")` on
   `POST /v1/telemetry/`, which forwards to `OTEL_EXPORTER_OTLP_ENDPOINT`.

The only span data that leaves the machine is the attribute set the
instrumentations produce.

### Attribute allowlist / redaction

The leak surface is span attributes, not a Go struct. The concrete identifiers
today come from same-origin request URLs the fetch and XHR instrumentations
capture as `http.url`. URL shapes the console requests include:

- `GET /api/tasks`, `POST /api/tasks`, `PATCH /api/tasks/{id}`,
  `DELETE /api/tasks/{id}`
- `GET /api/specs/tree`
- `/api/agent/sessions/{id}` (id URL-encoded)
- `/api/config`, `/api/me`
- `GET /api/explorer/file?path=…&workspace=…`,
  `GET /api/workspaces/browse?path=…`

The first ones carry opaque task IDs and chat IDs in the path. The file and
folder routes carry the absolute path of a file or a folder in the query, which
must not leave either. No route has source or diffs in its URL (content travels
in bodies, which OTel does not capture). The boundary control:

1. Install a `SpanProcessor` (or attribute hook) in `telemetry.ts` that rewrites
   `http.url` / `http.target` on every span before export: replace path
   segments that are IDs with a placeholder so the route shape is kept for
   dashboards (`/api/tasks/:id`) but the identifier is dropped.
2. Keep an explicit allowlist of attribute keys permitted to leave: span name,
   `service.name`, `http.method`, the scrubbed route template, and timing
   attributes. Drop or scrub anything else the instrumentations add.
3. Never enable `propagateTraceHeaderCorsUrls`, so `traceparent` is not sent to
   third-party hosts. This is already the case; the test pins it.

### Coordination channel egress

The second egress path is the phone-home channel: a signed-in, opted-in local
instance holds one outbound connection to wf.latere.ai (the coordinator role of
wallfacerd) carrying presence, an allow-listed metadata projection, and
spec-comment events. The data boundary governs this channel too. Three controls:

1. Opt-in gate. The connection opens only when the instance is signed in AND
   opted in to coordination, which a signed-in instance is by default until its
   user opts out. Otherwise the instance dials nothing and emits zero bytes to wf.latere.ai: no connection, no manifest, no projection
   push. The opt-in switch is the first boundary control
   on this path, the same role cloud-mode plays for RUM.
2. Allow-list as the boundary control. Only three payload classes cross:
   presence hints (which principal is online on which instance, focus), the
   enumerated metadata-projection fields (task counts, titles, statuses, actor
   subs, timestamps, usage totals), and spec-comment anchors and bodies. Source
   code, diffs, agent output, secrets, env vars, and repo paths NEVER cross. The
   projection is derived from the local `store.TaskEvent` stream, redacted to the
   allow-list before it leaves the process; nothing outside the allow-list is
   pushed.
3. Ownership of the lists. This spec owns the boundary RULE (only the three
   allow-listed classes cross) and the opt-in gate. The precise projection field
   list is owned by the metadata-projection leaf
   (`coordination-plane/metadata-projection.md`); the comment payload schema is
   owned by the archived
   [spec-comments](../.archive/cloud/latere-integration/coordination-plane/spec-comments.md)
   spec. This
   spec enforces that whatever those leaves enumerate is the only thing that
   crosses, and that an unlisted field is dropped before export.

### Remote execution egress

A third path is drafted and not built: a task whose execution target is
`hosted` runs as an agent session on the Latere platform
([hosted executor](latere-integration/topos-remote-executor.md)). Unlike the two
paths above, it sends content on purpose: the task's prompt, and the task
branch pushed to a git remote the user already configured. It is governed by a
different control from an allow-list, because there is nothing to redact:

1. Per-task choice. A task is `local` unless the user set its target to
   `hosted`. Signing in changes no task's target, and a failed hosted dispatch
   never falls back to another target on its own.
2. Named before it leaves. The first hosted dispatch in a workspace asks for
   confirmation and states what is pushed and where.
3. Nothing beside the push and the prompt. No environment variable, no local
   path, and no file outside the pushed history is sent.

The executor spec owns these controls and their tests. This spec owns the
statement that a `local` task, on any instance, makes no platform call.

### Coordination channel regression test

A test mirroring the RUM scrubber test, asserting the two invariants:

- Opted out or anonymous: the channel sends nothing. No connection is opened
  and no payload is emitted.
- Opted in: the payload the channel does send is a subset of the allow-list.
  Feed a representative `store.TaskEvent` (and a spec comment) through the
  projection/redaction step and assert the emitted field set is a subset of the
  enumerated allow-list, and that source, diffs, agent output, secrets, env vars,
  and repo paths are absent. A regression is caught in CI if the gate is removed
  or an unlisted field starts crossing.

### Regression test

A frontend test (planned as `frontend/src/telemetry.test.ts`) that:
- Asserts `initTelemetry` is only invoked in cloud mode (the gate in
  `main.ts`), so local-mode egress stays zero.
- Feeds representative URLs (`/api/tasks/abc123`,
  `/api/agent/sessions/xyz`) through the scrubber and asserts IDs are
  replaced and route shape is preserved.
- Asserts the exported attribute set is a subset of the allowlist.

## Implementation

- `frontend/src/telemetry.ts`: URL/attribute scrubber and attribute allowlist
  applied before export.
- `frontend/src/main.ts`: cloud-mode gate (already present; covered by test).
- `frontend/src/telemetry.test.ts`: gate + scrubbing + allowlist tests.
- `internal/cli/web.go`: egress mount (inventory only; no change expected).
- Documentation in `docs/internals/data-and-storage.md` describing the cloud
  RUM path and what leaves the machine.

## Test Plan

- Unit (frontend): scrubber replaces ID path segments, preserves route shape.
- Unit (frontend): exported attribute set is a subset of the allowlist.
- Unit (frontend): RUM exporter inits only in cloud mode; local mode produces
  no exporter.
- Manual: in a cloud build, capture an outbound `/v1/telemetry/v1/traces`
  payload and confirm no raw task IDs, chat IDs, paths, or content.

## Success

- The SPA exports RUM only in cloud mode; local and local-first mode emit
  nothing.
- Span attributes that leave the machine are a reviewed, scrubbed set with no
  raw identifiers or content.
- The coordination channel opens only on sign-in. A signed-in instance is
  opted in by default, which is a deliberate product decision, and an explicit
  opt-out (`WALLFACER_COORDINATION=0` or the in-app toggle) closes it. A local-anonymous or opted-out instance emits zero
  bytes to wf.latere.ai. What a connected instance sends is a subset of the
  allow-list, with no source, diffs, agent output, secrets, env vars, or repo
  paths.
- A CI test fails if either gate is removed, if the scrubber stops covering
  identifier-bearing URLs, or if an unlisted field starts crossing the
  coordination channel.
- This spec answers users who ask "what leaves my machine?":
  in cloud mode, browser RUM spans over one same-origin proxy route with
  identifiers scrubbed in `telemetry.ts`; and, only if signed in and opted in,
  presence plus an allow-listed metadata projection plus spec comments over the
  coordination channel. Opted out or anonymous, nothing leaves. Once hosted runs
  exist: additionally, for a task the user set to `hosted`, that task's prompt and
  its branch.
