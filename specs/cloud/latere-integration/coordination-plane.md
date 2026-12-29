---
title: Cloud Coordination Plane
status: drafted
depends_on: []
affects:
  - internal/coordinator/
  - internal/server/web.go
  - internal/auth/
  - internal/handler/
  - internal/store/
  - frontend/src/plan/
  - frontend/src/shell/
effort: xlarge
created: 2026-06-14
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Cloud Coordination Plane

Anchor spec for **Cloud v1 (metadata coordination)**, the lead axis of the
[latere-integration](../latere-integration.md) track. It settles where cloud
metadata coordination lives (a separate Latere service, or a mode of
Wallfacer's own server) in favor of a
coordinator **run by Wallfacer's own program** (`wallfacer web`; the public one
at wf.latere.ai was switched off in October 2026, so a team runs its own), and the [remote-control](../../identity/remote-control.md) open
question ("how does a signed-in local instance announce itself?") in favor of a
single outbound connection that every coordination capability rides.

## Problem

A plain `wallfacer run` can sign in to auth.latere.ai, and a signed-in user's
records are tied to a principal (`CreatedBy` / `OrgID`). One thing uses that
link across machines today: the comments on specs. Everything else stays between
a local instance and its own user:

- No one can see who else on their team is online (no presence).
- The user cannot see their own board from another device (no remote control).
- Org-level history / usage / team visibility has nowhere to aggregate.

Each of these, like the comments, needs the *same primitive*: a live,
authenticated channel from a local instance to a cloud coordinator keyed by
principal + org. This spec defines that channel once, and the capabilities that
ride it.

## The two axes (context)

The cloud track has two independent axes. This spec is **Axis A** only.

| Axis | What | Crosses the data boundary? | Status |
|------|------|----------------------------|--------|
| **A. Coordination plane** (this spec) | Presence, remote control, metadata projection, collaboration relay. Local stays source of truth. | Metadata + presence + spec comments only (allow-listed) | Cloud v1, lead |
| **B. Remote execution** | A task runs as a hosted agent session on the Latere platform. | Yes, the repository leaves deliberately | Cloud v2+, demand-gated |

Axis B ([hosted executor](topos-remote-executor.md)) is out of scope here. The
two share only the auth principal. The coordinator is Wallfacer's own server
role, not a platform capability.

## Core decision: relay + projection, never mirror

The coordinator is **never authoritative for local task data**. This preserves
the invariant remote-control already committed to ("latere.ai is a relay, not a
mirror; the local instance stays the source of truth"). The coordinator holds
exactly two kinds of state:

1. **Ephemeral routing + presence state** (in memory, lost on restart, rebuilt
   from reconnects): which principals are online, on which instances, focused on
   what. Never durable.
2. **A derived, allow-listed metadata *projection*** pushed from each instance's
   `store.TaskEvent` stream: counts, titles, statuses, actor subs, timestamps,
   usage totals. A read-model for org history / usage / team dashboards. It is a
   *projection of* local truth, regenerable by replay; it is never written back
   to an instance and never the system of record.

What the coordinator is **not**: a task store, a spec store, a credential store,
or a place local data is backed up. Pull the plug on wf.latere.ai and every
local instance keeps working exactly as today; only cross-instance features go
dark.

**One scoped exception:** inline spec comments are cloud-resident in v1 (see
capability 4). The coordinator is authoritative for that one collaboration
artifact, never for local task or spec *data*. The exception is bounded to
comments and is paid down by a planned git-export path.

### Why this is not "absorbing"

The platform integration forbids Wallfacer reimplementing what the Latere
platform owns: identity, sandbox runtime, file storage, model keys, the hosted
agent runtime. The coordinator does none of those. It
coordinates **Wallfacer's own domain** (specs, tasks, board presence, the
project graph) across a user's own instances. Coordinating your own concepts is
Wallfacer-owned work, the same way the local server already coordinates one
machine's tasks. It is what `wallfacer web` runs, not a new platform service.

## Architecture

```
 local wallfacer (laptop)  ──┐
 local wallfacer (desktop) ──┼──▶  outbound WSS to the comment server
 local wallfacer (teammate)──┘        (`wallfacer web`, the coordinator)
                                        ├─ presence registry (ephemeral)
                                        ├─ command router (remote control)
                                        ├─ metadata projection (per org)
                                        └─ collaboration relay (comments)
```

### The connection

On sign-in, a local instance opens **one** authenticated, long-lived outbound
connection to the coordinator (WebSocket over TLS; outbound-only, so it works
behind NAT with no inbound exposure). It carries the principal JWT; the
coordinator validates it on the same `internal/auth` path as every API request
(remote control is not an auth bypass), and takes the principal and the org from
it. The instance registers a manifest: its instance id, the Wallfacer version,
the repositories it currently serves (see below), and a capability list.
Presence adds a label for the host.

