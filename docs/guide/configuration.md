# Configuration

Neutron is configured through the Settings page, environment variables in `~/.neutron/.env`, CLI flags, and file-based overrides for system prompt templates. The `.env` file is created with a commented template on first run; edit it directly or through the Settings UI. The server re-reads it before each task run, so most changes take effect on the next task without a restart.

## Settings page

Open **Settings** from the menu at the bottom of the navigation or press `Cmd+,` (or `Ctrl+,`). The pages are listed at the side; in a narrow window a list to choose from has them. A switch, a list or a number is saved as soon as it is changed; a number outside its range is refused beside its field. Only what was changed is sent, so an edit of `.env` made at the same time in another setting stays.

### Execution

- **Automation**: the same switches as in the board's Automation menu. See [Automation](automation.md).
- **Parallel tasks per workspace** (1 or more): `NEUTRON_MAX_PARALLEL`. **Parallel tests per workspace** (1 or more), which are counted separately: `NEUTRON_MAX_TEST_PARALLEL`. As many commands of [hooks](workspaces.md#hooks) run at the same time. A workspace can have numbers of its own, in [its settings](workspaces.md#changing-one).
- **Minutes between summaries** (0 to 120): how often a running task is summarized; 0 summarizes it only when it stops. `NEUTRON_OVERSIGHT_INTERVAL`.
- **System prompts**: opens the editor described under [System prompt templates](#system-prompt-templates).
- **Prevent sleep**: the computer does not go to sleep by itself while Neutron runs, so that agents work on while you are away. The screen can still turn off. A laptop that you close still sleeps, and so does a computer that you put to sleep yourself. It is on unless you switch it off; `NEUTRON_KEEP_AWAKE`. On Linux it needs GNOME or systemd, and outside GNOME the system can ask for your password when you put the computer to sleep yourself.
- **Review**: how many critics look at a change, how many rounds they go at most, and how many tokens a review may use. See [How a review works](automation.md#how-a-review-works).
- **Older tasks**: writes the titles or summaries that existing tasks lack, for as many tasks as chosen.

### Models

Which models your agents use, and the accounts that have them.

- **Default model**: used for tasks, chats and agents without a model of their own. If not set, Neutron uses the default model of the first connected account on the page.
- **Model for tests**: tests the changes of a task. If not set, it is the model of the task.
- **Model for titles and summaries**: also writes commit messages. If not set, it is the small model of the account that the default model belongs to: Haiku for Claude, GPT-6 Luna for OpenAI. For Cursor and other providers, and for an account with its own base URL, it is the default model.

An agent with a model of its own always uses it. Otherwise the model of the task or chat counts, and then the one here.

The list of models has the usual ones of each account. The model of an account can also be entered by its name, which is sent as you write it.

#### Accounts

Each account has a card. The word at the right of its name says whether your agents can use it:

| Word | What it means |
|---|---|
| **Connected** | The last test worked, or you are signed in and no test has failed since |
| **Not working** | The last test failed; the card shows the reason |
| **Not tested** | There is a key or a sign-in of a program, and it has not been tested yet |
| **Not connected** | Nobody is signed in and there is no key |
| **Not installed** | The program that runs the models is not on this computer |

While you sign in or a test runs, it says so there as well. Below it is what the agents use, such as who is signed in, and when that was last tested.

**Test** asks an agent a short question and shows whether it answers. It runs like a task and leaves no card on the board. After you have signed in or saved a key, the test runs by itself. The result is kept until Neutron ends, or until the settings or the sign-in of the account change.

Keys and the base URL are under **Use an API key instead**. **Save** and **Discard** appear once something is changed, and **Test** then uses what you have entered, before it is saved.

| Account | Sign in | In place of that |
|---|---|---|
| **Claude** | **Sign in with Claude**, or `claude auth login` in a terminal | An API key, or a token from `claude setup-token`; the API base URL |
| **OpenAI** | **Sign in with OpenAI**, or `codex login` in a terminal | An API key; the API base URL |
| **Cursor** | `cursor-agent login` in a terminal | An API key |
| **Other providers** | In a terminal; see [below](#other-providers) | |

**Sign in with Claude** and **Sign in with OpenAI** start Claude Code or Codex, which opens the page of the provider in the browser of this computer. The program keeps the sign-in and renews it, so it is the same one that you have in a terminal. If no page opens, run the command that the card shows.

If there is more than one way to get in, the first of these counts:

1. the token of the card,
2. the API key of the card,
3. the sign-in of the program, or a command that prints a key in its own settings (`apiKeyHelper` of Claude Code),
4. a key in the environment of the terminal where Neutron was started, such as `ANTHROPIC_API_KEY`.

With the base URL of another server, only a key counts. Signing in to Claude takes the place of a saved token. A saved API key stays, and **Remove** beside it takes it away.

A saved key is shown only in part. An empty key field keeps it; an empty base URL goes back to that of the provider.

Neutron runs the models of an account through a program on this computer, such as Claude Code for those of Claude. The card says how to install one that is missing. Once it is there, press **Check again**; a restart is not needed. When Claude is at its usage limit and the account of OpenAI is ready, that one takes over the work, and the task says so.

Agents run with all the permissions of your user account. Run Neutron only on machines you trust.

#### Other providers

Models of other providers, and those that run on this computer, are used through OpenCode or Pi. Both keep their own sign-ins and settings, so set the provider up there first and try it in a terminal.

- **A provider such as Google, xAI or OpenRouter**: run `opencode auth login`, or `/login` in `pi`, and choose it. OpenRouter [describes its setup for OpenCode](https://openrouter.ai/docs/cookbook/coding-agents/opencode-integration).
- **Models on this computer**: set up Ollama as a provider, as [Ollama describes for OpenCode](https://docs.ollama.com/integrations/opencode).

Then press the logo wherever you choose a model, open **Other providers** and enter the model as `provider/model`, for example `ollama/qwen3-coder`. If both programs are installed, OpenCode is used.

#### Connectors of an organization in Claude

Connectors that your organization has set up at claude.ai are there only with a sign-in of Claude Code. Sign in under **Models** with the account of your subscription, remove a saved token or key there, and check the connections with `/mcp` in `claude`. API keys and tokens from `claude setup-token` do not give access to connectors. The restrictions that your organization has set for tools still hold. See [Claude's guide to connectors](https://code.claude.com/docs/en/mcp#use-mcp-servers-from-claudeai).

#### Key storage

**Key storage** offers the settings file, which is the first setting, and the **System keyring**. A change moves the saved keys and tokens. With the keyring, `.env` keeps only `NEUTRON_SECRET_STORE=keyring` and a reference in `NEUTRON_SECRET_BUNDLE`; the other settings stay in the file. The sign-ins that programs keep themselves, and the sign-in to a server, are stored elsewhere.

The keyring has to be unlocked when you save a key and whenever an agent starts. On Linux it needs a running Secret Service and a session bus. If a key cannot be read, no agent starts and the reason is shown; Neutron does not fall back to the file.

To move the keys back into `.env`, choose **Settings file** while the keyring can be opened. An `.env` file whose keys are in a keyring is not enough to set up another computer: enter the keys there again.

### Appearance

- **Theme**: Light, Dark, or System (as the computer is). The menu at the bottom of the navigation has the same choice; it is stored at `wallfacer-theme` in browser storage.
- **Colors**: named palettes for the whole console, in both themes. `Graphite`, the default, has greys only. `Midnight` has a dark blue sidebar and `Wine` a dark red one. Stored at `wallfacer-palette`; the choice is per browser.
- **Send chat messages with**: the key that sends in a chat, Enter or `Cmd+Enter` (`Ctrl+Enter` outside macOS). `Shift+Enter` begins a new line, and so does Enter alone when it does not send. Stored at `wallfacer-chat-send-mode`.

### Notifications

Where you get notifications while you look at something else, and what about. Under **Delivery** there is:

- **This browser**: press **Allow…** and then allow them in the question of the browser. If it says **Blocked**, the browser refuses them for this address, and only you can change that there: with the icon beside the address, or in Safari in its settings, under **Websites**. A press on a notification opens what it is about. You do not get one while you look at that very page, and one is enough for several tabs. If you have not been asked yet, the first message in the page has a button **Allow** too.
- **Slack**: for when you are [away from the computer](#slack-while-you-are-away).
- **This computer**: only on Linux with the program `notify-send`, which shows them when no browser does. On macOS and Windows a notification that no browser shows waits for the next page that you open, for up to an hour.

If the browser may show them and none appears, look at the notification settings of the operating system: it can block the browser as a whole.

The switches under **Notify me about** are off at first and hold for all workspaces; [reminders](schedule.md#reminders) are set at their events.

- **Tasks waiting for you**: a task waits for you or has failed, accepted work cannot be merged, or somebody has [written about a task](team.md#writing-about-a-task) or asks you to take one. You are not told of what [Automation](automation.md) does next by itself, such as a test or another try. Work that is ready to be accepted by itself, and a remote that does not answer, get ten minutes first.
- **Failing checks on GitHub**: checks begin to fail on a branch that work is merged into. This needs the [connection to GitHub](#github). A branch is watched while something is going on in its workspace, and for two hours after a merge.
- **Errors and outages in production**: a new error at one of the [sources](shipping.md#in-production) of a workspace, or an address that is down. A workspace with sources is watched also while you do not have it open.
- **Daily summary**: how many events you have today, what [waits for you](schedule.md#what-waits-for-you), what there is to decide and what was merged since yesterday. Choose the time and the days of the week. It comes once a day, up to four hours late if Neutron was not running, and not at all when there is nothing.

You are told of each thing once. Several that come together are one notification, and what was there before you switched it on is none.

#### Slack, while you are away

Slack brings a notification to your phone when you are not at the computer. It gets one when nobody has used Neutron for two minutes, and none that you have seen here: once you use the page again, what waits is not sent. Notifications that come together are one message.

1. Press **Connect…** and **Create Slack app**, choose your Slack there and press **Create**. The app belongs to you, and the only thing it can do is write to the place that you choose.
2. In the app, open **Incoming Webhooks** and switch on **Activate Incoming Webhooks**, if it is off. Press **Add New Webhook to Workspace**, choose your own name and press **Allow**. An administrator of your Slack may have to approve the app.
3. Copy the address under **Webhook URLs for Your Workspace**, enter it here and press **Connect**. A first message arrives at once.

Slack then has the title and the text of each notification, such as the title of a task, of an event or of an error. When a [phone](other-devices.md#links-in-slack) is connected, it also has a link to the page. It gets nothing before you connect it, and never code or the answer of an agent. In a channel, everybody there reads it. If a message in Slack does not reach your phone, look at the notification settings of Slack.

The address is a secret, because whoever has it can write to that place. It is kept where the [API keys](#key-storage) are, in the keyring or in the file `slack.secret`. **Disconnect** deletes it from this computer; the app stays in Slack until you delete it there. If Slack no longer takes the messages, for example because the app was removed, you are told here, and the page says **Expired**.

### Analytics

What the open workspace spent, and how long its tasks took. This page is about one workspace; the others hold for all. See [Oversight and Analytics](oversight.md#the-workspace).

### GitHub

Connects your GitHub account through a GitHub app of your own, which you create once.

1. Under **GitHub app**, press **Create a GitHub app with device flow**. It opens the form on GitHub with the permissions filled in. Switch on **Enable Device Flow** there, keep **Expire user authorization tokens** on, and create the app.
2. Enter the **Client ID** of the app, and what follows `/apps/` in its address as its name. For a GitHub Enterprise Server, enter its address too. Press **Save**.

Then connect your account:

1. Press **Connect**. The page shows a code.
2. Press **Open GitHub**, enter the code there and allow the app. It can be another device.
3. The page shows the name of your account. **Choose repositories** opens the page on GitHub where you give the app the repositories that it may reach.

**Disconnect** deletes the connection from this computer. The app stays allowed on GitHub until you remove it on the page that is offered then.

What Neutron does on GitHub carries your name, and it reaches only what both you and the app may reach. The connection is kept where the [API keys](#key-storage) are, in the keyring or in the file `github.secret`. Agents do not get it.

Another app needs a new connection. An app that was registered before Neutron could read issues has to be given **Issues: Read-only** under **Permissions & events** in its settings on GitHub, and GitHub asks whoever installed it to allow that. Everything else works without it.

[Shipping](shipping.md) describes what the connection is used for. A new task can also begin with [an issue](board.md#a-task-from-an-issue).

### Linear

Connects your account in Linear, so that a new task can begin with [an issue](board.md#a-task-from-an-issue) of your teams.

1. Press **Create a key with read and write access**. It opens the page of your account in Linear where you create a personal key. With a key that only reads, issues are listed and stay open when the work is merged.
2. Enter the key and press **Connect**. Neutron tries the key at once and shows whose it is.

Neutron sees the issues that you see, and what it closes carries your name. The key is kept where the [API keys](#key-storage) are, in the keyring or in the file `linear.secret`, and is not shown again. Agents do not get it. A person has one key here, so the issues are those of one workspace of Linear.

**Disconnect** deletes the key from this computer. It stays valid in Linear until you remove it there.

The issues of all your teams are offered at first. **Linear teams** in the [settings of a workspace](workspaces.md#changing-one) chooses some of them.

### Calendars

Connects the calendars whose events are on the [schedule](schedule.md). [Calendars](calendars.md) describes each way to do so.

### Organizations

The organizations that this computer has joined, each with its server and as whom, and what is wrong when it is not connected. A team shares its [board](team.md), its [rules](rules.md) and [comments on specs](comments.md#in-a-team) there.

- **Join** takes the address of a server. [Connecting to a server](plan.md#connecting-to-a-server) has the steps.
- **Leave** disconnects this computer from one. You are still a member, and your workspaces stay.
- **Sync boards, rules and comments** is on by default. While it is off, nothing is sent to any of them.

If Neutron was started with [`NEUTRON_COORDINATION_URL`](#operational) and has joined no organization, the switch is called **Share comments on specs**.

### Recording

How speech is transcribed when you [record a note](notes.md#recording) or [dictate a message](chat.md). The settings apply to all workspaces.

**Transcription** says who does it:

| Choice | What it means |
|---|---|
| **Off** | The default. Recordings are kept and can be transcribed later. Fields have no microphone. |
| **This computer** | The program `whisper-cli` of [whisper.cpp](https://github.com/ggml-org/whisper.cpp) transcribes. Nothing leaves this computer. |
| **Transcription service** | Each recording is sent to a service, with the title of the note and the names of its people, which it needs to write them correctly. The voices of others are then with that company. |

For **This computer**, install the program, on macOS with `brew install whisper.cpp`, and download a model: a file whose name begins with `ggml-`. [The page of the models](https://huggingface.co/ggerganov/whisper.cpp) has them. A larger one makes fewer mistakes and takes longer. The list shows the models in `~/.cache/whisper.cpp`, in `~/whisper.cpp/models` and beside the program; **Other file…** takes one from elsewhere.

For **Transcription service**, enter its address, the name of a model and your key. It can be OpenAI, Groq or any other with the same interface (`/v1/audio/transcriptions`), also one that you run yourself. The address begins with `https://`; with `http://` it can only be on this computer. The key is kept where the [API keys](#key-storage) are and is not shown again. After a change of the address it has to be entered once more.

**Record** beside **Test** records up to 10 seconds and shows the transcription.

- **Language**: detected automatically. Choose one if everybody speaks the same language; short sentences are recognized better then.
- **Keep recordings**: until transcribed, for 7 or 30 days, or until deleted. A change applies to new recordings. Recordings without a transcript are always kept.

### Storage

What the working copy of each task takes, the largest first. A press on a row opens the task. **Free space** deletes the files of the copy; its changes are kept, and the files come back when the task goes on. This is done by itself after 7 days without use. See [The working copy of a task](workspaces.md#the-working-copy-of-a-task).

### Backup

Saves your tasks, notes, chats and settings in one file, when you press **Back up now** and, with **Daily backup**, once a day. Both use the folder that you choose here. [Backup](backup.md) says what is in it and how to put it back.

### About

The version, the address of this server, the source and the license; and, as of now, how many agents run, the tasks of the workspace by status and the memory of the server. When starting agents keeps failing, it says so.

When there is a newer version, the page names it, with a link to what is new and the command that installs it. The menu at the bottom of the navigation then has a dot and the row **Update to** with the version, which opens this page. Stop Neutron, run the command, and start Neutron again. On Windows, and when you have given the program a name of your own, there is only the link: download the new version from that page and put it in the place of the old one.

- **Check for updates daily**: Neutron asks GitHub when it starts and then once a day which version is the newest. It sends nothing about you, your computer or the version that you have. While this is off, it does not ask, and no newer version is shown. It is on unless you switch it off; `NEUTRON_LOOK_FOR_UPDATES`. A development build never asks.

## System prompt templates

Built-in Go templates tell each agent what to do. There are eight. Settings → Execution → System prompts lists them by what they do:

| In Settings | File | Purpose |
|---|---|---|
| Refine a prompt | `task_prompt_refine.tmpl` | Turns a short prompt into a full description of the task |
| Write a title | `title.tmpl` | Names a task that was created without a title |
| Test a change | `test_verification.tmpl` | Checks the result of a task |
| Resolve conflicts | `conflict_resolution.tmpl` | What the agent of a task is told when its work conflicts with that of others, on a rebase or a merge |
| Write a commit message | `commit_message.tmpl` | Runs when the changes of a task are committed |
| Summarize a task | `oversight.tmpl` | Writes the summary of what the agent did |
| Plan, without specs | `spec_system_empty.tmpl` | Added to the plan while the workspace has no specs |
| Plan, with specs | `spec_system_nonempty.tmpl` | Added to the plan once the workspace has specs |

A changed prompt is a file with that name in `~/.neutron/prompts/`, whether it was changed in Settings or written by hand. The editor (`/api/system-prompts`) shows which prompts are changed, and refuses one that is not a valid template. **Reset to default** deletes the file.

## CLI reference

### neutron run

Start the local task board server and open the web UI.

```
neutron run [flags]
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `ADDR` | `:8080` | Listen address |
| `-home` | `NEUTRON_HOME` | `~/.neutron` | Folder for everything that Neutron keeps |
| `-data` | `DATA_DIR` | `data` in that folder | Folder of the tasks and notes only |
| `-env-file` | `ENV_FILE` | `.env` in that folder | Env file with credentials and runtime settings |
| `-no-browser` | | `false` | Skip auto-opening the browser |
| `-log-format` | `LOG_FORMAT` | `text` | Log output format: `text` or `json` |
| `-log-level` | `LOG_LEVEL` | `info` | Least that is logged: `debug`, `info`, `warn` or `error`. `debug` includes every request to the server |

Once it runs, it prints its address: `Neutron is running at http://localhost:8080`. If that port is in use, it takes another one.

It starts without an account too. Agents can work once one is ready; see [Models](#models).

Ctrl-C ends Neutron and the agents that work at that moment, and so does closing the terminal. A task that was under way waits for you after the next start. To let Neutron run without its terminal, start it with `nohup neutron run &`.

`:8080` listens on all addresses of the computer, so that [other devices](other-devices.md) in the same network can reach it. Tasks, files and settings open only with the key of the server or with a device that you let in. The empty page of the console and [`/metrics`](oversight.md#from-another-program) need no key. With `-addr 127.0.0.1:8080` only this computer reaches the server.

#### A second Neutron

One Neutron has a folder. When it runs already, `neutron run` starts no second one: it opens the first in the browser, says where it is, and ends. If the first is just being stopped, it waits up to 15 seconds and then starts.

To try something without touching your work, start another one with a folder of its own:

```
neutron run -home /tmp/try
```

It begins empty: no workspaces, tasks, chats, keys or connections of the first. A sign-in to Claude or OpenAI on this computer counts for both. When the port `8080` is taken, it listens on a free one and opens that in the browser. To be rid of it, stop it and delete the folder. Keys that you have entered there can be in the keyring of the system; remove them in its settings before.

Both can run at the same time. Work on a repository in one of them only: each starts its agents without knowing of the other's.

`-home` moves everything, also when `DATA_DIR` or `ENV_FILE` are set. `-data` alone moves the tasks and notes. Workspaces, chats and settings are then still shared. Do not run two at the same time that differ only in `-data`: each would work on the chats of the other.

### neutron status

Print the board of a workspace in the terminal.

```
neutron status [flags]
```

| Flag | Default | Description |
|---|---|---|
| `-addr` | `http://localhost:8080` | Server address |
| `-home` | `~/.neutron` | Folder of the Neutron that is asked, as for `neutron run` |
| `-workspace` | the one opened last | Name or id of the workspace |
| `-watch` | `false` | Re-render every 2 seconds until Ctrl-C |
| `-json` | `false` | Print the tasks of the workspace as JSON, for scripts |

This command and `neutron spec` use colors in a terminal only. Set `NO_COLOR` to turn them off there as well.

### neutron backup

Save tasks, notes, chats and settings in one file. Neutron can run meanwhile. [Backup](backup.md) says what is in it.

```
neutron backup [flags] [file]
```

Without a name, or with that of a folder, the file is called `neutron-<computer>-<date>-<time>.zip`. It is readable only for you, and a file that is there already is not replaced.

| Flag | Default | Description |
|---|---|---|
| `-with-secrets` | `false` | Add keys, tokens and sign-ins, also those in the keyring |
| `-home`, `-data`, `-env-file` | `~/.neutron` | Where the things are, as for `neutron run` |

Exit codes: `0` saved, `1` not saved, `2` on a wrong flag.

### neutron restore

Put a backup in place of what is there, which is moved aside and not deleted. It refuses while Neutron runs.

```
neutron restore [flags] <file>
```

The flags `-home`, `-data` and `-env-file` are those of `neutron backup`. Exit codes: `0` restored, `1` when nothing was changed, `2` on a wrong flag or without a file.

### neutron spec

Spec tooling for the [Plan](plan.md) workflow. Both commands work on the specs of the folder they run in, [wherever these are](plan.md#where-specs-are). On a computer without the app, such as one that runs checks, that is `specs/`.

```
neutron spec new [flags] <path>
neutron spec validate [flags] [paths...]
```

`spec new` scaffolds a spec file with valid frontmatter. The path must be under a track directory, for example `specs/default/my-feature.md`. Flags: `-title` (default: title-cased filename), `-status` (default `vague`), `-effort` (default `medium`), `-author` (default: git `user.name`), `-force`.

`spec validate` checks the spec tree against the document model rules. Flags: `-specs-dir` (a directory with specs, instead of those of the folder), `-json`, `-warnings` (default `true`). Cross-spec checks (cycle detection, unique dispatch) always run across the full graph; positional paths only filter the output. A dependency is looked up in the tree that is checked, and an affected path in the folder that holds it. In the JSON report each entry of `results` has `path`, `severity`, `rule` and `message`. Exit codes: `0` clean, `1` on validation errors and on a file that cannot be parsed, `2` on a wrong flag, a path that names no spec file, or a tree that is missing or cannot be read.

### neutron doctor

Check whether agents can work here: the folders, the `.env` file, each account with the program that runs its models and its version, the chosen models, and git. `neutron env` is an alias.

```
neutron doctor [flags]
```

A line with `[ok]` is in order, one with `[!]` has to be repaired, and one with `[ ]` is missing but not needed. One account is enough, so only the one that agents use when nobody chooses can be marked with `[!]`. Keys are shown only in part.

### neutron auth

Connect this computer to a [server](#neutron-web), or sign in at latere.ai.

```
neutron auth login --server <address>    # Join an organization at a server
neutron auth login                       # Sign in at latere.ai
neutron auth logout --server <address>   # Leave the organizations at this server
neutron auth logout                      # Leave all of them, and sign out at latere.ai
neutron auth whoami                      # Print who you are there
```

Both ways to log in open a page in the browser, where you confirm a code. The first can be repeated for [several organizations](team.md#several-organizations), and the [Settings › Organizations](#organizations) of the settings does the same without a terminal.

| Flag | Command | Description |
|---|---|---|
| `-server <address>` | `login` | Server to connect to, such as `https://neutron.example.com` |
| `-name` | `login -server` | What the server calls this computer. The default is its own name |
| `-server <address>` | `logout` | Leave only the organizations at this server, and stay signed in at latere.ai |
| `-no-browser` | `login` | Print the address of the page and do not open it |
| `-home`, `-env-file` | all | Folder and env file of the Neutron that is connected, as for `neutron run` |
| `-org`, `-personal` | `login` at latere.ai | Sign in for an organization, or for none |
| `-auth-url`, `-client-id`, `-scopes` | `login` at latere.ai | Another service of the same kind (default `https://auth.latere.ai`), its client (default `wallfacer-cli`), and what to ask it for |

`whoami` asks each server whether the computer is still connected. The sign-in at latere.ai is shared with the `latere` command.

### neutron web

Start a server for several people. They sign in to it with an account that they already have, belong to organizations, and connect their computers, on each of which a Neutron of their own runs. [Comments on specs](comments.md#in-a-team) go over the server, and it keeps the [boards that a team shares](team.md). It runs no tasks. How to set one up is in [Plan](plan.md#running-a-server).

```
neutron web [flags]
neutron web backup [file]
neutron web restore <file>
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `NEUTRON_WEB_ADDR` | `:8080` | Listen address |

It reads its settings from the environment only, not from `~/.neutron/.env`:

| Variable | Default | Description |
|---|---|---|
| `NEUTRON_DATABASE_URL` | | PostgreSQL database for people, organizations, computers, boards and comments. Without it all of this is kept in memory and lost with a restart |
| `NEUTRON_DATABASE_POOL_URL` | | Address of a connection pooler in front of that database, if there is one. `NEUTRON_DATABASE_URL` stays the address of the database itself |
| `NEUTRON_BACKUP_DIR` | | Folder for a [backup each day](#backup-of-a-server) |
| `NEUTRON_URL`, `NEUTRON_SIGNIN…` | | How people sign in, see [below](#signing-in). Without them the server only passes on the comments of people with an account at latere.ai, and its page says what to set |

Computers that are [signed in at latere.ai](plan.md#with-an-account-at-latereai) can connect too. These variables say which sign-ins the server accepts from them:

| Variable | Default | Description |
|---|---|---|
| `AUTH_AUDIENCE` | `AUTH_CLIENT_ID`, or `wallfacer` | Whom a sign-in has to be meant for. It has to be the value that the connecting Neutrons use, which is `wallfacer` unless they set `AUTH_AUDIENCE` or `AUTH_CLIENT_ID` |
| `AUTH_URL` | `https://auth.latere.ai` | Service that signs people in |
| `AUTH_JWKS_URL` | derived from `AUTH_URL` | Address of the public keys of that service |
| `AUTH_ISSUER` | | Issuer a sign-in must come from; not checked when empty |

Put the server behind a proxy that adds HTTPS and lets WebSocket connections through.

#### A second process that stands by

`neutron web` can run twice with the same `NEUTRON_DATABASE_URL` and the same settings, for example on two computers. One serves. The other stands by, and takes over within about a second when the first is stopped, crashes or loses its connection to the database. When the computer of the first is gone without a word, it takes 20 seconds, and with PostgreSQL 13 or older much longer. The connected computers and open pages connect again by themselves.

| Address | The one that serves | One that stands by |
|---|---|---|
| `/readyz` | 200 | 503, with the reason |
| `/livez` | 200 | 200 |
| All others | as usual | 503 |

Have your proxy send requests to where `/readyz` answers 200. Whether a process has to be started again is what `/livez` tells.

The process that was started last serves. To update the server, start the new version, wait until its `/readyz` answers 200, and stop the old one. A server with v0.8.0 or older does not stand by: stop it before you start the new version.

Without a database, do not run a second process. Each would have people and comments of its own.

#### Backup of a server

`neutron web backup` writes the whole database into one file. The server can run meanwhile. The command takes the database from `NEUTRON_DATABASE_URL`, as the server does. Without a name, the file goes into the folder in which you are. A file that is there already is never replaced.

To have one each day, set `NEUTRON_BACKUP_DIR` to a folder for this server alone. The last seven stay. When one fails, the log says so, and the server tries again after an hour.

To put a backup back:

1. Create an empty database, and set `NEUTRON_DATABASE_URL` to it.
2. Run `neutron web restore <file>`. Do this before a server uses the database: the command refuses one that has tables of a server already.
3. Start the server with this database.

Everything is as it was when the backup was made. People stay signed in and their computers connected. What was changed later is undone: whoever was removed from an organization after the backup is a member again, so remove them once more.

A file from before an update can be restored with the new version. An older version can refuse the file of a newer one. If a restore fails, the database stays empty.

The file has names, email addresses, comments and the text of tasks, and is not encrypted. Only the user who runs the command can read it. It opens no account: of sign-ins, invitations and connected computers it has only hashes. The settings of the server, such as the secrets of the services to sign in with, are not in it. What members keep on their own computers is in [their own backups](backup.md).

#### Signing in

People sign in to the server with an account they already have. Google and GitHub are known by name; any other service works that speaks OpenID Connect, such as Keycloak, Entra ID, Okta or latere.ai. Several can be on at once, and each gets a button.

| Variable | Default | Description |
|---|---|---|
| `NEUTRON_URL` | | Address at which people open the server, such as `https://neutron.example.com`. The services send the browser back to it, and the links of invitations begin with it |
| `NEUTRON_SIGNIN` | | Services to sign in with, in the order of their buttons: `google`, `github`, or a word of your own in letters and digits, such as `company` |
| `NEUTRON_SIGNIN_<SERVICE>_CLIENT_ID` | | Client ID that the service gave you |
| `NEUTRON_SIGNIN_<SERVICE>_CLIENT_SECRET` | | Client secret, where the service gave one. Google and GitHub always do |
| `NEUTRON_SIGNIN_<SERVICE>_ISSUER` | that of Google, or `https://github.com` | Address of the service. It has to begin with `https://`. For GitHub, set it only to use a GitHub Enterprise Server |
| `NEUTRON_SIGNIN_<SERVICE>_NAME` | `Google`, `GitHub`, or the word itself | Name on the button |

For example:

```
NEUTRON_URL=https://neutron.example.com
NEUTRON_SIGNIN=google,github,company
NEUTRON_SIGNIN_GOOGLE_CLIENT_ID=…
NEUTRON_SIGNIN_GOOGLE_CLIENT_SECRET=…
NEUTRON_SIGNIN_GITHUB_CLIENT_ID=…
NEUTRON_SIGNIN_GITHUB_CLIENT_SECRET=…
NEUTRON_SIGNIN_COMPANY_ISSUER=https://login.example.com
NEUTRON_SIGNIN_COMPANY_CLIENT_ID=…
NEUTRON_SIGNIN_COMPANY_NAME=Example Inc.
```

The server does not start when one of these settings is missing or wrong, and says which one. It does not start either while the database in `NEUTRON_DATABASE_URL` cannot be used, because it would know nobody. An address without `https://` works, but others on the network can then take over a sign-in, so use one only to try the server out.

A sign-in asks for the name, the email address and the picture of a person, and for no access to anything they have there. The email address is shown to the members of their organizations and is not used to recognize them: whoever signs in with two services has two accounts, unless they add the second service under **Account → Sign-in methods**.

**Everybody whom a service lets in can sign in.** A new person gets an organization of their own and sees no other until somebody invites them. To let in fewer people, limit it at the service, as described below.

##### Register at Google

1. Open the [Google Cloud console](https://console.cloud.google.com/auth/clients), choose or create a project, and set up its consent screen when asked. **Internal** lets in the people of your Google Workspace only. **External** lets in every Google account once the app is published, and until then the test users that you list.
2. Under **Clients**, choose **Create client** and the type **Web application**.
3. Under **Authorized redirect URIs**, enter `<NEUTRON_URL>/signin/google/callback`, such as `https://neutron.example.com/signin/google/callback`.
4. Copy the client ID and the client secret into the settings.

Google accepts an address without `https://` only for `localhost`.

##### Register at GitHub

An OAuth app and a GitHub App both work. In your account or your organization, open **Settings → Developer settings**.

- **OAuth app**: choose **OAuth Apps → New OAuth app**. Enter the address of the server as **Homepage URL**, and `<NEUTRON_URL>/signin/github/callback` as **Authorization callback URL**. Every GitHub account can sign in.
- **GitHub App**: choose **GitHub Apps → New GitHub App**. Enter the address of the server as **Homepage URL**, and `<NEUTRON_URL>/signin/github/callback` as **Callback URL**. Turn off **Active** under **Webhook**, and give no permissions. **Only on this account** lets in the members of the organization that owns the app, **Any account** every GitHub account.

Then choose **Generate a new client secret**, and copy it and the client ID into the settings. A GitHub App also shows an App ID, which is another number and does not work here.

GitHub gives the email address only of people who show it on their profile. For the others it stays empty.

##### Register at another service

Create a client for a web application with the *authorization code* flow, and enter `<NEUTRON_URL>/signin/<service>/callback` as its redirect address, with the word from `NEUTRON_SIGNIN` in place of `<service>`. The issuer is the address below which the service has `/.well-known/openid-configuration`.

## Environment variables

Where a variable is read from depends on what it is for:

| Variables | Read from |
|---|---|
| Credentials, models and runtime knobs, and `NEUTRON_SERVER_API_KEY` | `~/.neutron/.env` only |
| `AUTH_…` and `NEUTRON_COORDINATION…` | The environment that Neutron is started in, and then the file |
| The other operational ones, and those of the [flags](#flags-as-environment-variables) | The environment only |

Agents get what is in the file and in the environment, except `NEUTRON_SERVER_API_KEY`, `AUTH_CLIENT_SECRET` and `AUTH_COOKIE_KEY`.

### Credentials and models

| Variable | Description |
|---|---|
| `NEUTRON_MODEL` | Default model: `opus`, `gpt-6.2-sol`, `ollama/qwen3-coder`, or the name of an account (`claude`, `openai`, `cursor`, `others`) for its default model. [Settings › Models](#models) sets this and the next two |
| `NEUTRON_TEST_MODEL` | Model for tests; empty: that of the task |
| `NEUTRON_SMALL_MODEL` | Model for titles, summaries and commit messages; empty: the small one of the same account (`haiku`, `gpt-6-luna`), or the default model when it has none |
| `CLAUDE_CODE_OAUTH_TOKEN` | Claude OAuth token from `claude setup-token`; takes precedence over the API key |
| `ANTHROPIC_API_KEY` | Anthropic API key |
| `ANTHROPIC_AUTH_TOKEN` | Bearer token for a gateway. The page Settings does not show it |
| `ANTHROPIC_BASE_URL` | Custom Anthropic-compatible endpoint |
| `OPENAI_API_KEY` | OpenAI API key; not needed when Codex is signed in on this computer. Codex gets it as `CODEX_API_KEY` |
| `OPENAI_BASE_URL` | Custom OpenAI-compatible endpoint |
| `CURSOR_API_KEY` | Cursor API key; not needed after `cursor-agent login` |
| `OPENCODE_SERVER_PASSWORD` | Reserved for a future OpenCode server-attach path |

Which model `claude` or `openai` stands for when no certain one is chosen:

| Variable | Description |
|---|---|
| `CLAUDE_DEFAULT_MODEL`, `CODEX_DEFAULT_MODEL` | The default model of Claude and of OpenAI |

### Runtime knobs

| Variable | Default | Description |
|---|---|---|
| `NEUTRON_MAX_PARALLEL` | `1` | Concurrent running tasks. It is 1 at first because the programs that run the models share state in folders such as `~/.claude` and `~/.codex` |
| `NEUTRON_MAX_TEST_PARALLEL` | `2` | Concurrent test verification runs |
| `NEUTRON_MAX_AGENTS` | `8` | How many agents run at the same time in all workspaces together. Further ones wait, and [Automation](automation.md) starts no task while so many tasks and tests run. `0` is no limit |
| `NEUTRON_AGENT_NICE` | | Niceness applied to agent processes; negative disables |
| `NEUTRON_OVERSIGHT_INTERVAL` | `0` | Minutes between periodic oversight generation (0 = only at completion) |
| `NEUTRON_REVIEW_FORKS` | `1` | Independent critic forks per Review verification run |
| `NEUTRON_REVIEW_ROUNDS` | `3` | Per-fork debate round cap |
| `NEUTRON_REVIEW_COST_CAP` | `50000` | Soft token budget per Review run. Tokens read from or written to the cache do not count |
| `NEUTRON_AGENT_SESSION_WINDOW_DAYS` | `30` | Default window for session cost analytics; 0 = all time |
| `NEUTRON_HOST_CLAUDE_BINARY` | found on `PATH` | Where the program `claude` is; likewise with `_CODEX_`, `_CURSOR_`, `_OPENCODE_` and `_PI_` |
| `NEUTRON_TERMINAL_ENABLED` | `true` | Integrated host terminal panel; set `false` to disable |
| `NEUTRON_KEEP_AWAKE` | `true` | Keeps the computer awake while Neutron runs; set `false` to let it sleep |
| `NEUTRON_LOOK_FOR_UPDATES` | `true` | Asks GitHub once a day whether there is a newer version; set `false` to never ask |
| `NEUTRON_NOTIFY_WAITING` | `false` | Tells you when work waits for you; [Settings › Notifications](#notifications) sets this and the next three |
| `NEUTRON_NOTIFY_FAILING` | `false` | Tells you when a branch begins to fail |
| `NEUTRON_NOTIFY_PRODUCTION` | `false` | Tells you of new errors in production, and when an address is down |
| `NEUTRON_NOTIFY_DAY` | | The time at which you are told of your day, and the days of the week with 0 for Sunday, as in `08:30 1,2,3,4,5`. Without days it is every day |
| `NEUTRON_GITHUB_CLIENT_ID` | | Client ID of the GitHub App to connect through; [Settings › GitHub](#github) sets this and the next two |
| `NEUTRON_GITHUB_APP` | | The name of that app in the address of its page on GitHub |
| `NEUTRON_GITHUB_URL` | `https://github.com` | Address of a GitHub Enterprise Server |

### Operational

| Variable | Default | Description |
|---|---|---|
| `NEUTRON_SERVER_API_KEY` | generated at `~/.neutron/server-api-key` | Require `Authorization: Bearer <key>` on API requests. A signed-in identity replaces the key for a client on the same machine only; a client on another host presents the key whether or not it is signed in. SSE endpoints accept `?token=`. Without a configured key, one is generated on the first start and the file path is logged; `neutron status` and the e2e scripts read it from there. The browser receives the key through the page only over a loopback connection, so a client on another host opens `http://<host>:<port>/?token=<key>` once |
| `NEUTRON_DRIFT_TESTER` | off | Experimental spec drift pipeline: on task completion, an assessment agent classifies the linked spec as complete or stale instead of completing it directly |
| `NEUTRON_TOMBSTONE_RETENTION_DAYS` | `7` | Days soft-deleted tasks remain restorable from the Trash |
| `NEUTRON_MAX_TURN_OUTPUT_BYTES` | `8388608` | Per-turn output budget; longer output is truncated (0 = unlimited) |
| `NEUTRON_CONTAINER_CB_THRESHOLD` | `5` | Consecutive agent launch failures before the circuit breaker opens |
| `NEUTRON_CONTAINER_CB_OPEN_SECONDS` | `30` | Seconds the circuit breaker stays open before probing |
| `NEUTRON_WORKTREE_GC_INTERVAL` | `24h` | How often working copies that no task needs are removed, and files that were not used for 7 days are deleted (such as `6h`) |
| `NEUTRON_FLOWS_DIR` | `~/.neutron/flows` | Directory scanned for user flow descriptors; loaded at startup, merged with the built-ins, and reloaded when the directory changes |
| `NEUTRON_AGENTS_DIR` | `~/.neutron/agents` | Directory scanned for user agent descriptors; loaded and reloaded the same way |
| `NEUTRON_PROMPT_HISTORY_LIMIT` | | Cap on retained prompt revisions per task |
| `NEUTRON_RETRY_HISTORY_LIMIT` | | Cap on retained retry records per task |
| `NEUTRON_COORDINATION_URL` | | Address of a server that shares [comments on specs](plan.md#with-an-account-at-latereai) between people with an account at latere.ai, `wss://<host>/api/coordination/ws`. It has no effect on a computer that has joined an [organization](#organizations) |
| `NEUTRON_COORDINATION` | on | Set `0` to keep Neutron from connecting to a server until somebody switches it on in the [Settings › Organizations](#organizations) |

### Sign-in (OIDC)

`neutron run` offers no sign-in unless one of these variables or `NEUTRON_COORDINATION_URL` is set. `AUTH_URL=https://auth.latere.ai` is enough for an account at latere.ai: what is not set is filled in for its public client, which has no secret. The variables are `AUTH_URL`, `AUTH_CLIENT_ID`, `AUTH_CLIENT_SECRET`, `AUTH_REDIRECT_URL`, `AUTH_COOKIE_KEY` (auto-generated at `~/.neutron/cookie-key` for the public client), `AUTH_AUDIENCE` (whom a token for the API has to be made out to, by default the client ID), `AUTH_ISSUER`, and `AUTH_JWKS_URL`.

`AUTH_REDIRECT_URL` defaults to `http://localhost:<port>/callback` for the requested listen port. When that port is taken, for instance by another Neutron instance on the same machine, `neutron run` starts on a free port and the default callback URL no longer leads to it. Sign-in by browser redirect is off on such an instance: the server logs a warning at startup, and `/login` answers the error `redirect_sign_in_unavailable`. The console signs in and changes the organization with a code, which works on any port, as `neutron auth login` does. An explicitly set `AUTH_REDIRECT_URL` is used as given, whatever port the server is on.

### Flags as environment variables

`LOG_FORMAT`, `LOG_LEVEL`, `ADDR`, `NEUTRON_HOME`, `DATA_DIR`, and `ENV_FILE` stand for the flags `-log-format`, `-log-level`, `-addr`, `-home`, `-data` and `-env-file` of `neutron run`. Every command that has the flag reads the variable too.

## Files and locations

With `-home` or `NEUTRON_HOME`, that folder takes the place of `~/.neutron`. You need one of them when `~/.neutron` belongs to another program.

| Path | Contents |
|---|---|
| `~/.neutron/.env` | Credentials and runtime settings |
| `~/.neutron/data/` | Task board state and events, and the [notes](notes.md) |
| `~/.neutron/workspaces.json` | Workspace definitions |
| `~/.neutron/worktrees/` | The [working copies](workspaces.md#the-working-copy-of-a-task) of the tasks |
| `~/.neutron/prompts/` | System prompt template overrides |
| `~/.neutron/agent-sessions/` | Chat and Plan session history |
| `~/.neutron/github.secret` | The connection to GitHub, unless it is in the keyring |
| `~/.neutron/devices.json` | The [other devices](other-devices.md) that may use the console, without their keys |
| `~/.neutron/linear.secret` | The key for Linear, unless it is in the keyring |
| `~/.neutron/slack.secret` | The address in Slack that takes notifications, unless it is in the keyring |
| `~/.neutron/server.json` | The organizations that this computer has joined, with their servers, and as whom |
| `~/.neutron/server-….secret` | The token for each of them, unless it is in the keyring |
| `~/.neutron/calendars/` | Your events, what is planned for them, and what was read from connected calendars |
| `~/.neutron/calendar-….secret` | The addresses of calendars and connections to Google, unless they are in the keyring |
| `~/.neutron/recording.json` | How recordings are transcribed, and how long they are kept |
| `~/.neutron/speech-service.secret` | The transcription service, with its key, unless it is in the keyring |
| `~/.neutron/backup.json` | The folder for [backups](backup.md), and how the last ones went |
| `~/.neutron/before-restore-…/` | What a restored backup has replaced. You can delete it |
| `~/.neutron/before-migration-…/` | What an [update](#after-an-update) has converted, as it was. You can delete it |
| `~/.neutron/format.json`, `~/.neutron/data/format.json` | In which form the files are stored |
| `~/.neutron/server.lock` | Keeps a backup from being restored while Neutron runs |
| `~/.neutron/data/running/` | Which Neutron has these tasks, and its address while it runs |
| `~/.neutron/cookie-key` | Session cookie encryption key |
| `~/.neutron/processes/` | Which agents run at the moment, so that none of them goes on when Neutron is killed |
| `~/.neutron/tmp/` | Scratch space |
| `<UserConfigDir>/latere/token.json` | latere.ai sign-in token, shared with the `latere` CLI |

### After an update

When a new version stores something in another form, it converts your tasks, chats and settings once, the first time you start it. A folder that has tasks outside of `~/.neutron`, set with `-data` or `DATA_DIR`, is converted when you first start with it.

Each file that was changed is kept as it was in `before-migration-` and the time, in the same folder. Delete it when everything is as you expect.

Stop the earlier version before you start the new one. While it runs at the same address, the new one does not start.

If something cannot be converted, Neutron does not start and says which file it is about. Start it again after you have repaired that; what is converted already stays so.

To go back to the earlier version:

1. Stop Neutron.
2. Copy what is in `before-migration-…` to where it was. Of the settings it has only the lines that were changed: add them to your `.env`.
3. Delete `format.json` in `~/.neutron` and in `~/.neutron/data`, so that the next update converts the files again.
4. Install and start the earlier version.

Tasks and chats that went on after the update are then as they were before it.

From version 0.8.0 or before, the [working copies](workspaces.md#the-working-copy-of-a-task) of tasks that have begun are converted as well, and the earlier version cannot go on with them. Accept or cancel these tasks before you go back.

#### From Wallfacer

Up to version 0.8.0, Neutron was called Wallfacer.

- **The folder:** the first start renames `~/.wallfacer` to `~/.neutron` and leaves a file `~/.wallfacer` that says so. Scripts that read something in the folder need the new path. A folder that you chose with `-home` or `NEUTRON_HOME` keeps its name. When the folder cannot be renamed, for example on Windows while a program has one of its files open, Neutron goes on with the old one and tries again at the next start.
- **Tasks that have begun:** the working copies move with the folder. Each agent starts a new conversation once and is told what happened so far. A tool that has stored the path of the copy, such as a Python environment, has to be set up again.
- **Variables:** those that begin with `WALLFACER_` still work. When the one with `NEUTRON_` is set as well, that one counts.
- **The command:** it is `neutron`. The install script leaves `wallfacer` as a second name of it. If you download the file, name it `neutron` and delete the old one.

To go back to version 0.8.0 or before, also delete the file `~/.wallfacer` and rename `~/.neutron` to `~/.wallfacer` before you start it.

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
| `e` | Files |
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

### On the page Files

| Key | Action |
|---|---|
| `Cmd+S` / `Ctrl+S` | Save the open file |

### On the page Whiteboard

| Key | Action |
|---|---|
| `Cmd+S` / `Ctrl+S` | Save the drawing now |

While the focus is in the drawing, the other keys belong to it, see [Whiteboard](whiteboard.md#keys).

### On a card with the focus

| Key | Action |
|---|---|
| `Enter` | Open the task |
| Arrow keys | Go to the next card |
| `Option+↑` / `Alt+↑` | Move it up in the backlog |
| `Option+↓` / `Alt+↓` | Move it down in the backlog |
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
- [Agents and workflows](agent-graph.md): your own agents and workflows, and the model of each
- [Workspaces](workspaces.md): folder sets and per-workspace settings
- [Architecture](../internals/architecture.md): internals for contributors
