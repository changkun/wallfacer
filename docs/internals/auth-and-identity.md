# Sign-in and Identity

This page explains who may send a request to the server, how a person signs in, what a sign-in adds, and what the server for several people does differently. The order of all checks is in [API and Transport](api-and-transport.md#the-way-of-a-request); what the environment variables mean to a user is in the [configuration guide](../guide/configuration.md#sign-in-oidc).

Wallfacer works without an account and has none of its own: `wallfacer run` belongs to the one person at the computer. Comments shared between computers need a second party: the computer joins a [server](#people-and-organizations), or the person signs in at latere.ai, which also puts a name on tasks and events and lets a workspace belong to an organization there.

## Two parts and a core

One program has two servers:

| | Package | Started with | For |
|---|---|---|---|
| Edge | `internal/edge` | `wallfacer run` | the one person whose code, agents and credentials are on this computer |
| Server | `internal/server` | `wallfacer web` | several people, who meet there; it runs no agent and has no code |
| Core | `internal/core` and what it uses, with `internal/handler` as its API | `wallfacer run`, through the edge | boards, tasks, chats and specs |

The server has no boards yet and does not mount the core. What it will show of a team's work is an [open question](../../specs/cloud/local-edge-and-server.md#open-questions). Until then both share only `internal/failure`, `internal/auth` and the coordinator.

The core has no switch that tells it which part it is in. It gets two things from the part:

- **Who asks.** The part checks the sign-in and puts an `auth.Identity` into the context of the request: the subject, the organization, whether it is a program and whether it administers the installation. The core reads nothing else, so it needs no library for sign-in. For latere.ai, the checks are in `internal/auth/latere`. Two packages below the core do know the sign-in of the computer, `internal/atlatere` and `internal/builtin`, because the [agent at latere.ai](agents.md#the-agent-at-latereai) works with it. The part tells the core whether that agent can work (`RunnerConfig.Hosted`).
- **What only the part knows.** `core.Host` is asked how a person signs in here, in which repository they started Wallfacer, whether there is a newer release, whether the computer shows notices, and whether it is kept awake. It is told to keep it awake and to look for releases. The core asks when it answers and keeps no copy. None of this is about a request. Whether the person who sends one can choose a folder in a window of the system is therefore a function that only the API has (`Handler.SetFolderWindow`).

The [list of routes](api-and-transport.md) says which part answers each, and that part mounts it, see [Adding a Route](api-and-transport.md#adding-a-route). `TestParts` in `internal/cli` holds the three apart: no part imports the other, the core imports neither, nor its own API, and the server reaches nothing that starts agents, reads the settings file and the keyring with its credentials, or works in a repository.

`wallfacer run` is for one person, whatever stands in front of it. Earlier versions had the variable `WALLFACER_CLOUD` for a server with several people, so `wallfacer run` refuses to start while it is on, instead of opening such a server to everybody.

## Two credentials

A request can carry two different things, and they answer different questions.

- The **server key** says that the caller may use this server. It is `WALLFACER_SERVER_API_KEY`, sent as `Authorization: Bearer <key>`. It names nobody.
- An **identity** says who the caller is. A caller who sends a signed token of the sign-in service (a JWT) in the same header is the one that the token names, see [Which tokens are accepted](#which-tokens-are-accepted). Every other request is in the name of the person who is signed in on this computer (`account.inTheNameOfThePerson`), whichever page, device or script sends it. `auth.PrincipalFromContext` returns the identity to a handler, and nothing while nobody is signed in.

`wallfacer run` always has a key. When none is configured it generates one at the first start and keeps it in `~/.latere/server-api-key`. No agent gets it: the values of the env file reach the environment of every agent, except the secrets of the server itself (`envconfig.IsOwnSecret`). These are the key, `AUTH_CLIENT_SECRET` and `AUTH_COOKIE_KEY`, whether they stand in the file or were exported. This prevents a copy in a transcript and not access, because an agent runs as the same user and can read the files. The console gets the key inside its page, and the page holds it only for a caller on the same computer or one who already presents the key. `fromThisComputer` in `internal/edge/access.go` says who is on the same computer: the connection comes from it, the address in the browser names it, and no header of a proxy says that the request is passed on. The connection alone would not do. A tunnel on this computer connects from here for everybody, and a website can have its own name lead here (DNS rebinding), whose page would then read the key. A proxy that sets `Host` to `localhost` and adds no header cannot be told apart. A streaming route, an image or a download may carry the key as `?token=`, because a browser opens these without a way to set a header. A page that an agent wrote is opened by a [ticket](api-and-transport.md#pages) instead, because the page in it must not learn the key.

**Another device of the same person** has a key of its own, which stands in for the server key. `internal/device` makes and checks it, and `internal/edge/devices.go` has the routes. The person asks for a code in **Settings › Other devices**. `POST /api/devices/connect` takes the code, and is the only route of the API that is marked `Open`, because whoever calls it has nothing yet but the code. It answers with the key in a cookie that scripts cannot read. A code has eight signs, ends after ten minutes, after ten wrong tries and when it was used, and there is one at a time. `devices.json` holds a hash of each key, never the key. `requireKey` asks `Devices.Admit`, which also returns a context that ends when the device is removed. The request runs in it, so an open stream or terminal of the device ends at that moment and not at the next request. `devices.json` is not in a backup, because a copy of it elsewhere would let the devices in there too.

The console shows the page `/connect` in place of itself when a request is answered `unauthorized` and the page came without the server key (`shutOut` in `frontend/src/api/client.ts`). The code stands behind the `#` of the address, which no browser sends, so it is in no log.

**A sign-in is no permission.** The server key is asked for before a request gets the name of the person, so being signed in opens nothing. Only a token of a caller's own stands in for the key, and only from the same computer. From another one it says who they are and not that the owner of this computer let them in.

Some requests need none of these: the console and its files, `/metrics`, `POST /api/devices/connect`, and, from the same computer, `/login` and `/callback`. Signing out needs one of the two, because it signs the whole computer out. It is `POST /logout`, which answers with the address that signs the browser out at latere.ai as well, and no address to open.

A request from another site is refused before all this: a changing request whose `Origin` or `Referer` names another host gets an error. A request without both headers, as from a script, passes.

## Signing in

A computer has one sign-in at latere.ai, for the server, the commands and the `latere` command. It is a file, and `login.Keeper` (`internal/auth/latere/login`) is the only code that reads or writes it: `$LATERE_AUTH_TOKEN_FILE`, else `latere/auth-token.json` in `$XDG_CONFIG_HOME` or `~/.config`, on every system. Its form is that of the `latere` command.

- **A refresh token is in one place only.** latere.ai gives a new one at each renewal, and takes an old one that comes again for a stolen one, which ends the whole sign-in. So no browser has a session, no other file has a copy, and a token is renewed under a lock beside the file. Whoever waited for the lock reads the file again before they ask.
- **The file says for whom it was made.** It has the client of the sign-in, and its token names the service. A renewal and a sign-out name that client, because the service refuses the token of one client to another. A sign-in at another service than the configured one counts for nothing and is not replaced (`ErrElsewhere`).
- **Nothing is remembered.** `Keeper.Who` reads the file, so a sign-in or a sign-out by another program counts at once.
- **A sign-in that the service refuses has ended** (`ErrEnded`). One that it does not answer about has not.
- **Signing out** ends the sign-in at the service and deletes the file. When the service cannot be reached, the file goes all the same.

Tests get a service that behaves like latere.ai from `internal/auth/latere/lateretest`, and `testenv` keeps them away from the file of whoever runs them.

There are two ways to sign in, and both end in `Keeper.save`:

| Way | How it works |
|---|---|
| Code | The program shows a short code, the person confirms it at latere.ai, and the program asks there until the answer comes (`Keeper.Code`, `Keeper.Confirmed`). |
| Browser | The browser goes to latere.ai and comes back with a code for the server (`Keeper.Begin`, `Keeper.Finish`). `Finish` takes the session that `authkit` would leave in a cookie and puts it into the file. |

The console asks for a code first (`internal/edge/device_auth.go`). When the service answers that this program gets none (`ErrNoCodes`), it goes to `/login`, which is open to the computer itself only. `wallfacer auth login` does the same (`latereLogin` in `internal/cli/auth_latere.go`) and listens for the browser itself. One code sign-in runs at a time in a server; a second one ends the first.

latere.ai gives codes, so the browser is for other services. The address that latere.ai has for it is `http://localhost:8080/callback`. When the server has another port, `strayRedirect` in `internal/edge/signin.go` switches this way off: `/login` answers `redirect_sign_in_unavailable`, and `/api/config` says so to the console. Without that, the code would reach whatever program has that port. A redirect address that was configured is trusted as it is, and codes work on any port.

An earlier Wallfacer kept the sign-in of the commands in `latere/token.json` in the configuration folder of the system. `Keeper.takeOver` moves it when there is no other sign-in, and deletes the earlier file. The cookie of an earlier session is deleted when the console asks who is signed in (`Keeper.ForgetSession`).

The sign-in uses `latere.ai/x/pkg/authkit` and works with latere.ai and services like it only, because the list of organizations and the sign-out are specific to it. Any other service is for the [server](#people-and-organizations).

## Which tokens are accepted

`wallfacer run` accepts tokens once one of `tokenSettings` in `internal/edge/signin.go` is set: an `AUTH_*` variable, or `WALLFACER_COORDINATION_URL`. The others have defaults that name latere.ai and the client of Wallfacer there. The person at the computer needs none of this.

A token opens the API only when the service signed it for this server, that is, when its audience is `AUTH_AUDIENCE` (by default the client id). The token of a sign-in is made out to latere.ai alone and opens nothing here. A program that wants to call the server exchanges it at latere.ai for an actor token, one that is made out to the server and names the same person (`Keeper.Actor`). This keeps a token that leaks from one service useless at the others.

A token that is missing, expired or made out to someone else does not cause an error by itself. The request goes on without it and is stopped by the key check or by a route that needs a person.

## What a sign-in changes

Nothing is hidden by it. Every workspace and every task of the computer is there for whoever may use its server, signed in or not and as whomever: the server belongs to the one person at the computer, who can read the files anyway. The address of a request names its workspace, and `Handler.InWorkspace` (`internal/handler/scope.go`) resolves it.

A sign-in puts a name on what is made. New tasks and workspaces carry the person (`created_by`). Every event carries the person who caused it and whether it was a user or a service (`actor_sub`, `actor_type`); both are empty for the runner and for a caller who has only the server key. `InWorkspace` puts the caller into the context of the request, and the store takes them from there, so what it records by itself names them as well.

A sign-in also says in which organizations at latere.ai the person is. They are in `GET /api/organizations` as `latere`, and a workspace can [belong to one](#the-organizations-of-a-computer).

## GitHub

The connection to GitHub is apart from every sign-in. It belongs to the person at the computer, and `github.Connection` holds it. Only the edge has its routes, and those of the shipping page, which works with it.

- **Connecting** uses GitHub's device flow. `Connect` gets a code, the person enters it on GitHub, and `Status` finds out that they did, as often as GitHub allows it to be asked. The flow needs the client ID of a GitHub App and no secret. The app comes from the settings each time it is needed (`newGitHub` in `internal/edge/signin.go`), so a change needs no restart. A connection counts only for the app and the server that it was made with.
- **The tokens** are valid for some hours. A request that finds them ended renews them. Each renewal ends the pair before it, so it happens once at a time, and the new pair is kept before it is used. When a second server on the same computer has renewed them, the pair that it kept is read instead.
- **Where they are kept** is up to `envconfig.Secret`: in the system keyring or in `~/.latere/github.secret`, wherever the person keeps the keys of the model providers. They are not in the settings file, because its values reach the environment of every agent.
- **Which repository** a folder belongs to follows from its remote. `Connection.Repo` accepts only remotes on the GitHub of the connection.

A failed request has one meaning (`internal/github/errors.go`), and `GitHubFailure` in `internal/core/github.go` gives each its sentence. `internal/github/githubtest` is a GitHub for tests.

## Linear

`linear.Connection` holds the personal key of the same person, with the name that Linear gives for it and the address of the workspace of Linear that it is for. A key works in one of them. There is no sign-in with OAuth, because that needs an app with a secret, which a program on a computer cannot keep.

- **`Connect` tries the key** before it is kept, so a wrong one is refused in the field. It is sent as it is in `Authorization`, without "Bearer".
- **It is kept** by an `envconfig.Secret` of the name `linear`, as the tokens of GitHub are, and is in no answer, no log and no [backup](data-and-storage.md).
- **A key that Linear refuses has ended.** The connection says so until another one is entered, and asks nothing more with it.
- **After a 429** it sends nothing until the time in `Retry-After` is over.

`internal/linear` knows only the API, one GraphQL request for each question. `LinearFailure` in `internal/core/linear.go` gives each kind of error its sentence, and `internal/linear/lineartest` is a Linear for tests.

## Slack

`slack.Connection` holds the address of an incoming webhook: whoever has it can write to one place in one Slack, and can do nothing else. The person makes the app for it, with a manifest that the console puts into the link. Wallfacer has no app of its own, because installing one ends with a secret that a program on a computer cannot keep.

- **`Connect` sends a first message** before the address is kept, so a wrong one is refused in the field.
- **Only the hosts in `slack.Services` are taken**, with a path below `/services/`. Whatever a person enters or is told to enter, a notice goes to no other server.
- **The address is a secret.** It is kept by an `envconfig.Secret` of the name `slack` and is in no answer, no log and no [backup](data-and-storage.md). It is also the path of each request, so these have no span, and `net/http`'s errors are taken without their address.
- **Texts that others wrote** are escaped and sent as `verbatim`. Without that, the title of an event could mention a channel or hide where a link leads.
- **A 403, 404 or 410 ends the connection**, and the person is told at the computer. A 429 is tried again after `Retry-After`.

`internal/slack/slacktest` is a Slack for tests. `TestSlack_…` in `internal/edge` go through the server.

## Coordination

People who work on the same repository can comment on each other's specs from their own computers. A central server, the coordinator, passes the comments on. `wallfacer run` holds one outgoing WebSocket connection for each [organization that the computer has joined](#the-organizations-of-a-computer).

- Each connection gets the token that its server gave, and each token goes only to the server that it is for. While nothing is joined, `WALLFACER_COORDINATION_URL` can name a server for the comments, which gets an actor token of latere.ai (`commenter` in `internal/edge/coordination.go`). There is no default, because a token of the person goes to whatever answers there.
- Without either, nothing is dialed and no token is asked for.
- The connector asks for the access before each try and once a second while it is connected, so a new sign-in counts without a restart. A token that is renewed ends no connection.
- The connections are on by default, all or none (`optIn` in `internal/edge/coordination.go`). `WALLFACER_COORDINATION=0` changes the default, and a choice made in the console is kept in `~/.latere/coordination-opt-in` and wins. While they are off, nothing is sent and the comments that had come are dropped.
- The computer tells a coordinator a random id, its version and the repositories that the person can read in the workspaces of the organization, in the form `host/owner/repo`. Local paths stay on the computer. A folder without a remote takes no part.
- Who cannot read a repository gets nothing that is about it, see [Access follows the repository](#access-follows-the-repository).
- The random id is for the logs. The coordinator knows a computer by its connection (`internal/coordinator/registry.go`), because two can have the same id: it comes with a copy of `~/.latere`. Each of them gets what is for it. After a restart, the old connection of a computer stays there beside the new one until a ping fails, for 80 seconds at most.
- What the coordinator sends to a computer waits in a queue of its connection (`internal/coordinator/sender.go`), so a computer that is asleep holds up nobody else. The connection ends when more than 8 MiB wait or one frame takes longer than 20 seconds. The computer then connects again and gets all comments. `Sender.Send` is for what others cause and returns at once. `Sender.Deliver` puts more in the queue than may wait there, and lets its caller wait until all of it is written: the comments of a repository when a computer connects, and the notices about a board.
- The comments that a manifest asks for go out beside the reading of the connection (`Coordinator.passComments`), because pings are answered by whoever reads. A ping that has to wait for a large frame is asked again until its 60 seconds are over (`Ping`). So a computer on a slow line keeps its connection as long as it takes each frame in time.
- One request at a time reads comments in order to change them or to pass them on (`CommentService.take`). Its turn lasts until the result is in the queues, so that two people who write in one thread lose nothing, and each computer gets the states of a thread in the order in which they were stored.
- A thread goes out as one frame, so it has a limit: 20,000 letters for each comment and for the lines that it is on, and 512 KiB for all of it, which leaves the other half of a frame for the names of the authors. The limits are in `internal/speccomment/limits.go`. The computer asks them to tell its person, and the coordinator asks the same functions again, because a computer can have an earlier version. People leave the last 64 KiB to agents, whose answers are cut and not refused.
- A thread from before the limits stays in the database as it is. When it goes out, its texts are cut as far as needed (`Thread.Cut`), or it is left out when it has too many comments for a frame. The log has a warning for each. `Sender` refuses a frame of more than 1 MiB whatever it is about, so no frame can end a connection.
- For latere.ai it presents an actor token and renews the sign-in when it has expired. When latere.ai gives none for this server (`ErrNotGiven`), it is asked again after five minutes or at another sign-in. The token of a server that was joined does not end by time.
- Comments are kept by the coordinator only. It stamps the author from the token, keeps whether an agent of the author wrote it (`Comment.Agent`, the column `agent`), and passes a comment on within the same organization to those who can read the repository, or, for a person without one, between that person's own computers.
- A comment is kept with the id of its author. The name and the picture are looked up in the directory for each event that goes out (`CommentService.People`), so a new name reaches old comments, and nothing that a computer sends can set one. Whoever connects with a token of latere.ai is not in the directory and stays without a name.
- While the connection is down, writing a comment fails with an error that tells the person to try again.
- Signing out, or `wallfacer auth logout`, removes the token, and the connection ends.

`internal/coordinator/client` is the local end, `internal/coordinator` the central one, and `internal/core/commentrelay.go` stands between the connection and the [comments](comments.md#what-a-team-shares) of a workspace. `internal/edge/organization.go` connects them.

`wallfacer web` mounts the coordinator at `/api/coordination/ws` (`internal/server/coordination.go`). A token of its own is tried first. When the database cannot be asked about one, the answer is 500 and not 401, so that a short outage does not tell the computer that it was disconnected. Every other token is checked like one at the API of `wallfacer run`, against the audience in `AUTH_AUDIENCE`, else `AUTH_CLIENT_ID`, else `wallfacer`, which is what `wallfacer run` asks for by default. An audience is always required, because a token that was made out to another service would otherwise open the comments of its owner. The two kinds of people do not meet: the comments of an organization of this server and of one at latere.ai are kept under different keys.

Everything is kept in PostgreSQL when `WALLFACER_DATABASE_URL` is set. Without it, everything is in memory, where a restart loses it, and the server logs an error (`internal/server/storage.go`). When the database is configured and cannot be used, a server that only passes on comments goes on in memory as well. One where people sign in does not start: it would take everybody for a new person and tell their computers that they are no longer connected. `WALLFACER_DATABASE_POOL_URL` can name a connection pooler for the queries. Migrations, the lock of the process that serves, and backups always use the direct address, because they need one connection from their beginning to their end.

### One process serves

What the connected computers show, who looks at a board, and what a person can read is in the memory of the process. So of several processes at one database, one serves. The [spec](../../specs/cloud/local-edge-and-server/running-a-server.md) has the reasons.

- `postgres.Turns` (`internal/store/postgres/turns.go`) decides whose turn it is, with session-level advisory locks on a connection of its own. The exclusive one, `(class, 0)`, is held by whoever serves. A process that has started shows with a shared one, `(class, n)`, that it asks for the turn. `n` is higher than all that are shown, so the newest goes first. `class` is made from the schema, so two servers can share a database.
- Each looks once a second. Whoever serves gives the turn back when a higher number is shown. After its first turn a process shows no number any more: it waits until the lock is free, and takes the turn from nobody.
- The lock goes with the connection. The database ends a connection on which nothing was said for 20 seconds (`idle_session_timeout`), which is how the lock of a computer that is gone or a process that hangs becomes free.
- `door` (`internal/server/door.go`) is in front of all routes. It answers `/livez`, `/healthz` and `/readyz` itself, and every other address with 503 `server_stands_by` while the process stands by. `/readyz` names one of a few fixed reasons, because anybody can ask; the cause is in the log.
- A `term` is one time of serving. Its routes are built anew each time (`newMux`), so nothing in memory outlives it. When it ends, streams and WebSockets end at once, because they follow its context. Other requests have five seconds before they are cut off. Only then is the lock given back. **A new route without an end has to follow this context**: `until` does that for a handler that takes the connection over.
- The migrations run before a process asks, so for a moment the old program works with the new tables. A migration has to leave them usable for the version before.

Without a database there is nobody to share with, and the door is open from the start.

### Access follows the repository

Being a member of an organization gives nobody access to code, and a comment or the title of a task can say what is in it. So both go only to people who can read the repository at its host. The [spec](../../specs/cloud/local-edge-and-server/shared-board.md#access-follows-the-repository) compares the ways to find that out.

- `readable` in `internal/edge/readable.go` asks the hosts with `boardkey.Find`. The [place](architecture.md#the-border-to-the-code) of the code answers it with `git ls-remote` and the credentials of the person (`Keys`). It asks when the connection begins, when the workspaces change, about those without an answer, and once an hour about all. It does not ask more often, because some keys have to be touched for each question. A yes counts for 90 minutes, so that one question may go without an answer. It asks about the workspaces that are not open, too: the person can look at the server without having one open.
- The manifest names the repositories with a yes, each with `readable`. `Manifest.Readable` is the only way that the coordinator reads them, so an installation of a version that does not ask is taken for one that can read nothing.
- `CommentService` (`internal/coordinator/comments.go`) checks the repository of a new comment, and for an answer the repository of the thread, not the one that the frame names. A thread that the person may not have is one that does not exist.
- A thread of comments also has a [key](#the-key-for-comments).
- A workspace that is shown carries the repositories of all its folders (`SharedWork.Repositories`), or none when one of them has no address at a host. `teamBoard` shows it to its own person and to whoever can read every one of them (`internal/server/board.go`). The addresses are not sent to browsers. A task that has worked in a folder which is not in the workspace any more is not shown.
- What a person can read is what all their computers in the organization have said. It counts for 24 hours after a computer has disconnected. The server keeps it in memory, so a restart ends that.
- `CommentList.unreadable` has the repositories that a host has refused, and the line below a spec names them. An op about one is not sent, because the coordinator would drop it without an answer.

For workspaces that are shown, the server believes what an installation says. That stops what happens without intent, and a folder whose address was set to the repository of somebody else, but not a changed program. For the boards that a team shares, it asks for a [key in the repository](team-boards.md#who-may-see-a-board), and for comments as well.

### The key for comments

A repository has one key for the comments on its specs, the commit that `refs/wallfacer/access/comments` names. It is like the keys of boards, but nobody registers it at the server. The [spec](../../specs/cloud/local-edge-and-server/comment-keys.md) has the reasons.

- **The computer shows what it has found.** The manifest has `comment_keys` for each repository, the newest first. The commit of a key has the one before it as its parent, so the earlier ones come from the commits (`KeyHistory` of the place, for `boardkey.ReadComments`). They are fetched when the ref has changed, and nothing in the folder names them, neither a ref nor `FETCH_HEAD`. git removes such commits after a while, and then they are fetched again when they are needed.
- **The server binds a thread to a key.** A new thread gets the hash of the newest key that the installation of its author has shown (`Thread.Key`, the column `key_hash`), and none without one. `CommentService.Registered` gives a thread without a key the one that its author shows, and that of no other. After that it does not change: `PutThread` leaves the column alone.
- **One check** says who may have a thread, `access.to` in `internal/coordinator/access.go`. New comments, answers, everything else that is done with a thread, what is passed on and what is sent after a connect go through it. A thread without a key is there for whoever says that they can read the repository, which is all that an installation from before the keys can say.
- **A key is made for a comment.** `commentSender` in `internal/edge/commentkeys.go` makes the first one before it sends a comment or an answer, and sends the manifest with it first. When that takes more than 20 seconds or the host refuses, the comment goes without. Resolving a thread makes none.
- **It is renewed after a week** by the first computer that may push and asks its hosts. `ContinueKey` of the place puts a key only in place of the one that was seen, and answers with a `place.Refused` that has `Moved` when it is not there any more. Whoever comes second asks the host again and takes the key of the other one. A host that has refused one is offered the next after a day (`keyAgainAfter`).
- **The others hear of it.** When nobody else in the organization has shown a key yet, `CommentService` sends the frame `board-keys` to their installations, which then ask all their hosts. Without it, they would get no thread with this key for up to an hour.
- **A removed ref takes the threads away.** `git push --mirror` from a clone without the ref removes it, and the next key has none before it, so nobody shows the earlier ones. An operator of the server gives the threads back with `UPDATE spec_comment_threads SET key_hash = '' WHERE org_id = … AND workspace_id = …`. The second is the repository, such as `github.com/acme/shop`. Then they are there for whoever says that they can read it, until their authors show the new key.

A key goes to the server as it is. The server keeps its hash only, and no log has a key: `internal/place/computer/keys.go` leaves out what git says when something fails with one.

### What others see of a workspace that is shown

This is what there was before [boards of a team](team-boards.md). It goes on for workspaces that are shown, and the console offers it for no other.

The same connection carries what a person shows of their work to their organization. The [spec](../../specs/cloud/local-edge-and-server/team-board.md) has the reasons.

- `shown` of a workspace in `workspaces.json` says whether the members of the organization that it belongs to see it, as far as they can read its code. It is false again when the workspace is given to another one. A file of version 0.8 has the ID of the organization in `shown_to` instead, and is read as both.
- `internal/core/shared_work.go` makes the frame `coordinator.SharedWork` out of a workspace. Each field is copied by name, so a new field of a task is not shown until somebody decides that it is. It sends one after each connect, and again when it differs from the last one, once a second at most. A workspace that is shown stays open.
- `internal/coordinator/work.go` checks what arrives, because others see it: at most 300 tasks, titles of 200 letters, statuses that it knows, and addresses with `https://`. It keeps the last frame of each connection in memory and drops it with the connection. Only connections with a token of this server take part.
- `GET /api/o/{org}/board` is the stream of the page (`internal/server/board.go`), over the [connection of the page](api-and-transport.md#many-streams-over-one-connection). It begins with every workspace that the reader may see, then has the members with whether they are connected, which is the end of the beginning, and goes on with each change. It asks every 15 seconds whether the reader is a member still and what they can read.
- What people say about a task is `Task.Remarks`, on the computer of its owner, and goes along with the task that is shown. `POST /api/o/{org}/board/remarks` (`internal/server/seat.go`) has the server send the frame `remark` to the computer that shows the task, with the ID and the name of the member who is signed in. The computer answers with `remark-taken` once the task has it (`App.TakeRemark` in `internal/core/remarks.go`). Without that answer within ten seconds, the page is told 504 `message_not_arrived`. A message is known by its ID, so one that comes twice is there once.
- No agent gets a remark. It would run what any member writes on the computer of another. The console puts one into the field for the next message to the agent when the owner asks for it (`frontend/src/task/open/TaskRemarks.vue`).

## People and organizations

`internal/server` is the part of the program on which people meet: they sign in, belong to organizations, and connect their computers. The [spec](../../specs/cloud/local-edge-and-server.md) has the reasons. `wallfacer web` mounts it when a service to sign in with is configured (`internal/server/web.go`), with the console of the server. Without one it has a page at `/` that says what to set and how to connect with an account at latere.ai. It has none of the task API.

| Package | Does |
|---|---|
| `internal/signin` | signs a person in with another service and says who they are |
| `internal/server/directory` | keeps people, sessions, organizations, invitations and computers, in PostgreSQL or in memory |
| `internal/server` | the routes and cookies over both |
| `internal/server/boards` | keeps the [boards of a team](team-boards.md), and decides who may do what on them |
| `internal/joining` | what a computer and a server say to each other; `joining/client` is the side of the computer |
| `internal/failure` | answers a failed request with a code, a sentence and the cause |

### Services

`signin.Provider` has two methods. `Address` is where the browser goes, and `Finish` reads what it brings back. Between the two stands an `Attempt`: the state, the nonce and the PKCE verifier. The server keeps it in a cookie for ten minutes and removes it when the browser comes back, so an answer counts once and only in the browser that asked.

- **OpenID Connect** (`oidc.go`) reads the discovery document and checks the signature, issuer, audience, end and nonce of the ID token. It asks for `openid profile email`. The access token may be opaque; it is used only where the ID token has no name, to ask for the person. Google is this one with its address filled in.
- **GitHub** (`github.go`) has no ID token. The person is read from `GET /user`, and the subject is the number of the account, because a login name can go to somebody else. No scope is asked for. A GitHub App therefore works like an OAuth app, and the email address is there only when the account shows it.

The tokens of a service are dropped as soon as the person is known. Access to repositories is no part of a sign-in.

A person is the pair of issuer and subject. Two accounts with the same email address are two people, because a service that does not check addresses would otherwise let one take the place of the other. Somebody who is signed in can add a second account to their own.

### Sessions and rights

- A session is a random id in the cookie `wallfacer_session`. The table has its hash only. It lasts 30 days from its last use. Over TLS the cookies are `Secure` and have the prefix `__Host-`, so that no other server of the domain can set them.
- The open organization is a field of the person, not of the session or of a token. Going to another one needs no new sign-in.
- The membership is read for each request. Somebody who was removed gets 404 at the next one, the same as for an organization that does not exist.
- How an organization ships is a row in `organization_shipping`, and there is none while no owner has said it. A computer reads the one of the organization that it joined. See [Shipping and GitHub](shipping.md#the-choices).
- An organization always has an owner. The last one can neither leave nor become a member. PostgreSQL runs each change as a serializable transaction and repeats it after a conflict, so that two owners who leave at the same moment do not both succeed.
- Some addresses have a secret in their path: that of an invitation, which lets in whoever has it, and the code of a computer. The operator can send traces and logs to a place that more people read. So such a request has no span, and the log names it without the secret (`internal/server/secrets.go`). **A new address with a secret has to be added to `secretAddresses`.** A test finds the routes that have `{secret}` or `{code}`, but no pages.
- One person can own 50 organizations, and one organization can have 200 open invitations (`internal/server/directory/directory.go`). A new one after that is refused with 409 `too_many_organizations` or `too_many_invitations`. The organization that somebody gets when they sign in for the first time is never refused.
- A request that changes something is refused when it comes from a page of another site (`http.CrossOriginProtection`). The page to return to after a sign-in has to be a path of this server.

### Computers

A computer proves itself with a token of this server, so that comments do not depend on the service somebody signed in with.

1. `wallfacer auth login --server` sends `POST /api/edge/join`, which gives a code, the address where it is confirmed, and a secret. They last ten minutes.
2. A signed-in person opens the address, compares the code, chooses an organization and confirms. A code has eight letters. After ten wrong ones the server answers that person for ten minutes with 429 `too_many_codes` (`internal/server/codetries.go`), so nobody finds the computer of somebody else by trying.
3. The computer asks `POST /api/edge/token` with the secret once a second and gets the token, once, with the names of the person and the organization. The server keeps the hash of it.
4. `client.Kept` adds the server and the names to the list in `server.json` beside the settings file, and writes the token to the keyring or to `server-<random>.secret`, whichever the person uses for the other keys. The same organization joined again takes the place of the one before, whose server is told.

The page Organizations of the settings does the same with `POST /api/organizations` (`internal/edge/joinserver.go`). One attempt waits at a time, and the page asks for its state with the list.

`wallfacer auth whoami` asks `GET /api/edge`, and leaving sends `DELETE /api/edge`; when the server is away, the computer forgets its token all the same and says that it has to be removed there (`client.Untold`).

`Server.Edge` reads the token of a request. The person has to be a member of that organization still; otherwise the token is worth nothing. `Coordinator.Serve` takes a connection together with `Peer.Still`, which says whether its person may still take part, asks it before each message and at each ping, and ends the connection when the answer is no. Only "not found" is a no. A database that cannot be asked ends no connection.

### The organizations of a computer

A computer can have joined several organizations, at one server or at several. `organizations` in `internal/edge/organizations.go` has them, and the [spec](../../specs/shared/organizations-and-projects.md#several-organizations-on-a-computer) the reasons.

- **An `organization` has everything that there is once for each** (`internal/edge/organization.go`): the connection, what the hosts say about its repositories, the comments of others, the client for the boards and what asks for the [rules](rules.md#how-the-rules-get-here). It is made when the computer joins, and its context ends when the computer leaves. Nothing in it is changed to another organization.
- **`look` compares** the list in `server.json` with what is connected, every two seconds and after each change of the page. So a command in a terminal and the page need not know of each other. `Kept.change` replaces the file as a whole, under a lock of the program. A command and a running program that write in the same moment can lose one of the two changes.
- **`Workspace.Organization` says to whom a workspace belongs**: the key of an organization, `workspace.Personal` for the person alone, or nothing while nobody has said it. `Membership.Key` is made of the server and the ID of the organization there, so it is the same after the computer has left and joined again.
- **`Manager.Settle` writes down what nobody has said** when the number of organizations changes: all workspaces belong to the one that was joined first, before anything goes to the second. A new workspace belongs to the only one that there is. With several, a request to open a folder without `organization` is answered with 409 `workspace_organization_needed`, and the console asks.
- **`core.Teams` is what the core knows of it.** A `Board` asks for the one of its workspace each time (`Board.team`) and keeps none. For a workspace of an organization that was left, the answer is nil, as for one of the person alone. The API shows both as `""`.
- While a workspace has a `team_board`, it cannot be given away (`workspace_organization_fixed`).
- **The rules are the exception**: they follow the repository, so `rules.Book` has those of all organizations and takes the first one that is about a repository.
- The server of `WALLFACER_COORDINATION_URL` is an `organization` without an ID. It is there only while nothing is joined, and has comments and nothing else. It shows them to the organization that the sign-in is for, so it gets those of the workspaces of that one only, and with a sign-in for the person alone those of the workspaces that are theirs (`organizations.commentsOn`).
- **An organization at latere.ai** can own a workspace as well, as `latere:` with its ID there. `latereOrganizations` in `internal/edge/organizations_latere.go` asks for the list after each sign-in and every few minutes, and keeps the names in `latere-organizations.json`, so that they are known without a network and after a sign-out. Such an organization has no connection, no boards and no rules.

| Request | Does |
|---|---|
| `GET /api/organizations` | The list, with those at latere.ai in `latere`; for each that was joined its `state`: `connected`, `connecting`, `refused` (the server does not know the computer), `signed-out` (there is no token), or `off`; whether the connections are on; and an attempt to join |
| `POST /api/organizations` | Asks a server for a code |
| `DELETE /api/organizations/joining` | Gives up waiting for its confirmation |
| `PUT /api/organizations` | Switches the connections on or off |
| `DELETE /api/organizations/{organization}` | Leaves one |

### Trying it

`internal/signin/signintest` has a stand-in for an OpenID Connect service and one for GitHub. They hold the server to the standard: a code works once, for its client and callback, and with its verifier. Both can be told who signs in next, and the first can be told to forge a claim. The tests of `directory` run in memory and, with `WALLFACER_TEST_DATABASE_URL`, against PostgreSQL.
