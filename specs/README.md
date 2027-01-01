# Specs

Wallfacer roadmap, organized by track and connected by shared design foundations.

A spec that shipped or was dropped is archived: it moves to `specs/.archive/`, at
the same relative path, and its row says **Archived**. After a while `/condense` in
the chat writes its ideas into [ideas.md](ideas.md), deletes the file and takes the
row out. What shipped
is described in the [documentation](../docs/internals/internals.md). A row that says
**Complete** is built and not archived yet. The console redesign stays, because the
frontend's tests and the screenshot suite cite it.

To read a spec that was deleted, find its commit and its path, then its text:

```sh
git log -1 --diff-filter=D --name-only --format=%h -- 'specs/.archive/*authentication.md'
git show <commit>^:<path>
```

Statuses in this index mirror each spec's frontmatter. `Drafted` means designed
and unbuilt, or built in part, and the row says which; it does not mean
scheduled. `Stale` means that premises of the design do not fit the code, and
the spec says which.

In a route, `…` stands for the address of a workspace,
`/api/o/{org}/w/{workspace}`, so `…/tasks` is its tasks.

| Document | Status | Has |
|------|--------|----------|
| [ideas.md](ideas.md) | Vague | Ideas that were not built and why, what was built and removed, and decisions whose reason still holds, by subject. Look there before you design something new. |

## Identity

Everything about principals, sessions, delegation, and what data crosses the machine boundary. Authentication is the anchor; the rest build on the principal context it establishes. `wallfacer run` offers a sign-in only where one is set up, and the server takes any provider ([local-edge-and-server](cloud/local-edge-and-server.md)); remaining work is remote control, and other providers for `wallfacer run` itself.

| Spec | Status | Delivers |
|------|--------|----------|
| [multi-user-collaboration.md](identity/multi-user-collaboration.md) | Stale | Members of one organization on one board, with names on what they did, roles, an audit log and private chats. The fields for who did what exist; the rest is unbuilt, three of its premises do not fit the code, and a refresh waits on whether a hosted board ships. |
| [third-party-oidc.md](identity/third-party-oidc.md) | Vague | Sign-in to a self-hosted instance through another identity provider, such as Keycloak, Entra ID or Okta. An idea with open questions; what needs latere.ai, such as shared comments, would not work under such a provider. |
| [remote-control.md](identity/remote-control.md) | Drafted | Watching and operating one's own local instances from latere.ai or a phone, over the connection that the [coordination plane](cloud/latere-integration/coordination-plane.md) has. Unbuilt. |

Multi-user collaboration is the gate for cloud *team* hosting (org-scoped shared boards).

---

## Local Product

Desktop experience and developer workflow improvements. No cloud dependency. Ships value to single-user deployments.

