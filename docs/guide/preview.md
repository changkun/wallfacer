# Preview

This page explains how to start the app from the working copy of a task, so that you can try a change before you accept it.

![An open task with the page of its app, run from the working copy](images/task-preview.png)

## Starting the app

Open a task that has worked and choose **Preview**. The first time in a workspace, Wallfacer reads how your repositories start their app and proposes it:

| What it finds | What it proposes |
|---|---|
| `Procfile.dev` or `Procfile` | one program for each line |
| `package.json` with a script `dev`, `start` or `serve` | that script, and the install that fits the lock file |
| `Makefile` with `dev`, `serve`, `run` or `start` | that target |
| `manage.py`, `bin/rails` | the server of Django or of Rails |
| `index.html` | a small server for the files |

**Start like this** takes it, and starts the app. **Something else** opens the fields to change it first. The choice is kept for all tasks of the workspace, and stands in its [settings](workspaces.md#changing-one) under **How the app starts**.

The app runs from the working copy, with everything that the agent has changed. Wallfacer starts it only when you press a button. It runs with your rights on your computer, as the tests of the task do.

| Field | What to enter |
|---|---|
| **Start with** | The command that starts the app and goes on until it is stopped, for example `npm run dev` or `make run`. |
| **In** | The folder of the workspace, and a folder below it if the app is there. |
| **Before that** | A command that has to run once in a new working copy, for example `npm ci` or `bundle install`. A working copy has no installed packages. |
| **Variables** | A file with variables such as `.env`, in your own folder. The app gets them. They are not written into the working copy, where the agent could read them. |

**Another program** adds one more, for an app that needs a server and a page. Each program then has a name.

### The port

Each preview gets a free port, so several run side by side. The app finds it in the variable `PORT`. If your program takes the port as an argument, write `{port}` in its place: `python3 -m http.server {port}`. An app that ignores both is found by the address that it prints.

With several programs, each one also finds the others: a program named `api` is at `API_URL`, and its port is in `API_PORT`.

## Trying it

| Control | What it does |
|---|---|
| **With the change**, **Without it** | Goes between the working copy and your own folder as it is now. Each of them is started by itself. |
| The address | Opens the page in a tab of its own. |
| **Full**, **Phone** | Shows the page as wide as there is room, or as wide as a phone. |
| **Output** | What the program prints. It is open by itself when the app ends or has no page. |
| **Tell the agent** | Puts the end of the output into your message. You can change it before you send it. |
| **Stop** | Ends the app, with everything it has started. |
| **⋯** | **Start again**, **Prepare again**, which also repeats the command under **Before that**, and **Change how it starts…**. |

Most development servers show a changed file at once. For others, the preview says when the agent has worked on the task after the start, and **Start again** shows the new state.

A card on the board says when the app of its task runs. A press on it opens the preview.

## When it ends

What the agent starts by itself, such as a server in the background, ends with its turn. A preview goes on.

A preview ends with **Stop**, when the task lands, is cancelled or deleted, after eight hours, and when Wallfacer stops. At most six run at the same time.

If the app ends by itself, the preview says so and keeps its output until you start it again or close it.

## Good to know

- **Files that the app writes** into the working copy become part of the change, unless git ignores them. Look at **Changes** before you accept the work.
- **Cookies are shared** by all pages of `localhost`. When you sign in to the app in one preview, you may be signed in or out in another one.
- **A page can refuse to be shown inside another page.** The preview then offers a tab for it.
- **On another computer** the page cannot be shown, because it is at the `localhost` of the computer that runs Wallfacer. You see the output there.
- **A database** or another service that the app needs is not started for you. You can start it under **Before that**, for example with `docker compose up -d db`. Wallfacer does not stop it.

## See also

- [Board](board.md#the-open-task): the other tabs of the open task
- [Automation](automation.md): tests and reviews by an agent
- [Workspaces](workspaces.md): folders and working copies
