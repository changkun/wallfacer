---
title: "Local Edge and Server: Any Sign-In, Organizations, Separate Work"
status: complete
depends_on:
  - specs/cloud/latere-integration/coordination-plane.md
affects:
  - internal/cli/
  - internal/edge/
  - internal/server/
  - internal/failure/
  - internal/handler/
  - internal/workspace/
  - internal/store/
  - internal/auth/
  - internal/coordinator/
  - internal/apicontract/
  - frontend/src/shell/
  - frontend/src/stores/
  - docs/
effort: xlarge
created: 2026-12-25
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Local Edge and Server: Any Sign-In, Organizations, Separate Work

Wallfacer has two jobs that need different things. On a person's computer it runs
agents on their code. On a server it brings people together. This spec gives each
its own part around a shared core, lets people sign in through any provider, and
gives wallfacer organizations of its own.

All six [steps](#steps) are built and can be used: each workspace has a board and an
address of its own, the two parts are apart, people sign in to `wallfacer web` and belong
to organizations there, their computers join it, and one page shows what a team works on
([The Board of a Team](local-edge-and-server/team-board.md)).

## Problem

As it was before this spec:

- **One open workspace for the whole process.** `workspace.Manager` has one
  current workspace. When one person opens another one, everybody who uses that
  server is moved. The automation switches, the breakers, the chat and the
  routines exist once as well.
- **The mode is spread out.** `WALLFACER_CLOUD` is asked in about nine places, from
  the start of the program to the names of tasks.
- **Sign-in works with latere.ai only.** The client has fixed paths instead of
  reading the provider's discovery document, needs an access token that is a JWT,
  takes organizations from `/me/orgs`, and mints tokens at `/actor-tokens`. Google,
  Keycloak and Auth0 lack some or all of these. GitHub signs people in with OAuth 2
  and gives no ID token at all.
- **An organization is a word in a token.** Wallfacer has no members and no
  invitations. Going to another organization ends the session and signs the person
  in again.
- **Each handler has to remember the check.** The open workspace is the process's and
  not the caller's, so whether a caller may see it is asked in each handler. Seven
  routes did not ask: somebody else could create tasks and routines in a hidden
  workspace, change its automation, read and draw on its whiteboard, and get a shell.
  A test asked every route after that, but the next one could still forget.

## The two parts

| | Edge | Server |
|---|---|---|
| Started with | `wallfacer run` | `wallfacer web` |
| Is | Where the code is | Where people meet |
| Owns | Checkouts, worktrees, agent processes, the commit queue, git and model credentials, the terminal | People, sessions, organizations, members, comments, messages, what a team sees of a board |
| People | One | Up to about 50 in an organization |
| Works offline and signed out | Yes, with everything it owns | No |
| Storage | Files | Postgres |
| Never | Listens to the network without a key | Runs an agent, opens a shell, or holds code |

The last row is the important one. A server that runs agents for many people runs
code of strangers next to each other, which needs isolation that wallfacer does
not have. As long as agents run on edges, the server needs none, and code stays
where it is. Work on a machine in the cloud, which the server leads and does not
run itself, is the subject of [Places](../shared/places.md).

It stays one program. The two commands put different parts around the same core:

```
internal/edge     folder window, terminal, server key, GitHub, shipping, connection to a server
internal/server   sign-in, sessions, organizations, members, invitations
        \            /
         the core    boards, tasks, chats, specs, comments; is given a board, knows no mode
```

The core imports neither of the others and no library for sign-in. `TestParts` in
`internal/cli` checks the imports. A route that only one part has is registered by
that part.

### What was decided when it was built

- **`WALLFACER_CLOUD` is gone, and `wallfacer run` refuses to start with it.** The edge
  is for one person and gives its key to whoever comes from the same computer. Behind
  a proxy that is every visitor, so a server that was set up for several people must
  not start quietly as one for a single person.
- **The core asks the part that runs it, and keeps no copy.** `core.Host` has three
  methods: how a person signs in, whether there is a window to choose a folder, and
  whether there is a server for comments. This replaced setters and fields that
  repeated what another package knew.
- **Who asks is an `auth.Identity`**: subject, organization, whether it is a program,
  whether it administers the installation. The part makes it from its sign-in. The
  checks for latere.ai are in `internal/auth/latere`. They stay beside the tokens of the
  server, because accounts at latere.ai go on working.
- **The keyring stays in `internal/envconfig`**, which the core uses. A key can be in
  the settings file or in the keyring, and the runner reads both together at each
  start of an agent. A part of its own for it would take one reading apart. The test of
  the imports holds that the server contains neither.
- **GitHub and shipping belong to the edge.** Their credentials are on the computer.
  Their code is in the core's package and only the edge has the routes.
- **The server does not mount the core.** The truth about a task is on the edge that runs
  it, and the server shows what connected computers send, for which it needs none of the
  core. So the table of the core's routes stays in `internal/edge`.
- **`internal/failure` answers failed requests for both.**

## Scope: what a request is about

```go
// A Board is one open workspace with all that belongs to it alone.
type Board struct {
	*Handler // what all boards share: settings, runner, caches

	id    string       // of the workspace
	key   string       // of its data
	store *store.Store // its tasks
	// its chats, routines, switches, breakers, watchers and work in flight
}

// InWorkspace hands a request to the board of the workspace that its address
// names. A workspace that the caller may not see is answered like one that does
// not exist.
func (h *Handler) InWorkspace(serve func(*Board, http.ResponseWriter, *http.Request)) http.HandlerFunc
```

Everything about a workspace has an address of the form
`/api/o/{org}/w/{workspace}/tasks/…`. One place reads it, looks up the workspace and
answers 404 when the person may not see it. **Each route about a workspace is a method
of the board**, and the server does not start when one is not. A handler cannot forget
the check, because it is given the board only after it.

The check looks at the workspace and at the organization in the address. Until an edge
belongs to an organization of wallfacer, the second is `local` while nobody is signed
in, `personal` for a person without an organization, and else the id that the sign-in
gives. The role of a member is looked up in the same place once there are members.

Two tabs can show two workspaces, and two organizations once an edge can belong to
several. What the server remembers of the workspace opened last is for the start of the
console, and nothing else.

### How long a board stays open

- It opens with the first request about its workspace. All workspaces are opened once
  when the server starts, so that their switches and routines work without a visitor.
- It stays open while something uses it (a request, a stream, work in the background),
  while a switch is on, a routine has a next time, or a task is in progress,
  committing or waiting.
- Otherwise it closes about a minute after the last use.
- Deleting the workspace closes it at once and ends the requests about it.

The board keeps no copy of the folders. It asks the workspace manager each time, and so
do its chats.

### One limit for the whole server

Every board follows its own switches, so several work at once. `WALLFACER_MAX_AGENTS`
bounds them together: 8 unless it is set, 0 for no limit. Further agents wait, and the
automation starts no task and no test while so many run in all workspaces. A task that a
person starts by hand asks only the limit of its workspace, because it is one decision
of somebody who is there.

## Sign-in

```go
// A Provider signs a person in through another service.
type Provider interface {
	// Address is where the browser goes to sign in.
	Address(ctx context.Context, a Attempt) (string, error)
	// Finish reads the answer that the browser brings back.
	Finish(ctx context.Context, a Attempt, answer url.Values) (Identity, error)
}

// An Attempt is one sign-in on its way. The server keeps it in a cookie of the
// browser that began, and an answer counts for that one only.
type Attempt struct{ State, Nonce, Verifier string }

// An Identity is what a provider says about a person. Issuer and Subject name
// them for good; the others can change.
type Identity struct {
	Issuer, Subject      string
	Name, Email, Picture string
}
```

A provider sees no request and no answer of the server. Cookies, redirects and the
address to return to are written once, for all of them.

Two implementations are enough:

- **`oidc`** for each service that has a discovery document: latere.ai, Google,
  Keycloak, Entra ID, Okta, Authelia. It checks the ID token and asks for nothing
  that is not in the standard.
- **`github`**, where the person is read from `GET /user` with the token that the
  sign-in gives, and the subject is their numeric id. It asks for no scope, so an
  OAuth app and a GitHub App both work, and the address can be that of a GitHub
  Enterprise Server.

Google and GitHub are named choices with a button each. For any other service the
person who runs the server gives an issuer, a client and a name. Several can be on
at once, and each has a callback address of its own, so that an answer of one is
not taken for that of another.

A sign-in asks who the person is and for nothing else. Access to repositories, a
calendar or a drive is a connection of its own, made where it is needed.

**Everything after `Finish` is wallfacer's own.** The session is a random id in a
cookie and a row in the database. The provider's tokens are not kept. This makes
a session independent of how long a provider's token lives, lets an owner end
sessions, and lets a person change the organization without signing in again.

A person can have several identities. They add one while they are signed in with
another. Wallfacer **never joins two by their email address**: a provider that does
not check addresses would let one person take the account of another.

Latere is a provider like the others. What only Latere has (runs on the platform,
its models) is a connection of a person to that platform, made separately and
missing without harm.

## Organizations

| Table | Holds |
|---|---|
| `people` | Name, picture |
| `identities` | Issuer and subject, unique together, and the person |
| `sessions` | The hash of the id, the person, the end |
| `organizations` | Name, short name for the address |
| `memberships` | Organization, person, role |
| `invitations` | The hash of the link, the organization, the end, who made it. A used one is removed |
| `edge_joins` | A computer that waits for its code to be confirmed, for ten minutes |
| `edges` | A computer: the hash of its token, the person, the organization |

- **Two roles.** An *owner* manages members, invitations and the organization. A
  *member* does everything else. A third role is added when somebody needs it.
- **The personal account is an organization with one member**, made at the first
  sign-in. Work without an owner no longer exists, and neither does the rule that
  shows it to some and not to others.
- **An invitation is a link** that works once and for seven days. No mail server
  is needed.
- **Membership is read for each request.** Somebody who is removed is out at once,
  not when a token ends.

| Belongs to | What |
|---|---|
| The organization | Workspaces, tasks, routines, chats, comments, messages, limits, agents and workflows |
| The person | Name, sessions, appearance, language |
| The edge | Folders, credentials, processes, settings of the machine |

## How an edge joins a server

The connection is one outbound WebSocket from the edge
([coordination plane](latere-integration/coordination-plane.md)), and the edge proves
itself to the server and not to Latere. `wallfacer auth login --server <address>` opens
the server in a browser, the person confirms a code there, and the server gives
the edge a token **of its own**. The coordinator needs no actor token from
Latere, so comments work with each provider.

### What was decided when it was built

- **One server at a time, and the one that was joined comes first.** An edge that has
  joined a server uses that one and not `WALLFACER_COORDINATION_URL`. Joining another one
  leaves the first. Each token goes only to the server that it is for.
- **Accounts at latere.ai keep working**, with an actor token as before, at each
  `wallfacer web`. Their organizations are not those of the server, so the two kinds of
  people do not see each other's comments.
- **A login counts while the edge runs.** The edge reads what is kept and holds no copy.
  With another login, or none, the connection ends and the comments that came with it are
  dropped.
- **The person at the console needs no sign-in** when the computer has joined. The key of
  the edge is what lets them in, and the token is that of the computer.
- **`wallfacer run` offers no sign-in without settings** ([question 4](#open-questions)).
  One of the `AUTH_` variables or `WALLFACER_COORDINATION_URL` asks for one. A token of
  latere.ai that is left on the computer does not, because the `latere` command puts one
  there as well.
- **Without a database the server keeps everything in memory** and logs an error, which is
  enough to try it. With a database that is configured and cannot be used it does not
  start, because it would take everybody for a new person and tell their computers that
  they are no longer connected. Without a sign-in it goes on in memory, as before.
- **Settings that do not fit together end the start**: a service without a client, an
  address that is none, `WALLFACER_SIGNIN` without `WALLFACER_URL`. Without any service the
  server starts as before and says what to set. The address is never taken from a request,
  because whoever sends the request writes it.
- **Ten wrong codes in ten minutes are the limit of a person.** The count is in memory, so
  a restart begins it again. A code has eight letters of twenty and lasts ten minutes.
- **An unanswered question ends no connection.** `Peer.Still` ends it only when the person
  or the computer is gone, and a login that cannot be checked is answered 500 and not 401.

### What is known to be missing

- Comments of people who connect with a token of latere.ai carry no name, so they are
  "Person 1" and so on.
- Whoever reaches the server can ask for codes without a sign-in. A thousand can wait at a
  time; a stranger who takes them all keeps others from joining until they end.
- Comments pass between the computers that are connected to the process that serves.

## Storage and scale

- `store.StorageBackend` is the seam. The edge keeps the files. The server gets a
  Postgres implementation in which each key begins with the organization and the
  workspace.
- A board stays in memory while it is open, as today. For the assumed size that is
  cheap: 10,000 tasks of one organization are some tens of megabytes.
- **One process serves.** Live updates and the commit order live in it. A second one
  [stands by](local-edge-and-server/running-a-server.md). For several that serve at
  once, each board needs one process that owns it (a lease in the
  database) and requests that are passed on to it. The design leaves room for that
  because nothing outside a `Board` holds its state. It is not built before it is
  needed.

## Assumptions

- Organizations are teams: up to about 50 people, 10,000 tasks and 100 agents at
  the same time. A server has up to about 100 organizations.
- Members of an organization trust each other with what is about code that they can read. Whoever cannot
  read a repository sees nothing that is about it, whatever their role.
- Everybody who runs agents has a computer or a machine of their team on which an
  edge runs.

## Constraints

- An edge without a network and without a sign-in keeps every function it has.
- The [data boundary](data-boundary-enforcement.md) stays: code, changes and output
  of agents do not go to the server.
- Tasks, workspaces and chats that exist are kept. Records with an organization of
  Latere are given to the matching organization when a person of it signs in for
  the first time.

## What this changes in earlier decisions

| Spec | It said | Now |
|---|---|---|
| [third-party-oidc](../identity/third-party-oidc.md) | GitHub is out of scope; gaps are closed in `authkit` | GitHub is a provider. This spec replaces that one |
| [multi-user-collaboration](../identity/multi-user-collaboration.md) | No people or organizations in wallfacer; one process per organization | Wallfacer has both; one process for all |
| [latere-integration](latere-integration.md) | Identity is Latere's | Sign-in is any provider's. The platform's features still need Latere |
| Platform-native, dropped since | A hosted board is no goal | The server runs no agents. A person can put a workspace there for their other devices, which is drafted in [Places](../shared/places.md) |

Signing in with GitHub gives access to nothing. What wallfacer may do in a
person's repositories is a connection of its own, kept on the edge:
[GitHub](../intent/github.md).

## Steps

1. **Scope and board.** Built. The workspace is in the address, and what belongs to one
   workspace is its board's. Useful on an edge alone: two workspaces in two tabs.
2. **Two parts.** Built. `internal/edge` and `internal/server`; the flag is gone.
3. **Sign-in** with `oidc` and `github`, and wallfacer's sessions. Built in
   `internal/signin`, `internal/server` and `frontend/src/server`, and served by
   `wallfacer web` since 2026-12-25.
4. **Organizations**, invitations and the switch. Built in the same places, with step 3.
5. **Edges join a server** with its token; comments work for all providers. Built on
   2026-12-25: the server's half in `internal/server`, the edge's in
   `internal/joining/client`, `internal/cli/auth_server.go` and
   `internal/edge/commentserver.go`.
6. **[The board of a team](local-edge-and-server/team-board.md).** Built on 2026-12-26.
   The [schedule](../intent/before-the-prompt/schedule.md) with its events and reminders
   stays on the computer of a person, so a server has neither its addresses nor its page
   (`TestWeb_HasNothingOfAPerson`, `frontend/src/server/pages.test.ts`). Routines run in a
   workspace on the computer of a person, and are not shown to others either.

## Tests

- For each route: somebody outside the organization gets 404, for a read and for a
  write. The test goes through the table of routes, so a new one cannot be missed
  (`internal/edge/server_workspace_access_test.go`).
- Two people with two workspaces open do not see each other's changes.
- The automation of a workspace works while nobody looks at it, and again after a
  restart. A workspace without work closes.
- A server that was set up for several people does not start as an edge.
- Sign-in against a stand-in for a provider that has only what the standard
  requires: an access token that is no JWT, no list of organizations.
- Two identities with the same email address are two people.
- A member who is removed gets 404 at the next request.
- An edge with no network passes the tests it passes today.

## Open questions

1. **Where is the truth about a task of a team?** Answered: on the edge that runs it.

   | | On the edge that runs it | On the server |
   |---|---|---|
   | The server has | A copy of chosen fields | The task |
   | Others can | Look, comment, send messages | Also create, start and edit |
   | Without a network | Everything works | Agents finish what runs; nothing new starts |
   | Prompts leave the computer | No | Yes, which changes the data boundary |
   | Fits earlier decisions | Yes: "relay, never a mirror" | No |

   It is enough for seeing and discussing each other's work, and it can grow into the
   other one. It does for the boards of a team: since 2026-12-27 they have
   [their tasks on the server](local-edge-and-server/shared-board.md), and one's own board stays on the computer
   unless the person [puts it on the server](../shared/places.md#what-is-kept-where), which is drafted.
2. **Organizations of its own, or those of the provider?** GitHub, Latere and
   Keycloak each have groups of their own shape, and Google has none. Suggested:
   wallfacer's own. Taking over members from a provider can be added.
3. **Are workspaces that nobody looks at automated?** Answered: yes. Each board follows
   its own switches, and [one limit](#one-limit-for-the-whole-server) keeps the number of
   agents in bounds.
4. **What does `wallfacer run` offer without settings?** Answered: nothing. An edge needs
   no sign-in until it joins a server, and then it is the computer that has a token.
