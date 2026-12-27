---
title: Workspace and Repo Identity
status: drafted
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - internal/coordinator/
  - internal/handler/
  - internal/workspace/
  - frontend/src/plan/
effort: large
created: 2026-06-15
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Workspace and Repo Identity

The data model under the whole coordination plane: how the coordinator knows and
trusts the repositories an org collaborates on, and what it stores versus what
stays on the client. Everything collaborative (presence, comments, the projection)
keys on this. A wallfacer workspace is a set of folder **paths** (`Workspace` in
`internal/workspace/groups.go`), possibly several repos, so "the workspace" is not
one git remote.

## What exists today

Built: the canonical remote form (`NormalizeRemoteURL` in
`internal/coordinator/identity.go`) and the manifest's per-workspace remote,
which spec comments already key on. An instance asks the host whether it can read a
repository, and names only those that it can. Not built: a proof of it that the coordinator can check, and the
durable record of a repository.

## The collaboration unit is the Repo

Decided: presence and comments scope to a **repo**, identified by its canonical
coordinates `host/owner/repo` (`NormalizeRemoteURL`,
`internal/coordinator/identity.go`), not to a local folder and not to a
workspace-group. Rationale: "teammates working on the same project" means clones
of the same repo; the repo identity is the only thing stable across
machines, clones, and forks-of-record. A comment is keyed `(repo, spec_path,
anchor)`; presence is "who is on this repo". A workspace-group with three repos
simply registers three repo identities; collaboration happens per repo within it.

## Entities

| Entity | Source | Scope |
|--------|--------|-------|
| **Org** | Identity JWT `OrgID` | the tenant boundary (the security perimeter, below) |
| **Repo** | canonical `host/owner/repo` | the durable, org-scoped collaboration unit |
| **Workspace / folder** | the folders of a `workspace.Workspace` (local paths) | per-machine, ephemeral; *resolves to* repos |
| **Instance** | a connected `wallfacer` | serves some repos right now |

## What is stored where

The folder-to-repo resolution stays on the **client**; the server stores repo
**identities**, never folders. This keeps local paths off the server (the data
boundary forbids repo paths) and makes the repo the stable anchor.

| Fact | Lives | Durability |
|------|-------|------------|
| Local folder paths | client only | never sent (local, sensitive, meaningless cross-machine) |
| Repo identity (`host/owner/repo`, derived client-side from each folder's `origin`) | sent in the manifest | the only workspace fact that crosses |
| Instance -> [verified repos it serves now] | Valkey (`wf:coord:ws:<remote>`) | ephemeral, rebuilt from manifests |
| Org -> [Repo records]; per-repo comments + projection rollups | Postgres (`wallfacer` db) | durable, outlives any connection |

So "how is the folder/repo/GitHub association stored on the server": **not as a
folder mapping at all.** The client resolves folder -> `git remote origin` ->
`host/owner/repo` and sends only the identity. The server keeps a durable, org-
scoped **Repo record** (the stable anchor for comments and history) plus the
ephemeral set of instances currently serving it. A repo record persists even when
no instance is connected, so a comment thread survives every teammate going
offline.

## The org boundary is the security perimeter

The coordinator keys every query and channel on `OrgID` from the validated JWT, so
**cross-tenant access is structurally impossible**: an instance in org A can never
see org B's repos, presence, or comments, regardless of what repo URL it claims.
Within the org a second boundary holds: seeing something about repo R requires access to R at its host. A
comment quotes the text of a spec, so a gap here shows somebody what they may not read.

## Who may see a repository's comments

Being a member of the organization is not enough. A person gets the comments of a repository when they can
read it at its host.
[Access follows the repository](../../local-edge-and-server/shared-board.md#access-follows-the-repository)
has the decision, the ways that were compared, and the two steps to it. Both are the same for the
comments and the board of a team.

An earlier version of this spec had a second way, in which an administrator lists repositories and each
member of the organization may see them. It is dropped: it would show people something about code
that they may not read.

The coordinator does not ask the host itself. That would need a token for each user, and the tokens
of [GitHub](../../../intent/github.md) stay on the edge of the person they belong to.

## Non-goals

- Storing local folder paths server-side. Never; only repo identities cross.
- Brokering GitHub App installation tokens to verify repositories. The platform
  does not offer them.
- Cross-org collaboration. The org boundary is absolute; an external collaborator
  is an Identity/org-membership concern, not this spec.
- Mirroring repo *contents* to the coordinator. Comments anchor to specs by path
  and content hash (see [spec-comments](../../../.archive/cloud/latere-integration/coordination-plane/spec-comments.md)); the coordinator never
  holds source.

## Open questions

1. **Repo identity for forks / renames.** A renamed or transferred GitHub repo
   changes `owner/repo`. Follow GitHub's rename redirect, or treat as a new repo
   and migrate threads? Likely a later concern, noted.
