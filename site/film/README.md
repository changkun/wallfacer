# The films of the start page

The page has a long film, from the first message to the merged change, and a
short one for each function of the console. All are recordings of the console
itself: the demo of [`frontend/scripts/ui-shots`](../../frontend/scripts/ui-shots)
runs the server with example data, and an agent that follows a script answers,
changes the files, runs the tests and writes the commit. Only the pointer, or
the mark of a finger, is drawn over the page.

## Record them again

```bash
site/film/record.sh                      # all of them, in both themes; about half an hour
site/film/record.sh board board-dark     # some, by name
KEEP=/tmp/film site/film/record.sh sync  # keeps the recording without loss
```

It needs what the demo needs (Go, Bun, Node.js and Playwright in the folder that
`UI_SHOTS_TOOLS` names) and ffmpeg with `libx264` and `libwebp`. `SKIP_BUILD=1`
uses the `wallfacer` that is already built, and `PORT` chooses the port. With
another port each, several can run at the same time.

The results are in `site/public/film`: an `.mp4` (H.264), a poster as `.webp`,
and a `.json` with the size of the window, the length in seconds and the second
at which each part starts. The site does not build while one is missing.

A recording stops when the page reports a fault or when what the story waits for
does not come. `<name>-stopped.png` then shows the page, and the message names
the controls that were on it. Look at every film after a recording.

## What is in them

| File          | What it holds                                                             |
| ------------- | ------------------------------------------------------------------------- |
| `lead.mjs`    | the long film: what the person does, in the parts `ask`, `work`, `look` and `merge` |
| `story.mjs`   | its texts, and what the agent does in its two turns                        |
| `clips.mjs`   | the short films. Each names the page where it begins and what is pressed   |
| `answers.mjs` | what the agent answers in the short films                                  |
| `agent.mjs`   | the agent                                                                  |
| `stage.mjs`   | the browser and the window                                                 |
| `camera.mjs`  | the clock, the pointer and the pictures                                    |
| `record.mjs`  | records one film                                                           |

The long film exists for a wide window and for a phone, `desktop` and `phone`.
A short one often begins with a scene of the pictures in the guide, whose
answers of GitHub or a calendar are made up. Its name and its sentence on the
page are in `site/src/text.ts`, under `screens`.

The starts of the parts are counted while recording, so a change of a story
needs no other change.

## How time works

The page does not run on the clock of the computer. `camera.mjs` holds the
clock, moves it on by a thirtieth of a second, takes a picture and goes on, so
each transition advances by the same amount from one picture to the next,
however long a picture takes. While the server or the agent is at work,
`camera.cut` lets the clock run without pictures until the result is there.

In the long film the agent waits before each step until `lead.mjs` allows it,
and says when it has finished. The two use the files `cue` and `done` in the
folder `FILM_CUES`; both hold the number of a step, counted over both turns.
