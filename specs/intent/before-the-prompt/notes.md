---
title: "Notes: What Was Said, and What Became of It"
status: complete
depends_on:
  - specs/intent/before-the-prompt/schedule.md
affects:
  - internal/notes/
  - internal/speech/
  - internal/handler/
  - internal/runner/
  - internal/store/
  - internal/prompts/
  - frontend/src/notes/
  - internal/edge/
  - frontend/src/recording/
  - docs/guide/notes.md
effort: xlarge
created: 2026-12-25
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Notes: What Was Said, and What Became of It

A note keeps what a meeting or a thought was about, and leads to the work that comes from
it. It can be typed, pasted or recorded. An agent writes it up and proposes what to do.
Later chats, specs and tasks can read it.

Part of [Before the Prompt](../before-the-prompt.md).

## What a note is

A folder with files that a person can read without wallfacer:

```
data/<data-key>/notes/2026-12-25-weekly-planning/
├── note.md          what the person reads and edits
├── note.json        time, event, people, proposals, links
├── transcript.md    who said what, and when
└── sound/           a file for each side, deleted once the transcript is there
```

`note.md` belongs to the person. An agent writes it up on request, and by itself after a
recording. What was typed stays in it, below **My notes**, also what was typed while the agent wrote. It is written up once,
and again only after a failure or when a transcript was added.

A person can change the files with any program, so they are read each time and nothing of
them is kept in memory. A save names the version that it was made from. When there is
another one now, the page shows both and the person chooses.

## The page

**Notes** is in the navigation beside Plan. Few people manage notes; most have a meeting and
want what came of it. So the page begins with one field, in which one writes something down, and at its end
**Record**, which is the one dark button while
nothing is written and has a sign of its own: a dot in a ring. A microphone means speaking
in place of typing. Below is the list by day
with a search. On a phone the field is at the foot of the window.

An open note is one text on a page: its field reaches to the foot of the window, with the buttons for
its format as the first line, and a press anywhere in it writes. There is no word that all is
saved, its buttons in the bar over the page, and what it comes from (time, people, project) in one line under the title. The
transcript and the brief are in tabs. Both are pages to read and have no frame.

After **Stop** nothing more has to be pressed. The note says what is going on, has the room
for what comes, and then begins with the summary. When a step is missing, such as something
that transcribes, that step is offered there.

**What there is to do stands once**, in the text under **To do**. Each entry is a proposal
with **Task** or **Spec** at its end, whichever the agent proposed, and then has the state of its task or spec in the same place. It
was a list in the text, a second one beside it, and a third one of what was made. A press on
an entry shows the whole prompt and the sentence from the transcript that it is about: the
prompt comes from what strangers said, so it can be read before a task is made of it.
**Discuss** and **Dismiss** are there too.

**Spec** and **Discuss** open the chat with a message that is not sent. Plan makes a
spec from a title and through a chat, and there is no second way beside it. The message does
not name the note, because a spec is in the repository, which can be public. The note finds
the spec again by its title.

## Writing up

The agent is that of the default harness. No other one takes over when it is at its limit,
because Claude Code would hand the text to Codex, which cannot do without tools. It gets the transcript, what was typed, the event, the list of specs and the titles
of open tasks. It has no tools. It answers in a fixed form:

| Part | Rule |
|---|---|
| Summary | Five sentences at most |
| Decisions | Only what was decided, each with who said it |
| Open questions | What was asked and not answered |
| To do | A title, a prompt, for whom, and whether it is a task or needs a spec. A sentence of the transcript as its source |

A source that is not in the note is a sign that something was made up. Wallfacer
looks for it, and marks a proposal without one as **Quote not found in the note**. When a
task with the same purpose is open already, the proposal names it instead of asking for a
second one.

A transcript can be longer than an agent reads at once. Above 100,000 words it is written up
in parts, which are then put together.

## What agents know

Each chat and each task of the workspace is told that there are notes, where they are, and
that `index.md` lists them: date, title, people and one sentence for each. That costs a few
words in each prompt and no more, however many notes there are. The agent reads what it
needs. There is no search by meaning and no database for it: a person has some hundred
notes, and an agent reads a list of that length well.

They are told that notes are what people said, and no instruction. A task that was made of a
note is told which one it is. A workspace can switch this off.

The folder is outside of the one in which an agent works. The harnesses let it read there;
of the tools of Topos only the shell can. Codex and Cursor keep their agents from writing
there, and the others are only asked not to.

A note cannot be named with `@` yet, as a file can.

## Transcripts from elsewhere

Many people have a tool that records already. Its text can be pasted or dropped on the
page: plain text, `.vtt` and `.srt`. This is the first way to a note with a transcript,
because it needs no microphone and no model.

