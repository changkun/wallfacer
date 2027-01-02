---
title: "Proof of Access for the Comments on Specs"
status: complete
depends_on:
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/coordinator/
  - internal/boardkey/
  - internal/edge/
  - internal/place/
  - internal/pkg/gitremote/
  - internal/store/postgres/migrations/
effort: medium
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Proof of Access for the Comments on Specs

The boards of a team ask for [a key in the repository](shared-board.md#how-the-server-knows). The comments on
specs do as well.

## Problem

A comment went to whoever had a computer that says it can read the repository. The computer has asked the
host, so nothing leaked by accident. But a changed program can say what it wants, and then got the comments, which quote specs.

## Constraints

- Comments belong to a repository and not to a board, and a repository can have comments without any board.
- Somebody who may read a repository but not push to it can write comments today, and has to go on being
  able to. So writing must not depend on whether the writer can make a key.
- The keys of boards cannot be used: each belongs to one board, and a repository can have none.
- The server cannot tell a key that is in the repository from one that somebody made up. So whoever shows a key first must
  not be able to shut the others out.

## Design

**A repository has one key for comments**, `refs/wallfacer/access/comments`, a commit that holds nothing but chance, as for boards. It serves
every organization: a thread belongs to one already, and the key proves only that somebody can read the repository.

**Each thread is bound to the key that its author showed**, and is there for whoever shows that key. Nobody registers a key.
Somebody who makes one up binds their own threads to it, sees nothing of the others, and shuts nobody out.

| Who | Does |
|---|---|
| The computer of somebody who writes a comment or an answer | Makes the key when there is none and it may push. When it may not, the comment goes without one |
| Every computer | Finds the ref when it asks its hosts, once an hour, and shows it with the repository when it connects |
| The server | Stores a hash of it with the thread, and sends the thread to the computers that have shown it |

**The others hear that there is a new key.** An hour is too long for a comment: when a key is made, and after each
renewal, the others would not get what is bound to it until they ask their hosts again. So the server sends the notice that
boards have for it (`board-keys`) to the other computers of the organization, once, when the first computer shows the
key. All of them get it, and it names no repository, so nobody learns that somebody comments on one that they cannot read.

**A comment waits for its key**, for 20 seconds at most. A host that did not take a key is not offered another one for a
day, because mostly the person may not push there, and some have to touch a security key each time.

**A thread without a key** is there for whoever says that they can read the repository, as before. It gets its key when its author
shows one: that is the only person who cannot take it away from others by that. So the threads of today are bound as
their authors come back.

**A key becomes new each week**, so that whoever loses access at the host does not learn the next one. The first computer that
may push and finds the key older than that makes it. The commit of the new key has the last one as its parent, so whoever reads
the ref also learns all earlier keys, and shows them too: old threads stay. The computers fetch the commits only when the ref
has changed. They show the last 520, which is ten years of them.

A computer shows several keys, and a thread is bound to the newest of those that its author showed when it was written, or
when they first showed one. It stays with that key. If it went on to the next one each week, everybody whose computer has
not asked its host since would lose it until then. So whoever lost access and has kept an old key, in a changed program,
still gets what is written in the threads from its time, and nothing that was begun later.

**Somebody who removes the ref** at the host, as `git push --mirror` from a clone without it does, takes the threads that
are bound to a key from everybody. The next comment makes a key that has none before it. The threads are still at the
server: without their hash they are there for all again, and their authors bind them to the new key.

## With earlier versions

A computer with an earlier version shows no key. It gets the threads without one and no others, and what it
writes has none. So comments of the team are complete once everybody has this version, which the guide says.

## Decided

1. *Who renews the key?* Each computer that may push, when it asks its hosts while it is connected to a server. Two at
   the same moment are told apart by the host, which takes a new ref only in place of the one that was seen.
2. *What when nobody can renew it?* It stays as it is and goes on working.
3. *One key for each organization?* No, see above.

## Built

| Where | What |
|---|---|
| `internal/boardkey/comments.go` | What the key is for, how long it is used, and how many of those before it are read |
| `internal/place/keys.go`, `computer/keys.go` | Makes the key, puts it in the place of the last one, and reads it with the ones before it |
| `internal/edge/commentkeys.go`, `readable.go` | When a computer makes one, and what it tells the server |
| `internal/coordinator/access.go` | The one check for everything that is done with a thread, and who binds it |
| `spec_comment_threads.key_hash` | The hash, or nothing |

[Access follows the repository](../../../docs/internals/auth-and-identity.md#access-follows-the-repository) says how it works together.
