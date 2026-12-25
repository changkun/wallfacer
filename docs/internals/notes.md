# Notes

What was said in a meeting or thought of by a person, how an agent writes it up, and how a proposal becomes a task or a spec. What a person sees is in the [guide](../guide/notes.md).

| Package | What it does |
|---|---|
| `internal/notes` | The folder of the notes (`Folder`), transcripts from other programs (`ParseTranscript`), the write-up and the proposals. It knows no HTTP and starts no agent |
| `internal/handler/notes*.go` | The routes, and what connects notes with the runner, the tasks and the specs of a workspace |
| `internal/runner/answer.go` | An agent that answers a prompt without tools (`Answer`) |
| `internal/prompts/note.tmpl` | What the agent is asked |

Only the server for one person has the routes, by the same rule as for a [schedule](schedule.md): what people said stays on the computer of the person. They are in `ownEndpoints` in `internal/edge/endpoints.go`.

## The Files

```
data/<data-key>/notes/
├── index.md                      # all notes, one line for each
└── 2026-12-25-weekly-planning/   # the ID of the note
    ├── note.md                   # the title as a heading, then the text
    ├── note.json                 # time, people, event, write-up, proposals
    └── transcript.md             # one paragraph for each line, with time and speaker
```

People edit these files with other programs, and agents read them. That decides most of the rest:

- **Nothing is kept in memory.** A note is read from its files each time. `index.md` is the only file that is made from the others, and is written again after each change through the server.
- **A save names the version that it changes.** `Version` is a hash of `note.md`. When it is another one now, `Save` returns `ErrChanged` with the note as it is, which the route answers with 409 `note_changed` and the note in `details`. The console shows both texts.
- **A `note.json` that cannot be read is said and never replaced.** The note still has its text and says `broken`. A change that would write the file is refused.
- **The ID is the name of the folder**, and an ID from outside is looked up among the folders that are there.

All changes of notes in the server go through one lock (`changing`), so reading a note and writing it again is one step.

## A Transcript From Elsewhere

`ParseTranscript` makes lines of a text or of WebVTT and SubRip. A `Line` has a time, a speaker and a text, and both of the first two can be unknown. `Folder.AddTranscript` puts lines behind those that a note has. It is the only way in, also for a recording.

## The Write-Up

`Folder.Begin` marks a note as being written up, and `Folder.WriteUp` does it. In between, the state on disk is `writing`. No agent is at work on a workspace that opens, so a note that says `writing` then becomes `failed` with `interrupted`.

**The text comes from strangers**, so the agent must not be able to do anything with it. `PermissionNone` of `internal/harness` switches all tools off where the harness can do that, and is read-only otherwise; `Harness.Toolless` says which it is, and `GET /api/config` hands the list to the settings page. The agent works in an empty temporary folder. In the prompt, the text stands between two lines with a random mark that nobody can know beforehand, and is called data. No other harness takes over when one is at its limit, because it could have tools. What a hostile text can achieve is a wrong summary and proposals that a person reads.

**The answer has a fixed form.** It is one JSON object that is checked strictly, with a length for each field. When it does not fit, the agent is asked once more and told what was wrong. After that the write-up has failed. A text of more than 100,000 words is written up in parts, whose answers are then put together by one more request.

**A source is looked up.** Case, spaces and punctuation do not count. `Found` of a proposal is false when nobody said the sentence.

**What the person typed is never lost.** The agent's text goes above it, under a heading of its own. A save that names the version from before the write-up is what somebody typed while the agent wrote, and gets the agent's text in front instead of a conflict (`WriteUp.Before` and `After`).

A failure is a `Problem`, one of a few codes. The console has a sentence for each, and the reason is in the log.

What an agent used is booked with the rounds of the chat in `agent-sessions/<data-key>/usage.jsonl`, with `note` as its activity.

## The Brief

A note of an event can have a `Brief`, which is kept in `note.json` beside the note and never in its text. `Folder.BeginBrief` and `Folder.WriteBrief` follow the two steps of the write-up, with the same agent without tools, the same problems and the same states. The text that was there before stays until a new one is written.

Wallfacer collects everything itself: the earlier notes of the series and of the people in them, what became of their proposals, what has landed, and what is at work. The notes package asks for the last three through `Work`, which the board implements. The agent only puts it into words, and its answer is Markdown of any form, because nothing is read from it. `From` names the notes that it was made from.

As long as nobody has written in a note, it follows its event: a new title, time or list of people is taken over when the event is read again.

## What Becomes of a Proposal

`Folder.Accept` writes the ID of the task into the note before the task is made, under the lock. So pressing twice makes one task, and a crash in between leaves an ID without a task, and the next press makes one. The task has the ID of the note in `NoteID`. Its status and its way into a release are asked from the task each time and are not kept in the note.

A spec is written by a chat, which knows nothing of the note, because a spec is in the repository and that may be public. When a note is read, an open proposal is linked to a spec with the same title (`FindSpecs`).

A note keeps the ID of a task and not its title: not everybody who may read the note may see every task.

## What Agents Are Told

`Folder.Tell` is two sentences with the path of the notes for the prompt of a chat and of a task, empty when there are none. A task that comes from a note is told which one. `notes_hidden` of the [workspace](workspaces-and-config.md) switches it off. The folder is outside of the working copy. The harnesses let an agent read there, on Topos only with the shell. Codex and Cursor, which have a sandbox of their own, keep it from writing there; the others are only asked not to.

## Work That No Request Asked For

What is planned for an event works on a workspace that nobody may be looking at. `Handler.AtWorkspace` opens it by its ID, and the board has the rest:

| Function | What it does |
|---|---|
| `Board.Notes().ForEvent` | The note of an event, made when there is none. It keeps the event as it was then |
| `Board.Notes().AddTranscript` | Adds lines to it |
| `Board.AtEvent` | Does one step of a plan: a brief, a note, a write-up or a task. An agent works in the background, and the person is told when it is done |
| `Board.AnswerWithoutTools` | Another text by an agent without tools, for which the caller has collected everything |

## See Also

- [Agents, Fleets and Harnesses](agent-graph-runtime.md): how an agent is started
- [Data and Storage](data-and-storage.md): the other files of a workspace
- [Plan Mode](plan-mode.md): specs, and how the chat writes them