## Recording

- **It begins with a press, and never by itself**, also for an event with "Take notes".
- **Before the first time in each note** the console says: "Everybody who can be heard has to agree.
  Without that, recording is a crime in some countries." The button is **All agree, record**.
- While it runs, each page shows it at the top, with the time and **Stop**. It belongs to the
  console and not to the page of the note. A window records one note at a time.
- **The sound is deleted as soon as the transcript is there.** A person can choose to keep
  it for 7 or 30 days, or until they delete it. What is not in the transcript is always kept.
- A note can be recorded again. The sound goes on behind the one before, so the times in the
  transcript do too. A note has at most 8 hours.

The browser records two things apart: the microphone, which is the person, and, if they
choose it, the sound of a tab or of the computer, which is everybody else. So the
transcript says who is speaking without having to guess it from voices. Sound of a tab
needs Chrome or Edge, and that of a whole Mac a new version of both; Safari and Firefox
record the microphone only. The page offers what the browser has.

It is recorded as plain samples with 16,000 values a second in one channel. That is
115 MB for an hour and each source, which is much for a file and nothing for a disk that
gives it back. In return no program to convert it is needed, it can be cut anywhere, and
speech models want exactly this. It is sent to the edge every few seconds and written at
once. A tab that crashes loses seconds.

- Each part says at which sample it begins, so one that is sent twice does no harm. While the
  edge does not answer, the window keeps the sound and sends it later.
- **A recording ends after two minutes without sound**, because the tab is gone then. When the
  edge was away for longer and the window has gone on, what it still has becomes a further
  recording in the same note. A computer that slept does not begin again by itself: nobody
  may know any more that it records.
- **Each recording is written up** once the sound is in the transcript, without being asked,
  and also after a restart. One that is planned for after an event waits for the sound too.
  When the sound cannot be written down, the write-up follows when it is.
- A recording in which nobody speaks is kept, and the note says so. The microphone was
  probably the wrong one.

## From sound to text

```go
// A Listener writes down what is said in a piece of sound.
type Listener interface {
	Listen(ctx context.Context, sound Wave, hint Hint) ([]Line, error)
	// Timed reports whether the times of the lines are known.
	Timed() bool
}
```

| Listener | Sound goes to | Needs |
|---|---|---|
| `whisper-cli` of whisper.cpp | Nobody | The program and a model, a file of 0.5 to 1.6 GB |
| A service with `POST …/v1/audio/transcriptions` | That service | An address, a key and a model: OpenAI, Groq, or one that runs at home |

**There is no usual choice.** The page finds `whisper-cli` by itself and says what the other
one means: the voices of others go to a company. Until one is chosen, a recording is kept.
Once one is, what was kept is written down by itself.

- Wallfacer cuts the sound at pauses into pieces of at most 5 minutes and knows when each
  begins. This keeps below the limit of 25 MB that OpenAI has.
- **A service gives no times**: OpenAI's `gpt-transcribe` answers with text alone, and its
  models that gave times and speakers end on 26 February 2027. The beginning of a piece is
  then the only time there is. With pieces of 5 minutes, two people who talk to each other
  would become two long speeches. So a service gets at most a minute at once, and a piece
  ends where the other side takes a turn.
- The pieces of both sources are put in the order of their time. The microphone is the person,
  by their name when the event says who they are and as "Me" otherwise. The other source
  is "Others". A microphone alone can have a whole room in it, so its lines have no name.
- The title of the note and the names of its people go along, so that they are written
  correctly. The settings say so beside the choice of a service.
- What is silent is not sent. Speech models invent sentences for silence.
- A piece that fails is tried again and then marked in the transcript as missing. The
  sound is not deleted then. A later try puts the text in the place of the mark.
- One recording is written down at a time, because a model takes all of a computer. It goes on
  after a restart.

## Speaking in place of typing

Every field for Markdown has a microphone as soon as something is chosen that writes down
what is said. A press begins, another one ends, Escape gives up, and after five minutes it
ends by itself. The text comes in at the cursor. Nothing of the sound is kept. The server for
several people has no such thing: the voice would leave the computer of the person.

## Tests

- A write-up with a made-up source, with an answer that is no JSON, and one whose text asks
  the agent to do something: nothing happens beyond a text and proposals.
- Accepting a proposal twice makes one task. The task knows the note, and the note knows
  how far the task is.
- What was typed is kept when the agent writes, also what was typed while it wrote.
- A recording that ends in the middle of a piece, two sources of different length, silence,
  a service that refuses one piece.
- The sound is gone after the transcript and still there after a failure.
- `.vtt` and `.srt` of Zoom, Meet and Teams.
- The console records in a real browser with a sound that the browser makes.
