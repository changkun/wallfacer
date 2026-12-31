---
title: Comments That Reach an Agent
status: complete
depends_on:
  - specs/shared/messages-between-tasks.md
affects:
  - internal/comments/
  - internal/speccomment/
  - internal/coordinator/
  - internal/store/
  - internal/runner/
  - internal/agentsession/
  - internal/handler/
  - internal/record/
  - internal/apicontract/routes.go
  - frontend/src/comments/
  - frontend/src/plan/
  - frontend/src/task/open/
  - frontend/src/files/
  - docs/
effort: large
created: 2026-12-27
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Comments That Reach an Agent

A person writes a comment on lines of a spec, of the changes of a task, or of any file, and the agent
that is responsible goes back to work. It answers each comment at its
line. The comment stays there until the person resolves it.

## Problem

| On | Kept in | Seen by others | Reaches an agent |
|---|---|---|---|
| A spec | The server of a team, so only with a server, a sign-in and a git remote | Yes | **Never** |
| The changes of a task | The browser (`frontend/src/task/open/reply.ts`) | No | Once, as text; then **deleted** |
| A file | Nowhere: it takes no comments | | |

- **The loop is open.** Comments on a spec collect and nothing happens. Comments on changes are gone when
  they are sent, so nobody sees which of them the agent dealt with.
- **A person who works alone cannot comment on a spec**, although nothing in a comment needs a second person.
- **Two of everything:** the form, the store, the place, the mark beside a line and the card.

## One thing to comment on: lines of a file

A spec is a file. A change is a file in the working copy of a task. Code is a file. So there is one kind of
comment and no interface for kinds.

```go
// A Thread is a conversation about lines of a file.
type Thread struct {
	ID         string
	Folder     string     // the repository
	Path       string     // in it, with slashes
	Removed    bool       // the lines are in the file as it was before the task
	Anchor     Anchor     // what the lines are, and what is around them
	Writer     string     // the task that wrote them, for a file of the workspace
	Said       []Comment  // by people and by the agent, the first one first
	Sent       string     // the last of them that an agent was given
	Task, Chat string     // who was given them last; one of them is empty
	Resolved   time.Time  // zero while it is open
	Shared     string     // the repository, by its remote, when a team shares it
}
```

A comment on a task as a whole is not a new thing: it is a
[message](messages-between-tasks.md) to the task, and what others say about it is passed on with one press.

### Where a thread is

It is found by what the lines say and what is around them, as comments on specs are today
(`Reposition`). When the lines were changed and those around them were not, the thread stays at the
new lines: that is the usual case after an agent did what the comment asks for. No place is better than a
wrong one: a thread that is not found is listed above the file with the lines that it was about.

For the changes of a task, the text that is searched is the patch that the person sees, so the lines on the
screen and the lines that the server knows are the same.

### What state it is in

It follows from what was said, and nothing stores it:

| State | When | On screen |
|---|---|---|
| Open | A person wrote after it was last sent, or it was never sent | "Not sent" |
| Given | It was sent and no agent has answered | "With the agent", or "In the backlog" when there was no room to start its task |
| Answered | The agent has the last word | Its answer |
| Resolved | A person said so | Folded, or hidden |

**Only a person resolves.** An agent that says it did something is not proof of it. A person who answers an
answer makes the thread open again, and it goes with the next sending.

## Who gets it

| A comment on | Goes to | Because |
|---|---|---|
| The changes of a task | Its agent, with the next message to it | It is at work on them |
| A spec | The last chat about that spec, or a new one | Specs are written in chats |
| Any other file | The task that wrote the lines, if it is still in the workspace. Otherwise a new task with all such comments | It knows why the lines are as they are |

**The task that wrote a line** is known: `git blame` gives the commit, and the landings of the tasks in the
store say whose it is. A line that is not committed, or that a person wrote, has none. Lines of several tasks
have none either.

A task that has landed goes on, as with any message of a person: a new working copy, the same session, and
a second landing. The person can choose a new task instead.

## Sending

The field for a comment has a tick, "Send to agent", which is on each time at first:

- **On:** the comment is saved and given to its agent at once, alone. Other comments that wait and a message
  that is begun stay as they are. An agent that is at work reads it after its present turn.
- **Off:** the comment stays at its line as "Not sent".

A reply in a thread has the same tick. It is off at first where others of a team have written in the thread,
because their words go to the agent with it, and only the person decides that.

A comment that was saved and could not be given stays as "Not sent", and a toast says why.

What waits is sent together:

- **In an open task** the comments go with the reply. The button says "Send with 3 comments".
- **On a spec and on a file** there is one button for all that are open: "Send 3 comments". It says to whom.

What the agent is told is the text that a person sees in the conversation: each comment has a number, its
place, its lines as they were at that moment, and what was said in the thread. The message keeps these words
beside the text of the person, with the number and the thread. So taking the message back gives the person
their own text again. The task keeps the numbers only.

