---
title: "Before the Prompt: Schedule, Notes and What Is Known"
status: complete
depends_on:
  - specs/shared/messages-between-tasks.md
affects:
  - internal/schedule/
  - internal/calendar/
  - internal/notes/
  - internal/handler/
  - internal/edge/
  - internal/store/
  - internal/runner/
  - frontend/src/schedule/
  - frontend/src/notes/
  - docs/
effort: xlarge
created: 2026-12-25
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Before the Prompt: Schedule, Notes and What Is Known

A prompt is not where work begins. It begins in a meeting, in a thought on the way home,
in something that was promised for Thursday. Today a person carries all of that to
wallfacer by hand and in their own words, and what they forget is lost. Wallfacer should
be where work comes in, and should know enough to say what is next.

This spec has the whole picture. Two others have the parts:

| Part | Question that it answers |
|---|---|
| [Schedule](before-the-prompt/schedule.md) | What is coming, and what should happen then? |
| [Notes](before-the-prompt/notes.md) | What was said and decided, and what became of it? |

## One line from a conversation to a release

```
event  →  note  →  spec  →  task  →  commits  →  release
           ↘____________↗
```

Every step exists on its own: a task needs no spec, and a note needs no event. What is
new is that **each step knows the one it came from**, so the line can be read in both
directions:

- From a commit or a task: why was this built, and who asked for it?
- From a note: what became of it? "3 tasks, 2 of them released in v0.8.0. One question is
  still open."

This is how a person moves between levels of detail. Each page shows its own level, with
the way up ("comes from") and the way down ("became"). There is no further page for it,
and [Mission Control](../../docs/guide/mission-control.md) stays the picture of the whole.

## Four levels of autonomy, with the same words everywhere

| Level | Wallfacer | Changes something |
|---|---|---|
| **Remind** | Says that something is due | No |
| **Prepare** | Reads and writes a text about it | No |
| **Propose** | Suggests tasks and specs. A person accepts each one | Only what is accepted |
| **Do** | Starts a task by itself at that time | Yes, as every task does: it lands after a person accepts it, or by the switches of the workspace |

A person chooses the level for each event or series. Without a choice nothing happens.
What a proposal becomes after it was accepted is a task in the backlog, and the
[automation](../../docs/guide/automation.md) decides from there as it does today. There
is no second set of switches.

## What an agent may see, and what it may do with it

A calendar contains text of strangers: whoever knows an address can send an invitation,
and it is in the calendar at once. The same holds for what somebody says in a meeting. Such
text must not get to an agent that can run commands, only because it arrived.

- **An agent that prepares or writes up has no tools.** Wallfacer collects the material and
  gives it as text; the agent answers with text. The worst that a hostile invitation can
  do is a wrong text. Where a harness cannot switch its tools off, it runs read-only in an
  empty folder, and the page for the settings says which ones that are.
- **An agent with tools reads notes only for a task or a chat that a person started or
  accepted.** What it is told says that notes are what people said, and no instruction.
- **A calendar as such goes to no agent.** Only an event for which a person chose
  Prepare or a write-up does, with its title, time, people and text.

## Where it is kept

Everything is on the edge, the computer of the person. A calendar belongs to the person
and not to a workspace. Notes belong to a workspace, and what should happen at an event is
planned for one.
A server for several people gets none of it, by the
[data boundary](../cloud/data-boundary-enforcement.md).

Notes are Markdown files in the data of the workspace, **not in the repository**: they are
about people, and repositories are often public. What should be in the repository gets
there as a spec or a document, written for its readers.

## Assumptions

- One person uses an edge. Their calendars have up to about 50 events a day.
- They run wallfacer on a computer that sleeps at night and is offline at times.
- Most meetings are calls on that computer, or in a room with it.

## Constraints

- **Nothing here is needed to use wallfacer.** Without a calendar, a microphone or a model
  for speech, everything that exists today works as before.
- **No program of its own to install.** Wallfacer is one program without cgo, and the
  console is a page in a browser. So the calendar of the Mac is read through a script that
  macOS brings, and sound is recorded by the browser.
- **Nobody is recorded without knowing.** See [Notes](before-the-prompt/notes.md#recording).
- Credentials of a calendar are kept like that of GitHub, and an address of a calendar is
  a credential too: whoever has it can read the calendar.

## Steps

Each one is useful without those after it. All are built since 2026-12-26.

1. **Schedule as a page**: routines with a time of day and days of the week, tasks that
   start at a time, events of one's own, reminders. Correct after the computer has slept.
2. **Calendars** in it: by address, of the Mac, of Google.
3. **Notes**: written by hand or from a transcript, written up by an agent, with proposals
   that become tasks and specs. Agents of the workspace can read them.
4. **What happens at an event**: prepare, take notes, do.
5. **Recording** and transcription.
6. **The day**: what is due, what waits, what is to decide and what landed, as a list and
   as a notice in the morning. See [The day](before-the-prompt/schedule.md#the-day).
7. **Writing into calendars** ([schedule](before-the-prompt/schedule.md#writing)), and
   speaking in place of typing in every text field.

## What this changes in earlier decisions

[GitHub](github.md) and the sign-in were written with "no calendar, no mail, no drive".
Calendars are taken in now. Mail and files are not: a calendar says what is coming, which
nothing else in wallfacer knows, while both of the others are places where work already
was. That can be looked at again when the notes are in use.

## Not in this spec

- Finding a time with others, and inviting them. A calendar does that.
- A program that joins a call by itself. It is a guest that nobody invited.
- Video.
- Telling the voices of several other people apart. What is known is who used this
  computer and who did not.
- Notes that a team shares. They need the
  [board of a team](../cloud/local-edge-and-server.md#steps) first.