The connection is the liveness signal (heartbeat). Drop or 60 s silence ⇒ the
instance's presence is cleared. The connection is built **once** and shared by
all four capabilities, rather than per feature.

### Workspace and repo identity

A Wallfacer workspace is a set of local folders, possibly several repos, so "the workspace" is not one git remote. The collaboration unit is the **repo**
(canonical `host/owner/repo`), the only identity stable across machines and clones.
The folder-to-repo resolution stays on the client; the server stores repo
**identities**, never folder paths. Repo claims are **verified** within the org by
a layered model (default: local credential proof using the user's own git creds;
fallback: org-admin-registered repos + membership),
with the **org boundary as the security perimeter** (cross-tenant access is
structurally impossible). The full data model, storage tiers, and verification
flow are in [repo-identity](coordination-plane/repo-identity.md).

### Multiple replicas

`wallfacer web` runs one replica today. The design is for several: an instance's WSS
lands on one replica (its home) while presence and routing must span all of them.
Cross-replica state then reuses the shared managed **Valkey** (`latere-valkey`): a TTL-refreshed instance
index plus pub/sub fan-out, namespaced
`wf:coord:*`, config-gated by `WALLFACER_REDIS_URL` with an in-memory
single-replica fallback for local dev. Valkey is a cache and holds only ephemeral
coordination state; **durable, authoritative** data (spec comments, the projection
long-tail rollups) lives in **Postgres** (`latere-pg`, the `wallfacer`
database). The full design is in
[connection](coordination-plane/connection-and-presence/connection.md).

## Capabilities riding the plane

Each is a thin feature on the one connection; each becomes a child spec.

### 1. Presence (Cloud v1, lead)

Every member opening a board served by an instance connected to the coordinator
appears in an org-wide presence list, even though each runs their own instance
on their own machine. The avatar-stack / focus / typing UI is the one of
[multi-user-collaboration](../../identity/multi-user-collaboration.md); the
source of the presence list is the coordinator, which aggregates it across
instances.

#### Two deployment models, one coordinator

Both topologies are supported and are just different clients of the same
coordinator (decided: keep both as parallel deployments):

- **Local-first sync (primary).** N teammates each run their own local
  `wallfacer`, each connected outbound to the coordinator. Presence and
  collaboration aggregate across instances. This is the lead model.
- **Hosted shared (alternative).** One `wallfacer web` serves an org and members
  point browsers at it (the instance-per-org model in multi-user-collaboration).
  That hosted instance is itself one more coordinator client; its in-process
  presence and the coordinator's cross-instance presence reconcile to one list.

multi-user-collaboration's RBAC matrix, audit log, attribution, and
optimistic-concurrency are valid under **both** models; only the *source* of the
presence/collaboration feed is the coordinator.

### 2. Remote control

The user's browser on wf.latere.ai (or a phone) lists their online instances and
routes an action (view board, dispatch, cancel) to a chosen instance over the
connection. The registry, routing, per-action audit, and opt-out of
[remote-control](../../identity/remote-control.md) land here as the
command-router capability rather than on a wire of their own.

### 3. Metadata projection

Each instance pushes the allow-listed projection (above) so the org gets
history / usage / team-visibility dashboards without any instance exposing
source or diffs. This is the umbrella's coordination seam (tap `store.TaskEvent`,
redact to an allow-list, push), with a defined destination.

### 4. Collaboration: inline spec comments (built)

Teammates on the same repository (joined by git-remote identity) comment on spec
lines and resolve what is settled. Storage is **hybrid: cloud-now,
git-export later** (decided).

- **v1, cloud-resident.** Comment threads live in the coordinator, authoritative
  there, pushed to connected peers in real time, so nobody has to push a commit
  before a comment is seen. It is the **one scoped
  exception** to relay-not-mirror: the coordinator is authoritative for *spec
  comments* (a new collaboration artifact), but never for local task or spec
  *data*, which stays projection-only. The exception is bounded to this one
  type and is paid down by:
- **later, git-export.** A follow-up adds export/import so comment threads can be
  materialized into the repo (e.g. `.wallfacer/comments/<spec>.ndjson`) and
  travel with the project, restoring portability and offline access. Specced as
  its own leaf; the v1 schema is designed export-friendly from the start (stable
  ids, content-hash anchors) so the later path is not a rewrite.

Rationale for cloud-now: real-time visibility is the collaboration value users
asked for; git-resident-first would tie the feature to how often a team syncs
through git. The lock-in risk is contained by committing to the export path and an
export-friendly schema up front. Comments are attributed through the same actor
model (`ActorSub`) as task events.

## Data boundary

This plane is the one channel by which a **local instance phones home**.
[data-boundary-enforcement](../data-boundary-enforcement.md) governs it, with:

- **Opt-in.** The connection is gated on sign-in **and** the coordination
  opt-in, which is on for a signed-in instance until its user opts out. That
  default is a deliberate product decision. Anonymous and signed-in-but-opted-out
  instances phone home nothing. Local-anonymous behavior stays byte-identical.
