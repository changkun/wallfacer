---
title: Remote control of signed-in local wallfacer instances
status: drafted
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - internal/coordinator/
  - internal/auth/
  - internal/handler/
effort: large
created: 2026-04-19
updated: 2027-01-01
author: changkun
dispatched_task_id: null
---

# Remote Control

> **What no longer fits.** This page sends commands to a computer. In
> [Places](../shared/places.md) a person gives a task that computer as its place, and to stop or
> answer it is a change of the task, so no command is sent. Of this page remain seeing what
> only a computer has, which is encrypted there, the choice of a computer, what is shown
> while one is away, and the record of what was done.

## Problem

A locally-running wallfacer signed in to latere.ai is already **linked** to a
user's account: `CreatedBy` / `OrgID` tie every local record to a principal.
That link is the foundation for remote control, the latere.ai web UI (or a
phone browser) observing and operating a user's local instances without
exposing the machine to the public internet.

Nothing uses the link for this yet. A signed-in instance holds a connection to
the coordinator, and what travels on it is spec comments. There is no way for
latere.ai to read its board or to run an action on it.

## The connection it uses

Remote control has no transport of its own. The
[coordination plane](../cloud/latere-integration/coordination-plane.md) and its
[connection-and-presence](../cloud/latere-integration/coordination-plane/connection-and-presence.md)
child define:

- the **one** long-lived outbound WSS every signed-in instance holds,
- the coordinator **instance registry** (`principal_id -> [instances]`),
- **routing** a command to a specific `instance_id`,
- the instance **announce / manifest** (host label, OS, version, capability
  list, served workspaces; the host label is planned and not sent today),
- the **heartbeat** and presence liveness,
- **connection-level JWT** validation on the `internal/auth` path.

Remote control is the **command-router capability** on that shared
connection, and is not built. What this spec covers is everything specific
to routing a UI action to a chosen instance and running it safely: the control
UI, the instance picker, offline handling, per-action authorization, per-action
audit, the action set, and the remote-control opt-out.

## Control UI

The coordinator (`wallfacer web`) has no pages and no browser sign-in today, so
this UI needs a host first. There, a signed-in user in a desktop or phone browser
sees,
per org, the instances the coordinator reports online for their principal.

- **Instance picker.** A user with a desktop and a laptop signed in on both
  sees both, labeled by host + OS + last-seen. Every remote action targets one
  chosen `instance_id`, never "any instance the user is signed in on." The
  picker is the routing address.
- **Offline instances.** An action against an instance the coordinator has no
  live connection for (laptop closed, NAT drop) is handled as: a bounded queue
  with a short timeout for transient drops, a `503` on timeout, and an explicit
  "instance offline" state in the picker so the user is not waiting blind.
  Long-offline instances are not queued.

The cloud-side implementation of this UI lives with the cloud product; this
spec fixes the UX contract (picker, target-by-instance, offline states) the
command router must support.

## Remote actions

Each action is a routed command that the instance executes by invoking its own
existing local API route, through the normal handler path, exactly as a local
browser would. There is no special remote entry point.

| Action | Instance-side route |
|--------|---------------------|
| View board (snapshot + live) | `GET …/tasks`, `GET …/tasks/stream` |
| Inspect a task | `GET …/tasks/{id}/events`, `GET …/tasks/{id}/diff` |
| Dispatch a task | `POST …/tasks` (and `POST …/specs/transition` for spec dispatch) |
| Cancel a running task | `PATCH …/tasks/{id}` with `status=cancelled` |
| Answer a waiting task | `POST …/tasks/{id}/feedback`, `POST …/tasks/{id}/done` |
| Resume a failed task | `POST …/tasks/{id}/resume` |

The action set is deliberately the routes a user would reach from the local
board. Adding an action means mapping it to an existing route, not widening the
API.

## Authorization: not a bypass

Connection-level auth happens upstream (the JWT on the WSS, validated by the
coordinator). That is necessary but not sufficient. When a routed command
arrives, the instance invokes the target route through its **own** handler
chain, so the same per-route authentication and authorization checks a local
request goes through run again, instance-side. Remote control adds no authenticated path that
skips them. The principal is already on every request (`auth.Identity`), so
per-action authorization needs no new identity work.

## Audit

Every remote action writes an audit record stamped with the calling principal
and the source IP of the control-plane client, distinct from a local-board
action. The record names the action and the target `instance_id`. This is the
command-router's responsibility, recorded instance-side at invocation.

## Opt-out

Remote command execution has its own switch, separate from sign-in and from
the coordination opt-in. A user who is signed in and connected (so presence and
projection may be enabled) can still refuse remote command execution. The
switch is an instance-side setting, persisted the way the coordination opt-in
is. It is not a token scope: identities carry roles and no scopes, and a
credential that outlives a change of mind is the wrong place for this choice.
With the switch off, the instance accepts no routed actions: it keeps the
connection, and the command router rejects every action. Opt-out is
per-instance, evaluated instance-side.

## Design space

The connection shape is decided upstream: one long-lived outbound WSS per
signed-in instance (outbound-only, NAT-friendly), shared by all coordination
capabilities. Remote control uses it.

## Non-goals

- **Paid-features gate.** Remote control is gated by identity alone. Wallfacer
  has no billing surface and no paid tier to gate on.
- **Keeping what it passes on.** The coordinator relays, and keeps nothing of an
  answer. What a person has on the server for all their devices, and how work is started
  on another computer, is in [Places](../shared/places.md): a task is given that computer
  as its place, without a command.
- **Metering.** Remote viewing is not metered and produces no charge; local
  runs still cost on local credentials.

## Out of scope for this spec

- The transport, registry, routing, announce, and heartbeat: owned by the
  coordination plane and its connection-and-presence child.
- The cloud-side control UI implementation and any phone client code: cloud
  product.

## Dependencies

- The coordination plane connection (the wire, registry, routing, heartbeat).
- Auth (done): principal on every request, which per-action authorization and
  audit reuse. The dependency chains through the coordination plane.
