---
title: "Running a Server: One That Stands By, and a Backup"
status: complete
depends_on:
  - specs/cloud/local-edge-and-server.md
affects:
  - internal/server/
  - internal/store/postgres/
  - internal/cli/
  - internal/backup/
  - internal/pkg/backupfile/
  - docs/guide/configuration.md
  - docs/guide/plan.md
effort: medium
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Running a Server: One That Stands By, and a Backup

`wallfacer web` can run twice, so that an update or a crash interrupts nobody for longer than a reconnect. It can write
all it keeps into one file and read it back.

## Problem

- **Two processes lose messages without a word.** What the connected computers show, who looks at a board, and to whom a
  comment goes is in the memory of the process. With a second one, each has half of the computers. The guide says to run
  one, and nothing prevents two: an update that starts the new process before the old one has ended does
  it for a moment each time.
- **A server has no backup of its own.** Who runs one needs the tools of PostgreSQL in the right version.

## One serves, the other stands by

A server is for one team of up to 50 people, which one process serves with ease. So a second one is for when the
first is gone, and not to share the load.

| Considered | Why not |
|---|---|
| Both serve, and pass everything to each other through the database | Every message and all that is in memory goes twice, for load that is not there |
| Refuse to start a second one | An update has a gap, and a crash needs somebody |

With a database, a process serves only while it holds a lock there:

- **It has the lock:** it serves. `/readyz` says 200.
- **Another one has it:** it stands by. `/readyz` says 503, and so does every other address except `/livez`, with a sentence that says why. It is up and listens, so a health check
  finds it alive.
- **The one that has it ends or loses the database:** the lock is free, and the one that stands by takes it. The computers and the pages
  connect again by themselves, as they do after a restart.

**The newest one serves.** A process that starts asks the one that serves to stand by. An update that waits until the new process is ready
before it ends the old one would otherwise wait for ever. Only a start asks, so two processes do not take
turns. One that stands by and hears of a newer one lets it go first. When the one that serves is gone and several stand by that have
served before, any of them takes the lock.

A process that stops serving ends its streams and WebSockets at once, gives other requests five seconds, and forgets what it had in
memory. Then it gives the lock back. One that has lost the lock with its connection does the same, and for those seconds the last
requests of two processes can meet in the database, whose transactions are made for that.

The lock is held on a connection of its own to `WALLFACER_DATABASE_URL`, because a pooler would give it to somebody else, and it is asked
every second whether it still is there. The database ends that connection after 20 seconds without a word, for a computer
that is gone and a process that hangs. PostgreSQL can do so from version 14.

This holds for every server with a database, also for one where nobody signs in and that only passes on comments. Without a database
nothing changes: there is nothing that two processes could share. The same goes for a server for comments whose database cannot be reached at the start, which
goes on in memory as before.

## Backup

```
wallfacer web backup [file]
wallfacer web restore <file>
```

`backup` reads all tables as they are at one moment and writes them into one file, while the server goes on. `restore` writes them into a
database that has none of it yet, and refuses any other, so that nothing is overwritten. The file names the version of the tables. A newer
program reads an older file: it makes the tables as they were at that version, fills them, and then updates them as those of a server
are updated. A file with tables of a newer version is refused. A restore is one transaction, so one that fails leaves nothing.

With `WALLFACER_BACKUP_DIR` the process that serves writes one each day and keeps the last seven, with the rules
that [the backup of a computer](../../local/backup.md) has. When it fails, the log says so and it is tried again after an hour.

The file holds names, email addresses, comments, and the text of tasks. Sessions, invitations, the tokens of computers and the keys of boards are kept as hashes only. The
codes with which a computer joins are in the database as they are and work for ten minutes; they are left out. So the file opens
no account. It is written so that only its owner can read it.

## Out of scope

Several processes that serve at once.