| Spec | Status | Delivers |
|------|--------|----------|
| [task-prompt-attachments.md](local/task-prompt-attachments.md) | **Complete** | Files and pictures that a person gives with a task, a message or a chat: kept with the task, never in its working copy, and named in the prompt. |
| [internal-consolidation.md](local/internal-consolidation.md) | Drafted | Refactors that change no behavior: one place each for logic that was copied. More than half of what it asks for is in the code; the spec says under each item what is left. |
| [commands-in-tasks.md](local/commands-in-tasks.md) | Complete | `/` in the field of a task puts a text into it that people write often, which the person then changes. |
| [budgets.md](local/budgets.md) | Complete | What a task may take is told to its agent, which can look at any time how much is used. Nothing is stopped by it, and no organization limits money. |
| [host-mounts.md](local/host-mounts.md) | Drafted | Paths on the machine that a task may read, named in its first prompt. Nothing is copied, and read-only is a request to the agent. Unbuilt. |
| [live-serve.md](local/live-serve.md) | **Complete** | A preview starts the app from the working copy of a task and shows it beside the changes. Several run at once, each on a port of its own; the programs are a choice of the workspace, proposed from what the repository says. |
| [notices-away.md](local/notices-away.md) | Complete | A notice that nobody has seen for two minutes goes to Slack, by an app that the person makes there with one press and that can do nothing else. |
| [working-copies.md](local/working-copies.md) | Complete | Each working copy is a repository of its own that borrows the objects of the person's. No branches in their repository, nothing shared with it, their folder stays free, and files are put away when nobody needs them. |
| [only-what-is-new.md](local/only-what-is-new.md) | Complete | A page that shows a task or a chat asks for what has been added since, and draws the steps that somebody looks at. Long work is as quick as short work. |
| [typed-answers.md](local/typed-answers.md) | Complete | What each route takes and gives is read from the code of its handler. The console calls a route by its address and cannot claim another answer, and neither can the stand-in of its tests. |
| [changes-of-a-task.md](local/changes-of-a-task.md) | Complete | A person and the automation change a task through the same functions, which own the lock, the limit and the look whether the task is still as it was seen. |
| [other-devices.md](local/other-devices.md) | Complete | A code in the settings lets a phone in. It gets a key of its own that can be taken away, and only a page of this computer gets the server key. |
| [backup.md](local/backup.md) | **Complete** | One file with everything that cannot be made again, by command, by a button or once a day, without keys unless one asks for them. A restore replaces only what a backup holds and deletes nothing. |
| [stored-format.md](local/stored-format.md) | Complete | Files of earlier versions are converted once, when the new version starts first. All other code reads the present form only. |
| [terminal-ui.md](local/terminal-ui.md) | Drafted | The board, the logs and the steps of a task in a terminal program over the same HTTP API. Unbuilt. |
| [first-run-onboarding.md](local/first-run-onboarding.md) | Complete | A new person comes to a chat that knows their project: it offers up to four things to begin with, and an answer can propose tasks that one press starts. |

---

## Shared Design

Specs that serve both tracks. These define interfaces and behaviors that local product and cloud platform both depend on.

