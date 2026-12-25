# Browser checks and pictures of the console

These scripts start the console on demo data, open every screen of it in a real browser, and then check the screen or take its picture.

| Command | What it does |
|---|---|
| `make ui-test` | Checks every screen. CI runs it as the job `ui-test` of [frontend.yml](../../../.github/workflows/frontend.yml). |
| `frontend/scripts/ui-shots/regen.sh` | Takes all pictures of the guide, the website and the README again, in light and dark. |
| `frontend/scripts/ui-shots/demo.sh bash` | Starts the console on the demo data and leaves it running until the shell is closed. |

`SKIP_BUILD=1` uses the `./wallfacer` that is there, and `PORT` chooses the port (8097 at first). Nothing here calls a model or touches your own data: the demo has a home folder of its own, and its agents are a stand-in that ends at once.

## The files

| File | What is in it |
|---|---|
| `scenes.mjs` | The list of screens: how to open each, and what has to be there. A new screen gets an entry here, and both the checks and the pictures know it. |
| `inspect.mjs` | The rules that hold for every screen. |
| `checks.mjs` | Opens the scenes in four windows: desktop, desktop in dark, tablet and phone. |
| `snap.mjs` | Takes pictures of chosen scenes. |
| `seed.mjs` | Writes the demo data: a workspace, its tasks in every state, its chats, and the settings. |
| `demo.sh` | Builds, writes the demo data, installs Playwright outside the repository and starts the server. |

## What is checked

On each screen and in each window:

- Nothing throws, and no request fails.
- The page does not scroll sideways.
- Every control has a name, lies inside the window, and is not covered by something else.
- Text has enough contrast with what is behind it.
- Text that is cut off can be read in full somewhere, for example in a tooltip.
- No id is used twice, and nothing is blurred.

A finding names the scene, the window and the element. To work on one screen:

```bash
SKIP_BUILD=1 frontend/scripts/ui-shots/ui-test.sh --only board,task-done --shots ./out
```

`--shots` keeps a picture of every screen on which something was found.

## Pictures of the guide

`docs/guide/images/` holds each picture twice, `name.png` and `name-dark.png`. A page names only the light one, and the console shows the one that fits the theme.
