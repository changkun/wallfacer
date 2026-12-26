# Configuration

Wallfacer is configured through the Settings page, environment variables in `~/.wallfacer/.env`, CLI flags, and file-based overrides for system prompt templates. The `.env` file is created with a commented template on first run; edit it directly or through the Settings UI. The server re-reads it before each task run, so most changes take effect on the next task without a restart.

## Settings page

Open **Settings** from the menu at the bottom of the navigation or press `Cmd+,` (or `Ctrl+,`). A switch, a list or a number is saved as soon as it is changed; a number outside its range is refused beside its field. Only what was changed is sent, so an edit of `.env` made at the same time in another setting stays.

### Execution tab

- **Automation**: the same switches as in the board's Automation menu. See [Automation](automation.md).
- **Tasks at the same time** (1 or more): `WALLFACER_MAX_PARALLEL`. **Tests at the same time** (1 or more): `WALLFACER_MAX_TEST_PARALLEL`. A workspace can have numbers of its own.
- **Minutes between summaries** (0 to 120): how often a running task is summarized; 0 summarizes it only when it stops. `WALLFACER_OVERSIGHT_INTERVAL`.
- **Review**: how many critics look at a change, how many rounds they go, and how many tokens a review may use. See [Automation](automation.md).
- **System prompts**: opens the editor described under [System prompt templates](#system-prompt-templates).
- **Older tasks**: writes the titles or summaries that existing tasks lack, for as many tasks as chosen.

### Harness tab

**Default harness** is used by tasks and agents that name none (`WALLFACER_DEFAULT_SANDBOX`); not set, it is Claude Code. The harness of a task wins over that of its agent, and both win over the default. The place of the keys is described under [Where keys are kept](#where-keys-are-kept).

Below, each harness has a card. It says when the harness cannot be used and why. **Test** asks its agent a short question with the values in the card, before they are saved, and shows whether it answers. A test starts the same program as a task and leaves no card on the board. **Save** and **Discard** appear once something in the card is changed.

- **Claude Code**: sign-in token (`CLAUDE_CODE_OAUTH_TOKEN`), Anthropic API key (`ANTHROPIC_API_KEY`), address of the API, model, and model for titles, with a **Sign in with Claude** button. Without a token or a key it uses its own sign-in on this computer.
- **Codex**: OpenAI API key, address of the API, model, and model for titles, with a **Sign in with OpenAI** button.
- **Cursor**: `CURSOR_API_KEY`, or run `cursor-agent login` once outside Wallfacer.
- **OpenCode**: no key field; the `opencode` CLI manages provider credentials itself (`opencode auth login`).
- **Pi**: no key field; the `pi` CLI reads provider keys (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`) from the same environment.
- **Topos**: no key field; it uses the Anthropic API key.

A saved key is shown only in part. An empty key field keeps it; an empty model or address goes back to that of the harness. To remove a key, delete its line from `.env`.

The `WALLFACER_SANDBOX_*` variables below send implementation, testing, titles, summaries and commit messages to different harnesses.

Tasks run as host processes with the account's full permissions. Run Wallfacer only on trusted machines.

#### Organization connectors in Claude

Wallfacer runs the installed Claude CLI with its normal home and configuration.
For claude.ai organization connectors, open `claude` in a terminal, use `/login`
to sign in with the subscription account, and confirm the connections in `/mcp`.
Remove `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY`, and `ANTHROPIC_AUTH_TOKEN`
from the Wallfacer environment when choosing that login method. API keys and
tokens from `claude setup-token` do not grant connector discovery. Organization
tool restrictions still apply. See [Claude's connector authentication guide](https://code.claude.com/docs/en/mcp#use-mcp-servers-from-claudeai).

#### Ollama and OpenRouter

Select **OpenCode** as the task harness to use providers configured in the local
OpenCode CLI. For local models, configure the Ollama provider in OpenCode and
verify it there first; [Ollama's OpenCode setup](https://docs.ollama.com/integrations/opencode)
describes the connection. For OpenRouter, run `opencode auth login`, choose
OpenRouter, and select a provider model using
[OpenRouter's OpenCode setup](https://openrouter.ai/docs/cookbook/coding-agents/opencode-integration).
Use the configured default or enter its provider/model identifier on the task.
Wallfacer passes the model through to OpenCode.

#### Where keys are kept

In **Settings → Harness → Where keys are kept**, choose **Keyring of this
computer**. Wallfacer moves saved provider tokens into the operating system keyring
and leaves only `WALLFACER_SECRET_STORE=keyring` and a
`WALLFACER_SECRET_BUNDLE` reference in `.env`. Ordinary settings remain in the
file. This covers Claude, Anthropic gateway, OpenAI, Cursor, and OpenCode
credentials saved by Wallfacer. Native CLI sign-ins and server authentication
have their own storage.

Unlock the keyring before saving or starting agents. On Linux, a running Secret
Service and session bus are required. If a credential cannot be read, Wallfacer
reports an error and prevents agent launch. It does not fall back to plaintext.
Settings connection tests use temporary credentials without changing saved ones.

For headless deployments, configuration-file storage remains the default. To
move credentials back into the private `.env` file, explicitly select
**Settings file** while the keyring is available. Moving a
keyring-backed `.env` file to another machine also requires transferring or
recreating its credential bundle; the reference alone is insufficient.

### Appearance tab

- **Theme**: Light, Dark, or System (as the computer is). The menu at the bottom of the navigation has the same choice; it is stored at `wallfacer-theme` in browser storage.
- **Colors**: named palettes for the whole console, in both themes. `Graphite` (greys, black and white) is the default. `Paper` is a cream canvas with blue links, and `Amber`, `Rose` and `Copper` are named after the color of theirs. Stored at `wallfacer-palette`; the choice is per browser.
- **Send a message with**: the key that sends in a chat, Enter or `Cmd+Enter` (`Ctrl+Enter` outside macOS). `Shift+Enter` begins a new line, and so does Enter alone when it does not send. Stored at `wallfacer-chat-send-mode`.

### Notifications tab

What you are told while you look at something else. All switches are off at first and hold for all workspaces; [reminders](schedule.md#reminders) are set at their events.

- **Work needs you**: a task waits for you or has failed, accepted work cannot land, or somebody has [written about a task](workspaces.md#writing-about-a-task). You are not told of what [Automation](automation.md) does next by itself, such as a test or another try. Work that is ready to be accepted by itself, and a remote that does not answer, get ten minutes first.
- **A branch fails**: the checks on GitHub begin to fail on a branch that work lands on. This needs the [connection to GitHub](#github-tab). A branch is watched while something is going on in its workspace, and for two hours after work has landed.
- **Something is wrong in production**: a new error at one of the [sources](shipping.md#in-production) of a workspace, or an address that is down. A workspace with sources is watched also while you do not have it open.
- **Your day**: how many events you have today, what [waits for you](schedule.md#what-else-needs-you), what there is to decide and what has landed since yesterday. Choose the time and the days of the week. It comes once a day, up to four hours late if Wallfacer was not running, and not at all when there is nothing.

You are told of each thing once. Several that come together are one notification, and what was there before you switched it on is none.

**Where** says whether this browser may show notifications. While no page of Wallfacer may, macOS and Linux show them by themselves.

### GitHub tab

Connects your GitHub account. No other sign-in is needed for it.

1. Press **Connect**. The page shows a code.
2. Press **Open GitHub**, enter the code there and allow the app. It can be another device.
3. The page shows the name of your account. **Choose repositories** opens the page on GitHub where you give the app the repositories that it may reach.

**Disconnect** deletes the connection from this computer. The app stays allowed on GitHub until you remove it on the page that is offered then.

What Wallfacer does on GitHub carries your name, and it reaches only what both you and the app may reach. The connection is kept where the [API keys](#where-keys-are-kept) are, in the keyring or in the file `github.secret`. Agents do not get it.

**App on GitHub** is for a GitHub Enterprise Server, and for an app of your own. **Register an app** opens the form on GitHub with the permissions filled in. After you have saved it there:

1. Switch on **Enable Device Flow** in the settings of the app. Keep **Expire user authorization tokens** on.
2. Enter its **Client ID** here, and what follows `/apps/` in the address of the app as its name.
3. For a GitHub Enterprise Server, enter its address.

Another app needs a new connection. An app that was registered before Wallfacer could read issues has to be given **Issues: Read-only** under **Permissions & events** in its settings on GitHub, and GitHub asks whoever installed it to allow that. Everything else works without it.

[Shipping](shipping.md) describes what the connection is used for. A new task can also begin with [an issue](board.md#a-task-from-an-issue).

### Calendars tab

Connects the calendars whose events are on the [schedule](schedule.md). [Calendars](calendars.md) describes each way to do so.

### Recording tab

Who writes down what is said, when you [record a note](notes.md#recording) or [speak in place of typing](chat.md). It holds for all workspaces.

| Choice | What it means |
|---|---|
| **Nobody yet** | The first setting. A recording is kept and can be written down later. Fields have no microphone. |
| **This computer** | The program `whisper-cli` of [whisper.cpp](https://github.com/ggml-org/whisper.cpp) does it. Nothing of what is said leaves this computer. |
| **A service** | Each recording is sent to a service, with the title of the note and the names of its people, which it needs to write them correctly. The voices of others are then with that company. |

For **This computer**, install the program, on macOS with `brew install whisper.cpp`, and download a model: a file whose name begins with `ggml-`. [The page of the models](https://huggingface.co/ggerganov/whisper.cpp) has them. A larger one makes fewer mistakes and takes longer. The list shows the models in `~/.cache/whisper.cpp`, in `~/whisper.cpp/models` and beside the program; **Another file** takes one from elsewhere.

For **A service**, enter its address, the name of a model and your key. It can be OpenAI, Groq or any other with the same interface (`/v1/audio/transcriptions`), also one that you run yourself. The address begins with `https://`; with `http://` it can only be on this computer. The key is kept where the [API keys](#where-keys-are-kept) are and is not shown again. After a change of the address it has to be entered once more.

**Try it** records up to ten seconds and shows what was understood.

- **Language**: found out by itself. Choose one when all speak the same; short sentences are understood better then.
- **Keep the sound**: until it is written down, for 7 or 30 days, or until you delete it. It holds for what is recorded from then on.

### Backup tab

Saves your tasks, notes, chats and settings in one file, when you press **Back up now** and, with **Every day**, once a day. Both use the folder that you choose here. [Backup](backup.md) says what is in it and how to put it back.

### About tab

The version, the address of this server, the source and the license; and, as of now, how many agents run, the tasks of the workspace by status and the memory of the server. When starting agents keeps failing, it says so.

## System prompt templates

Built-in Go templates tell each agent what to do. There are nine. Settings → Execution → System prompts lists them by what they do:

| In Settings | File | Purpose |
|---|---|---|
| Refine a prompt | `task_prompt_refine.tmpl` | Turns a short prompt into a full description of the task |
| Write a title | `title.tmpl` | Names a task that was created without a title |
| Test a change | `test_verification.tmpl` | Checks the result of a task |
| Resolve conflicts | `conflict_resolution.tmpl` | What the agent of a task is told when its work conflicts with that of others, on a rebase or a merge |
| Write a commit message | `commit_message.tmpl` | Runs when the changes of a task are committed |
| Summarize a task | `oversight.tmpl` | Writes the summary of what the agent did |
| Plan | `spec.tmpl` | Tells the agent of the plan how to work with specs |
| Plan, without specs | `spec_system_empty.tmpl` | Added to the plan while the workspace has no specs |
| Plan, with specs | `spec_system_nonempty.tmpl` | Added to the plan once the workspace has specs |

A changed prompt is a file with that name in `~/.wallfacer/prompts/`, whether it was changed in Settings or written by hand. The editor (`/api/system-prompts`) shows which prompts are changed, and refuses one that is not a valid template. **Restore the original** deletes the file.

## CLI reference

### wallfacer run

Start the local task board server and open the web UI.

```
wallfacer run [flags]
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `ADDR` | `:8080` | Listen address |
| `-data` | `DATA_DIR` | `~/.wallfacer/data` | Task data directory |
| `-env-file` | `ENV_FILE` | `~/.wallfacer/.env` | Env file with credentials and runtime settings |
| `-no-browser` | | `false` | Skip auto-opening the browser |
| `-log-format` | `LOG_FORMAT` | `text` | Log output format: `text` or `json` |

Startup requires the `claude` binary on `PATH` (or `WALLFACER_HOST_CLAUDE_BINARY`); the server exits with an install hint otherwise.

### wallfacer status

Print the board of a workspace in the terminal.

```
wallfacer status [flags]
```

| Flag | Default | Description |
|---|---|---|
| `-addr` | `http://localhost:8080` | Server address |
| `-workspace` | the one opened last | Name or id of the workspace |
| `-watch` | `false` | Re-render every 2 seconds until Ctrl-C |
| `-json` | `false` | Print the tasks of the workspace as JSON, for scripts |

This command and `wallfacer spec` use colors in a terminal only. Set `NO_COLOR` to turn them off there as well.

### wallfacer backup

Save tasks, notes, chats and settings in one file. Wallfacer can run meanwhile. [Backup](backup.md) says what is in it.

```
wallfacer backup [flags] [file]
```

Without a name, or with that of a folder, the file is called `wallfacer-<computer>-<date>-<time>.zip`. It is readable only for you, and a file that is there already is not replaced.

| Flag | Default | Description |
|---|---|---|
| `-with-secrets` | `false` | Add keys, tokens and sign-ins, also those in the keyring |
| `-data` | `~/.wallfacer/data` | Task data directory, as for `wallfacer run` |
| `-env-file` | `~/.wallfacer/.env` | Env file, as for `wallfacer run` |

Exit codes: `0` saved, `1` not saved, `2` on a wrong flag.

### wallfacer restore

Put a backup in place of what is there, which is moved aside and not deleted. It refuses while Wallfacer runs.

```
wallfacer restore [flags] <file>
```

The flags `-data` and `-env-file` are those of `wallfacer backup`. Exit codes: `0` restored, `1` when nothing was changed, `2` on a wrong flag or without a file.

### wallfacer spec

Spec tooling for the [Plan](plan.md) workflow.

```
wallfacer spec new [flags] <path>
wallfacer spec validate [flags] [paths...]
```

`spec new` scaffolds a spec file with valid frontmatter. The path must be under a track directory, for example `specs/local/my-feature.md`. Flags: `-title` (default: title-cased filename), `-status` (default `vague`), `-effort` (default `medium`), `-author` (default: git `user.name`), `-force`.

`spec validate` checks the spec tree against the document model rules. Flags: `-specs-dir` (default `specs`), `-json`, `-warnings` (default `true`). Cross-spec checks (cycle detection, unique dispatch) always run across the full graph; positional paths only filter the output. A dependency is looked up in the tree that is checked, and an affected path in the folder that holds it. In the JSON report each entry of `results` has `path`, `severity`, `rule` and `message`. Exit codes: `0` clean, `1` on validation errors and on a file that cannot be parsed, `2` on a wrong flag, a path that names no spec file, or a tree that is missing or cannot be read.

### wallfacer doctor

Check prerequisites and configuration: config paths, the `.env` file, the credentials of Claude, Codex and Cursor, harness binaries with their versions, and git. `wallfacer env` is an alias.

```
wallfacer doctor
```

Output marks passing checks `[ok]`, issues `[!]`, and unconfigured optional items `[ ]`. Credential values are masked.

### wallfacer auth

Connect this computer to a [server](#wallfacer-web), or sign in at latere.ai.

```
wallfacer auth login --server <address>   # Connect this computer to a server
wallfacer auth login                      # Sign in at latere.ai
wallfacer auth logout                     # Undo both
wallfacer auth whoami                     # Print who you are there
```

Both ways to log in open a page in the browser, where you confirm a code. [Connecting to a server](plan.md#connecting-to-a-server) describes the first.

| Flag | Command | Description |
|---|---|---|
| `-server <address>` | `login` | Server to connect to, such as `https://wallfacer.example.com` |
| `-name` | `login -server` | What the server calls this computer. The default is its own name |
| `-server` | `logout` | Only disconnect from the server, and stay signed in at latere.ai |
| `-no-browser` | `login` | Print the address of the page and do not open it |
| `-env-file` | all | Env file of the Wallfacer that is connected, as for `wallfacer run` |
| `-org`, `-personal` | `login` at latere.ai | Sign in for an organization, or for none |
| `-auth-url`, `-client-id`, `-scopes` | `login` at latere.ai | Another service of the same kind (default `https://auth.latere.ai`), its client (default `wallfacer-cli`), and what to ask it for |

`whoami` asks the server whether the computer is still connected. The sign-in at latere.ai is shared with the `latere` command.

### wallfacer web

Start a server for several people. They sign in to it with an account that they already have, belong to organizations, and connect their computers, on each of which a Wallfacer of their own runs. [Comments on specs](plan.md#comments) go over the server, and it shows [what the others work on](workspaces.md#showing-it-to-others). It runs no tasks. How to set one up is in [Plan](plan.md#running-a-server).

```
wallfacer web [flags]
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `WALLFACERD_ADDR` | `:8080` | Listen address |

It reads its settings from the environment only, not from `~/.wallfacer/.env`:

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_DATABASE_URL` | | PostgreSQL database for people, organizations, computers and comments. Without it all of this is kept in memory and lost with a restart |
| `WALLFACER_DATABASE_POOL_URL` | | Address of a connection pooler in front of that database, if there is one |
| `WALLFACER_URL`, `WALLFACER_SIGNIN…` | | How people sign in, see [below](#signing-in). Without them the server only passes on the comments of people with an account at latere.ai, and its page says what to set |

Computers that are [signed in at latere.ai](plan.md#with-an-account-at-latereai) can connect too. These variables say which sign-ins the server accepts from them:

| Variable | Default | Description |
|---|---|---|
| `AUTH_AUDIENCE` | `AUTH_CLIENT_ID`, or `wallfacer` | Whom a sign-in has to be meant for. It has to be the value that the connecting Wallfacers use, which is `wallfacer` unless they set `AUTH_AUDIENCE` or `AUTH_CLIENT_ID` |
| `AUTH_URL` | `https://auth.latere.ai` | Service that signs people in |
| `AUTH_JWKS_URL` | derived from `AUTH_URL` | Address of the public keys of that service |
| `AUTH_ISSUER` | | Issuer a sign-in must come from; not checked when empty |

Put the server behind a proxy that adds HTTPS and lets WebSocket connections through. `/livez` and `/readyz` are for health checks. Run one process only: a second one does not get the comments that arrive at the first, nor the work of the computers that are connected there.

#### Signing in

People sign in to the server with an account they already have. Google and GitHub are known by name; any other service works that speaks OpenID Connect, such as Keycloak, Entra ID, Okta or latere.ai. Several can be on at once, and each gets a button.

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_URL` | | Address at which people open the server, such as `https://wallfacer.example.com`. The services send the browser back to it, and the links of invitations begin with it |
| `WALLFACER_SIGNIN` | | Services to sign in with, in the order of their buttons: `google`, `github`, or a word of your own in letters and digits, such as `company` |
| `WALLFACER_SIGNIN_<SERVICE>_CLIENT_ID` | | Client ID that the service gave you |
| `WALLFACER_SIGNIN_<SERVICE>_CLIENT_SECRET` | | Client secret, where the service gave one. Google and GitHub always do |
| `WALLFACER_SIGNIN_<SERVICE>_ISSUER` | that of Google, or `https://github.com` | Address of the service. It has to begin with `https://`. For GitHub, set it only to use a GitHub Enterprise Server |
| `WALLFACER_SIGNIN_<SERVICE>_NAME` | `Google`, `GitHub`, or the word itself | Name on the button |

For example:

```
WALLFACER_URL=https://wallfacer.example.com
WALLFACER_SIGNIN=google,github,company
WALLFACER_SIGNIN_GOOGLE_CLIENT_ID=…
WALLFACER_SIGNIN_GOOGLE_CLIENT_SECRET=…
WALLFACER_SIGNIN_GITHUB_CLIENT_ID=…
WALLFACER_SIGNIN_GITHUB_CLIENT_SECRET=…
WALLFACER_SIGNIN_COMPANY_ISSUER=https://login.example.com
WALLFACER_SIGNIN_COMPANY_CLIENT_ID=…
WALLFACER_SIGNIN_COMPANY_NAME=Example Inc.
```

The server does not start when one of these settings is missing or wrong, and says which one. It does not start either while the database in `WALLFACER_DATABASE_URL` cannot be used, because it would know nobody. An address without `https://` works, but others on the network can then take over a sign-in, so use one only to try the server out.

A sign-in asks for the name, the email address and the picture of a person, and for no access to anything they have there. The email address is shown to the members of their organizations and is not used to recognize them: whoever signs in with two services has two accounts, unless they add the second service under **Account → Ways to sign in**.

**Everybody whom a service lets in can sign in.** A new person gets an organization of their own and sees no other until somebody invites them. To let in fewer people, limit it at the service, as described below.

##### Register at Google

1. Open the [Google Cloud console](https://console.cloud.google.com/auth/clients), choose or create a project, and set up its consent screen when asked. **Internal** lets in the people of your Google Workspace only. **External** lets in every Google account once the app is published, and until then the test users that you list.
2. Under **Clients**, choose **Create client** and the type **Web application**.
3. Under **Authorized redirect URIs**, enter `<WALLFACER_URL>/signin/google/callback`, such as `https://wallfacer.example.com/signin/google/callback`.
4. Copy the client ID and the client secret into the settings.

Google accepts an address without `https://` only for `localhost`.

##### Register at GitHub

An OAuth app and a GitHub App both work. In your account or your organization, open **Settings → Developer settings**.

- **OAuth app**: choose **OAuth Apps → New OAuth app**. Enter the address of the server as **Homepage URL**, and `<WALLFACER_URL>/signin/github/callback` as **Authorization callback URL**. Every GitHub account can sign in.
- **GitHub App**: choose **GitHub Apps → New GitHub App**. Enter the address of the server as **Homepage URL**, and `<WALLFACER_URL>/signin/github/callback` as **Callback URL**. Turn off **Active** under **Webhook**, and give no permissions. **Only on this account** lets in the members of the organization that owns the app, **Any account** every GitHub account.

Then choose **Generate a new client secret**, and copy it and the client ID into the settings. A GitHub App also shows an App ID, which is another number and does not work here.

GitHub gives the email address only of people who show it on their profile. For the others it stays empty.

##### Register at another service

Create a client for a web application with the *authorization code* flow, and enter `<WALLFACER_URL>/signin/<service>/callback` as its redirect address, with the word from `WALLFACER_SIGNIN` in place of `<service>`. The issuer is the address below which the service has `/.well-known/openid-configuration`.

## Environment variables

Where a variable is read from depends on what it is for:

| Variables | Read from |
|---|---|
| Credentials, models and runtime knobs, and `WALLFACER_SERVER_API_KEY` | `~/.wallfacer/.env` only |
| `AUTH_…` and `WALLFACER_COORDINATION…` | The environment that Wallfacer is started in, and then the file |
| The other operational ones, and those of the [flags](#flags-as-environment-variables) | The environment only |

### Credentials and models

| Variable | Description |
|---|---|
| `CLAUDE_CODE_OAUTH_TOKEN` | Claude OAuth token from `claude setup-token`; takes precedence over the API key |
| `ANTHROPIC_API_KEY` | Anthropic API key; one Claude credential is required for tasks |
| `ANTHROPIC_AUTH_TOKEN` | Bearer token for a gateway proxy (read-only, managed externally) |
| `ANTHROPIC_BASE_URL` | Custom Anthropic-compatible endpoint |
| `CLAUDE_DEFAULT_MODEL` | Default model for Claude tasks |
| `CLAUDE_TITLE_MODEL` | Model for title generation; falls back to the default model |
| `CLAUDE_CODE_MODEL` | Model passed through to the Claude CLI for a specific run |
| `OPENAI_API_KEY` | OpenAI key for Codex; optional when `~/.codex/auth.json` exists |
| `OPENAI_BASE_URL` | Custom OpenAI-compatible endpoint |
| `CODEX_DEFAULT_MODEL` | Default model for Codex tasks |
| `CODEX_TITLE_MODEL` | Codex title model; falls back to `CODEX_DEFAULT_MODEL` |
| `CURSOR_API_KEY` | Headless credential for `cursor-agent` |
| `OPENCODE_SERVER_PASSWORD` | Reserved for a future OpenCode server-attach path |

### Runtime knobs

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_MAX_PARALLEL` | `1` | Concurrent running tasks. Defaults to 1 because the harness CLIs share state under `~/.claude` and `~/.codex`; set explicitly to opt into more |
| `WALLFACER_MAX_TEST_PARALLEL` | `2` | Concurrent test verification runs |
| `WALLFACER_MAX_AGENTS` | `8` | How many agents run at the same time in all workspaces together. Further ones wait, and [Automation](automation.md) starts no task while so many tasks and tests run. `0` is no limit |
| `WALLFACER_AGENT_NICE` | | Niceness applied to agent processes; negative disables |
| `WALLFACER_OVERSIGHT_INTERVAL` | `0` | Minutes between periodic oversight generation (0 = only at completion) |
| `WALLFACER_ARCHIVED_TASKS_PER_PAGE` | `20` | Has no effect; the board loads archived tasks as it is scrolled |
| `WALLFACER_REVIEW_FORKS` | `1` | Independent critic forks per Review verification run |
| `WALLFACER_REVIEW_ROUNDS` | `3` | Per-fork debate round cap |
| `WALLFACER_REVIEW_COST_CAP` | `50000` | Soft token budget per Review run. Tokens read from or written to the cache do not count |
| `WALLFACER_AGENT_SESSION_WINDOW_DAYS` | `30` | Default window for session cost analytics; 0 = all time. `WALLFACER_PLANNING_WINDOW_DAYS` is a deprecated alias |
| `WALLFACER_DEFAULT_SANDBOX` | `claude` | Default harness for all activities |
| `WALLFACER_SANDBOX_IMPLEMENTATION` | | Harness override for implementation |
| `WALLFACER_SANDBOX_TESTING` | | Harness override for test verification |
| `WALLFACER_SANDBOX_TITLE` | | Harness override for title generation |
| `WALLFACER_SANDBOX_OVERSIGHT` | | Harness override for oversight |
| `WALLFACER_SANDBOX_COMMIT_MESSAGE` | | Harness override for commit messages |
| `WALLFACER_HOST_CLAUDE_BINARY` | `$PATH` lookup | Explicit path to the `claude` binary; likewise `_CODEX_`, `_CURSOR_`, `_OPENCODE_`, `_PI_` variants |
| `WALLFACER_TERMINAL_ENABLED` | `true` | Integrated host terminal panel; set `false` to disable |
| `WALLFACER_NOTIFY_WAITING` | `false` | Tells you when work needs you; [Settings › Notifications](#notifications-tab) sets this and the next three |
| `WALLFACER_NOTIFY_FAILING` | `false` | Tells you when a branch begins to fail |
| `WALLFACER_NOTIFY_PRODUCTION` | `false` | Tells you of new errors in production, and when an address is down |
| `WALLFACER_NOTIFY_DAY` | | The time at which you are told of your day, and the days of the week with 0 for Sunday, as in `08:30 1,2,3,4,5`. Without days it is every day |
| `WALLFACER_GITHUB_CLIENT_ID` | | Client ID of the GitHub App to connect through; [Settings › GitHub](#github-tab) sets this and the next two |
| `WALLFACER_GITHUB_APP` | | The name of that app in the address of its page on GitHub |
| `WALLFACER_GITHUB_URL` | `https://github.com` | Address of a GitHub Enterprise Server |

### Operational

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_SERVER_API_KEY` | generated at `~/.wallfacer/server-api-key` | Require `Authorization: Bearer <key>` on API requests. A signed-in identity replaces the key for a client on the same machine only; a client on another host presents the key whether or not it is signed in. SSE endpoints accept `?token=`. Without a configured key, one is generated on the first start and the file path is logged; `wallfacer status` and the e2e scripts read it from there. The browser receives the key through the page only over a loopback connection, so a client on another host opens `http://<host>:<port>/?token=<key>` once |
| `WALLFACER_DRIFT_TESTER` | off | Experimental spec drift pipeline: on task completion, an assessment agent classifies the linked spec as complete or stale instead of completing it directly |
| `WALLFACER_TOMBSTONE_RETENTION_DAYS` | `7` | Days soft-deleted tasks remain restorable from the Trash |
| `WALLFACER_MAX_TURN_OUTPUT_BYTES` | `8388608` | Per-turn output budget; longer output is truncated (0 = unlimited) |
| `WALLFACER_CONTAINER_CB_THRESHOLD` | `5` | Consecutive agent launch failures before the circuit breaker opens |
| `WALLFACER_CONTAINER_CB_OPEN_SECONDS` | `30` | Seconds the circuit breaker stays open before probing |
| `WALLFACER_WORKTREE_GC_INTERVAL` | `24h` | Interval between worktree garbage collection runs (duration syntax, e.g. `6h`) |
| `WALLFACER_FLOWS_DIR` | `~/.wallfacer/flows` | Directory scanned for user flow descriptors; loaded at startup, merged with the built-ins, and reloaded when the directory changes |
| `WALLFACER_AGENTS_DIR` | `~/.wallfacer/agents` | Directory scanned for user agent descriptors; loaded and reloaded the same way |
| `WALLFACER_PROMPT_HISTORY_LIMIT` | | Cap on retained prompt revisions per task |
| `WALLFACER_RETRY_HISTORY_LIMIT` | | Cap on retained retry records per task |
| `WALLFACER_REFINE_SESSIONS_LIMIT` | | Cap on retained refine sessions per task |
| `WALLFACER_COORDINATION_URL` | | Address of a server that shares [comments on specs](plan.md#with-an-account-at-latereai) between people with an account at latere.ai, `wss://<host>/api/coordination/ws`. It is not needed on a computer that is connected with `wallfacer auth login --server`, and has no effect there |
| `WALLFACER_COORDINATION` | on | Set `0` to keep Wallfacer from connecting to a server until somebody turns comments on in Plan |

### Sign-in (OIDC)

`wallfacer run` offers no sign-in unless one of these variables or `WALLFACER_COORDINATION_URL` is set. `AUTH_URL=https://auth.latere.ai` is enough for an account at latere.ai: what is not set is filled in for its public client, which has no secret. The variables are `AUTH_URL`, `AUTH_CLIENT_ID`, `AUTH_CLIENT_SECRET`, `AUTH_REDIRECT_URL`, `AUTH_COOKIE_KEY` (auto-generated at `~/.wallfacer/cookie-key` for the public client), `AUTH_AUDIENCE` (whom a token for the API has to be made out to, by default the client ID), `AUTH_ISSUER`, and `AUTH_JWKS_URL`.

`AUTH_REDIRECT_URL` defaults to `http://localhost:<port>/callback` for the requested listen port. When that port is taken, for instance by another Wallfacer instance on the same machine, `wallfacer run` starts on a free port and the default callback URL no longer leads to it. Sign-in by browser redirect is off on such an instance: the server logs a warning at startup, `/login` and organization switching answer the error `redirect_sign_in_unavailable`, and the account menu shows the reason. Device-code sign-in from the account menu and `wallfacer auth login` work on any port. An explicitly set `AUTH_REDIRECT_URL` is used as given, whatever port the server is on.

### Flags as environment variables

`LOG_FORMAT`, `ADDR`, `DATA_DIR`, and `ENV_FILE` mirror the `wallfacer run` flags of the same names.

## Files and locations

| Path | Contents |
|---|---|
| `~/.wallfacer/.env` | Credentials and runtime settings |
| `~/.wallfacer/data/` | Task board state and events, and the [notes](notes.md) |
| `~/.wallfacer/workspaces.json` | Workspace definitions |
| `~/.wallfacer/worktrees/` | Per-task git worktrees |
| `~/.wallfacer/prompts/` | System prompt template overrides |
| `~/.wallfacer/agent-sessions/` | Chat and Plan session history |
| `~/.wallfacer/github.secret` | The connection to GitHub, unless it is in the keyring |
| `~/.wallfacer/server.json` | The server that this computer is connected to, and as whom |
| `~/.wallfacer/server.secret` | The token for that server, unless it is in the keyring |
| `~/.wallfacer/calendars/` | Your events, what is planned for them, and what was read from connected calendars |
| `~/.wallfacer/calendar-….secret` | The addresses of calendars and connections to Google, unless they are in the keyring |
| `~/.wallfacer/recording.json` | Who writes down what is said, and how long sound is kept |
| `~/.wallfacer/speech-service.secret` | The service that writes it down, with its key, unless it is in the keyring |
| `~/.wallfacer/backup.json` | The folder for [backups](backup.md), and how the last ones went |
| `~/.wallfacer/before-restore-…/` | What a restored backup has replaced. You can delete it |
| `~/.wallfacer/server.lock` | Keeps a backup from being restored while Wallfacer runs |
| `~/.wallfacer/cookie-key` | Session cookie encryption key |
| `~/.wallfacer/tmp/` | Scratch space |
| `<UserConfigDir>/latere/token.json` | latere.ai sign-in token, shared with the `latere` CLI |

## Keyboard shortcuts

Press `?` for this list. Keys without `Cmd` or `Ctrl` do nothing while you write in a field or while a dialog is open.

### Everywhere

| Key | Action |
|---|---|
| `Cmd+K` / `Ctrl+K` | Search and run commands |
| `Cmd+,` / `Ctrl+,` | Settings |
| `` Ctrl+` `` | Open or close the terminal |
| `?` | The list of keys |
| `n` | New task |
| `e` | Open or close the files |
| `p` | Switch between Board and Plan |
| `c` | Open or close the chat |
| `Escape` | Close what is on top |

### In the search

| Key | Action |
|---|---|
| Up, down | Choose a row |
| `Enter` | Open the row |
| Left, right | Change the type, when the cursor is at that end of the text |
| `Alt+Enter` | The other actions of the row |

### On the board

| Key | Action |
|---|---|
| `/` | Filter the tasks |
| `Cmd+S` / `Ctrl+S` | Save the open file |

### On a card with the focus

| Key | Action |
|---|---|
| `Enter` | Open the task |
| Arrow keys | Go to the next card |
| `s` | Start |
| `d` | Mark as done |
| `r` | Resume or retry |
| `t` | Test |
| `p` | Plan |

### In Plan

| Key | Action |
|---|---|
| `d` | Dispatch the open spec |
| `b` | Break the open spec down |

### While writing

| Key | Action |
|---|---|
| `Cmd+Enter` / `Ctrl+Enter` | Save or send |
| `Cmd+B` / `Ctrl+B` | Bold |
| `Cmd+I` / `Ctrl+I` | Italic |
| `Cmd+Shift+X` / `Ctrl+Shift+X` | Strikethrough |
| `Cmd+E` / `Ctrl+E` | Code |
| `Cmd+Shift+U` / `Ctrl+Shift+U` | Link |
| `Cmd+Shift+7` / `Ctrl+Shift+7` | Numbered list |
| `Cmd+Shift+8` / `Ctrl+Shift+8` | Bullets |
| `Cmd+Shift+9` / `Ctrl+Shift+9` | Quote |
| `Tab`, `Shift+Tab` | At the start of a list item: put it below the one before it, or back |

## See also

- [Getting Started](getting-started.md): installation and first run
- [Concepts](concepts.md): the mental model and primitives
- [Automation](automation.md): toggles, retries, and guard rails
- [Agents and fleets](agent-graph.md): your own agents and fleets, and the harness of each
- [Workspaces](workspaces.md): folder sets and per-workspace settings
- [Architecture](../internals/architecture.md): internals for contributors