| Spec | Status | Serves | Delivers |
|------|--------|--------|----------|
| [models-not-programs.md](shared/models-not-programs.md) | **Complete** | Both | A person chooses a model, and Wallfacer the program that runs it. One field in place of two, accounts in place of harnesses in Settings, and one base under all programs, with a test that holds each to it. |
| [workflows-by-agents.md](shared/workflows-by-agents.md) | Drafted | Both | The agent of a task splits it into parts by a file, and other agents do them at the same time, each in its own copy. Wallfacer starts, checks and merges the parts, and calls the first agent when there is something to decide. Open: the other orders of a workflow, and saving a split as a workflow. |
| [sessions-that-spawn-and-fork.md](shared/sessions-that-spawn-and-fork.md) | Vague | Both | Two open questions about a conversation that begins with all that another one knows: as an action of a person on a task, and for the tasks of a spec. |
| [shared-notes-and-files.md](shared/shared-notes-and-files.md) | Complete | Both | The pictures of a task go to the team with its text, and a note does when its author shares it. |
| [one-purpose-per-page.md](shared/one-purpose-per-page.md) | Complete | Both | Each page of the console answers one question and has its next step at the top: ten pages in place of eleven, Mission Control as a view of Plan, a page for files and one for the artifacts, notes that begin with a recording or a text, several drawings that go to an agent. |
| [core-api-and-clients.md](shared/core-api-and-clients.md) | **Validated** | Both | What Wallfacer does, and what it says about it, is written once in Go, for a computer and for a server, so that the console and a native app for each system use the same code. Which package belongs to which layer, what the two programs give the core, where each route is answered, what native means, and what the app for the Mac will need. |
| [places.md](shared/places.md) | Drafted | Both | The work on a task is done on this computer, on another one of the person, or on a machine in the cloud that exists for the task. Who leads it in each place, what the server and the computers keep for each other, and what an agent can reach. |
| [around-projects.md](shared/around-projects.md) | **Validated** | Both | A project is a page: the conversation with its agent, and its work from what waits for the person to what is released. One Inbox for all that waits. The agent of a chat can change the board, and hears when its tasks end. |
| [agents-and-workflows.md](shared/agents-and-workflows.md) | Complete | Both | One engine runs what the drawing of a workflow shows: Implement is a workflow with one agent, a step can send work back, agents hand on work by messages. The page begins with who has the work, and a workflow is changed as a list |
| [task-hooks.md](shared/task-hooks.md) | Drafted | Both | The agent of a task tests its own work and shows how each requirement was checked. At four moments Wallfacer runs the commands and instructions that the person has set, with Review as a ready one, in place of the test agent, the check before landing and the preparation of a preview. Unbuilt; two questions are open. |
| [automation.md](shared/automation.md) | Complete | Both | A switch only for a decision that a person hands over: start, merge, fix and release. What has no alternative happens without one. |
| [inbox-triage.md](shared/inbox-triage.md) | Complete | Both | Issues with a label and new errors in production come to the Inbox. An agent without tools has read them and has written the task, which the person creates or ignores, or which is created without them. |
| [website-demo.md](shared/website-demo.md) | Drafted | Both | The start page of the website has the console itself, which plays films of itself, from a request to a release. A visitor can take it over. A stand-in inside the page answers in place of the server. Built; no release has published it yet. |
| [built-in-agent.md](shared/built-in-agent.md) | Drafted | Both | Agents work with a key of Latere and no other program: Wallfacer starts its own binary as an agent, on the library Topos. Latere is an account with the models of many makers behind one address. |
| [languages.md](shared/languages.md) | **Validated** | Both | The console speaks English and Chinese, and others later. The English text in the source is the key, the build looks up the texts of a page, and a test names each one that a language lacks. Built for the console, the website, the guide and the changelog; no release has it yet. |
| [neutron.md](.archive/shared/neutron.md) | **Archived** | Both | A new name for the product. Given up: it stays Wallfacer. |
| [spec-location.md](shared/spec-location.md) | Complete | Both | The specs of a repository are in a folder of it, or in the app, and the workspace settings say which. A repository with `specs/` stays as it is, one without gets none. A spec keeps its address when it is moved to the repository. |
| [comments-to-agents.md](shared/comments-to-agents.md) | Complete | Both | Comments on lines of a spec, of the changes of a task and of any file go to the agent that is responsible, and it answers each one at its line. One system in place of two. |
| [comments-on-artifacts.md](shared/comments-on-artifacts.md) | Drafted | Both | Adds comments on what is not lines of a file: a page, a drawing, and the console itself. Unbuilt and on hold; two questions are open. |
| [organizations-and-projects.md](shared/organizations-and-projects.md) | Complete | Both | An organization is one team, a workspace is where work lands, a project is one goal with all that is known about it. Two roles, one source for each right. Agents share what is in their project, and write to those of others. |
| [messages-between-tasks.md](shared/messages-between-tasks.md) | Complete | Both | Tasks that see what the others do and write to each other, and a person who can write to a task at any time. It uses only what every harness has. Adapters that bring a message to a harness during a turn are left for later. |
| [console-redesign.md](shared/console-redesign.md) | **Complete** | Both | How the console looks, how its code is arranged, and what every screen promises: the parts, the page, loading and errors, layers, readable text. One spec for each screen below. |
| ↳ [console-redesign/tokens-and-primitives.md](shared/console-redesign/tokens-and-primitives.md) | **Complete** | Both | Colors of the default palette and what is derived from them, the limits for contrast, sizes and shadows, and the shared classes in `primitives.css`. |
| ↳ [console-redesign/shell.md](shared/console-redesign/shell.md) | **Complete** | Both | Rail, top bar, search, workspace, layers, requests and docked panels: everything around a page. |
| ↳ [console-redesign/board.md](shared/console-redesign/board.md) | **Complete** | Both | The columns, the card, the filter, the automation switches, and writing a task. |
| ↳ [console-redesign/agents-move-the-work.md](shared/console-redesign/agents-move-the-work.md) | **Validated** | Both | Screens that begin with what is due: the board on a phone, cards by state, View, a waiting task as a handover, a new task. |
| ↳ [console-redesign/task-detail.md](shared/console-redesign/task-detail.md) | **Complete** | Both | An open task: what it needs from a person, its activity, changes, verification, history and timeline. |
| ↳ [console-redesign/chat.md](shared/console-redesign/chat.md) | **Complete** | Both | A conversation with an agent, shown on the Chat page, in a window over other pages and on Plan. It says how messages wait for the agent, and how a message is tied to a spec, a task or the workspace. |
| ↳ [console-redesign/plan.md](shared/console-redesign/plan.md) | **Complete** | Both | The list of specs beside the page of one: how a spec is found and addressed, its next step, its comments, and what a narrow window shows. |
| ↳ [console-redesign/settings.md](shared/console-redesign/settings.md) | **Complete** | Both | A page for each subject, in a grouped list at the side: what each holds, and when a change is saved. |
| ↳ [console-redesign/agent-graph.md](.archive/shared/console-redesign/agent-graph.md) | **Archived** | Both | The page of agents and fleets, replaced by [agents-and-workflows.md](shared/agents-and-workflows.md). |
| ↳ [console-redesign/panels-and-overlays.md](shared/console-redesign/panels-and-overlays.md) | **Complete** | Both | What lies over a page or stands beside it: dialogs, menus, search, notices, the terminal, the files and the editor. |
| ↳ [console-redesign/text-fields.md](shared/console-redesign/text-fields.md) | Complete | Both | Every field in which Markdown is written shows it styled while it is typed, with a row of tools above the text. The stored text stays the Markdown as typed. |
| ↳ [console-redesign/secondary-screens.md](shared/console-redesign/secondary-screens.md) | **Complete** | Both | Analytics, Routines, Map of the plan, Whiteboard, Artifacts and Docs: what each page shows and what can be done there. |
| ↳ [console-redesign/verification-and-docs.md](shared/console-redesign/verification-and-docs.md) | **Complete** | Both | Tests of the source, of components and in a browser; how the pictures and the guide stay true. |

