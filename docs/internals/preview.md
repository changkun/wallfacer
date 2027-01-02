# Preview

How the app of a task is started from its working copy, how its page is found, and what keeps an app that an agent wrote apart from the console. What a person sees is in the [guide](../guide/preview.md).

`internal/preview` owns the programs and their state. It knows folders and commands, and nothing of tasks. It starts none itself: it asks the [place](architecture.md#the-border-to-the-code) of the code to run one (`Serve`) and for free ports (`FreePorts`), which `commands.go` in `internal/place/computer` does on this computer. `internal/handler/previews.go` turns a task into folders and has the routes. The [server for several people](auth-and-identity.md#people-and-organizations) runs no code and has none of it.

## Which Commands Run

The programs belong to the workspace (`Workspace.Programs`), because an app can need several of its repositories. They are never read from a repository at the start: an agent can change every file in it, and could then decide what runs. `preview.Find` reads the repositories only to propose something, and a person takes it with a press, together with the hooks that [`hooks.Find`](hooks.md#what-is-suggested) proposes.

A start is always a press. Nothing in the automation starts a preview.

## The Copy and the Folder

A preview belongs to a task or to the folders of the workspace as they are (`preview.Folder`). For a task, each folder of a program is replaced by its working copy.

- **The copy is made ready first**, by the [hooks](hooks.md#before-an-agent-works) of the workspace that it has not had. `App.Prepare` does it once for all programs, and none starts when it fails. The phase is `preparing` once a hook runs, so a copy that has had all of them shows nothing of it. The folder of the person gets no hooks.
- **Variables** are read by the place from the file in the folder of the person at each start, and given to the process. They are not written to a file, because the agent works in the same copy, and no answer has them. Variables of the server that begin with `WALLFACER_` are left out.
- **A preview ends before its copy is deleted.** The runner calls `StopIn` first, for each way in which a copy goes. On Windows a folder cannot be deleted while a program runs in it, and elsewhere the program would go on without its files.

A program is started as the leader of a group of processes (`internal/pkg/procgroup`), and the whole group is ended with it. `npm run dev` alone is three processes.

## Finding the Page

Each program is given a free port that is held until all have one. A start again takes the ports of the preview before it, so that a tab which is open goes on.

`findPage` then asks where something listens: at the port that was given, and at addresses that the program has printed. An address counts only when it is on this computer and is neither that of the server nor one of another preview. An address that is not at the given port has to answer for longer, since it can belong to something that the program talks to. A program without a page counts as running after 20 seconds.

The page is asked for once. `X-Frame-Options` and `frame-ancestors` say whether it may be shown inside the console.

## What the Page May Do

The page is code that an agent wrote and nobody has read yet. It runs in a frame of the console, at another port and therefore at another origin:

- It reads neither the console nor an answer of the API. What it sends to the API is refused by the check of the origin, and so is a connection to the terminal or to the streams.
- The sandbox of the frame lets it run scripts, send forms and open windows, and does not let it replace the console.
- The [policy](api-and-transport.md#the-console) of the console allows frames of `http://localhost:*`.

Cookies are not kept apart by ports. The key of the console is not in a cookie, but a session after a sign-in is, and the app gets it with each request. The app runs with the rights of the person anyway and could read the same from the disk.

The process itself has no walls: like the tests of a task, it has the rights of the person.

## State and Output

The event `previews` of the [stream of tasks](api-and-transport.md#the-stream-of-tasks) has all previews of the workspace, at the start and after each change. The output of a program is plain text without the codes for a terminal. The last 256 KB are kept in memory (`internal/pkg/livelog`), and `…/previews/{of}/output` sends them and what follows.
