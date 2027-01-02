---
title: Coordination Connection and Presence
status: drafted
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - internal/coordinator/
  - internal/server/web.go
  - internal/edge/coordination.go
  - internal/edge/organization.go
  - internal/auth/
  - internal/handler/
  - frontend/src/shell/
  - frontend/src/board/
effort: xlarge
created: 2026-06-14
updated: 2027-01-02
author: changkun
dispatched_task_id: null
---

# Coordination Connection and Presence

Phase 1 (lead child) of the [coordination plane](../coordination-plane.md). It
builds the **one outbound connection** every coordination capability rides, the
coordinator-side **registry** that connection feeds, and the first capability on
it: **org-wide presence**. Remote control, metadata projection, and spec
comments are children that reuse this connection unchanged; they are out
of scope here except where they constrain the wire shape.

The connection and the single-replica registry are built (see "What exists
today" in [connection](connection-and-presence/connection.md)), and spec comments
use them. Presence is not, and neither is the multi-replica directory it needs
before `replicas` rises above 1. Everything below about presence, focus and the
browser's `event: presence` is design.

This spec settles the anchor's open question 1 (connection shape) as: long-lived
WSS, because presence needs push. It does not re-decide anything else; the
relay-not-mirror, coordinator-as-role-of-wallfacerd, opt-in, and git-remote
identity decisions are inherited.

## The two transports, kept separate

The distinction this spec turns on. There are **two** wires
and they do not merge:

1. **Browser to local instance.** The board talks to its own serving instance
   over the SSE stream it already has (`internal/handler/stream.go`,
   `GET …/tasks/stream`), plus a planned `POST /api/presence/focus`. There is
   no second SSE endpoint and no WebSocket on this leg, as
   [multi-user-collaboration](../../../identity/multi-user-collaboration.md)
   plans it. The planned browser event is `event: presence` with
   `{present: [{id, name, avatar, role, focus}]}`.
2. **Instance to coordinator.** A signed-in, opted-in instance holds one
   long-lived outbound WSS to the coordinator. It uses
   `github.com/coder/websocket`, as `internal/edge/terminal.go` does, and is
   outbound-only, so it traverses NAT with no inbound exposure.

The coordinator is the source of each browser's `present[]` list; the browser
does not learn that there is a second wire.

## 1. Connection lifecycle

### Where the code lives

- **Coordinator (accept side):** the package `internal/coordinator/`, mounted
  on the server of `wallfacer web` (`internal/server/web.go`, `Run`, service
  `wallfacer-web`). The coordinator has one handler, `GET /api/coordination/ws`,
  which checks the actor token of the instance.
- **Client (dial side):** a connector in `internal/coordinator/client`, which
  shares the wire types with the accept side. `links.connect`
  (`internal/edge/organization.go`) makes one in `wallfacer run` for each
  organization that the computer has joined, or, while it has joined none, for the
  server in `WALLFACER_COORDINATION_URL`. A hosted shared instance runs **both**:
  it serves browsers and dials the coordinator.

### Open

The connector opens when **both** hold:

- The instance is signed in (the login of this machine exists, from which the
  connector mints a token for the coordinator).
- Coordination is **opted in** (the anchor's gate; one switch, on by default for
  a signed-in instance, see open question 4 there). Anonymous instances and signed-in-but-opted-out
  instances open nothing and phone home nothing. Local-anonymous behavior is
  byte-identical.

On dial the connector sends the principal JWT (WSS handshake `Authorization`
header). The coordinator validates it on the **same** `internal/auth` path as
every API request (`latere.Auth`, `auth.PrincipalFromContext`). A failed validation
opens no socket; this is not an auth bypass.

### Manifest registration

First frame after the handshake is the **manifest** (instance to coordinator):

```json
{
  "type": "manifest",
  "instance_id": "inst_<persisted>",// stable per data-dir, survives restart
  "host_label": "changkun-mbp",     // planned: label for the instance picker
  "version": "wallfacer/<semver>",
  "workspaces": [                    // the repositories that the person can read now
    {"remote": "github.com/latere-ai/wallfacer", "readable": true}
  ],
  "capabilities": ["presence", "focus", "projection", "remote-control", "comments"]
}
```

The principal and the org are not in it: the coordinator takes them from the
validated token. `workspaces[].remote` is the **canonical git remote URL**
(cross-machine join key, below), and `readable` says that its host lets the person
read it ([Access follows the repository](../../local-edge-and-server/shared-board.md#access-follows-the-repository)).
`capabilities` lets later children
negotiate without a protocol bump; it holds `comments` today. The manifest is re-sent when
the repositories in it change.

### Heartbeat / liveness

The connection itself is the liveness signal. The connector sends a ping frame
every 20 s; the coordinator clears the instance from the registry on socket
close or **60 s** of silence (the liveness window multi-user plans for
SSE-based presence). No separate heartbeat endpoint.

### Reconnect / backoff

On any drop the connector reconnects with exponential backoff (1 s, capped at
30 s, full jitter) while signed-in and opted-in. Each reconnect **re-registers
the full manifest**; the registry is rebuilt from reconnects and never
durable (anchor decision). The browser SSE leg is independent: a coordinator
outage degrades cross-instance presence to process-local without dropping the
board.

### Teardown

Clean teardown on sign-out, coordination opt-out, or process exit: the
connector sends a close frame and cancels backoff. The coordinator drops the
instance immediately on close, which clears its presence rows and re-broadcasts
to peers (no 60 s wait on a graceful close).

## 2. Coordinator-side registry

In-memory, ephemeral, rebuilt from reconnects. Never persisted (anchor: "lost
on restart, rebuilt from reconnects"). It holds the connections, each by a number of
its own, and answers which instances serve a repository, which is what spec
comments need. Presence adds two indices, both keyed off the validated principal,
both guarded by one mutex:

- `principal -> []instance` : every live connection for a `Sub` (one person,
  many machines). Each entry carries the manifest plus the live socket handle
  for the command router (phase 3) and projection (phase 2) to reuse.
- `org -> set<principal>` : derived membership of who is present in an org,
  recomputed as instances join and leave.

A third lookup, `remote-url -> set<instance>`, joins instances on the
cross-machine workspace key for collaboration (phase 4). Presence aggregates per
org, not per workspace.

The registry exposes a narrow interface (Join, Leave, manifest update, snapshot,
subscribe) so each capability child consumes it without touching socket
plumbing. Restart of wf.latere.ai empties it; instances reconnect and rebuild it
within one backoff cycle.

## 3. Org-wide presence

### Goal

Every member who opens a board served by a connected, opted-in instance appears
in one org-wide presence list, even though each teammate runs their own instance
on their own machine. The presence/focus/typing UI is multi-user's (the header
avatar stack, the per-card viewer avatars, the "X is typing" indicator), with the
coordinator as the list's source. multi-user's RBAC, audit, attribution, and
optimistic-concurrency are unaffected and not touched here.

### The path of a focus hint

The browser does what multi-user specifies; the further hops are on the
instance-to-coordinator wire:

1. Browser to its instance: `POST /api/presence/focus` with
   `{task_id, thread_id, editing}`, server-side rate limit **500 ms** per client,
   typing TTL **3 s** (multi-user's numbers).
2. Instance to coordinator: the instance relays the focus/typing hint up the WSS
   as a coordinator-wire delta (below). This is the "coordinator path" the
   browser endpoint feeds; the endpoint contract to the browser does not change.
3. Coordinator aggregates the hint into the principal's registry entry and fans
   it to **peer instances** in the same org (and, phase 4, the same remote URL).
4. Each peer instance emits the merged list on its **own** browser SSE as
   `event: presence`. The browser never learns there was a second wire.

### Coordinator-wire shapes (distinct from the browser event)

Instance to coordinator (presence delta):

```json
{
  "type": "presence",
  "instance_id": "inst_…",
  "principal": "u_…",
  "focus": {"remote": "github.com/…", "task_id": "…", "thread_id": "…",
            "editing": "task:<id>.prompt", "ttl_ms": 3000}
}
```

Coordinator to instance (org aggregate, fan-out):

```json
{
  "type": "presence-snapshot",
  "org": "org_…",
  "present": [
    {"sub": "u_…", "host_labels": ["changkun-mbp"],
     "focus": {"remote": "…", "task_id": "…", "thread_id": "…", "editing": "…"}}
  ]
}
```

The coordinator carries **only** the allow-listed presence hints (sub, host
label, focus anchors, typing target). No source, no diff, no prompt text, no
repo path. The receiving instance hydrates each `sub` into the browser
`{id, name, avatar, role, focus}` shape from its own org-member cache
(`GET /api/org/members`, multi-user), so PII expansion happens instance-side,
not on the wire. The fan-out is full-snapshot on every change (membership is
small, dozens per org, the same fan-out multi-user already accepts).

## 4. Two-deployment reconciliation

Both topologies are clients of the one coordinator (anchor decision). The hard
case is hosted-shared, where one wallfacerd has presence from **two** sources at
once:

- **Direct browsers** on that hosted instance, tracked in its **process-local
  Presence map** (multi-user's design: an active SSE subscription means present).
- **Its own outbound WSS** to the coordinator, which carries cross-instance
  presence from every other instance in the org (teammates' laptops, other
  hosted replicas).

Reconciliation is a **merge keyed on `Sub`**, performed at the single point
where each browser's `present[]` is rendered for the SSE emit:

1. Take the process-local present set (direct browsers on this instance).
2. Take the coordinator `presence-snapshot` for this org.
3. Union by `Sub`. A member who is present via a direct browser session **and**
   via their own laptop instance collapses to **one** row. Multiple instances or
   sessions for the same `Sub` flatten into one entry; their focus hints merge
   (most recent wins per anchor, the same last-write semantics multi-user uses
   for fuzzy state).

Because the merge happens at the emit point feeding
`event: presence`, the browser UI is identical across both deployment models: it
always renders one de-duplicated org list. Local-first sync (N laptops, no
direct browsers on any) is just the degenerate case where the process-local set
is empty and the merge is the coordinator snapshot alone.

## Cross-machine workspace identity

The local key stays the local key. The data key of a workspace
(`Workspace.DataKey` in `internal/workspace/groups.go`, random for a new one)
differs per machine and cannot mean "same workspace" to two teammates, so it
stays the instance-local routing key only. `NormalizeRemoteURL`
(`internal/coordinator/identity.go`) strips scheme, credentials and the `.git`
suffix and lowercases the host, which gives the canonical `host/owner/repo` as the
**cross-machine join key** from `git remote get-url origin`. A workspace
with no remote is local-only: it never registers a remote URL, never joins org
presence or collaboration, and stays invisible to the coordinator.

## Data boundary

[data-boundary-enforcement](../../data-boundary-enforcement.md) governs this
connection, the one channel by which a local instance phones home.

- **Opt-in gate.** Connection requires sign-in **and** the coordination opt-in,
  which is on by default for a signed-in instance. A regression test asserts that an anonymous instance
  and a signed-in-but-opted-out instance open no outbound socket and emit no
  frame.
- **Allow-list as the boundary.** Only the enumerated presence fields (sub, host
  label, focus/typing anchors, capability list, workspace remote URLs) cross the
  WSS. Source, diffs, agent output, secrets, env vars, and **local repo paths**
  never do. The allow-list has a regression test.

## Non-goals

- **Remote control, projection, comments.** Later children on this same
  connection. Here we only reserve their capability strings and the registry
  indices they reuse.
- **Durable presence or registry.** Ephemeral by decision; no database.
- **Another browser transport.** The browser uses its SSE stream and
  `POST /api/presence/focus`. The WSS is instance-to-coordinator only.
- **CRDT / live cursors.** Presence is awareness, not co-editing (inherited
  non-goal).

## Dispatch split

This child is `xlarge`; it dispatches as two leaves, the second building on the
first:

- [connection.md](connection-and-presence/connection.md) (foundation, large): the
  outbound WSS, opt-in gate, JWT auth, manifest (persisted instance id +
  git-remote identity), heartbeat, reconnect, teardown, and the coordinator
  registry with the narrow interface the capability leaves consume. No presence.
  Built for one replica.
- [presence.md](connection-and-presence/presence.md) (large): org-wide presence on
  top of the registry, the coordinator-wire deltas, focus/typing relay, the
  browser's `event: presence`, and the two-deployment merge.

The acceptance criteria and open questions below are the umbrella view; each leaf
carries its own slice.

## Acceptance criteria

1. Two teammates, each on their own machine, each `wallfacer run` signed in and
   opted in, see each other in the org presence list within 2 s of either
   opening a board; either going offline clears the other's view within 60 s
   (immediately on clean sign-out).
2. A signed-in instance that has **not** opted in opens no outbound socket and
   sends zero frames (test asserts on the connector and on a wire capture).
3. Killing wf.latere.ai drops cross-instance presence but every board stays
   live; instances reconnect with backoff and rebuild the registry, presence
   reappears within one backoff cycle, no manual action.
4. In hosted-shared mode, a member present via a direct browser **and** via
   their own laptop instance appears as exactly **one** row in the presence list
   (merge by `Sub`).
5. Two teammates on the same repo by **git remote URL** (different local paths,
   different data keys) join the same workspace presence; a teammate on a
   workspace with no remote never appears in org collaboration.
6. The allow-list regression test fails if any field outside the enumerated set
   (notably a local path or diff) is added to a coordinator-bound frame.
7. A focus change made in one teammate's browser surfaces on a peer's card
   viewer avatar within the rate-limit window, with the browser
   `event: presence` payload shape of multi-user.

## Instance identity (decided)

`instance_id` is a **persisted id**, not per-process, so the logs and a
remote-control target name the same instance after a restart. It is generated once
and stored at `<configDir>/instance-id`. The `host_label` travels alongside for the
picker UI but is not the identity.

It does not tell two connections apart. The instance writes it itself, a person can copy
the config folder to another computer, two instances with different `--data` dirs share
the file in the config folder, and a member can send the ID of a colleague. So the
coordinator keys the registry on the **connection**, by a number of its own, and each
connection gets what its principal and its manifest allow. Whatever needs to know which
computer it is takes the one that the token proved, as the seats of the team board do.

An instance that reconnects before its old connection has ended is in the registry twice
for up to 80 s. Presence has to show it once, by its principal and ID. The coordinator
does not close the old connection: the other side would connect again at once, and two
computers with a copied folder would throw each other out without end, each time with all
comments.

## Open questions

1. **Opt-in surface.** Where the coordination switch lives and whether it is
   org-policy enforced or per-instance. Anchor open question 4 keeps it one
   switch, with the server default on for a signed-in instance. The console offers
   to turn it on beside the comments of a spec (`frontend/src/plan/CommentNotices.vue`)
   and has no control that turns it off.