---

## Cloud Platform

Integration track. Latere is one platform: one console (`platform.latere.ai`), one API origin (`https://api.latere.ai/v1/<capability>`), one issuer, one credential. Wallfacer is an application on it. For a run on the platform it calls the **Agents** capability and nothing beneath it: it creates no sandbox, stages no files, and holds no provider key for a remote run. Every seam is config-gated, so Wallfacer works without the platform.

The track has **two axes** (see the umbrella). **Axis A, the coordination plane (Cloud v1, lead)** has signed-in local instances hold one outbound connection to a coordinator (`wallfacer web`, run by the team itself) for presence, remote control, an allow-listed metadata projection, and spec-comment collaboration; local stays source of truth (relay + projection, never mirror). It is wallfacer's own domain and not a platform capability. **Axis B, remote execution (Cloud v2+, demand-gated)** runs a task as a hosted agent session at `/v1/agents`: the task branch is pushed to the platform's git host, the session works on a branch of its own, and wallfacer fetches it back.

| Spec | Status | Delivers |
|------|--------|----------|
| [latere-integration.md](cloud/latere-integration.md) | Drafted | Umbrella: which services of the Latere platform Wallfacer uses and how it signs in to them, in two parts, coordination between instances and runs on the platform. Read it first; the coordination connection is what exists. |
| ↳ [latere-integration/coordination-plane.md](cloud/latere-integration/coordination-plane.md) | Drafted | One connection from each signed-in instance to a coordinator at latere.ai, which passes on and never copies the local data. The connection and spec comments are built; presence, history for a team and remote control are not. |
| ↳↳ [coordination-plane/repo-identity.md](cloud/latere-integration/coordination-plane/repo-identity.md) | Drafted | People work together on a repository, known by host, owner and name, and paths never leave the machine. The name is formed and sent, once the host lets the computer read the repository; a proof that the server can check is unbuilt. |
| ↳↳ [coordination-plane/connection-and-presence.md](cloud/latere-integration/coordination-plane/connection-and-presence.md) | Drafted | The connection, and who of an organization is online on what. The connection is built for a coordinator of one process; presence is not built. |
| ↳↳↳ [connection-and-presence/connection.md](cloud/latere-integration/coordination-plane/connection-and-presence/connection.md) | Drafted | The connection from an instance: when it is opened, what it announces, and how it is kept alive. Built for one coordinator process; several at once are not. |
| ↳↳↳ [connection-and-presence/presence.md](cloud/latere-integration/coordination-plane/connection-and-presence/presence.md) | Drafted | Who is online in an organization, and what they look at, gathered over all instances. Unbuilt. |
| ↳↳ [coordination-plane/metadata-projection.md](cloud/latere-integration/coordination-plane/metadata-projection.md) | Drafted | A copy of chosen fields of tasks at latere.ai, for history and usage of a team; prompts and code are never among them. Unbuilt. |
| ↳ [latere-integration/topos-remote-executor.md](cloud/latere-integration/topos-remote-executor.md) | Drafted | A task that the person sends to the Latere platform runs there as an agent session; its events appear on the task, and its branch is fetched back. Unbuilt. |
| [cloud-infrastructure.md](cloud/cloud-infrastructure.md) | Stale | The board itself hosted on the platform, with every agent running there too. Unbuilt. It takes the cloud mode of `wallfacer run` as the server, which is gone; whether a board is hosted at all is undecided. |
| [local-edge-and-server.md](cloud/local-edge-and-server.md) | Complete | One core with two parts around it: the edge, which runs agents on the code of one person, and the server, where a team meets. Sign-in through any provider, and organizations of wallfacer itself. Each workspace has a board and an address, and computers join a server. |
| ↳ [local-edge-and-server/team-board.md](cloud/local-edge-and-server/team-board.md) | Complete | One page on the server that shows what the members of an organization work on, live from their computers and kept nowhere else, and on which they write to each other about it. Only who can read the code sees it. |
| ↳ [local-edge-and-server/shared-board.md](cloud/local-edge-and-server/shared-board.md) | Complete | A team works on one board. A task has a reporter and an owner, whose computer runs it. The text is on the server; code and output are not. Who cannot read a repository sees nothing that is about it. |
| ↳ [local-edge-and-server/comment-keys.md](cloud/local-edge-and-server/comment-keys.md) | Complete | A key in the repository proves that somebody can read it, also for the comments on specs. Each thread is bound to the key that its author showed. |
| ↳ [local-edge-and-server/running-a-server.md](cloud/local-edge-and-server/running-a-server.md) | Complete | A second process of the server stands by and takes over when the first is gone or an update starts. The server writes all it keeps into a file, by command or once a day. |
| [governing.md](cloud/governing.md) | Complete | What an organization requires of the work in its repositories, in seven sentences, with what the host holds and what only Wallfacer does. Each landing says in its commit who accepted it and what was checked. Owners see what each member spends. |
| [data-boundary-enforcement.md](cloud/data-boundary-enforcement.md) | Drafted | What may leave the machine: what the coordination connection carries, and hosted runs. The switch for the connection is built; the tests are not. |