The agent is asked to end its answer with a part for each number:

```
--- comment 2
Renamed it everywhere. Get stays as it is, because the API has that name.
```

This is the form that [messages at the end of an answer](messages-between-tasks.md#what-an-agent-sees-and-does)
have. It needs a prompt and a text that comes back, which every agent program has. The server takes these
parts out of the answer of a task and puts them into the threads. A chat keeps its answer as it was written,
because it is read as a conversation, and shows a heading for each part. **A missing part is no error**: the thread then says
that the agent has finished without a word on it.

Numbers are counted over the life of a task and not per message. So two messages that are read in one turn
do not have the same number, and an answer that comes a turn later still finds its comment.

A message that is taken back before it was read makes its comments open again.

## Where threads are kept

| Threads on | Kept in | They go |
|---|---|---|
| The changes of a task | `comments.json` in the folder of the task | With the task: into the trash, out of it, and when it is purged |
| Files of the workspace | `comments.json` in the data of the workspace | When the person removes them |
| Specs, while comments are shared | The server, as today | As today |

The first two are the same code on two folders. For the third there is an adapter that reads what the
server sent and hands on what a person writes. The frames between computer and server stay as they are, with
one addition: a comment can say that an agent wrote it. It is shown as "Kim's agent".

**What is shared stays as it is.** Comments on specs are shared when the person has turned that on. Comments on
changes and on code quote source code, and [no source code leaves the computer](../cloud/data-boundary-enforcement.md),
so they stay on it.

## Routes

| Route | Does |
|---|---|
| `GET …/comments`, `GET …/tasks/{id}/comments` | The threads on files of the workspace, or on the changes of a task, each with its present place |
| `POST` on the same | A new thread |
| `POST …/comments/{thread}` | Says something in a thread |
| `PATCH …/comments/{thread}` | Resolves it, opens it again, or changes what was not sent yet. A comment without a text is removed |
| `POST …/comments/send` | Sends threads on files to whom they belong |
| `GET …/comments/stream` | Says that something has changed |

Those for a task have the same endings. Each change answers with all threads as they are now. `POST …/tasks/{id}/feedback` takes `comments`, the threads that go with
the message. `…/spec-comments` goes away.

## On screen

One folder `frontend/src/comments/` has the store, the card and the form. All three places use them:

- **Changes of a task:** the card is under its line.
- **A spec:** beside the text, as today.
- **A file:** under its line in the editor. The sign for a new comment is beside the line numbers. It is
  absent while the file has changes that are not saved, because the server knows the saved text only.

A card has who said what and when, a field for an answer, and "Resolve". Its state is a word in grey.

## Assumptions

- Threads are tens in a workspace, not thousands. One file for all of them can be read and written as a whole.
- An agent follows the form of the answer most of the time. Where it does not, nothing is lost.
- People comment on text that they see. When an agent changed it in the meantime, the comment is still worth
  something: it is kept with the lines that were seen, and it is put on a line only if one says the same.

## Constraints

- A comment never changes a file of the repository.
- Text of a teammate goes to the agent of a person only when that person sends it. An agent has all rights of
  its person, so nobody else may give it work.
- The access of a thread on changes is that of its task.

## Known limits

- When two people of a team send the same comment on a spec, two agents work on it: that it was sent is known
  on the computer that sent it, and others see the answer.
- An older server drops the mark that an agent wrote. The answer then has the name of its person.

## Steps

1. **Threads on this computer:** the package, for tasks and for the workspace.
2. **The changes of a task:** threads instead of the comments in the browser, sent with the reply and answered
   by number. What is still in a browser is stored once.
3. **Specs and files:** sending, whom to, new tasks and chats, the editor.
4. **Shared comments on specs** through the same routes, and the old ones go away.
5. Guide, internals, changelog, pictures.

## Tests

- A comment on the changes of a task that waits puts it to work, the answer is in the thread, and the part is
  not in the answer that the task shows.
- An answer for one of three comments leaves the other two without a word, and none is resolved.
- Two messages before one turn have different numbers.
- A message that is taken back leaves its comments open.
- After the agent changed the line, the comment is at the changed line. After it removed the function, the
  comment is listed without a place.
- A comment on a line that a task wrote continues that task. One on a line of a person, and one whose task was
  deleted, make a new task.
- A comment on a spec goes to its chat, with and without a server.
- A comment on text that has changed is kept with what was seen, and is on no wrong line.
- Nobody sees the comments of a task that is hidden from them.
- With sharing on, no frame has a comment on a change or on code.
- With the tick, a comment is given at once and alone. Without it nothing is sent. A failure leaves the comment
  as one that is not sent.
- The reply in a thread with words of others begins without the tick.
