---
title: Data Boundary Enforcement
status: drafted
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - internal/edge/coordination.go
  - internal/coordinator/client/
effort: medium
created: 2026-04-12
updated: 2027-01-01
author: changkun
dispatched_task_id: null
---

# Data Boundary Enforcement

## Problem

One path can carry data off the user's machine without the user sending it each
time: the coordination channel. A signed-in local instance holds one outbound
connection to a coordinator (see "Coordination channel egress" and
[coordination-plane](latere-integration/coordination-plane.md)). An instance
without a coordinator, that nobody signed in to, or whose user has switched
coordination off, sends nothing.

The data boundary defines what the channel may carry. It must exclude source
code, file contents, diffs, agent output, secrets, env vars, and repo paths. The
console itself sends no measurements to anybody.

## What exists today

Built:

- The coordination opt-in gate (`optIn` in
  `internal/edge/coordination.go`), on by default for a computer that has joined an organization or is signed in, and
  without effect without a coordinator. It is a switch in the settings, under Organizations, for all of them at once, and
  `WALLFACER_COORDINATION=0` changes its default. An organization is told only of the workspaces that
  [belong to it](../shared/organizations-and-projects.md#several-organizations-on-a-computer). What crosses the
  channel is the manifest (an instance ID, the version, the host, owner and name of each
  open repository's git remote with its [keys for comments](local-edge-and-server/comment-keys.md), and a list of capabilities) and spec comments,
  each with the path of the spec in its repository, the headings above the place,
  the text it is about, and the commit it was made on.

- The boards that a person has shared with a team. The text of their open tasks, tags, messages and the state
  of each go to the server of the team (`internal/teamboard/client`), over the same switch and the same token. Sharing is
  a decision for each board, and the question before it says what goes. A branch goes to the host when a task is handed over.
- What a workspace shows that was [shown before there were such boards](local-edge-and-server/team-board.md): titles and states.

Not built: the regression test, and the metadata projection the allow-list
governs. Hosted runs, and so their controls, do not exist.

## Scope

- The gates of the coordination channel, and the allow-list as the only thing
  that crosses.
- Tests that assert both, so a regression is caught in CI.
- The statement of what a hosted run sends.

## Design

### Coordination channel egress

A signed-in, opted-in local instance holds one outbound connection to the
coordinator that `WALLFACER_COORDINATION_URL` names, carrying presence, an
allow-listed metadata projection, and spec-comment events. Three controls:

1. Gate. The connection opens only when a coordinator is configured, the
   instance is signed in, and it is opted in to coordination, which a signed-in
   instance is by default until its user opts out. Otherwise the instance dials
   nothing: no connection, no manifest, no projection push. There is no built-in
   address, because the instance presents a token of the person to whatever
   answers there.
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
   `internal/speccomment`. This
   spec enforces that whatever those leaves enumerate is the only thing that
   crosses, and that an unlisted field is dropped before export.

A board that a person [shares with a team](local-edge-and-server/shared-board.md#where-what-is) is the exception: the text of its tasks
goes to the server, because the team could not read it otherwise. `teamboard.Text` and `teamboard.Standing` have all
fields that go. Code, changes, output and paths stay out of it, as above.

A workspace that a person [puts on the server](../shared/places.md#what-is-kept-where) for their own devices is
drafted, and sends the same fields, with projects, routines, notes and whiteboards. It is a decision for each
workspace as well, and being signed in puts none there.

### What is passed on to another device

Drafted and not built: a person who has switched it on for a computer can see on their phone what an agent
there said and changed ([From another device](../shared/places.md#from-another-device)). It goes over the
connection to the server and is encrypted between the computer and the phone. So it is not on the allow-list,
which is about what the server can read, and the test below holds that the server gets nothing readable of it.

### Remote execution egress

A second path is drafted and not built: a task whose place is
[the cloud](../shared/places.md#the-cloud). Unlike the channel above, it sends content on purpose: the
text of the task, and its branch pushed to a git remote the user already configured. The agent works
on a machine there, and the server keeps its conversation, which quotes code, because nobody could read or
answer the task otherwise while the computers are off. It is governed by a different control from an
allow-list, because there is nothing to redact:

1. A choice for each task or workspace. Work stays on the computer unless the person gave it a place in the
   cloud. Signing in changes no task's place, and nothing moves there by itself.
2. Named before it leaves. The first such task in a workspace asks for confirmation and states what is
   pushed, where, and what the server keeps.
3. Nothing beside the push and [what the server keeps](../shared/places.md#what-is-kept-where) of this one
   task: its text, its messages, its conversation in the cloud, its checks and the name of the workspace. No
   environment variable, no local path, and no file outside the pushed history is sent.
4. Gone with the task. Deleting the task deletes its conversation on the server.

[Places](../shared/places.md#safety) owns these controls and their tests. This spec owns the
statement that a task whose place is a computer, on any instance, makes no platform call.

### Coordination channel regression test

A test of two invariants:

- Opted out, anonymous, or without a coordinator: the channel sends nothing. No connection is opened
  and no payload is emitted.
- Opted in: the payload the channel does send is a subset of the allow-list.
  Feed a representative `store.TaskEvent` (and a spec comment) through the
  projection/redaction step and assert the emitted field set is a subset of the
  enumerated allow-list, and that source, diffs, agent output, secrets, env vars,
  and repo paths are absent. A regression is caught in CI if the gate is removed
  or an unlisted field starts crossing.

## Implementation

- `internal/edge/coordination.go`: the gates (present; covered by the test).
- `internal/coordinator/client`: the one place where payloads are built, held to
  the allow-list.
- Documentation in `docs/internals/auth-and-identity.md` of what leaves the
  machine.

## Success

- The coordination channel opens only with a coordinator and on sign-in. A
  signed-in instance is opted in by default, which is a deliberate product
  decision, and an explicit opt-out (`WALLFACER_COORDINATION=0` or the in-app
  toggle) closes it. What a connected instance sends is a subset of the
  allow-list, with no source, diffs, agent output, secrets, env vars, or repo
  paths.
- A CI test fails if a gate is removed, or if an unlisted field starts crossing.
- What is passed on to another device of the person is readable only there.
- This spec answers users who ask "what leaves my machine?": with a coordinator,
  signed in and opted in, presence, an allow-listed metadata projection and spec
  comments. Otherwise nothing. Once there is work in the cloud: additionally, for a task
  that the person gave a place there, what
  [the server keeps of it](../shared/places.md#what-is-kept-where).
