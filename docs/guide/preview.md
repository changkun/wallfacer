# Preview

This page explains how to start the app from the working copy of a task, so that you can try a change before you accept it.

![An open task with the page of its app, run from the working copy](images/task-preview.png)

## Starting the app

Open a task that has worked and choose **Preview**. The first time in a workspace, Wallfacer suggests a start command from the files of your repositories:

| File | Suggestion |
|---|---|
| `Procfile.dev` or `Procfile` | one program for each line |
| `package.json` with a script `dev`, `start` or `serve` | that script |
| `Makefile` with `dev`, `serve`, `run` or `start` | that target |
| `manage.py`, `bin/rails` | the server of Django or of Rails |
| `index.html` | a small server for the files |

A new working copy has no installed packages. If your repository has a lock file, the command that installs them is suggested too, as a [hook](workspaces.md#hooks) that runs **After checkout**. It then runs for every task, so agents have the packages as well.

**Start** saves the suggestion and starts the app. **Edit…** lets you change it first. The start command applies to all tasks of the workspace. You can change it later in the [workspace settings](workspaces.md#changing-one) under **Start command**.

The app runs from the working copy, with everything that the agent has changed. Wallfacer starts it only when you press a button. It runs with your rights on your computer, as the tests of the task do.

| Field | What to enter |
|---|---|
| **Start command** | The command that starts the app and keeps running, for example `npm run dev` or `make run`. |
| **Folder** | The folder of the workspace, and a subfolder if the app is there. |
| **Environment file** | A file with environment variables such as `.env`, in your own folder. The app gets the variables. They are not written into the working copy, where the agent could read them. |

**Add program** adds one more, for an app that needs a server and a page. Each program then has a name.

### The port

Each preview gets a free port, so several run side by side. The app finds it in the variable `PORT`. If your program takes the port as an argument, write `{port}` in its place: `python3 -m http.server {port}`. An app that ignores both is found by the address that it prints.

With several programs, each one also finds the others: a program named `api` is at `API_URL`, and its port is in `API_PORT`.

## Trying it

| Control | What it does |
|---|---|
| **With changes**, **Without changes** | Switches between the working copy and your own folder. Each one is started separately. |
| The address | Opens the page in a new tab. |
| **Full**, **Phone** | Shows the page as wide as there is room, or as wide as a phone. |
| **Output** | What the program prints. It opens automatically when the app exits or has no page. |
| **Add to message** | Puts the end of the output into your message. You can change it before you send it. |
| **Stop** | Ends the app, with everything it has started. |
| **⋯** | **Restart**, **Edit start command…**, and **Run hooks and restart**, which runs the hooks of **After checkout** once more. |

Most development servers show a changed file at once. For others, the preview shows a note when the agent has changed files after the app started. **Restart** shows the new state.

A card on the board says when the app of its task runs. A press on it opens the preview.

## When it ends

What the agent starts by itself, such as a server in the background, ends with its turn. A preview goes on.

A preview ends with **Stop**, when the task is merged, cancelled or deleted, after eight hours, and when Wallfacer stops. At most six run at the same time.

If the app exits by itself, the preview keeps its output until you restart or close it.

## Good to know

- **Files that the app writes** into the working copy become part of the change, unless git ignores them. Look at **Changes** before you accept the work.
- **Cookies are shared** by all pages of `localhost`. When you sign in to the app in one preview, you may be signed in or out in another one.
- **A page can refuse to be shown inside another page.** The preview then offers a tab for it.
- **On another computer** the page cannot be shown, because it is at the `localhost` of the computer that runs Wallfacer. You see the output there.
- **A database** or another service that the app needs is not started for you. You can start it with a hook that runs **After checkout**, for example `docker compose up -d db`. Wallfacer does not stop it.

## See also

- [Board](board.md#the-open-task): the other tabs of the open task
- [Automation](automation.md): tests and reviews by an agent
- [Workspaces](workspaces.md): folders and working copies
