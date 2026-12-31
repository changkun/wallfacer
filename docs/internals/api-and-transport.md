# API and Transport

This page explains how the HTTP API of `wallfacer run` is built and how a program uses it: what an answer and a refusal look like, what a request passes before it reaches its handler, how a client follows changes, and how a route is added.

All routes are in [`api-contract.json`](api-contract.json), each with its method, address, purpose and groups. The file is written from the code, so it is always complete. It has the routes of both programs, and `on` says which one answers: `computer` is `wallfacer run`, which this page is about, and `server` is `wallfacer web`, where [people meet](auth-and-identity.md#people-and-organizations). No address is on both, so the address tells a client whom to ask. The one exception is `/api/live`, which carries the [streams](#many-streams-over-one-connection) of whichever program is asked. Routes with the tag `edge` are for computers that have joined a server and not for a client; they begin with `/api/edge`. The API is made for the console that comes with the server and has no version: a route can change with any release, together with the console.

## Requests and Answers

A request and its answer are JSON. A body with a field that the route does not know is refused, so that a misspelled name is an error and does not go unnoticed.

### The Address of a Workspace

Everything about a workspace has an address that begins with `/api/o/{org}/w/{workspace}`: its tasks, chats, routines, specs, files, repositories and costs, its drawings and its terminal. On these pages `…` stands for this beginning, so `…/tasks` is `/api/o/{org}/w/{workspace}/tasks`.

- `{workspace}` is the `id` of the workspace in the answer of `GET /api/workspaces`.
- `{org}` is the `org` beside it, which is always `local`. The place is for a server that has the boards of several organizations.

The server has no open workspace of its own. Two tabs can therefore show two workspaces, and a script reads one without changing what somebody else sees. `Handler.InWorkspace` in `internal/handler/scope.go` is the only code that reads this address. It answers 404 `workspace_not_found` when there is no such workspace. Otherwise it hands the request to the [board](workspaces-and-config.md#open-workspaces) of the workspace.

What is about no workspace has a plain address: the list of workspaces, the settings, agents and workflows, the docs, the sign-in, GitHub, the [schedule](schedule.md) of the person, and the state of the server.

### Work That Takes Long

Work that takes long goes on after the answer. A request that starts a task, answers its agent or commits its work changes the state of the task, hands the rest to a goroutine and answers at once. What follows arrives over the [stream of tasks](#the-stream-of-tasks). A few requests do wait, because their result is what the caller asks for: a push, a sync with the remote, the check of a harness.

### Refusals

A refused request gets a status of 400 or higher and this body:

```json
{
  "error": {
    "code": "folder_not_in_workspace",
    "message": "This folder does not belong to the open workspace. Reload the page and try again.",
    "details": { "reason": "…" }
  }
}
```

- `code` is stable. A client decides by it what to do, never by the message.
- `message` is one sentence for the person: what happened and what to do next.
- `details` is optional. `reason` in it is the cause for a developer. Other fields are there for the client, such as the tasks that stand in the way.

Each refusal is declared once, with `failure.New`, beside the code that refuses. It names a kind, such as `failure.Conflict`, whose value is the status, or the status itself where there is always a request. A handler answers with it: `internal/failure` does this for every server of the program, and `fail` is its short name in `internal/handler`. What the core refuses comes back as a `core.Refusal`, which `refuse` answers with. A code that is declared twice, and a message that is not one sentence, stop the program at the start, so a code always comes with the same status and message. A status of 500 or higher is also written to the log with its cause.

An address under `/api/` that no route has is refused in the same form: `unknown_endpoint`, or `method_not_allowed` for a known address with another method. Without this it would get the page of the console, which a client could take for a success.

## Who May Ask

| A request presents | How | What it says |
|---|---|---|
| the server key | `Authorization: Bearer <key>` | the caller may use this server |
| the key in the address | `?token=<key>`, on routes marked `KeyInURL` only | the same, for what a browser opens without being able to set a header |
| the key of a device | the cookie of a phone or another computer that was let in with a code | the same; see [Sign-in and Identity](auth-and-identity.md#two-credentials) |
| a token of latere.ai | `Authorization: Bearer <JWT>` | who the caller is |

Which of them is enough is in [Sign-in and Identity](auth-and-identity.md#two-credentials).

`KeyInURL` marks event streams, the terminal, pictures of the docs and the raw output of a task. It is a field of the route in `internal/apicontract/routes.go`, and it is `key_in_url` in the contract. A test fails when a handler opens an event stream or a WebSocket and its route is not marked.

### What a Caller May See

`WithTask` in `internal/handler/scope.go` stands before every route under `…/tasks/{id}`. A task that is not in the workspace of the address gets 404 `task_not_found`.

A [part](task-lifecycle.md#parts) is found by its ID like any task, and is in no list of tasks. Whoever may see it can read all of it with `GET`. Of the changes, only a message, taking a message back and stopping it are possible (`WithTaskOrPart`): any other gets 409 `task_is_part`, because what becomes of a part is up to the agent that has split the task. A task whose parts are open cannot be accepted: 409 `task_parts_open`.

The chat keeps the same rule. While the agent answers in a chat about such a task, `busy_thread_id` in `GET …/agent/sessions` is empty. A message that waited is checked again when its turn comes, with the rights of who sent it.

## The Way of a Request

A connection is closed when the head of a request takes longer than 10 seconds, or when 2 minutes pass without a request. Everybody in the network can open one, and each takes one of the files that the process may have open. A stream or a WebSocket that is under way has no limit, and neither has the body of a request, also of one without a key.

Every request passes the same layers. `withMiddleware` in `internal/edge/middleware.go` puts them together:

```mermaid
flowchart LR
    Trace["trace"] --> Log["log and metrics"] --> Origin["origin"] --> Token["token"] --> Key["key"] --> Person["person"] --> Mux["route"]
```

| Layer | What it does |
|---|---|
| Trace | starts a span, except for `/metrics` |
| Log and metrics | logs the request and counts it by the pattern of its route, so that a thousand tasks make one series; a method that HTTP does not know counts as `other` |
| Origin | refuses a changing request from the page of another site |
| Token | reads who the caller is from a token, where a setting asks for that |
| Key | asks for the server key or for a token that stands in for it; the console, `/metrics`, the sign-in, the sandbox proxy and the files of pages pass without |
| Person | gives a request that names nobody the person who is signed in on the computer |

Then come the checks of the single route. `Edge.guarded` in `internal/edge/endpoints.go` applies them in this order, and the tables in the same file say which ones a route has:

1. The body is not longer than 1 MiB, or `bodyLimit`: 512 KiB for a message to a task, 13 MiB for saving a file, 32 MiB for a drawing. A longer one gets 413 `body_too_large`.
2. The [workspace](#the-address-of-a-workspace) in the address, for every route that has one.
3. `needsFolder`: the workspace has a folder, otherwise 503 `no_workspace`. This is for what makes work run in its folders: creating tasks and routines, running a routine, and messages, resume, sync and hooks of a task, a review among them. Starting a task with `PATCH …/tasks/{id}` asks the same in its handler. Every other route also answers for a workspace of which only the history is left.

### Routes Outside the Contract

`Edge.Routes` in `internal/edge/routes.go` also mounts what is no part of the API of the console:

- `GET /` is the console. A file of the build is sent as it is, and an address without a file extension gets the page, so that a link into the console works.
- `GET /page/{ticket}/{path...}` is a file of a [page](#pages). The ticket in the address opens it.
- `GET /metrics` is for Prometheus, see [Metrics](#metrics).
- `/internal/sandbox-proxy/…` is the [proxy for sandboxes](service-identity.md). It checks its callers by a token of its own, so the server key is not asked for.

## What a Page May Do

### The Console

`writePage` in `internal/webserver` sends every page with a `Content-Security-Policy` (`internal/webserver/policy.go`). Scripts come from the server only, and a script in the page itself is allowed by the hash of its text: the one that sets the theme, and the one with the configuration of the console. Text of an agent that ever got into the page as HTML could therefore not run. The policy also keeps the page out of any frame. The comment in the file says what is allowed beyond the server and for what.

The policy lets a page show pictures of other websites, because files do. A message or a comment must not: the address of a picture would tell its server what an agent has read, so a picture in one is shown as a link. A diagram has many ways to name a picture, among them the styles that it brings with it, and the browser asks for each while Mermaid draws. So Mermaid runs in a hidden frame of its own (`frontend/src/ui/diagram/`), whose page has a stricter policy: no picture but one that is a part of the diagram. The result is shown in another frame with that policy and without scripts, and never put into the page. For a diagram in a file the policy of both frames allows other websites.

`Referrer-Policy: same-origin` keeps the address of the console, which can hold the key, from other websites. Answers of the API carry `X-Content-Type-Options: nosniff`, so that a file of the workspace is never taken for a script of the server.

Three things in the libraries do not fit the policy, and `frontend/vite.config.ts` changes them in the build: text that is run as a script to find the global object, the address of esm.sh for the fonts of Excalidraw, which the build carries in `/fonts/`, and the worker in which Excalidraw cuts the fonts of an exported drawing. `make ui-test` fails when the browser refuses something.

### Pages

**Artifacts** shows the [pages](data-and-storage.md#pages) that Wallfacer keeps for a workspace in a frame, and **Files** those of a repository. They were written by agents, so they get no rights in the console:

- Its address has a ticket in the path, `/page/<ticket>/report/index.html`, and no key. `GET …/pages` gives the addresses of those that Wallfacer keeps, `GET …/explorer/page` that of a web page in a repository. The files themselves cannot ask for a session, because the browser sends none for this page: whoever has an address can read the folder until the ticket ends, also after a sign-out. A ticket reads one folder and nothing else: the one in which Wallfacer keeps the pages, or the one that has the file of a repository (`internal/handler/page_tickets.go`). A page can come from anybody, and its scripts can send away what they read, so it gets no file from above its folder, nothing hidden, and only the kinds of files that pages are made of (`page.TypeOf`). One at the top of a repository can read all files of these kinds in it. It is valid for 12 hours and is replaced in the list after 6, so an address works for at least 6 hours. Tickets are in memory and end with the server.
- Every answer carries the policy `sandbox` without `allow-same-origin`, and the frame of the console has the same sandbox. The page therefore has no origin, in the frame and in a tab of its own. It cannot read an answer of the API or the console around it, the check of the origin refuses what it sends, and the terminal refuses its connection.
- Because the ticket is in the path, relative addresses in the page lead to its own files with the same ticket. A page without an origin asks for modules, fonts and data as a stranger, so the answers allow every origin to read them.
- `Referrer-Policy: no-referrer` keeps the ticket from other websites. The address is neither logged nor traced.

A cookie on the path `/page/` would not do. A browser takes what a page without an origin loads for a request of another site and sends no cookie with it. With an origin the page could read the key in the page of the console.

## Following Changes

A client that shows something live opens a stream. Most are server-sent events: one long answer in which each event has a name and JSON data. The console reads them all [over one connection](#many-streams-over-one-connection).

| Stream | Events | How the server notices a change |
|---|---|---|
| `…/tasks/stream` | see [below](#the-stream-of-tasks) | the store tells it |
| `…/git/stream` | without a name: the state of every folder | asks git every 5 seconds, and [the remotes](git-worktrees.md#git-commands-for-the-users-folders) every few minutes |
| `…/specs/stream` | `snapshot`: the whole tree of specs | reads the specs every 3 seconds |
| `…/comments/stream` | `comments`: that something about them has changed | the store and the coordinator tell it |
| `…/explorer/stream` | `connected`; `refresh`: the folders that changed | looks at the watched folders every 3 seconds |
| `…/explorer/file/stream` | `connected`; `changed`: the path of the file | events of the system, and a look every 3 seconds |

Each stream sends an event `heartbeat` every 15 seconds, and ends when its workspace is deleted. The streams that look at fixed intervals send something only when it differs from what they sent last.

Two more routes stream plain text, because they pass on what an agent does. `…/tasks/{id}/logs` sends the stored turns of a task and then, while one is running, what its program prints. With `format=events` it is what the agents did, one `AgentEvent` a line, in a form that is the same for every program. `…/agent/messages/stream` sends the events of the answer that is being written in a chat, or 204 when there is none. Both send an empty line while nothing arrives, never inside a line.

### Only What Is New

A task and a chat become long, so a client that has the beginning asks for the rest.

| What | Asked with | What the answer begins with |
|---|---|---|
| The output of a task, `…/tasks/{id}/logs?format=events` | `after=`: the last turn that the client has whole | the turn after it |
| The messages of a chat, `…/agent/messages?thread=` | `from=`: the time of the last message that the client has | this message, or the first of the chat when it was emptied meanwhile |
| The history of a task, `…/tasks/{id}/events` | `after=`: the ID of the last entry, with `limit=` | the entry after it |

In the events of a task a line `{"kind":"turn","turn":12}` comes before each turn. After a line without a number comes what is written now. Several agents can work at the same time there, such as the reviewers of a consensus, so the line with a number comes again wherever another one goes on. A turn that has ended while others go on is sent twice, as it is kept and among what is written now; its runs are known by their first line (`system_init`). A client that has lost the connection asks for the turns after the last one up to which all are kept, and drops what it has of later ones. When a task is tried again, it has another `execution_attempt` and its turns begin at 1; the output of the earlier attempt is deleted then.

`last=` gives the end of the output of a task: so many bytes, from the beginning of a line on. When something comes before them, the first line is `{"type":"system","subtype":"earlier_left_out"}`. A wrong value of `after` or `last` is answered with 400 and the code `task_log_query_invalid`.

The answer that is being written in a chat, `…/agent/messages/stream`, starts from its beginning when it is opened again.

### Many Streams over One Connection

Over HTTP/1.1 a browser opens at most six connections to a server, for all of its tabs together, and a stream holds one for as long as it is open. With a few tabs none is left, and every further request waits without an end. A WebSocket is not counted among the six.

So the console reads all streams over one WebSocket for each page, `GET /api/live` (`internal/live/live.go`). Nothing else changes: the routes above stay, and other clients open them one by one. The [server for several people](auth-and-identity.md#people-and-organizations) has the same route, for the board of an organization.

| Message | Direction | Form |
|---|---|---|
| begin a stream | to the server | `{"open": 3, "path": "/api/o/local/w/{workspace}/tasks/stream"}`; the page chooses the number |
| end a stream | to the server | `{"close": 3}` |
| the status of the answer | from the server | `{"stream": 3, "status": 200}` |
| a piece of the answer | from the server | binary: the number in four bytes, the highest first, then the bytes of the answer |
| the answer is complete | from the server | `{"stream": 3, "ended": true}` |
| nothing has happened | from the server | `{}`, every 15 seconds |

The server hands each path to its own routes, as a `GET` from whoever opened the connection, so each route goes on to check who may read it. The connection is refused for a page of another site, like that of the [terminal](#the-terminal), and closed when a page asks for an address outside `/api/`, a number that is taken, or more than 64 streams.

A page that takes nothing for 20 seconds loses its connection. One slow stream holds up the others of the same page, but never those of another one.

### The Stream of Tasks

`StreamTasks` in `internal/handler/stream.go` follows the workspace in its address. A page that goes to another workspace opens the stream of that one and closes the first.

| Event | When | Data |
|---|---|---|
| `parts` | right before each `snapshot`, without an `id` | the [parts](data-and-storage.md#parts) of the tasks in it, which are tasks with `kind: "part"` |
| `snapshot` | at the start, and when the changes since the last event are not known | all live tasks; with `include_archived=true` the archived ones too |
| `task-updated` | a task was created, changed, archived or restored | the whole task |
| `part-updated` | a part was created or changed, or its task was archived or restored | the whole part |
| `task-deleted` | a task or a part was deleted | its `id` |
| `counts` | at the start, and when a number changes in any workspace | how many tasks run and wait in every workspace that has such tasks |
| `previews` | at the start, and when one starts, changes or ends | all [previews](preview.md) of the workspace |
| `agents` | at the start, when one begins or ends, and when one that works on a task does [something else](agents.md#what-an-agent-does-at-this-moment) | all [agents at work](agents.md#who-works-now) in the workspace |
| `projects` | at the start, and when one is made or changed | all [projects](workspaces-and-config.md#projects) of the workspace |
| `workspace` | at the start, and when it has changed: its settings, a switch of the automation, a limit, Linear, a step that [rests](automation.md#circuit-breakers) | the workspace as `GET …` returns it |

Every event about tasks has an `id`, which says to which workspace, which opening of its store and which change it belongs. A client that connects again passes the latest `id` back unread, as `last_event_id` in the address or in the header `Last-Event-ID`. It gets the changes it missed, or a snapshot when the server no longer has them. How many the store keeps, and why the numbers start again, is in [Telling Others About a Change](data-and-storage.md#telling-others-about-a-change).

`workspace` also tells what the server has changed by itself, as when an answer that was cut off switches the start of tasks from the backlog off. Whoever changes something that `WorkspaceState` has publishes `boards.settings`, and each stream sends the state when it differs from what it sent last. A change of a task does not lead to that comparison, because the state is worked out with git.

The stream subscribes before it reads the tasks, so no change falls in between. A client that reads too slowly is cut off and has to connect again. So one slow page cannot hold up the others.

### In the Console

A page of the console has [one connection](#many-streams-over-one-connection) for all that it follows, `frontend/src/lib/live.ts`:

- `openEvents` and `useSse` in `lib/useSse.ts` listen to a stream of events. `useSse` does it for a component, and only while the page is in sight, because for most streams the server looks at files every few seconds. The stream of tasks stays open out of sight.
- `lib/followText.ts` reads plain text.
- When the connection breaks, the page asks after about one second, then after longer pauses of up to 5 seconds, whether the server answers `GET /api/debug/health`, and connects once it does. A browser holds a WebSocket back for up to a minute after several others have failed, but not a plain request. Every stream begins again with it, without the id of the last event: the stream of tasks begins with a snapshot, which replaces what is on screen, and the texts begin from the start.
- When nothing arrives for 35 seconds, the page takes the connection for dead and opens another one.
- When the server ends a single stream, the page asks for it again after one second, then after longer pauses of up to 30 seconds.
- `lib/connection.ts` holds whether the server is there, for the bar over the page and for what has to be loaded again when it is back.

## The Terminal

`GET …/terminal/ws` is a WebSocket to shells on the computer of the server. `cwd` in the address names the folder to start in, which has to be in the workspace; otherwise it is the first folder of the workspace. `WALLFACER_TERMINAL_ENABLED=false` switches the terminal off.

A shell can do everything, so the server accepts the connection only from a page of its own host. Browsers do not check this for a WebSocket. A program that sends no `Origin` passes with the key.

One connection holds several shells, and one of them is active: input goes to it, and its output comes back as binary messages. All other messages are JSON with a `type`:

| From the client | From the server |
|---|---|
| `input` with `data` in base64 | `sessions`: every shell, the `cwd` in which it began and which one is active, at the start and after each change. `windows_build` is there when the server runs on Windows, whose consoles draw their lines again after a new size, so that xterm.js must not |
| `resize` with `cols` and `rows` | `session_created`, `session_switched`, `session_closed`, each with the `session` |
| `create_session`, with the `cwd` in which the shell begins, which is checked like the one in the address | `session_exited`: the shell has ended; its neighbor becomes the active one |
| `switch_session`, `close_session` with the `session` | `error` with a text in `data` |
| `ping` | `pong` |

The shell is the one that the environment variable `SHELL` names, if it can be run. Without it, it is bash or sh, and on Windows PowerShell 7, Windows PowerShell or the command prompt, the first one that is there. `internal/pkg/pty` starts it in a pseudo-terminal, on Windows in a pseudo console (ConPTY, from Windows 10 1809). Closing a shell ends everything that uses its terminal: with SIGHUP and, two seconds later, SIGKILL for its process group; on Windows by closing the console, which ends its programs. A program with a window of its own goes on.

The connection ends with its last shell. A shell belongs to the workspace in which it was opened, and goes on when the page shows another one. The server side is `internal/edge/terminal.go`, the console's is `frontend/src/terminal/connection.ts`.

## The Events of a Task

`GET …/tasks/{id}/events` gives the history of a task: all of it, or a page with `after`, `limit` or `types`. Both have one form:

```json
{ "events": [], "next_after": 347, "has_more": true, "total_filtered": 250 }
```

- `after` is the number of the last event that the client has. The next page is asked for with `next_after`.
- `limit` is 200 for a page unless given, and at most 1,000.
- `types` names [kinds of events](data-and-storage.md#events), separated by commas. An unknown one is refused.
- `total_filtered` counts all events of these types after `after`.

## Contract and Types

`internal/apicontract` lists every route once, those of the computer in `routes.go` and those of the server in `routes_server.go`. `make api-contract` writes three files, and a test fails when one of them is out of date:

- `docs/internals/api-contract.json`, the list of the routes.
- `frontend/src/api/types.gen.ts`, the Go types that are marked with `//ts:export` and those they use. Comments on fields are carried over. `internal/apicontract/tstypes` explains the translation.
- `frontend/src/api/routes.gen.ts`, what each route takes and gives, in these types. Nobody writes it down: `internal/apicontract/routetypes` follows the `http.ResponseWriter` through the code of a handler to the call that answers and the call that reads the body, and takes the types from the compiler. A handler whose answer is a `map[string]any`, or that hands the writer to a function that the package does not know, stops `make api-contract` with its place. A route that never gives JSON is there by name alone, in `OtherRoute`.

The console imports types from `frontend/src/api/types.ts`, which passes the generated ones on.

The tests of the console answer for the server with `serve` in `frontend/tests/page.ts`, by the method and the address. `frontend/tests/answers.ts` reads from `routes.gen.ts` what the route behind an address gives, and the type check refuses any other answer, and an address that no route has. A test gives as much of an answer as it is about. An answer that is broken on purpose is a `Response`, and so is one that is not JSON. A field too many is found only in an object that is written where it is handed over, or that was declared with its type, because TypeScript looks for one nowhere else.

### Adding a Route

These steps are for a route of `wallfacer run`. One of `wallfacer web` stands in `internal/apicontract/routes_server.go`, its handler and its entry in a table (`Server.endpoints` and `Server.boardEndpoints`) are in `internal/server`, and steps 4 to 6 are the same.

1. Add it to `onComputer` in `internal/apicontract/routes.go`. The pattern of a route about a workspace is `InWorkspace` and what follows it.
2. Write its handler. One about a workspace is a method of `Board` in `internal/handler`, which wraps the board of the core with the tasks, chats and folders of that workspace. It is called only after the check, so it does not ask who may see the workspace. Any other is a method of `Handler`. Read the body with `decodeBody`, refuse with `fail`, answer with `reply.JSON`, open a stream with `openStream`. What the automation or another client needs as well is a method of `Board` or `App` in `internal/core`, which knows of no request, and the handler calls it. What only the computer of a person can do, such as a window of its system, is a method of `Edge` in `internal/edge`, or a function there that is given the board.
3. Add it to a table in `internal/edge/endpoints.go`, under the same name, with what a request needs: `coreEndpoints`, or `ownEndpoints` for what is in `internal/edge` or needs the credentials of the person. A handler about a workspace stands in `board`, any other in `serve`. `handler.WithTask` reads the `{id}` of a task. The server does not start with a route that has no entry, with an entry that has no route, nor with a route about a workspace that its board does not answer.
4. Run `make api-contract`. It finds the types of the body and of the answer itself. When an answer has changed, `make lint-js` names the screens and the tests that still count on the old one. `//ts:export Name` gives a type another name in the console, and marks one that no route gives, such as that of an event in a stream.
5. In the console, ask with `call('METHOD /address', { … })` from `frontend/src/stores/call.ts`. The compiler knows from the address which parts and which body it needs, and what comes back. `request` in `api/client.ts` is for what is no JSON, such as a file.
6. Test it with a request, and test each refusal by its code.

## Metrics

`GET /metrics` answers in the text format of Prometheus. The series are in the guide, under [From another program](../guide/oversight.md#from-another-program). Two more are for developers:

- `wallfacer_autoimplement_phase2_miss_total`, by `watcher`: a [watcher](automation.md#what-always-holds) found a task to act on, and the second look found that it no longer fitted.
- `wallfacer_worktree_restorations_total`: a working copy was missing or damaged and was made again.

Gauges are computed when somebody asks (`internal/edge/gauges.go`). Counters are raised where the thing happens.

## Graceful Shutdown

`SIGTERM`, `SIGINT` and `SIGHUP`, which comes when the terminal of the server is closed, stop the server. On Windows, Go turns a closed terminal into `SIGTERM`. A server that was started with `SIGHUP` ignored, as `nohup` does, goes on ignoring it. While the server ends, another `SIGHUP` changes nothing, since a closed terminal sends two; another Ctrl-C ends the process at once.

A log that nobody reads any more does not stop the server. When `tee` ends in `wallfacer run | tee log`, the server and its agents go on without a log, since `Start` listens for `SIGPIPE` before it does anything else. Ctrl-C still ends them in good order.

`ServerComponents.Shutdown` in `internal/edge/server.go` ends the server in this order:

1. The address in the [data folder](data-and-storage.md#one-server-for-each-data-folder) goes, so that a server that is started now waits for this one. The context that all requests and watchers share is cancelled. The streams and the watchers end.
2. The server takes no new connections and gives open requests 5 seconds.
3. The agent of the chat is stopped.
4. The runner ends the agents of all tasks and waits for its goroutines, without a limit. Every 3 seconds the log says which ones are still at work.
5. A backup that is being made ends, and its unfinished file is removed. The server gives back the locks of its [settings folder](data-and-storage.md#restoring) and of its data folder.
6. Traces, metrics and log records that are still held back are sent.

A task whose agent was ended this way stays `in_progress` on disk. The next start decides what becomes of it, see [Crash Recovery](task-lifecycle.md#crash-recovery).
