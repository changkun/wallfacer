---
title: "Proof of Access for the Comments on Specs"
status: drafted
depends_on:
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/coordinator/
  - internal/boardkey/
  - internal/edge/
  - internal/store/postgres/migrations/
effort: medium
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Proof of Access for the Comments on Specs

The boards of a team ask for [a key in the repository](shared-board.md#how-the-server-knows). Now the comments on
specs do as well.

## Problem

A comment goes to whoever has a computer that says it can read the repository. The computer has asked the
host, so nothing leaks by accident. But a changed program can say what it wants, and then gets the comments, which quote specs.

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
| The computer of somebody who writes a comment | Makes the key when there is none and it may push. When it may not, the comment goes without one |
| Every computer | Finds the ref when it asks its hosts, once an hour, and shows it with the repository when it connects |
| The server | Stores a hash of it with the thread, and sends the thread to the computers that have shown it |

**A thread without a key** is there for whoever says that they can read the repository, as before. It gets its key when its author
shows one: that is the only person who cannot take it away from others by that. So the threads of today are bound as
their authors come back.

**A key becomes new each week**, so that whoever loses access at the host does not learn the next one. The first computer that
may push and finds the key older than that makes it. The commit of the new key has the last one as its parent, so whoever reads
the ref also learns all earlier keys, and shows them too: old threads stay. The computers fetch the commits only when the ref
has changed.

A thread is bound to the newest of the keys that its author showed.

## With earlier versions

A computer with an earlier version shows no key. It gets the threads without one and no others, and what it
writes has none. So comments of the team are complete once everybody has this version, which the guide says.

## Decided

1. *Who renews the key?* Each computer that may push. Two at the same moment are told apart by the host, which takes
   a new ref only in place of the one that was seen.
2. *What when nobody can renew it?* It stays as it is and goes on working.
3. *One key for each organization?* No, see above.
