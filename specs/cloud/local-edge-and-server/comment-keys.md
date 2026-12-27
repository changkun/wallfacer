---
title: "Proof of Access for the Comments on Specs"
status: drafted
depends_on:
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/coordinator/
  - internal/boardkey/
  - internal/edge/
effort: medium
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Proof of Access for the Comments on Specs

The boards of a team ask for [a key in the repository](shared-board.md#how-the-server-knows). The comments on
specs do not yet.

## Problem

A comment goes to whoever has a computer that says it can read the repository. The computer has asked the
host, so nothing leaks by accident, and a folder whose address was set to a repository of somebody else
gets nothing. But a changed program can say what it wants, and then gets the comments, which quote specs.

## Constraints

- Comments belong to a repository and not to a board, and a repository can have comments without any board.
- Somebody who may read a repository but not push to it can write comments today, and has to go on being
  able to. So the first comment cannot depend on whether its writer can make a key.
- The keys of boards cannot be used: each belongs to one board, and a repository can have none.

## Idea

A repository gets a key of its own for each organization, `refs/wallfacer/access/comments/<organization>`, made by the first
computer that may push there. The server asks for it from then on. Until there is one, it believes the computers,
and the line under a spec says so.

## Open questions

1. Somebody who claims a repository first could make a key only by pushing to it, which proves more than reading. Is the one
   who has made it the one to renew it, or does each computer that may push?
2. What becomes of the comments when the key cannot be renewed, because nobody who may push is there any more?
3. Is a repository with comments of two organizations worth two refs, or does one key for all do?
