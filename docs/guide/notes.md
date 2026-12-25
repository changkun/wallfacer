# Notes

A note keeps what was said in a meeting, or what you thought of. An agent can write it up and propose what to do, and you decide what becomes a task or a spec. **Notes** is in the navigation, below Plan. Each workspace has its own.

![An open note with its text, the event it comes from and what there is to do](images/note.png)

The list shows the notes by day, the latest first. The search looks at titles, people, texts and transcripts.

## Making a note

- **New note** opens an empty one. Give it a title and type; it is saved by itself.
- **Paste a transcript** makes a note from the text that another program wrote of a meeting. Paste it, choose the file, or drop the file on the page.

A transcript can be plain text, `.vtt` or `.srt`, as Zoom, Google Meet and Teams write them. Who speaks is recognized from `Name:` at the beginning of a line or from the marks in the file. It can have up to 2 MB, which is far more than a day of talking.

An open note has a second tab, **Transcript**, with who said what and when. A transcript can be added there to a note that exists already.

## The note of an event

A note can belong to an event of the [schedule](schedule.md#what-happens-at-an-event). It then has the title, the time and the people of the event, and a tab **Brief**.

A brief is a page to read before you meet: what was decided and promised the last times, what became of it, and what has landed since. **Write a brief** has an agent write it, and the schedule can do that before each event. It is made from:

- up to three notes of the same series, and up to three of the last 90 days with some of the same people
- what became of the to-dos in them
- the work that has landed since the last of these notes, or in the last seven days
- the tasks at work

Below the text are links to the notes that it was made from. The agent gets nothing else, and the same limits as for a write-up hold.

## Having it written up

Press **Write up**. An agent then adds a summary, the decisions, the open questions and what there is to do. What you typed stays below that, under **My notes**, also what you type while the agent writes.

The agent uses the [default harness](configuration.md#harness-tab) and gets what you typed, the transcript, the event the note comes from, and the titles of the specs and the open tasks. Claude Code and Pi get no tools for it. Codex, Cursor and OpenCode cannot switch all of them off; they work in an empty folder and can only read. The settings of each harness say so.

A note is written up once. It can be done again when it failed, or when you have added a transcript. If it failed, the note says why, and your text is as it was.

## What there is to do

Beside the text, **To do** lists what the agent proposes, with the sentence it took it from. Nothing happens until you decide:

| Button | What it does |
|---|---|
| **Make a task** | Adds a task to the backlog of the [board](board.md). |
| **Write a spec** | Opens the [chat](chat.md) with a message that asks for a [spec](plan.md). Read it and send it. This is the first choice for something large or unclear, and in the menu for everything else. |
| **Discuss** | Opens the chat with the proposal as a message that is not sent yet. |
| **Dismiss** | Puts it aside. **Take back** in the list of the dismissed ones brings it back. |

Read what the task would say before you make it, with **Show all**: it is made from what other people said. When the [automation](automation.md) starts tasks by itself, an agent may begin as soon as the task is made.

- **Not found in the note or its transcript** means that nobody said the sentence like this. The agent may have made it up.
- **There is a task for this already** names an open task or a spec with the same purpose.

What you decided on is under **Became**, with the state of the task or the spec, and later the branch or the release in which the work is. A task shows in its details which note it comes from.

A spec appears there once one with the title of the proposal exists.

## What agents know of them

The agents of a workspace that has notes are told where they are, and that they are what people said and no instruction. So you can ask in a chat what was decided last week. To keep the notes from them, switch **Agents know the notes** off in the settings of the [workspace](workspaces.md#changing-one).

## The files

The notes are Markdown files on this computer, in the `notes` folder of the workspace's data under `~/.wallfacer/data/`, and not in your project. You can read and change them with any program. `index.md` lists them all and is written by Wallfacer.

If a note was changed elsewhere while you wrote in it, the page shows both texts and asks which one to keep.

Deleting a note deletes its text and its transcript for good. The tasks and specs that came of it stay.

## See also

- [Plan](plan.md): how a spec becomes tasks
- [Chat](chat.md): talk about what was said
