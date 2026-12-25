# The film of the start page

The film shows one task on the board, from its first words to the merged
change. It is a recording of the console: the demo of
[`frontend/scripts/ui-shots`](../../frontend/scripts/ui-shots) runs the server,
and an agent that follows a script changes the files, runs the tests and writes
the commit. Only the pointer, or the mark of a finger, is drawn over the page.

## Record it again

```bash
site/film/record.sh                 # all four versions
site/film/record.sh phone           # one of desktop, desktop-dark, phone, phone-dark
KEEP=/tmp/film site/film/record.sh  # keeps the recordings without loss
```

It needs what the demo needs (Go, Bun, Node.js and Playwright in the folder that
`UI_SHOTS_TOOLS` names), ffmpeg with `libx264` and `libsvtav1`, and `cwebp`.
`SKIP_BUILD=1` uses the `wallfacer` that is already built, and `PORT` chooses
the port.

The results are in `site/public/film`: for each version an `.mp4` (H.264), a
smaller `.webm` (AV1) and a poster as `.webp`, and `film.json` with the width,
the height, the length in seconds and the second at which each part starts.
A page names the `.webm` first: its ten bits keep the warm grey of the light
console, which the eight bits of the `.mp4` turn slightly pink.

Look at the whole film after a recording, in all versions.

## The four parts

| Part     | What happens                                                        |
| -------- | ------------------------------------------------------------------- |
| `write`  | A task is written, added and started.                               |
| `work`   | The task is opened, and the steps of the agent arrive one by one.   |
| `look`   | A line of the changes gets a comment, and the agent acts on it.     |
| `accept` | The change is accepted, and its commit is on `main`.                |

`story()` in `record.mjs` says what the person does and how long each thing
rests. `story.mjs` holds the texts and what the agent does in its two turns. The
starts of the parts are counted while recording, so a change of the story needs
no other change.

## How time works

The page does not run on the clock of the computer. `camera.mjs` holds the
clock, moves it on by a thirtieth of a second, takes a picture and goes on, so
each transition advances by the same amount from one picture to the next,
however long a picture takes. While the server or the agent is at work,
`camera.cut` lets the clock run without pictures until the result is there.

The agent waits before each step until `record.mjs` allows it, and says when it
has finished. The two use the files `cue` and `done` in the folder
`FILM_CUES`; both hold the number of a step, counted over both turns.
