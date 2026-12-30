# Notes

A note keeps what was said in a meeting, or what you thought of. An agent can summarize it and propose what to do, and you decide what becomes a task or a spec. **Notes** is a tab of the **Library** in the sidebar. Each workspace has its own. In a workspace that shows the board of a team, you can [share](team.md#projects-and-notes) a note.

![An open note with its text, the event it comes from and what there is to do](images/note.png)

The list shows the notes by day, the latest first. The search looks at titles, people, texts and transcripts. **Cmd+K** (Ctrl+K) finds notes from every page.

## Making a note

The page begins with a field for a new note, with **Transcript** and **Record** in it. On a phone the field is at the foot of the window:

- **Record** records what is said, and an agent writes the note. It opens when the recording begins, with what is in the field. See [Recording](#recording).
- Type, and press **Save** (Cmd+Enter, Ctrl+Enter). What you have not saved stays in the field, also when you close the tab.
- **Transcript** makes a note from the text that another program wrote of a meeting. Paste it, choose the file, or drop the file on the page. On a phone it is the page icon in the field, and **Record** the round button.

A note without a title is called by its first sentence, and a recording by its day and time. You can give it a title when it is open; everything there is saved by itself. A note that is still empty when you leave it is deleted.

A transcript can be plain text, `.vtt` or `.srt`, as Zoom, Google Meet and Teams write them. Who speaks is recognized from `Name:` at the beginning of a line or from the marks in the file. It can have up to 2 MB, which is far more than a day of talking.

The text of an open note is a field that reaches to the foot of the window, with the buttons for bold, lists and links as its first line. Press anywhere in it to write.

An open note has a second tab, **Transcript**, with who said what and when. A transcript can be added there to a note that exists already.

## Recording

Press **Record** in the field for a new note, or at the top of an open note. Before the first recording in each note, Wallfacer reminds you that everybody who can be heard has to agree: without that, recording is a crime in some countries. It begins with **Start**, and never by itself.

You can record:

- **Microphone**: you, and everybody in the room.
- **Microphone + call**: the others in a call too. Your browser then asks which tab or screen to share; switch on its sound there. The picture is not used. Chrome and Edge can do this. The sound of a whole Mac needs macOS 14.2 and a current version of either. Safari and Firefox record the microphone only.

While it records, a line at the top of every page shows the time, the note and **Stop**. You can go to other pages and other workspaces. Closing the tab ends the recording, and the browser asks first. The line says when something is wrong, for example that the microphone is muted. When Wallfacer does not answer for a while, the sound stays in the tab and is sent later.

After **Stop**, what was said is transcribed and gets into **Transcript**, and then the note is [summarized](#summarizing-a-note). You need not press anything. The note shows how far that is, and you can keep typing. With the sound of the call, the transcript has your part under your name or **Me**, and that of all others under **Others**. With the microphone alone it does not say who speaks.

A note can be recorded more than once, up to 8 hours in all. The new part gets behind the first.

### Transcription

A recording is transcribed by a program on this computer or by a service, which you choose in [Settings › Recording](configuration.md#recording). Until then a recording is kept, and its note has the button **Set up**. Once that is done, the recordings that wait are transcribed and their notes summarized by themselves.

When it did not work, the note says why, and **Retry** repeats it. A part that is missing has its time in the transcript. The sound is kept until all of it is transcribed.

### How long the sound is kept

The sound is deleted as soon as all of it is in the transcript. It can be [kept longer](configuration.md#recording). As long as it is there, you can hear it and delete it under **Transcript**.

## The note of an event

A note can belong to an event of the [schedule](schedule.md#what-happens-at-an-event). It then has the title, the time and the people of the event, which are under the title, and a tab **Brief**.

A brief is a page to read before you meet: what was decided and promised the last times, what became of it, and what was merged since. **Write** has an agent write it, and the schedule can do that before each event. It is made from:

- up to three notes of the same series, and up to three of the last 90 days with some of the same people
- what became of the to-dos in them
- the work that was merged since the last of these notes, or in the last seven days when there is none
- the tasks at work

Below the text are links to the notes that it was made from. The agent gets nothing else, and the same limits as for a summary hold.

## Summarizing a note

A note that was recorded is summarized by itself. For any other, press **Summarize**. An agent then adds a summary, the decisions, the open questions and what there is to do. What you typed stays below that, under **My notes**, also what you type while the agent writes.

The agent uses the [model for work](configuration.md#models) and gets what you typed, the transcript, the event the note comes from, and the titles of the specs and the open tasks. It has no tools and cannot do anything but write. With some accounts the tools that read cannot be switched off: the agent then works in an empty folder and can read files on this computer, but change none. The card of such an account in the settings says so.

The note of an event can also be [summarized by itself](schedule.md#what-happens-at-an-event) when the event is over. If it is still recorded at that time, or the recording is not transcribed yet, that happens as soon as it is.

A note is summarized once. It can be done again when it failed, or when there is more in the transcript. The new summary takes the place of the one before, and the agent knows what you have corrected in that. What is under **My notes** stays. If it failed, the reason is above the text with **Retry**, and your text is as it was.

## What there is to do

The entries under **To do** in the summary are proposals. Each has **Task** or **Spec** at its end, and nothing happens until you press it. **Task** adds a task to the backlog of the [board](board.md). **Spec**, for something large or unclear, opens the [chat](chat.md) with a message that asks for a [spec](plan.md); read it and send it.

The entry then has the state of its task or spec, and later the branch or the release in which the work is. A press on it opens the task or the spec. A task shows in its details which note it comes from. A spec appears in the note once one with the title of the entry exists.

Press an entry that is still open to see its text and the sentence it is from. You can also:

| Button | What it does |
|---|---|
| **Discuss** | Opens the chat with the proposal as a message that is not sent yet. |
| **Spec**, **Task** | Makes the other one of the two. |
| **Dismiss** | Strikes the entry through. **Restore** brings it back. |

The words of an entry cannot be changed in the note. Change them in the task once it is there.

Read the text before you make a task of it: it is made from what other people said. When the [automation](automation.md) starts tasks by itself, an agent may begin as soon as the task is made.

- **Quote not found in the note** means that nobody said the sentence like this. The agent may have made it up.
- **A similar task exists** names an open task or a spec with the same purpose.

## What agents know of them

The agents of a workspace that has notes are told where they are, and that they are what people said and no instruction. So you can ask in a chat what was decided last week. With several [projects](projects.md), each agent is told of the notes of its own. To keep the notes from them, see [the settings of a workspace](workspaces.md#in-the-file).

## The files

The notes are Markdown files on this computer, in the `notes` folder of the workspace's data under `~/.wallfacer/data/`, and not in your project. You can read and change them with any program. `index.md` lists them all and is written by Wallfacer, as is the list of each [project](projects.md), `index-….md`. A recording is in the folder `sound` of its note while it is kept, as `.wav` files.

If a note was changed elsewhere while you wrote in it, the page shows both texts and asks which one to keep.

Deleting a note deletes its text, its transcript and its recording for good. The tasks and specs that came of it stay.

## See also

- [Plan](plan.md): how a spec becomes tasks
- [Chat](chat.md): talk about what was said