### Cloud platform dependencies

```mermaid
graph LR
  AUTH[Identity → Authentication ✅] --> LI[Latere Platform Integration]
  LI --> CP[Coordination Plane ◐]
  LI --> HE[Hosted Agents Executor]
  TRI[Topos Runtime Integration ✅] --> HE
  AG[Platform Agents API ext] --> HE
  HE --> HB[Hosted Board Deployment]
  CP --> DB[Data Boundary]
  HE --> DB

  style AUTH fill:#d4edda,stroke:#28a745
  style TRI fill:#d4edda,stroke:#28a745
  style CP fill:#fff3cd,stroke:#ffc107
  style AG fill:#e8daef,stroke:#8e44ad
```

### Deployment modes

Signing in is optional in every mode on one's own machine:

1. **Local anonymous (today):** runs on the user's machine, no auth. Filesystem storage, host execution.
2. **Local authenticated (default-available):** same binary, signed in to latere.ai via the public client. Records belong to the account, and spec comments are shared through latere.ai; code and execution stay local. A person can put a workspace on the server for their other devices ([places.md](shared/places.md), drafted).
3. **Work in the cloud (Phase 3+, gated by demand):** a task that the person gives a place there runs on a machine of the Latere platform, led by the server, while the computers are off ([places.md](shared/places.md)). The repository travels by git, and no key is on the machine.
4. **A server for everybody (undecided):** whether somebody runs a public server on which people can put their workspaces. A team can run its own.

Why no wallfacer-owned sandbox? The platform has sandbox lifetime, network and credential injection. Its own agent runs there as a session, which composes all of it. The program of another maker runs in a sandbox that Wallfacer asks the platform for.

---

## Git Workflow

Git workflow on tasks. It is local git: every surface (tasks, planning rounds, spec transitions, explorer edits) commits with trailers and can be taken back, and pushing a branch uses the user's own git credentials. GitHub has a connection of its own, and work can land through pull requests. [shipping.md](intent/shipping.md) and [github.md](intent/github.md) describe it.

