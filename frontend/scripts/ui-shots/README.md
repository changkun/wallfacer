# Browser checks and pictures of the console

These scripts start the console on demo data, open every screen of it in a real browser, and then check the screen or take its picture.

| Command | What it does |
|---|---|
| `make ui-test` | Checks every screen. CI runs it as the job `ui-test` of [frontend.yml](../../../.github/workflows/frontend.yml). |
| `frontend/scripts/ui-shots/regen.sh` | Takes all pictures of the guide and the README again, in light and dark, makes the icons from the drawing of the mark, records the answers for the demo of the website, and takes the pictures of its beginning. |
| `make demo-test` | Checks the demo of the website and the start page around it, see [frontend/demo](../../demo/README.md). |
| `make demo-answers` | Records what the server says, for that demo. |
| `frontend/scripts/ui-shots/demo.sh bash` | Starts the console on the demo data and leaves it running until the shell is closed. |

`SKIP_BUILD=1` uses the `./wallfacer` that is there, and `PORT` chooses the port (8097 at first). `UI_LANG=zh` shows the console in Chinese; a scene still names its controls in English. Nothing here calls a model or touches your own data: the demo has a home folder of its own, its agents are a stand-in, and its clock says that it is afternoon.

## The files

| File | What is in it |
|---|---|
| `scenes.mjs` | The list of screens: how to open each, and what has to be there. A new screen gets an entry here, and both the checks and the pictures know it. |
| `server.mjs` | The pages of a team server, which the demo does not run: the console believes that it is on one, and what it asks is answered here. |
| `language.mjs` | Finds a control by its English name while the console speaks another language. |
| `inspect.mjs` | The rules that hold for every screen. |
| `ownType.mjs` | What has a type of its own beside the scale, with the reason. |
| `checks.mjs` | Opens the scenes in four windows: desktop, desktop in dark, tablet and phone. |
| `snap.mjs` | Takes pictures of chosen scenes. |
| `icon.mjs` | Makes the icons of the app and of the browser tab from `frontend/src/ui/brand.svg` and the colors in `tokens.css`. |
| `seed.mjs`, `seed/` | Write the demo data: a day of work in the workspace Latere, on agentlog, a small program that keeps how long agents worked, and on which project. The head of `seed.mjs` says which file writes what. |
| `ids.mjs` | The tasks, routines and chats that the demo data and the scenes both name. |
| `agent.mjs` | The stand-in for Claude Code and Codex. It answers at once, except for the task about signing out, on which it works until the server stops. |
| `start.mjs` | Says how the app of agentlog starts, runs it from a working copy, and replies to that task once the server runs. The server gives up a task that was running before it started, so a running one cannot be written with the data. |
| `demo.sh` | Builds, writes the demo data and starts the server. |
| `playwright.sh` | Puts the scripts and Playwright into a folder outside the repository. |
| `record-demo.mjs`, `clean.mjs`, `demo-pages.mjs` | Record the answers for the demo of the website from every page of it, and take out what is about this computer. |
| `demo-test.sh`, `demo-check.mjs`, `demo-stories.mjs`, `demo-serve.mjs` | Build the website with that demo, serve it, open the pages of the demo, play its films and use it as a visitor does. |
| `demo-picture.mjs` | Takes the pictures that the start page shows until the first film can begin. |

## What is checked

On each screen and in each window:

- Nothing throws, no request fails, and the browser refuses nothing because of the policy of the page (`internal/webserver/policy.go`).
- The page does not scroll sideways.
- Every control has a name, lies inside the window, can be scrolled to, and is not covered by something else. A bar that a pane scrolls beneath may cover it as long as the pane can be scrolled further.
- No control has padding above and below while it is laid out as a word in a line, because the line makes no room for it.
- What is said about a control stays within its row.
- On a phone, what is pressed is at least 40px high, with the room around it that belongs to it. A link within a text, the lines of a diff and what is drawn to a scale are left out.
- The frame of the page does not move when something in it is brought into view.
- The end of a page comes out from under the bar at the foot of a phone.
- The window does not scroll, and a pane that is pulled beyond its end moves alone.
- Text has enough contrast with what is behind it.
- Text, also what a field shows, has a size of the scale for the width of the window and one of the three weights (`tokens.css`). What has a type of its own is in `ownType.mjs`. A page inside the page, such as a preview or an artifact, is not looked at.
- A page has at most four sizes of text, not counting documents, code and drawings.
- On a phone the names in a list of work begin below each other and have their line for themselves, and one with a single line is at most 46px high.
- Text that is cut off can be read in full somewhere, for example in a tooltip.
- No letter is cut off below its line.
- No id is used twice, and only the bars that a page scrolls beneath blur what lies under them.

A finding names the scene, the window and the element. To work on one screen:

```bash
SKIP_BUILD=1 frontend/scripts/ui-shots/ui-test.sh --only board,task-done --shots ./out
```

`--shots` keeps a picture of every screen on which something was found.

## Pictures of the guide

`docs/guide/images/` holds each picture twice, `name.png` and `name-dark.png`. A page names only the light one, and the console shows the one that fits the theme.

## The demo data

The demo is a git repository with the history of three weeks, and the tasks that made its commits. Everything is dated from now backwards, so the numbers and the order are the same on every run while the dates move along.

A task is a story in `seed/tasks.mjs`: its prompt, and for each turn the steps, the answer, the minutes and the cost. `seed/write-task.mjs` makes the record, the events, the output, the usage and the summary from it, so that no two screens disagree. The changes of a task are in `seed/workspace.mjs`, as a commit when it is done and as a working copy when it is not.
