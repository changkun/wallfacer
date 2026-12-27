---
title: "Notes and Files in a Shared Workspace"
status: drafted
depends_on:
  - specs/shared/organizations-and-projects.md
  - specs/cloud/local-edge-and-server/shared-board.md
affects:
  - internal/teamboard/
  - internal/server/
  - internal/notes/
  - internal/attachment/
  - internal/handler/
  - frontend/src/notes/
  - frontend/src/team/
  - docs/guide/
effort: large
created: 2026-12-27
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Notes and Files in a Shared Workspace

A team that shares a board sees the text of its tasks. The pictures in that text and the notes behind it stay on
the computer of whoever made them. After this, they are where the task is.

## Problem

- **A task says "as in the picture", and the others have no picture.** Whoever takes the task gives their agent a text
  that names a file which is not there.
- **What was agreed in a meeting reaches one computer.** The agents of the others do not know it, and do
  something else.

## Files of a task

**They go with the text, without a question.** The text is shared already and speaks of them.

- A computer gives the files of a task to the server before the text that names them, and the server keeps them with the
  task. Files of messages about a task go the same way.
- The computer that takes a task fetches its files into the folder of the task, so that the agent gets them as if
  the person had put them there.
- A file is known by the hash of its content. It is stored once and never changed.
- **Limits:** 10 MB for a file, as today, and 50 MB for a task. The server can say less. What is over the limit is
  named beside the task: the others see that there is a file and that it was not shared.
- A file is gone from the server when nothing names it.

## Notes

**A note is shared when its author says so.** It is often about a talk with people who do not know Wallfacer, and it can
be about a person of the team. So the board that is shared does not take the notes with it.

| Of a note | Shared |
|---|---|
| Title, text, time, project, people | Yes |
| Recording and transcript | **No.** They stay on the computer that has them |
| What Wallfacer proposes from it | No. The tasks that come from it are on the board |
| The event in the calendar | No |

- Everybody with access reads and changes a shared note. A change names the version that it began with, and is refused when
  somebody else was first, as for the text of a task today.
- Whoever shared a note can take it back. It is gone from the server then, and stays on their computer.
- The computer of each member has the shared notes in the folder of notes, so that they are found, listed and told
  to agents as their own are. Without a connection they can be read and not changed.

## On the server

| Table | Has |
|---|---|
| `notes` | board, ID, project, title, text, time, people, who shared it, version, revision of the board |
| `files` | board, hash, size, type, content |
| `file_uses` | board, hash, task or message, name |

The content is in the database and not beside it. The server has one place for its state, so a backup has all of it, and a
second process needs no shared disk. Access is that of the board: everybody who can read its repositories.

## Tests

- A picture in a task that a member writes is in the prompt of the agent of another member who takes it.
- A file that is too large is named and not sent, and the task arrives.
- A file that no task names any more is gone from the server.
- A note that nobody shared is in no frame.
- A shared note is listed for the agents of another member, in its project. The transcript is not.
- Two people change a note at once: the second is told and loses nothing.
- Somebody who loses access to the repository gets neither notes nor files, and those on their computer are removed.
- A backup of the server that is restored has the files.
