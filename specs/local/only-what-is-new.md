---
title: "Only What Is New"
status: complete
depends_on: []
affects:
  - internal/handler/stream_logs.go
  - internal/handler/agentsession.go
  - internal/agentsession/
  - frontend/src/task/open/
  - frontend/src/chat/
  - frontend/src/steps/
  - docs/internals/api-and-transport.md
effort: medium
created: 2026-12-28
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Only What Is New

A task and a chat grow while somebody looks at them. The console asks for all of it again
whenever something is added, and draws all of it. Short work is fine that way. Long work
becomes slower with each turn and each message, and on a phone it stops the page.

## What it cost before

Measured in Chromium on a desktop computer, on the version of 2026-12-28:

| What happens | What it costs |
|---|---|
| A turn of a task begins or ends, or the connection is lost for a moment | The output of all turns is sent and read again |
| **Show earlier steps** in a turn of 10,000 steps | 2.2 s in which the page does not react, and 110,000 elements |
| A message in a chat of 100 answers with 50 steps each | 3.9 MB, up to six times for one answer |
| The same chat on the screen | 51,000 elements, nearly all in lists of steps that are closed |
| A task is open while its agent works | Its whole history and all times, every 4 s |

And with what is below, on 2026-12-29:

| What happens | What it costs |
|---|---|
| A turn of a task begins or ends, or the connection is lost for a moment | The turn that the page does not have whole |
| **Show earlier steps** in a turn of 10,000 steps | 50 to 85 ms and 2,200 elements for each 200 steps |
| A message in a chat of 100 answers with 50 steps each, 1.2 MB | 26 KB in three requests |
| The same chat on the screen | 1,500 elements |
| A task is open while its agent works | What its history has got since |

## What can be relied on

- **All three only grow.** The output of a turn that has ended never changes. A message of a
  chat and an entry of a history stay as they were written.
- **Two things begin anew.** A chat whose messages were deleted, and a task that is tried again,
  which has a new `execution_attempt`. Until now such a task kept the output of its earlier run
  beside that of the new one.
- **A turn that is under way is not worth a position inside it.** Its output comes from memory,
  with empty lines that keep the connection open, and is stored in another form of the same
  lines. Its beginning is a position; a byte in it is not.
- Old turns, chats and histories have no positions in them, so a position has to follow from what
  is stored already.

## Design

**A reader says how far it has come, and gets what follows.** Each position is something that the
answer has already:

| What | Position | Asked with | Begins anew |
|---|---|---|---|
| Output of a task | The last turn that the page has whole | `GET /tasks/{id}/logs?format=events&after=<turn>` | The task has another `execution_attempt` |
| Messages of a chat | The time of the last message | `GET /agent/messages?thread=<id>&from=<time>` | The answer begins with a message that the page does not have |
| History of a task | The ID of the last entry | `GET /tasks/{id}/events?after=<id>`, which exists | Never |

### The output of a task

In the form for the steps, the server writes one line before each turn, `{"kind":"turn","turn":12}`.
A reader that does not know this kind passes over it, as over any other.

The page has a list of the steps for each turn. The line of a turn begins its list, and
replaces the one that was there. So after a lost connection the page asks for what follows the last
turn that it has whole, and reads one turn again at most. A new turn costs only itself.

The number at the head of a turn is the one that the server gave, and no longer counted by the
page.

The text form is for reading the end of the output. The page keeps 400,000 characters of it,
so it asks for no more: `GET /tasks/{id}/logs?last=400000` begins at the first line within them.
When something was left out, the first line says so in the form that a cut turn has already. The
download has the whole output, as before.

### The messages of a chat

The answer stays a list, and begins with the message of the time that was given, or with the first
of several. That message proves that the page has the beginning of the same chat, so the page puts
the answer in the place of this message and what follows it. When there is no message of that time,
the chat was emptied, and the answer has all of it.

The first look at a chat still loads all of it, once. Its header adds up what all answers have
used, and an answer's cost, model and problem are read from its steps. To send a chat in pages the
server would have to read these. That is left until somebody has a chat for which one load is slow.

### The history and the times

The page adds what `after` returns, a thousand entries at a time. The times are computed from the
history, so they are asked for when the history has got longer, and not every 4 s.

### What is drawn

- The steps of an answer in a chat are drawn when they are opened. While an agent works they are
  open, as today.
- **Show earlier steps** adds 200 of them at a press, above those that are there, and what is on the
  screen stays where it is.
- The filter goes over all steps, and shows the last 200 that match, with the same button.

## Not part of this

- Pages for the first load of a chat, for the reason above.
- The list of chats, which is asked for every 3 s, and the board. Both have their own ways.
- Lists that draw only what is on the screen. With portions of 200 the browser has no trouble,
  and the search of the browser still finds what was said.

## Steps

1. The server: `after` and the line of a turn for the output, `last` for its text, `from` for messages.
2. The output of a task on the page, with a list for each turn, and portions.
3. Chats: added messages, and steps that are drawn when they are opened.
4. The history and the times.
5. Internals, changelog, and the measures of the table above on the new version.

## How it is checked

- A task with three turns: another one begins, and the page asks for what follows the third. The
  steps of the first three are there once, in order.
- The connection is lost within a turn: its steps are there once, and those before were not sent
  again.
- A task that is put back shows nothing of its earlier turns.
- A chat of two answers: after the third, the page has asked for what follows the second. When the
  chat was emptied on another device and has new messages, only those are there.
- An answer that is closed has no steps on the page; opened, it has all.
- The history of a task that works is asked for with the ID of its last entry.
