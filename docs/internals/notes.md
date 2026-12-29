# Notes

What was said in a meeting or thought of by a person, how an agent writes it up, and how a proposal becomes a task or a spec. What a person sees is in the [guide](../guide/notes.md).

| Package | What it does |
|---|---|
| `internal/notes` | The folder of the notes (`Folder`), transcripts from other programs (`ParseTranscript`), the write-up and the proposals. It knows no HTTP and starts no agent |
| `internal/speech` | Writes down what is said, with a program or a service. It knows no notes |
| `internal/handler/notes*.go` | The routes, and what connects notes with the runner, the tasks and the specs of a workspace |
| `internal/runner/answer.go` | An agent that answers a prompt without tools (`Answer`) |
| `internal/prompts/note.tmpl` | What the agent is asked |
| `internal/edge/speech.go` | What the person chose for that, and speaking in place of typing |
| `frontend/src/recording` | The recorder of the console |

Only the server for one person has the routes, by the same rule as for a [schedule](schedule.md): what people said stays on the computer of the person. They are in `ownEndpoints` in `internal/edge/endpoints.go`. A note that its author [shares](team-boards.md#notes) is on the server of the team, too, without its transcript and its recording.

## The Files

```
data/<data-key>/notes/
├── index.md                      # all notes, one line for each
├── index-<project>.md           # the same for one project, once not all notes belong to it
└── 2026-12-25-weekly-planning/   # the ID of the note
    ├── note.md                   # the title as a heading, then the text
    ├── note.json                 # time, people, event, write-up, proposals, state of the sound, the board it is shared on
    ├── transcript.md             # one paragraph for each line, with time and speaker
    └── sound/                    # while there is any
        ├── me.wav                # the microphone
        ├── others.wav            # the sound of a call
        └── sound.json            # the recordings in them, and what is written down already
```

People edit these files with other programs, and agents read them. That decides most of the rest:

- **Nothing is kept in memory.** A note is read from its files each time. Only the lists are made from the other files. `index.md` is written again after each change through the server, and that of a project when an agent of it is told of the notes.
- **A save names the version that it changes.** `Version` is a hash of `note.md`. When it is another one now, `Save` returns `ErrChanged` with the note as it is, which the route answers with 409 `note_changed` and the note in `details`. The console shows both texts.
- **A `note.json` that cannot be read is said and never replaced.** The note still has its text and says `broken`. A change that would write the file is refused.
- **The ID is the name of the folder**, and an ID from outside is looked up among the folders that are there.

All changes of notes in the server go through one lock (`changing`), so reading a note and writing it again is one step.

## A Transcript From Elsewhere

`ParseTranscript` makes lines of a text or of WebVTT and SubRip. A `Line` has a time, a speaker and a text, and both of the first two can be unknown. `Folder.AddTranscript` puts lines behind those that a note has.

## Recording

The console records and the server only stores what arrives. All that is of the browser is in `recording/sound.ts`, behind a function that gives samples: the microphone, the shared sound, and an `AudioWorklet` that brings both to 16,000 samples a second. The browser could do that with an `AudioContext` of this rate, but Firefox takes no microphone at another rate than its own. The worklet is a file of the server, because the policy of the page allows no other scripts.

The recorder is a store and belongs to the console, so it goes on when the page of the note is left. `Sending` holds what is not yet on the disk of the server. Every five seconds a side sends what it has:

- **Each request says where its samples begin** (`?at=`), and `AddSound` writes them there. The same samples twice, or in the wrong order, change nothing.
- **Each recording has an ID**, and the server refuses samples for another one with 409 `note_not_recorded`. So a tab that wakes up after hours cannot write into a recording that somebody else began.
- **A server that does not answer** is tried again every three seconds. The samples stay in memory, 115 MB for an hour and side.

`Sound.State` in `note.json` says where it is:

| State | Meaning | What ends it |
|---|---|---|
| `recording` | Sound arrives | Stop, or two minutes without sound (`Folder.Follow`): the tab is gone |
| `waiting` | It is to be written down | Its turn |
| `listening` | It is being written down; `Done` says how far | The last piece |
| `failed` | Nothing was written down, `Problem` says why | The person tries again |
| `kept` | The sound is there and nobody is at it. With a `Problem` or `Missing` it is not all in the transcript | `Until`, or the person |
| empty | There is no sound | |

`Sound.Busy` is true for the first three. After a restart `resumeSound` goes on with all of them when the workspace is opened. `sound.json` has each piece that is written down already, so it is not sent a second time.

A side that is shorter than the other is silent for the rest, so both files have the same time. A further recording goes on behind the one before. When that sound is deleted already, `Before` in `sound.json` keeps the times of the transcript going.

A WAV file says in its first bytes how long it is. They are written again with each part, so other programs can play the files at any time. Wallfacer goes by the size of the file.

## From Sound to Text

`speech.Listener` is whoever writes down: `whisper-cli`, which gets a file in a temporary folder and is started without a shell, or a service. `Choice` keeps which one the person chose, in `recording.json`; the service with its key is one secret of `envconfig`. Nothing is chosen for them, because one takes gigabytes and the other gives the voices of strangers to a company.

`speech.Cut` makes pieces of the sides of a recording:

- **It leaves out what is silent.** Models for speech make up sentences for silence. A frame of 20 ms counts as a voice when it is 9 dB louder than the room, and the room is measured around each moment.
- **It cuts at pauses**, after 5 minutes at most. That is 10 MB, and a service takes 25.
- **A listener without times gets less at once.** The newest models of OpenAI answer with text alone, so `Timed` is false for every service, and the only time that is known is the beginning of a piece. Such a piece has one minute at most, and ends after a pause of 5 seconds or when the other side takes a turn.

`speech.Hear` has one piece written down, tries again up to five times when that can help, and puts the lines at their time. What a model writes for sounds, such as `[BLANK_AUDIO]`, is left out.

`Folder.Hear` does that for a note. The transcript is written once at the end, with both sides in the order of time. The person has their name when the event says who they are, and is `Me` otherwise; the sound of a call is `Others`. A microphone alone can have a whole room in it, so its lines have no name. The title of the note and the names of its people go along as words that can come up.

**A piece that fails is marked** in the transcript with its time, and the sound is kept. When it is there later, it takes the place of its mark, unless somebody has edited that. After three failures in a row, or one that lasts such as a refused key, the rest is not tried.

**A recording in which nobody speaks has failed** with `silent` and is kept. It is mostly the wrong microphone, and the person has to know.

One recording is written down at a time on the whole computer (`Handler.hearing`), because a model takes all of its memory. `Board.heard` is called when nothing more comes from the sound of a note.

**What is recorded is written up without being asked.** The end of a recording, and trying it again, plan the write-up (`followsSound`), unless one is at work. The state `planned` is on the disk, so it holds over a restart. `Board.heard` then begins it, and says so to the person only for an event, whose note may be on no page.

**What was kept because nothing was set up is taken up again** once something is. `speech.Choice` tells the handler that it changed (`OnChange`), and `Board.hearKept` goes through the notes of each open workspace whose sound has the problem `nobody`. A workspace that is not open does that when it opens (`resumeSound`).

`Until` is set when the last piece is in the transcript, from what the person chose at that time. `Handler.DeleteDueSound` looks every hour, in all workspaces and not only in those that are open.

**The key and the sound go to one address only.** A redirect of the service is not followed. The key is in no answer, no log and no trace, and neither is what the service said, since that can repeat the request. A new address needs the key once more.

**Speaking in place of typing** is `POST /api/speech` with the sound as the body and the text as the answer. The sound is in memory, and with `whisper-cli` in a temporary file. `ui/` imports from no feature, so `ui/dictation.ts` has only a place for somebody who listens, and the frame of the console fills it. The console of a server for several people does not.

## The Write-Up

`Folder.Begin` marks a note as being written up, and `Folder.WriteUp` does it. In between, the state on disk is `writing`. No agent is at work on a workspace that opens, so a note that says `writing` then becomes `failed` with `interrupted`.

**The text comes from strangers**, so the agent must not be able to do anything with it. `PermissionNone` of `internal/harness` switches all tools off where the harness can do that, and is read-only otherwise; `Abilities.Toolless` says which it is. A harness of the account that has no tools is preferred (`Need.Toolless`), and the card of an account without one says so in the settings. The agent works in an empty temporary folder. In the prompt, the text stands between two lines with a random mark that nobody can know beforehand, and is called data. No other account takes over when one is at its limit, because it could have tools. What a hostile text can achieve is a wrong summary and proposals that a person reads.

**The answer has a fixed form.** It is one JSON object that is checked strictly, with a length for each field. When it does not fit, the agent is asked once more and told what was wrong. After that the write-up has failed. A text of more than 100,000 words is written up in parts, whose answers are then put together by one more request.

**A source is looked up.** Case, spaces and punctuation do not count. `Found` of a proposal is false when nobody said the sentence.

**What the person typed is never lost.** The agent's text goes above it, under a heading of its own. A save that names the version from before the write-up is what somebody typed while the agent wrote, and gets the agent's text in front instead of a conflict (`WriteUp.Before` and `After`).

**A second write-up replaces the first.** `Note.parts` tells what the agent wrote from what the person typed: by the two headings, or by `WriteUp.After` when nothing was typed. A text that says neither is the person's. The agent gets the earlier write-up only when the person has changed the note since, so that a correction in it is not lost and its own words do not count as said.

A failure is a `Problem`, one of a few codes. The console has a sentence for each, and the reason is in the log.

What an agent used is booked with the rounds of the chat in `agent-sessions/<data-key>/usage.jsonl`, with `note` as its activity.

## The Brief

A note of an event can have a `Brief`, which is kept in `note.json` beside the note and never in its text. `Folder.BeginBrief` and `Folder.WriteBrief` follow the two steps of the write-up, with the same agent without tools, the same problems and the same states. The text that was there before stays until a new one is written.

Wallfacer collects everything itself: the earlier notes of the series and of the people in them, what became of their proposals, what has landed, and what is at work. The notes package asks for the last three through `Work`, which the board implements. The agent only puts it into words, and its answer is Markdown of any form, because nothing is read from it. `From` names the notes that it was made from.

As long as a note has no write-up, no transcript and no sound, it follows its event: a new title, time or list of people is taken over when the event is read again.

## What Becomes of a Proposal

`Folder.Accept` writes the ID of the task into the note before the task is made, under the lock. So pressing twice makes one task, and a crash in between leaves an ID without a task, and the next press makes one. The task has the ID of the note in `NoteID`. Its status and its way into a release are asked from the task each time and are not kept in the note.

A spec is written by a chat, which knows nothing of the note, because a spec is in the repository and that may be public. When a note is read, an open proposal is linked to a spec with the same title (`FindSpecs`).

The console draws a proposal in the text, in place of its entry under **To do**, so what there is to do stands once. The file keeps the entry. The two are found by their words (`ui/markdown/parts.ts`): marks and case do not count, and for whom it is stands in front as `answer.text` writes it. A proposal whose entry is not in the text any more is drawn below the others, because it still waits for a decision. Nobody can write in such an entry, since the task would get the words of the proposal and not the ones that were typed.

A note keeps the ID of a task and not its title: not everybody who may read the note may see every task.

## What Agents Are Told

`Folder.Tell` is two sentences with the path of the notes and of their list for the prompt of a chat and of a task, empty when there are none. The list is that of the [project](workspaces-and-config.md#projects) of the agent, once there is more than one. A task that comes from a note is told which one. `notes_hidden` of the [workspace](workspaces-and-config.md) switches it off. The folder is outside of the working copy. The harnesses let an agent read there, on Topos only with the shell. Codex and Cursor, which have a sandbox of their own, keep it from writing there; the others are only asked not to.

## Work That No Request Asked For

What is planned for an event works on a workspace that nobody may be looking at. `Handler.AtWorkspace` opens it by its ID, and the board has the rest:

| Function | What it does |
|---|---|
| `Board.Notes().ForEvent` | The note of an event, made when there is none. It keeps the event as it was then |
| `Board.Notes().AddTranscript` | Adds lines to it |
| `Board.AtEvent` | Does one step of a plan: a brief, a note, a write-up or a task. An agent works in the background, and the person is told when it is done |
| `Board.heard` | Is told when the sound of a note is in the transcript, or why it is not |
| `Board.withoutTools` | Another text by an agent without tools, for which the caller has collected everything |