- **Allow-list as the gate.** Only the enumerated projection fields, presence
  hints, and spec comments cross. Source, diffs, agent output, secrets, env
  vars, and repo paths never do. The allow-list is the boundary control and has
  a regression test.

## Non-goals

- **Cloud as system of record for local task/spec data.** Never. Relay +
  projection only. (Spec comments are the one scoped, paid-down exception.)
- **Remote execution** (Axis B): a task running as a hosted agent session lives in
  the [hosted executor](topos-remote-executor.md) spec.
- **A new Latere service.** The coordinator is a role of `wallfacer web`, not a new
  standalone product and not a platform capability.
- **CRDT / live-cursor co-editing of specs or prompts.** Comments are
  append-and-resolve, not collaborative text editing (see multi-user non-goals).
- **Backing up local task data to the cloud.** Out of scope and counter to the
  relay-not-mirror decision.

## Phasing

0. **Repo identity** (foundation): the per-repo, verified workspace-identity model
   every capability keys on. Spec ready; underpins the connection manifest.
1. **The connection** + presence (lead): one outbound WSS, registry, heartbeat,
   org-wide presence list. Delivers visible value first.
2. **Metadata projection**: allow-listed push + org dashboards.
3. **Remote control**: command router + instance picker UI (absorbs
   remote-control).
4. **Spec comments**: cloud-resident (Postgres) store + coordinator relay + the
   comment UI; git-export is a later leaf.
5. **Data boundary**: opt-in gate + allow-list test (lands alongside 1).

## Child breakdown

- [repo-identity](coordination-plane/repo-identity.md) (foundation: per-repo, verified workspace
  identity, storage tiers, the org-boundary perimeter)
- [connection-and-presence](coordination-plane/connection-and-presence.md) (phase 1 transport + registry
  + heartbeat + org-wide presence; the lead child)
- [metadata-projection](coordination-plane/metadata-projection.md) (phase 2 allow-listed push + org
  dashboards + the coordinator read-model store)
- [remote-control](../../identity/remote-control.md), the command-router
  capability on this connection (phase 3)
- spec comments (built, see [Comments](../../../docs/internals/comments.md); phase 4
  cloud-resident threads + relay; export-friendly schema;
  [git-export](../../ideas.md#comments-that-are-also-kept-in-the-repository) is an idea without a spec)
- [data-boundary-enforcement](../data-boundary-enforcement.md), which governs the
  phone-home channel (phase 5, lands with phase 1)

## Open questions

1. **Connection shape.** Long-lived WSS (real-time, server cost scales with live
   instances) vs heartbeat-poll (cheap, latency floor). Remote-control's design
   space already framed this; WSS is the lead because presence needs push.
2. **Durable store for authoritative data (resolved).** Ephemeral coordination
   lives in Valkey; authoritative spec comments and the projection long-tail
   rollups live in Postgres (a cache is eviction-unsafe for a system of record).
   The deployment reads the `wallfacer` database's address from
   `WALLFACER_DATABASE_URL` (secret `wallfacer-db`). The implementation owns the
   schema and migrations.
3. **Comment anchoring across spec edits.** A comment pins to a spec
   line/section; the underlying spec changes in git. Anchor on content hash +
   fuzzy reposition, or section id? Decided in the spec-comments spec: content
   hash with reposition.
4. **Opt-in granularity.** One coordination switch, or per-capability (presence
   on, projection off)? Start with one switch; revisit if users want finer
   control.
5. **Workspaces without a remote.** Collaboration requires a shared git remote.
   Confirm the UX when a workspace has none (local-only, no presence join).

## What exists today

The **connection** (phase 1 transport) and **spec comments** (phase 4) are built:

- One outbound WSS per opted-in instance, to the server that its computer has
  [joined](../local-edge-and-server.md#how-an-edge-joins-a-server), or with an account
  at latere.ai to that of `WALLFACER_COORDINATION_URL` (`internal/edge/coordination.go`,
  `internal/coordinator/client`).
- A coordinator that is authoritative for comment threads, scoped to the
  organization and kept in Postgres (`internal/coordinator`).
- A relay in each instance that hands the threads to its browsers over SSE
  (`internal/handler/commentrelay.go`).
- The comments beside a spec in the Plan page: select text to comment, reply,
  resolve, and see comments whose place in the text is gone
  (`frontend/src/plan`).

The opt-in is persisted and defaults to **on for an instance with a login**; opt out
with `WALLFACER_COORDINATION=0`. The gate governs each user's `wallfacer run`,
not the `wallfacer web` coordinator.

**Presence, metadata projection, remote control, and the multi-replica
directory** are not built. The coordinator keeps its registry of connected
instances in memory (`internal/coordinator/registry.go`), and the deployment
runs one replica.
