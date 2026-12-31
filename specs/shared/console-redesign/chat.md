---
title: Chat
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/chat/
  - frontend/src/steps/StepList.vue
effort: medium
created: 2026-09-05
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Chat

## Overview

A conversation with an agent about the workspace, its specs, or the text of a
task. The same chats are on the page of a project, on a page for those of no project, in a window over the
other pages, and on the start page of Plan.

## State

What is said in a chat belongs to the chat, not to the page that shows it. The
store `chats.ts` holds the list, the chat that is open, and the actions of a
person. It stands on plain modules:

| Module | Purpose |
|---|---|
| `talks.ts` | the messages, the running answer and what the browser keeps of each chat |
| `sending.ts` | sends messages, follows the answer, sends what waits |
| `follow.ts` | reads the stream of an answer and connects again when it breaks |
| `turn.ts` | turns the output of an agent into steps, an answer, usage and a failure |
| `entries.ts` | the stored messages as the page shows them |
| `kept.ts` | the part of a chat that is in the storage of the browser |
| `chatList.ts` | names, groups and finds chats |
| `about.ts` | what the next message is about, and which chat the window shows |
| `subject.ts` | what is open on the page and can go with a message |

One reader follows an answer, however many places show it. An answer is new
until a place that is in sight has shown it: the window stays alive while it is
hidden, so each place reports what it shows.

The browser keeps the unsent text and what it is about, the rounds that were
undone, and the spec of the last message. The server does not know these.

## Messages that wait

The agent answers one message at a time in a workspace. A message that is sent
meanwhile waits with the spec and the model of that moment. When an answer
ends, the message that has waited longest in all chats goes out. It leaves the
storage before it is sent, so that two tabs do not send it twice.

- The server says that the agent is busy: the message waits.
- The server refuses a message for another reason: it is the unsent text again.
  One that had waited stays with the reason and holds back its chat only.
- The page is loaded while nothing runs: what waits is sent when the person says
  so.

## What a message is about

It stands above the field as a chip that says what it is (`SubjectLine.vue`): **Spec:** and its name, which leads to it, and
× to take it off. None is the whole workspace. A message says "Context: …" itself only when it was
about another spec than the one above the field, so that one name does not stand twice. A chat about a task is about nothing else. Otherwise it is the choice of
the person, made with **+** of the field (`SpecPicker.vue`), else what a
message that is begun was begun for (`Kept.writtenFor`), else the spec that Plan shows, else the one the
chat was about last. A command that needs a spec is not sent without one. The
specs are loaded again when an answer ends, since it may have written one.

While Plan shows the text of a task, the window shows the chat about it. That
chat is made with its first message.

A drawing, a file or a note that is open goes with a message in the same way, and **+**
attaches it as well. It is taken when the message is sent, so that the agent gets it as it is then. When
the page shows something else, a message that was begun keeps what was attached, and an
empty one does not. A message that could not be sent is in the field again.

A person who opens the window over a spec gets the last chat about it, or a new one. A
window that is open stays with its chat when the page changes.

Other screens hand a text to the window with `useChatWindowStore().say()`. It
goes to the last chat about the spec that has the focus, or to a new one.

## Parts

- `ConversationView.vue`: the messages, what waits, and the field. It opens at
  the end and stays there until the person scrolls back. They are one pane, and
  the field stands below it, so nothing that scrolls moves it. An empty chat greets nobody:
  what it asks is the placeholder. The
  field is at the foot from the beginning, on the page of a project, in the window and on a
  phone, so it stays where it is when the first message is sent. Above it is what chats are
  often used for (`ChatStart.vue`), until somebody writes. The page around it can put something at the top (the slot `new`).
- `AnswerView.vue`: the steps, the text, the usage, and the failure with its way
  out. While the agent works, one line says what it does and for how long.
- `ChatComposer.vue`: a [Markdown field](text-fields.md) with the model and Stop or Send, and under it
  what the message is about. The project is in the title. The key that sends is chosen in
  Settings › General, since it is chosen once. The field has the menus for `@`
  and `/`; `mentions.ts` gives the files to other forms too.
- `WaitingList.vue`: the messages that wait.
- `ChatTitle.vue`: the name, the cost and the actions, in the bar on the Chat page. A
  tight bar has the cost in its menu. The model is in the field and not here a second
  time. A new chat has none of them. In the window and on Plan the name also opens the
  other chats.
- `ChatList.vue`: the chats by age, a line for each, and the archive. What came of a chat
  (`outcome.ts`: "2 tasks, 1 waiting") is in its tooltip, and a gold dot says that a task waits. On a phone a row has no buttons: what can be done with a
  chat is in the menu of the open one.

## Where a chat stands

| Address | Shows |
|---|---|
| `/projects/<id>?chat=<id>` | a chat of the project beside its work (`projects/OpenProject.vue`) |
| `/chat?chat=<id>` | a chat that belongs to no project, alone (`ChatPage.vue`) |

Both have the conversation, or with `?view=history` the list of the other chats in its place (`PageTalk.vue`, `pageTalk.ts`).
`?chat=new` is a chat that begins with the next message, and an address without a name shows the chat that was used last. A
chat that belongs to another project than the address says is shown on the page of its own (`chatLink` in `lib/links.ts`,
`projects/openChat.ts`).

The page of a chat of no project says nothing of a project: its name stands in the bar, no project is marked in the sidebar,
and nothing is beside it. Whoever asks something about the code should not have to wonder which project they are in. The page of
General shows these chats too, because its work is what comes of them. What is made in such a chat belongs to no project.
A task that is opened from a chat lies over the page, whichever it is.

**Decision.** New chat could have asked for a project first, or have begun in the one that is open. The first is a question before
every chat, and with the second the same button does something else on each page. A chat can be moved to a project later.

## What Chat begins with

Beside a chat of a project is its work, with what needs the person first. So a new chat repeats none of it: it has the
field, a few ways to begin, and at the top what the person may want to go on with (`projects/BeforeChat.vue`).

- **Recent**: the chats, finished tasks, specs and notes of the project that were changed last, six at most, each with its
  kind or state, its name and the time (`projects/recent.ts`). What waits or runs is on the board and beside the chat of a project, and is left out.
- **Get started**, in a project that has none of these: a new task, a new note and the guide, each with a sentence.

Nothing is there until all lists are known, so that one never takes the place of the other. On a phone the work is the part beside the chat in the bar at the foot.

A computer goes on with the chat that was open last for an hour after its last message
(`RESUMED_MS` in `chats.ts`), and begins anew after that.

The messages and the field share both edges and are at most 760px wide. On the
Chat page the list has a width of 200px to 480px; below 900px it is a page of its own.
The window can be moved and resized; below 640px it takes the width of
the screen. The frame that the person chose is kept for a larger one.

## Tests

The tests of the modules need no page. `chats.test.ts` drives the store against a
server that answers when the test says so (`tests/chat.ts`).
`ConversationView.test.ts`, `ChatPage.test.ts` and `ChatWindow.test.ts` use the
screen as a person does. The scenes `chat…` and `chat-window` in
`scripts/ui-shots/scenes.mjs` are checked in a browser in three widths and both
themes.

## Decisions

- The queue is in the browser. The server would have to run it while nobody
  watches, and the person could no longer change a message that waits.
- After a reload nothing is sent without a word. A message may be hours old by
  then.
- As soon as there are specs the subject is written out, also when it is the whole
  workspace. An agent that changes files must not work on something the person
  does not see.
- The window is no dialog: the page behind it stays in reach, which is the
  reason to have it.
- Archiving has no question but an Undo; deleting has a question.