| Spec | Status | Delivers |
|------|--------|----------|
| [task-revert.md](intent/task-revert.md) | **Complete** | "Take back" undoes what a finished task has landed. It is a task of its own that git does and that lands through the line, with an agent only for conflicts. |
| [landing-queue.md](intent/landing-queue.md) | **Complete** | Accepted tasks wait in one visible line and land in order, on this computer or on the remote. A conflict goes back to the task and holds nobody up; accepted work never fails, and uncommitted changes of the person are left alone. |
| [shipping.md](intent/shipping.md) | **Complete** | A workspace makes two choices for all its repositories: how work lands (this computer, push, pull request, merge queue) and how it is released (not at all, each landing, a tag). A repository can differ. One page shows whether `main` is healthy, what is on its way there and what is not released yet. Works with any git remote. On a server an organization proposes how its work ships. |
| ↳ [github.md](intent/github.md) | **Complete** | The connection to a person's GitHub account, kept on their computer, and what it adds to shipping: pull requests, the merge queue, checks with their logs, reviews and deployments. Failed checks and reviews go back to the agent. The public app is not registered yet. |
| ↳ [production.md](intent/production.md) | **Complete** | What is wrong after a release: an address that is asked, the errors of Sentry, or what a command prints. Each names its release and the task that probably caused it, and becomes a task when the person presses. |
| ↳ [issues.md](intent/issues.md) | **Complete** | A person picks an issue of GitHub in the form for a new task and reads its text before an agent does. The issue is closed when the work lands. |
| ↳ [issue-trackers.md](intent/issue-trackers.md) | **Complete** | Issues come from any tracker behind one interface. Linear is the second after GitHub, and Wallfacer closes its issues when the work has landed. |
| ↳ [pull-review.md](intent/pull-review.md) | **Complete** | An agent without tools reads a pull request of others and a second one checks what it found. It becomes a part of the review that the person writes and posts. |
| [before-the-prompt.md](intent/before-the-prompt.md) | **Complete** | What comes before a prompt: calendars, meetings, notes and what became of them. Each step knows the one it came from, from a conversation to a release, and a person chooses how much happens by itself: remind, prepare, propose, do. |
| ↳ [schedule.md](intent/before-the-prompt/schedule.md) | **Complete** | One page for events, routines and tasks that start later. Routines get a time of day. Calendars are read by address, from the Mac and from Google, and each event can have something that should happen. |
| ↳ [notes.md](intent/before-the-prompt/notes.md) | **Complete** | Notes that are typed, pasted or recorded, written up by an agent without tools, with proposals that become tasks and specs. Agents of the workspace can read them. |

Shipping needs the landing queue and is the frame for GitHub and for production. Task revert uses the line of the landing queue for its commits.

---

## Ordering Rationale

**Identity / platform convergence:**
- Multi-user collaboration is stale on purpose: its tenant model, its permissions and its presence inside one process do not fit the code. It is refreshed against organization roles when the core is on the server ([places.md](shared/places.md)).
- Remote control is designed on the coordination connection and unbuilt. What [places.md](shared/places.md) leaves of it follows the core on the server.

**Within local product:**
- Two feature specs (host-mounts, terminal-ui) are designed and unbuilt. One refactor spec (internal-consolidation) is built in part. None is scheduled; each is dispatchable after validation.
- Agents and workflows are in use. Fleets are gone since [agents-and-workflows](shared/agents-and-workflows.md).

**Within cloud platform:**
- [latere-integration.md](cloud/latere-integration.md) is the umbrella; read it first.
- Axis A continues on the connection that exists: presence, then the metadata projection, then remote control.
- The hosted executor comes first of the two ways to run in the cloud, and both follow the core on the server ([places.md](shared/places.md#steps)). Its first end-to-end run waits on the issuer letting wallfacer's sign-in client mint a token for `api.latere.ai`.
- The hosted board is replaced by the core on the server ([places.md](shared/places.md)). Who runs a public server is open.

**Cross-track:**
- Sandbox runtime (scheduling, isolation, hardening) is the Latere platform's Environments capability. Wallfacer does not call it; a hosted agent session opens its own workload.
- The only hard cross-track dependency: the cloud integration track requires authentication (built).
