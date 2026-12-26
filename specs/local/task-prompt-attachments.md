---
title: Files and Pictures for a Task
status: complete
depends_on: []
affects:
  - internal/attachment/
  - internal/store/
  - internal/agentsession/
  - internal/handler/
  - internal/runner/messages.go
  - internal/edge/endpoints.go
  - internal/apicontract/routes.go
  - frontend/src/attachments/
  - frontend/src/task/
  - frontend/src/chat/
effort: medium
created: 2026-06-14
updated: 2026-12-26
author: changkun
dispatched_task_id: null
---

# Files and Pictures for a Task

## Problem

A task, a message to its agent and a message in a chat are text. A screenshot of
what is wrong, a drawing of what is wanted, a log or a PDF has to be described,
or put into the repository, where it ends up in the commit.

## What a person does

- They drop files on the text, paste a picture into it, or choose files with a
  button in its bar. This works where a task or a routine is written, where one
  that has not started is changed, where a message to an agent is written, and in
  a chat.
- The files are listed under the text with their name and size, a picture with a
  small view of itself. A press on one opens it, and each can be removed until it
  is sent.
- An open task shows the files that it was given. A message shows its own.

## Where a file is

A file goes to the server as soon as it is chosen, before there is a task: the
task may start the moment it is created, and a draft has to outlive a reload of
the page.

1. **It waits** in `<data of the workspace>/files/<id>/<name>`. The request that
   creates a task or sends a message names the ids. What nobody has sent after
   seven days is removed.
2. **It belongs to a task or to a chat** once that request is accepted, in
   `<folder of the task or the chat>/files/<name>`. It is a hard link to the file
   that waits, or a copy where the disk has no links. So several tasks of one
   text, and each task that a routine makes, have their own file without a second
   copy of its content, and to remove a task for good removes its files without a
   look at any other task.

A file that waited keeps its id in the task. When a message is taken back into
the field, the field names the same id again.

It is never in the working copy, so it cannot get into a commit. The files are
stored read-only, because the links share one content.

Two files of a task never have the same name: the second `image.png` becomes
`image-2.png`. A name loses its folders, control characters and what Windows
does not allow in one, and is cut to 120 bytes before its ending. The console
gives a pasted picture a name with the time, because browsers call each of them
`image.png`.

## What the agent is told

The prompt, or the message, ends with a sentence that files came with it and with
the absolute path of each. How it reads a picture is the matter of the agent. The
same is told to whoever tests or reviews the work, and to the chat in which the
prompt is refined, because "as in the picture" is part of what the work is judged
by. A task that is retried is told again.

An agent that runs inside of Wallfacer has no tool to look at a picture. It gets
the paths, and reads text with its shell.

## Limits

20 files with one text, 25 MB each. The console says so before it sends anything,
since a browser reports a request that is cut off as a lost connection; the
server refuses the rest.

## Opening a file

The server decides by the first bytes what a file is. Only an SVG is told by its
name, from other text:

| Content | Answer |
|---|---|
| PNG, JPEG, GIF, WebP, AVIF | the picture |
| SVG | the picture |
| Text of any kind, HTML and scripts too | `text/plain` |
| Everything else | a download |

Every answer has `nosniff` and the policy `default-src 'none'; style-src
'unsafe-inline'; sandbox`, so that nothing in a file runs, and least of all with
the rights of the console. A PDF is downloaded, because the viewers of the
browsers do not work under that policy.

## API

| Request | Purpose |
|---|---|
| `POST …/attachments?name=` | Keeps the body as a file that waits, and answers with its id, name, size and type |
| `GET …/attachments/{file}` | A file that waits |
| `GET …/tasks/{id}/files/{name}` | A file of a task or of a message to it |
| `GET …/agent/sessions/{id}/files/{name}` | A file of a chat |

`files`, a list of ids, is a field of the requests that create tasks and
routines, change them (the list that they are to have), and send a message. An id
that the server does not know refuses the whole request.

## Not part of this

- Folders and large data: [host-mounts.md](host-mounts.md) is about those.
- Files that an agent hands to a person: that is what artifacts are for.
- The server for several people, which has no tasks of its own.
- A task on another machine ([topos-remote-executor](../cloud/latere-integration/topos-remote-executor.md)),
  which cannot read these paths.

## Acceptance

1. A picture that is pasted into a new task is in the list, survives a reload, and
   the agent of the task is told its path. The commit does not have it.
2. The same for a routine, for each of several tasks from one text, for a message,
   and for a chat.
3. In the backlog, files can be added and removed. A message that is taken back
   into the field has its files.
4. An HTML file with a script, and an SVG with one, opened from the console, run
   nothing.
5. A file over the limit, the 21st file and a folder are refused in one sentence.
