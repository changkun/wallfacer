# Configuration

Wallfacer is configured through the Settings page, environment variables in `~/.latere/.env`, CLI flags, and file-based overrides for the instructions of the agents. The `.env` file is created with a commented template on first run; edit it directly or through the Settings UI. The server re-reads it before each task run, so most changes take effect on the next task without a restart.

## Settings page

Open **Settings** with the gear at the bottom of the sidebar, in the menu there while the sidebar is folded, or press `Cmd+,` (or `Ctrl+,`). The pages are listed at the side. On a phone the list comes first, and a page has the way back to it at the top. Those in the group with the name of a workspace are about this workspace, see [Workspaces](workspaces.md#changing-one). A switch, a list or a number is saved as soon as it is changed; a number outside its range is refused beside its field. Only what was changed is sent, so an edit of `.env` made at the same time in another setting stays.

### Execution

- **Automation**: the same switches as in the board's Automation menu. See [Automation](automation.md).
- **Parallel tasks**: how many tasks run at the same time in each workspace, 3 unless you change it (`WALLFACER_MAX_PARALLEL`). A workspace can have a number of its own, in [its settings](workspaces.md#changing-one). The commands of [hooks](workspaces.md#hooks) are counted separately, two at a time.
- **Prevent sleep**: the computer does not go to sleep by itself while Wallfacer runs, so that agents work on while you are away. The screen can still turn off. A laptop that you close still sleeps, and so does a computer that you put to sleep yourself. It is on unless you switch it off; `WALLFACER_KEEP_AWAKE`. On Linux it needs GNOME or systemd, and outside GNOME the system can ask for your password when you put the computer to sleep yourself.

How many commands of hooks run at once is only in the [settings file](#files-and-locations) (`WALLFACER_MAX_CHECKS`), because nearly nobody changes it. Once you have, it is shown here, with **Reset**.

### Models

Which models your agents use, and the accounts that have them.

- **Default**: used for tasks and chats whose model is **Auto**, and for agents without a model of their own. If it is **Auto** as well, Wallfacer uses the default model of the first connected account on the page.
- A reviewer uses the default model, and of several each uses another of your accounts. `WALLFACER_REVIEW_MODEL` in the [settings file](#files-and-locations) names another model for a single reviewer, or for the first of several. The settings of a workspace have [a model for each reviewer](workspaces.md#review).
- Titles, summaries and commit messages use the small model of the account that the default model belongs to: Haiku for Claude, GPT-6 Luna for OpenAI. For Grok Build and other providers, and for an account with its own base URL, it is the default model. `WALLFACER_SMALL_MODEL` names another one.

An agent with a model of its own always uses it. Otherwise the model of the task or chat counts, and then the one here.

The list of models has the usual ones of each account, below the program that runs them. The model of an account can also be entered by its name under **Older**, and is sent as you write it.

#### Accounts

Each account has a row with what your agents use, such as who is signed in. A word at its end is there when an account is connected or needs a look:

| Word | What it means |
|---|---|
| **Connected** | The last test worked, or you are signed in and no test has failed since |
| **Not working** | The last test failed; the reason is behind the row |
| **Not saved** | You have changed something behind the row and not saved it |

While you sign in or a test runs, it says so there as well. A row without a word is an account that is not connected, or whose key has not been tested yet. A press on the row opens the rest: when the account was last tested, **Test**, **Sign in** and the fields for a key.

**Test** asks an agent a short question and shows whether it answers. It runs like a task and leaves no card on the board. After you have signed in or saved a key, the test runs by itself. The result is kept until Wallfacer ends, or until the settings or the sign-in of the account change.

**Save** and **Discard** appear once something is changed, and **Test** then uses what you have entered, before it is saved.

| Account | Sign in | In place of that |
|---|---|---|
| **Latere** | **Sign in**, for the [agent at latere.ai](#the-agent-at-latereai) | An API key for the models, which you [create on the platform](https://platform.latere.ai/console/keys); the base URL |
| **Claude** | **Sign in**, or `claude auth login` in a terminal | An API key, or a token from `claude setup-token`; the API base URL |
| **OpenAI** | **Sign in**, or `codex login` in a terminal | An API key; the API base URL |
| **Grok Build** | `grok login` in a terminal | An API key of xAI |
| **Other providers** | In a terminal; see [below](#other-providers) | |

For Claude and OpenAI, **Sign in** starts Claude Code or Codex, which opens the page of the provider in the browser of this computer. The program keeps the sign-in and renews it, so it is the same one that you have in a terminal. If no page opens, run the command that is shown there.

If there is more than one way to get in, the first of these counts:

1. the saved token,
2. the saved API key,
3. the sign-in of the program, or a command that prints a key in its own settings (`apiKeyHelper` of Claude Code),
4. a key in the environment of the terminal where Wallfacer was started, such as `ANTHROPIC_API_KEY`.

Grok Build is different: its sign-in counts before the key, so run `grok logout` to use the key.

With the base URL of another server, only a key counts. Signing in to Claude takes the place of a saved token. A saved API key stays, and **Remove** beside it takes it away.

A saved key is shown only in part. An empty key field keeps it; an empty base URL goes back to that of the provider.

Wallfacer runs the models of an account through a program on this computer, such as Claude Code for those of Claude. If that one is missing and you have saved an API key for Claude or OpenAI, Pi runs them when it is there. The models of Latere need no program: Wallfacer has an agent of its own for them. It reads and changes files, runs commands and opens pages of the web, but it cannot search the web and has no MCP servers. Behind the row is how to install a program that is missing. Once it is there, press **Check**; a restart is not needed. When Claude is at its usage limit and the account of OpenAI is ready, that one takes over the work, and the task says so.

The models of Latere are those that you have chosen for its key. The list has the newest ones of each maker, and **Older** the others.

Agents run with all the permissions of your user account. Run Wallfacer only on machines you trust.

#### The agent at latere.ai

With an account at latere.ai, its agent can work on your tasks and answer in chats without an API key. It runs at latere.ai and uses the files and commands of this computer, in folders that you share with it. The credit of your account pays for it.

1. Install the [`latere` command](https://github.com/latere-ai/latere-cli#install), on macOS or Linux.
2. Press **Sign in** in the row **Latere** and confirm the code. If you are [signed in](getting-started.md#signing-in) already, there is no button. The agent works for a personal account only, and only in workspaces that belong to you and not to an organization.
3. Switch on **Agent** in the same row. It lists what you allow, and **Connect** confirms it. Wallfacer then keeps this computer connected to latere.ai while it runs, and shares the folder with the working copies of the tasks.
4. Choose a model. **Quick**, **Thorough** and **Sustained** are now in the list, with the least effort first. **Auto** uses **Thorough**, but only while no other account is connected.

The switch is off at first. Switch it off again to end the connection, also while an agent works. Another program can connect the computer instead, such as Latere Studio or `latere devices connect`; [the documentation of the command](https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md) describes it.

Before you use it:

- **What the agent reads is sent to latere.ai and saved there**, in the log of the conversation. It can read everything in the folders you share, also a file with passwords such as `.env`.
- **In a task or chat, nobody is asked** before the agent changes a file or runs a command in these folders. It can read what is in the services connected to your account at latere.ai, but Wallfacer allows it no changes there.
- **For a chat, share the folders of the workspace too**, under `folders` in `~/.config/latere/device.yaml`. The agent can change files only in the first of them.
- **It cannot open the files that you attach**, and in a chat it does not see the tasks of the board. Both are in folders of Wallfacer that you do not share. Copy what it needs into the message.
- **Commands reach only the hosts that you allow**; see [The network](https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md#the-network). In a task they cannot use git, unless you add the `.git` folder of the repository to `read_paths` in the same file, and then only to read. Wallfacer commits the work.
- **Titles, summaries and commit messages need another account or an API key.** Without one, a task has the first words of its text as its name, and you write the commit message when you merge.
- A conversation at latere.ai ends after 7 days. A task or chat that goes on later begins a new one there, and the agent is told what happened before.
- If Wallfacer is killed, the agent may go on and the computer may stay connected, until Wallfacer starts again. You can stop the agent at latere.ai, and the connection with `latere devices pause`.

#### Other providers

Models of other providers, and those that run on this computer, are used through OpenCode or Pi. Both keep their own sign-ins and settings, so set the provider up there first and try it in a terminal.

- **A provider such as Google, xAI or OpenRouter**: run `opencode auth login`, or `/login` in `pi`, and choose it. OpenRouter [describes its setup for OpenCode](https://openrouter.ai/docs/cookbook/coding-agents/opencode-integration).
- **Models on this computer**: set up Ollama as a provider, as [Ollama describes for OpenCode](https://docs.ollama.com/integrations/opencode).

Then open **OpenCode** or **Pi** wherever you choose a model, and enter the model as `provider/model`, for example `ollama/qwen3-coder`. **Default model** is the one that is set in that program.

#### Connectors of an organization in Claude

Connectors that your organization has set up at claude.ai are there only with a sign-in of Claude Code. Sign in under **Models** with the account of your subscription, remove a saved token or key there, and check the connections with `/mcp` in `claude`. API keys and tokens from `claude setup-token` do not give access to connectors. The restrictions that your organization has set for tools still hold. See [Claude's guide to connectors](https://code.claude.com/docs/en/mcp#use-mcp-servers-from-claudeai).

#### Key storage

**Key storage**, below the default model, offers the settings file, which is the first setting, and the **System keyring**. A change moves the saved keys and tokens. With the keyring, `.env` keeps only `WALLFACER_SECRET_STORE=keyring` and a reference in `WALLFACER_SECRET_BUNDLE`; the other settings stay in the file. The sign-ins that programs keep themselves, and the sign-in to a server, are stored elsewhere.

The keyring has to be unlocked when you save a key and whenever an agent starts. On Linux it needs a running Secret Service and a session bus. If a key cannot be read, no agent starts and the reason is shown; Wallfacer does not fall back to the file.

To move the keys back into `.env`, choose **Settings file** while the keyring can be opened. An `.env` file whose keys are in a keyring is not enough to set up another computer: enter the keys there again.

### Agents

The [agents and workflows](agent-graph.md) that do your work, while a workspace is open.

### General

- **Theme**: Light, Dark, or System (as the computer is). The menu at the bottom of the sidebar has the same choice; it is stored at `wallfacer-theme` in browser storage.
- **Colors**: named palettes for the whole console, in both themes. `Graphite`, the default, has greys only. `Midnight` has a dark blue sidebar and `Wine` a dark red one. Stored at `wallfacer-palette`; the choice is per browser.
- **Language**: Automatic (that of the browser, and English if the console does not have it), English, or Chinese, which stands there under its own name. A choice loads the page again. Stored at `wallfacer-language`; the choice is per browser.
- **Send with**: the key that sends a message in a chat or to the agent of a task, Enter or `Cmd+Enter` (`Ctrl+Enter` outside macOS). `Shift+Enter` begins a new line, and so does Enter alone when it does not send. Stored at `wallfacer-chat-send-mode`.

### Notifications

Where you get notifications while you look at something else, and what about. Under **Delivery** there is:

- **Browser**: press **Allow…** and then allow them in the question of the browser. If it says **Blocked**, the browser refuses them for this address, and only you can change that there: with the icon beside the address, or in Safari in its settings, under **Websites**. A press on a notification opens what it is about. You do not get one while you look at that very page, and one is enough for several tabs. If you have not been asked yet, the first reminder in the page has a button **Allow** too.
- **Slack**: for when you are [away from the computer](#slack-while-you-are-away).
- **Computer**: only on Linux with the program `notify-send`, which shows them when no browser does. On macOS and Windows a notification that no browser shows waits for the next page that you open, for up to an hour.

If the browser may show them and none appears, look at the notification settings of the operating system: it can block the browser as a whole.

The switches under **Notify** are off at first and hold for all workspaces; [reminders](schedule.md#reminders) are set at their events.

- **Waiting**: a task waits for you or has failed, work cannot be merged, a [hook](workspaces.md#after-merging-and-after-release) failed after a merge or a release, or somebody has [written about a task](team.md#writing-about-a-task) or asks you to take one. You are not told of what [Automation](automation.md) does next by itself, such as another try. Work that is merged by itself, and a remote that does not answer, get ten minutes first.
- **Checks**: checks begin to fail on a branch that work is merged into. This needs the [connection to GitHub](#github). A branch is watched while something is going on in its workspace, and for two hours after a merge.
- **Errors**: a new error at one of the [sources](shipping.md#in-production) of a workspace, or an address that is down. A workspace with sources is watched also while you do not have it open.
- **Daily**: how many events you have today, how much waits in your [Inbox](inbox.md) and what was merged since yesterday. Choose the time and the days of the week. It comes once a day, up to four hours late if Wallfacer was not running, and not at all when there is nothing.

You are told of each thing once. Several that come together are one notification, and what was there before you switched it on is none.

#### Slack, while you are away

Slack brings a notification to your phone when you are not at the computer. It gets one when nobody has used Wallfacer for two minutes, and none that you have seen here: once you use the page again, what waits is not sent. Notifications that come together are one message.

1. Press **Slack** and **Create app**, choose your Slack there and press **Create**. The app belongs to you, and the only thing it can do is write to the place that you choose.
2. In the app, open **Incoming Webhooks** and switch on **Activate Incoming Webhooks**, if it is off. Press **Add New Webhook to Workspace**, choose your own name and press **Allow**. An administrator of your Slack may have to approve the app.
3. Copy the address under **Webhook URLs for Your Workspace**, enter it here and press **Connect**. A first message arrives at once.

Slack then has the title and the text of each notification, such as the title of a task, of an event or of an error. When a [phone](other-devices.md#links-in-slack) is connected, it also has a link to the page. It gets nothing before you connect it, and never code or the answer of an agent. In a channel, everybody there reads it. If a message in Slack does not reach your phone, look at the notification settings of Slack.

The address is a secret, because whoever has it can write to that place. It is kept where the [API keys](#key-storage) are, in the keyring or in the file `slack.secret`. **Disconnect** deletes it from this computer; the app stays in Slack until you delete it there. If Slack no longer takes the messages, for example because the app was removed, you are told here, and the page says **Expired**.

### Usage

What the open workspace spent and what became of its tasks, and how long they took. The page is among those of the workspace. See [Oversight and Usage](oversight.md#the-workspace).

### GitHub

A row of the page **Connections**. It connects your GitHub account through a GitHub app of your own, which you create once.

1. Open **Own app** and press **Create app**. It opens the form on GitHub with the permissions filled in. Switch on **Enable Device Flow** there, keep **Expire user authorization tokens** on, and create the app.
2. Enter the **Client ID** of the app, and what follows `/apps/` in its address as its name. For a GitHub Enterprise Server, enter its address too. Press **Save**.

Then connect your account:

1. Press **Connect**. The page shows a code.
2. Press **Open**, enter the code there and allow the app. It can be another device.
3. The page shows the name of your account. **Repositories** opens the page on GitHub where you give the app the repositories that it may reach.

**Disconnect** deletes the connection from this computer. The app stays allowed on GitHub until you remove it on the page that is offered then.

What Wallfacer does on GitHub carries your name, and it reaches only what both you and the app may reach. The connection is kept where the [API keys](#key-storage) are, in the keyring or in the file `github.secret`. Agents do not get it.

Another app needs a new connection. An app that was registered before Wallfacer could read issues has to be given **Issues: Read-only** under **Permissions & events** in its settings on GitHub, and GitHub asks whoever installed it to allow that. Everything else works without it.

[Shipping](shipping.md) describes what the connection is used for. A new task can also begin with [an issue](board.md#a-task-from-an-issue).

### Linear

A row of the page **Connections**. It connects your account in Linear, so that a new task can begin with [an issue](board.md#a-task-from-an-issue) of your teams.

1. Press **Create key**. It opens the page of your account in Linear where you create a personal key. With a key that only reads, issues are listed and stay open when the work is merged.
2. Enter the key and press **Connect**. Wallfacer tries the key at once and shows whose it is.

Wallfacer sees the issues that you see, and what it closes carries your name. The key is kept where the [API keys](#key-storage) are, in the keyring or in the file `linear.secret`, and is not shown again. Agents do not get it. A person has one key here, so the issues are those of one workspace of Linear.

**Disconnect** deletes the key from this computer. It stays valid in Linear until you remove it there.

The issues of all your teams are offered at first. The page **Linear teams** of a [workspace](workspaces.md#changing-one) chooses some of them.

### Calendars

A row of the page **Connections**. It connects the calendars whose events are on the [schedule](schedule.md). [Calendars](calendars.md) describes each way to do so.

### Organizations

The organizations that this computer has joined, each with its server and as whom, and what is wrong when it is not connected. A team shares its [board](team.md), its [rules](rules.md) and [comments on specs](comments.md#in-a-team) there.

- **Join** takes the address of a server. [Connecting to a server](plan.md#connecting-to-a-server) has the steps.
- **Leave** disconnects this computer from one. You are still a member, and your workspaces stay.
- **Sync** sends boards, rules and comments, and is on by default. While it is off, nothing is sent to any of them.

If Wallfacer was started with [`WALLFACER_COORDINATION_URL`](#operational) and has joined no organization, the switch is called **Share comments**.

### Recording

How speech is transcribed when you [record a note](notes.md#recording) or [dictate a message](chat.md). The settings apply to all workspaces.

**Transcription** says who does it:

| Choice | What it means |
|---|---|
| **Off** | The default. Recordings are kept and can be transcribed later. Fields have no microphone. |
| **This computer** | The program `whisper-cli` of [whisper.cpp](https://github.com/ggml-org/whisper.cpp) transcribes. Nothing leaves this computer. |
| **Service** | Each recording is sent to a service, with the title of the note and the names of its people, which it needs to write them correctly. The voices of others are then with that company. |

For **This computer**, install the program, on macOS with `brew install whisper.cpp`, and download a model: a file whose name begins with `ggml-`. [The page of the models](https://huggingface.co/ggerganov/whisper.cpp) has them. A larger one makes fewer mistakes and takes longer. The list shows the models in `~/.cache/whisper.cpp`, in `~/whisper.cpp/models` and beside the program; **Other…** takes one from elsewhere.

For **Service**, enter its address, the name of a model and your key. It can be OpenAI, Groq or any other with the same interface (`/v1/audio/transcriptions`), also one that you run yourself. The address begins with `https://`; with `http://` it can only be on this computer. The key is kept where the [API keys](#key-storage) are and is not shown again. After a change of the address it has to be entered once more.

**Record** beside **Test** records up to 10 seconds and shows the transcription.

- **Language**: detected automatically. Choose one if everybody speaks the same language; short sentences are recognized better then. It is there once somebody transcribes.
- A recording is deleted when it has been transcribed. One without a transcript is always kept. To keep new ones longer, set `keep` in `~/.latere/recording.json` to `week` (7 days), `month` (30 days) or `note` (until you delete them) while Wallfacer is stopped.

### This computer

- **Storage**: how much disk space the working copies of all tasks take. The files of a copy are deleted after 7 days without use. **Free space** deletes those of all copies that are not in use at once. The changes are kept, and the files come back when the task goes on. See [The working copy of a task](workspaces.md#the-working-copy-of-a-task).
- **Backup**: saves your tasks, notes, chats and settings in one file, when you press **Back up** and, with **Daily**, once a day. Both use the folder that you choose here. [Backup](backup.md) says what is in it and how to put it back.
- **Wallfacer**: the version, the source and the license.

When there is a newer version, the page names it, with a link to what is new and the command that installs it. The menu at the bottom of the sidebar then has a dot and the row **Update** with the version, which opens this page. Stop Wallfacer, run the command, and start Wallfacer again. On Windows, and when the program has another name than `wallfacer`, there is only the link: download the new version from that page and put it in the place of the old one.

Wallfacer asks GitHub when it starts and then once a day which version is the newest. It sends nothing about you, your computer or the version that you have. `WALLFACER_LOOK_FOR_UPDATES=false` in the [settings file](#files-and-locations) ends that, and then no newer version is shown. A development build never asks.

## Instructions

The instructions tell each agent what to do. There are eight, each a Go template. **Settings › Instructions** lists them by what they do, and a press on one opens its text:

| In Settings | File | Purpose |
|---|---|---|
| Refine | `task_prompt_refine.tmpl` | Turns a few words into a full description of the task |
| Title | `title.tmpl` | Names a task that was created without a title |
| Review | `review.tmpl` | What a [reviewer](workspaces.md#review) of finished work is told. A debate has words of its own |
| Conflicts | `conflict_resolution.tmpl` | What the agent of a task is told when its work conflicts with that of others, on a rebase or a merge |
| Commit | `commit_message.tmpl` | Runs when the changes of a task are committed |
| Summary | `oversight.tmpl` | Writes the summary of what the agent did |
| Plan, no specs | `spec_system_empty.tmpl` | Added to the plan while the workspace has no specs |
| Plan | `spec_system_nonempty.tmpl` | Added to the plan once the workspace has specs |

When you change one, your text is a file with that name in `~/.latere/prompts/`. You can also write the file by hand. The page shows which are changed, and refuses a text that is not a valid template. It uses `/api/system-prompts`. **Reset** deletes the file.

## CLI reference

### wallfacer run

Start the local task board server and open the web UI.

```
wallfacer run [flags]
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `ADDR` | `:8080` | Listen address |
| `-home` | `WALLFACER_HOME` | `~/.latere` | Folder for everything that Wallfacer keeps |
| `-data` | `DATA_DIR` | `data` in that folder | Folder of the tasks and notes only |
| `-env-file` | `ENV_FILE` | `.env` in that folder | Env file with credentials and runtime settings |
| `-no-browser` | | `false` | Skip auto-opening the browser |
| `-log-format` | `LOG_FORMAT` | `text` | Log output format: `text` or `json` |
| `-log-level` | `LOG_LEVEL` | `info` | Least that is logged: `debug`, `info`, `warn` or `error`. `debug` includes every request to the server |

Once it runs, it prints its address: `Wallfacer is running at http://localhost:8080`. If that port is in use, it takes another one.

It starts without an account too. Agents can work once one is ready; see [Models](#models).

Ctrl-C ends Wallfacer and the agents that work at that moment, and so does closing the terminal. A task that was under way waits for you after the next start. To let Wallfacer run without its terminal, start it with `nohup wallfacer run &`.

`:8080` listens on all addresses of the computer, so that [other devices](other-devices.md) in the same network can reach it. Tasks, files and settings open only with the key of the server or with a device that you let in. The empty page of the console and [`/metrics`](oversight.md#from-another-program) need no key. With `-addr 127.0.0.1:8080` only this computer reaches the server.

#### A second Wallfacer

One Wallfacer has a folder. When it runs already, `wallfacer run` starts no second one: it opens the first in the browser, says where it is, and ends. If the first is just being stopped, it waits up to 15 seconds and then starts.

To try something without touching your work, start another one with a folder of its own:

```
wallfacer run -home /tmp/try
```

It begins empty: no workspaces, tasks, chats, keys or connections of the first. A sign-in to Claude or OpenAI on this computer counts for both. When the port `8080` is taken, it listens on a free one and opens that in the browser. To be rid of it, stop it and delete the folder. Keys that you have entered there can be in the keyring of the system; remove them in its settings before.

Both can run at the same time. Work on a repository in one of them only: each starts its agents without knowing of the other's.

`-home` moves everything, also when `DATA_DIR` or `ENV_FILE` are set. `-data` alone moves the tasks and notes. Workspaces, chats and settings are then still shared. Do not run two at the same time that differ only in `-data`: each would work on the chats of the other.

### wallfacer status

Print the board of a workspace in the terminal.

```
wallfacer status [flags]
```

| Flag | Default | Description |
|---|---|---|
| `-addr` | `http://localhost:8080` | Server address |
| `-home` | `~/.latere` | Folder of the Wallfacer that is asked, as for `wallfacer run` |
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
| `-home`, `-data`, `-env-file` | `~/.latere` | Where the things are, as for `wallfacer run` |

Exit codes: `0` saved, `1` not saved, `2` on a wrong flag.

### wallfacer restore

Put a backup in place of what is there, which is moved aside and not deleted. It refuses while Wallfacer runs.

```
wallfacer restore [flags] <file>
```

The flags `-home`, `-data` and `-env-file` are those of `wallfacer backup`. Exit codes: `0` restored, `1` when nothing was changed, `2` on a wrong flag or without a file.

### wallfacer spec

Spec tooling for the [Plan](plan.md) workflow. Both commands work on the specs of the folder they run in, [wherever these are](plan.md#where-specs-are). On a computer without the app, such as one that runs checks, that is `specs/`.

```
wallfacer spec new [flags] <path>
wallfacer spec validate [flags] [paths...]
```

`spec new` scaffolds a spec file with valid frontmatter. The path must be under a track directory, for example `specs/default/my-feature.md`. Flags: `-title` (default: title-cased filename), `-status` (default `vague`), `-effort` (default `medium`), `-author` (default: git `user.name`), `-force`.

`spec validate` checks the spec tree against the document model rules. Flags: `-specs-dir` (a directory with specs, instead of those of the folder), `-json`, `-warnings` (default `true`). Cross-spec checks (cycle detection, unique dispatch) always run across the full graph; positional paths only filter the output. A dependency is looked up in the tree that is checked, and an affected path in the folder that holds it. In the JSON report each entry of `results` has `path`, `severity`, `rule` and `message`. Exit codes: `0` clean, `1` on validation errors and on a file that cannot be parsed, `2` on a wrong flag, a path that names no spec file, or a tree that is missing or cannot be read.

### wallfacer doctor

Check whether agents can work here: the folders, the `.env` file, each account with the program that runs its models and its version, the chosen models, and git. `wallfacer env` is an alias.

```
wallfacer doctor [flags]
```

A line with `[ok]` is in order, one with `[!]` has to be repaired, and one with `[ ]` is missing but not needed. One account is enough, so only the one that agents use when nobody chooses can be marked with `[!]`. Keys are shown only in part.

### wallfacer auth

Connect this computer to a [server](#wallfacer-web), or sign in at latere.ai.

```
wallfacer auth login --server <address>    # Join an organization at a server
wallfacer auth login                       # Sign in at latere.ai
wallfacer auth logout --server <address>   # Leave the organizations at this server
wallfacer auth logout                      # Leave all of them, and sign out at latere.ai
wallfacer auth whoami                      # Print who you are there
```

Both ways to log in open a page in the browser, where you confirm it. The first can be repeated for [several organizations](team.md#several-organizations), and the [Settings › Organizations](#organizations) of the settings does the same without a terminal.

| Flag | Command | Description |
|---|---|---|
| `-server <address>` | `login` | Server to connect to, such as `https://wallfacer.example.com` |
| `-name` | `login -server` | What the server calls this computer. The default is its own name |
| `-server <address>` | `logout` | Leave only the organizations at this server, and stay signed in at latere.ai |
| `-no-browser` | `login` | Print the address of the page and do not open it |
| `-home`, `-env-file` | all | Folder and env file of the Wallfacer that is connected, as for `wallfacer run` |
| `-org <id>`, `-personal` | `login` at latere.ai | Sign in for an organization, or for yourself, which is the default. Only [comments](plan.md#with-an-account-at-latereai) need an organization. `whoami` lists the IDs |
| `-auth-url`, `-client-id`, `-scopes` | `login` at latere.ai | Another service of the same kind, its client, and what to ask it for. The defaults are `AUTH_URL` and `AUTH_CLIENT_ID`, as for [`wallfacer run`](#sign-in-oidc) |

`whoami` asks each server whether the computer is still connected, and latere.ai who is signed in.

There is [one sign-in at latere.ai](getting-started.md#signing-in) for the computer, which the console and the `latere` command use too. `login` shows a code and opens the page of latere.ai, where you confirm it.

### wallfacer web

Start a server for several people. They sign in to it with an account that they already have, belong to organizations, and connect their computers, on each of which a Wallfacer of their own runs. [Comments on specs](comments.md#in-a-team) go over the server, and it keeps the [boards that a team shares](team.md). It runs no tasks. How to set one up is in [Plan](plan.md#running-a-server).

```
wallfacer web [flags]
wallfacer web backup [file]
wallfacer web restore <file>
```

| Flag | Env var | Default | Description |
|---|---|---|---|
| `-addr` | `WALLFACERD_ADDR` | `:8080` | Listen address |

It reads its settings from the environment only, not from `~/.latere/.env`:

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_DATABASE_URL` | | PostgreSQL database for people, organizations, computers, boards and comments. Without it all of this is kept in memory and lost with a restart |
| `WALLFACER_DATABASE_POOL_URL` | | Address of a connection pooler in front of that database, if there is one. `WALLFACER_DATABASE_URL` stays the address of the database itself |
| `WALLFACER_BACKUP_DIR` | | Folder for a [backup each day](#backup-of-a-server) |
| `WALLFACER_URL`, `WALLFACER_SIGNIN…` | | How people sign in, see [below](#signing-in). Without them the server only passes on the comments of people with an account at latere.ai, and its page says what to set |

Computers that are [signed in at latere.ai](plan.md#with-an-account-at-latereai) can connect too. These variables say which sign-ins the server accepts from them:

| Variable | Default | Description |
|---|---|---|
| `AUTH_AUDIENCE` | `AUTH_CLIENT_ID`, or `wallfacer` | Whom a sign-in has to be meant for. It has to be the value that the connecting Wallfacers use, which is `wallfacer` unless they set `AUTH_AUDIENCE` or `AUTH_CLIENT_ID` |
| `AUTH_URL` | `https://auth.latere.ai` | Service that signs people in |
| `AUTH_JWKS_URL` | derived from `AUTH_URL` | Address of the public keys of that service |
| `AUTH_ISSUER` | | Issuer a sign-in must come from; not checked when empty |

Put the server behind a proxy that adds HTTPS and lets WebSocket connections through.

#### A second process that stands by

`wallfacer web` can run twice with the same `WALLFACER_DATABASE_URL` and the same settings, for example on two computers. One serves. The other stands by, and takes over within about a second when the first is stopped, crashes or loses its connection to the database. When the computer of the first is gone without a word, it takes 20 seconds, and with PostgreSQL 13 or older much longer. The connected computers and open pages connect again by themselves.

| Address | The one that serves | One that stands by |
|---|---|---|
| `/readyz` | 200 | 503, with the reason |
| `/livez` | 200 | 200 |
| All others | as usual | 503 |

Have your proxy send requests to where `/readyz` answers 200. Whether a process has to be started again is what `/livez` tells.

The process that was started last serves. To update the server, start the new version, wait until its `/readyz` answers 200, and stop the old one. A server with v0.8.0 or older does not stand by: stop it before you start the new version.

Without a database, do not run a second process. Each would have people and comments of its own.

#### Backup of a server

`wallfacer web backup` writes the whole database into one file. The server can run meanwhile. The command takes the database from `WALLFACER_DATABASE_URL`, as the server does. Without a name, the file goes into the folder in which you are. A file that is there already is never replaced.

To have one each day, set `WALLFACER_BACKUP_DIR` to a folder for this server alone. The last seven stay. When one fails, the log says so, and the server tries again after an hour.

To put a backup back:

1. Create an empty database, and set `WALLFACER_DATABASE_URL` to it.
2. Run `wallfacer web restore <file>`. Do this before a server uses the database: the command refuses one that has tables of a server already.
3. Start the server with this database.

Everything is as it was when the backup was made. People stay signed in and their computers connected. What was changed later is undone: whoever was removed from an organization after the backup is a member again, so remove them once more.

A file from before an update can be restored with the new version. An older version can refuse the file of a newer one. If a restore fails, the database stays empty.

The file has names, email addresses, comments and the text of tasks, and is not encrypted. Only the user who runs the command can read it. It opens no account: of sign-ins, invitations and connected computers it has only hashes. The settings of the server, such as the secrets of the services to sign in with, are not in it. What members keep on their own computers is in [their own backups](backup.md).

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

A sign-in asks for the name, the email address and the picture of a person, and for no access to anything they have there. The email address is shown to the members of their organizations and is not used to recognize them: whoever signs in with two services has two accounts, unless they add the second service under **Account › Sign-in**.

**Everybody whom a service lets in can sign in.** A new person gets an organization of their own and sees no other until somebody invites them. To let in fewer people, limit it at the service, as described below.

##### Register at Google

1. Open the [Google Cloud console](https://console.cloud.google.com/auth/clients), choose or create a project, and set up its consent screen when asked. **Internal** lets in the people of your Google Workspace only. **External** lets in every Google account once the app is published, and until then the test users that you list.
2. Under **Clients**, choose **Create client** and the type **Web application**.
3. Under **Authorized redirect URIs**, enter `<WALLFACER_URL>/signin/google/callback`, such as `https://wallfacer.example.com/signin/google/callback`.
4. Copy the client ID and the client secret into the settings.

Google accepts an address without `https://` only for `localhost`.

##### Register at GitHub

An OAuth app and a GitHub App both work. In your account or your organization, open **Settings › Developer settings**.

- **OAuth app**: choose **OAuth Apps › New OAuth app**. Enter the address of the server as **Homepage URL**, and `<WALLFACER_URL>/signin/github/callback` as **Authorization callback URL**. Every GitHub account can sign in.
- **GitHub App**: choose **GitHub Apps › New GitHub App**. Enter the address of the server as **Homepage URL**, and `<WALLFACER_URL>/signin/github/callback` as **Callback URL**. Turn off **Active** under **Webhook**, and give no permissions. **Only on this account** lets in the members of the organization that owns the app, **Any account** every GitHub account.

Then choose **Generate a new client secret**, and copy it and the client ID into the settings. A GitHub App also shows an App ID, which is another number and does not work here.

GitHub gives the email address only of people who show it on their profile. For the others it stays empty.

##### Register at another service

Create a client for a web application with the *authorization code* flow, and enter `<WALLFACER_URL>/signin/<service>/callback` as its redirect address, with the word from `WALLFACER_SIGNIN` in place of `<service>`. The issuer is the address below which the service has `/.well-known/openid-configuration`.

## Environment variables

Where a variable is read from depends on what it is for:

| Variables | Read from |
|---|---|
| Credentials, models and runtime knobs, and `WALLFACER_SERVER_API_KEY` | `~/.latere/.env` only |
| `AUTH_…` and `WALLFACER_COORDINATION…` | The environment that Wallfacer is started in, and then the file |
| The other operational ones, and those of the [flags](#flags-as-environment-variables) | The environment only |

Agents get what is in the file and in the environment, except `WALLFACER_SERVER_API_KEY`, `AUTH_CLIENT_SECRET` and `AUTH_COOKIE_KEY`.

### Credentials and models

| Variable | Description |
|---|---|
| `WALLFACER_MODEL` | Default model: `opus`, `gpt-6.2-sol`, `ollama/qwen3-coder`, or the name of an account (`latere`, `claude`, `openai`, `grok`, `others`) for its default model. A model of Latere has its name in front: `latere/anthropic/claude-opus-5.6`. `latere/quick`, `latere/thorough` and `latere/sustained` are the [agent at latere.ai](#the-agent-at-latereai). For other providers OpenCode is used, or Pi if that is missing; `pi:ollama/qwen3-coder` always uses Pi, and `pi:` alone its default model. [Settings › Models](#models) sets this and the next two |
| `WALLFACER_REVIEW_MODEL` | Model for reviews; empty: the default model |
| `WALLFACER_SMALL_MODEL` | Model for titles, summaries and commit messages; empty: the small one of the same account (`haiku`, `gpt-6-luna`), or the default model when it has none |
| `CLAUDE_CODE_OAUTH_TOKEN` | Claude OAuth token from `claude setup-token`; takes precedence over the API key |
| `ANTHROPIC_API_KEY` | Anthropic API key |
| `ANTHROPIC_AUTH_TOKEN` | Bearer token for a gateway. The page Settings does not show it |
| `ANTHROPIC_BASE_URL` | Custom Anthropic-compatible endpoint |
| `OPENAI_API_KEY` | OpenAI API key; not needed when Codex is signed in on this computer. Codex gets it as `CODEX_API_KEY` |
| `OPENAI_BASE_URL` | Custom OpenAI-compatible endpoint |
| `LATERE_API_KEY` | API key of the Latere platform |
| `LATERE_BASE_URL` | Another address for the models of Latere; empty: `https://api.latere.ai/v1/models` |
| `LATERE_AGENTS_URL` | Another address for the [agent at latere.ai](#the-agent-at-latereai); empty: `https://api.latere.ai` |
| `XAI_API_KEY` | xAI API key for Grok Build; not needed after `grok login` |
| `OPENCODE_SERVER_PASSWORD` | Reserved for a future OpenCode server-attach path |

Which model `claude` or `openai` stands for when no certain one is chosen:

| Variable | Description |
|---|---|
| `CLAUDE_DEFAULT_MODEL`, `CODEX_DEFAULT_MODEL` | The default model of Claude and of OpenAI |

### Runtime knobs

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_MAX_PARALLEL` | `3` | How many tasks run at the same time in a workspace |
| `WALLFACER_MAX_CHECKS` | `2` | How many commands of [hooks](workspaces.md#hooks) run at the same time |
| `WALLFACER_MAX_AGENTS` | `8` | How many agents run at the same time in all workspaces together. Further ones wait, and [Automation](automation.md) starts no task while so many tasks run. `0` is no limit |
| `WALLFACER_AGENT_NICE` | | Niceness applied to agent processes; negative disables |
| `WALLFACER_AGENT_SESSION_WINDOW_DAYS` | `30` | Default window for session cost analytics; 0 = all time |
| `WALLFACER_HOST_CLAUDE_BINARY` | found on `PATH` | Where the program `claude` is; likewise with `_CODEX_`, `_GROK_`, `_OPENCODE_` and `_PI_` |
| `WALLFACER_TERMINAL_ENABLED` | `true` | Integrated host terminal panel; set `false` to disable |
| `WALLFACER_KEEP_AWAKE` | `true` | Keeps the computer awake while Wallfacer runs; set `false` to let it sleep |
| `WALLFACER_CONNECT_LATERE` | `false` | Keeps this computer connected to latere.ai while Wallfacer runs, for [its agent](#the-agent-at-latereai). The switch in **Settings › Models** sets it, and asks you first |
| `WALLFACER_LOOK_FOR_UPDATES` | `true` | Asks GitHub once a day whether there is a newer version; set `false` to never ask |
| `WALLFACER_NOTIFY_WAITING` | `false` | Tells you when work waits for you; [Settings › Notifications](#notifications) sets this and the next three |
| `WALLFACER_NOTIFY_FAILING` | `false` | Tells you when a branch begins to fail |
| `WALLFACER_NOTIFY_PRODUCTION` | `false` | Tells you of new errors in production, and when an address is down |
| `WALLFACER_NOTIFY_DAY` | | The time at which you are told of your day, and the days of the week with 0 for Sunday, as in `08:30 1,2,3,4,5`. Without days it is every day |
| `WALLFACER_GITHUB_CLIENT_ID` | | Client ID of the GitHub App to connect through; [Settings › Connections](#github) sets this and the next two |
| `WALLFACER_GITHUB_APP` | | The name of that app in the address of its page on GitHub |
| `WALLFACER_GITHUB_URL` | `https://github.com` | Address of a GitHub Enterprise Server |

### Operational

| Variable | Default | Description |
|---|---|---|
| `WALLFACER_SERVER_API_KEY` | generated at `~/.latere/server-api-key` | Require `Authorization: Bearer <key>` on API requests. Being signed in does not replace the key. A [token of the sign-in service](#sign-in-oidc) does, for a client on the same machine only. SSE endpoints accept `?token=`. Without a configured key, one is generated on the first start and the file path is logged; `wallfacer status` and the e2e scripts read it from there. The browser receives the key through the page only over a loopback connection, so a client on another host opens `http://<host>:<port>/?token=<key>` once |
| `WALLFACER_DRIFT_TESTER` | off | Experimental spec drift pipeline: on task completion, an assessment agent classifies the linked spec as complete or stale instead of completing it directly |
| `WALLFACER_TOMBSTONE_RETENTION_DAYS` | `7` | Days soft-deleted tasks remain restorable from the Trash |
| `WALLFACER_MAX_TURN_OUTPUT_BYTES` | `8388608` | Per-turn output budget; longer output is truncated (0 = unlimited) |
| `WALLFACER_CONTAINER_CB_THRESHOLD` | `5` | Consecutive agent launch failures before the circuit breaker opens |
| `WALLFACER_CONTAINER_CB_OPEN_SECONDS` | `30` | Seconds the circuit breaker stays open before probing |
| `WALLFACER_WORKTREE_GC_INTERVAL` | `24h` | How often working copies that no task needs are removed, and files that were not used for 7 days are deleted (such as `6h`) |
| `WALLFACER_FLOWS_DIR` | `~/.latere/flows` | Directory scanned for user flow descriptors; loaded at startup, merged with the built-ins, and reloaded when the directory changes |
| `WALLFACER_AGENTS_DIR` | `~/.latere/agents` | Directory scanned for user agent descriptors; loaded and reloaded the same way |
| `WALLFACER_PROMPT_HISTORY_LIMIT` | | How many earlier versions of its text a task keeps |
| `WALLFACER_RETRY_HISTORY_LIMIT` | | Cap on retained retry records per task |
| `WALLFACER_COORDINATION_URL` | | Address of a server that shares [comments on specs](plan.md#with-an-account-at-latereai) between people with an account at latere.ai, `wss://<host>/api/coordination/ws`. It has no effect on a computer that has joined an [organization](#organizations) |
| `WALLFACER_COORDINATION` | on | Set `0` to keep Wallfacer from connecting to a server until somebody switches it on in the [Settings › Organizations](#organizations) |

### Sign-in (OIDC)

You can [sign in at latere.ai](getting-started.md#signing-in) without any of these. They are for another sign-in service of the same kind, and for programs that call the API with a token of the service: once one of these variables or `WALLFACER_COORDINATION_URL` is set, `wallfacer run` accepts such tokens. The variables are `AUTH_URL`, `AUTH_CLIENT_ID`, `AUTH_CLIENT_SECRET`, `AUTH_REDIRECT_URL`, `AUTH_COOKIE_KEY`, `AUTH_AUDIENCE` (whom a token for the API has to be made out to, by default the client ID), `AUTH_ISSUER`, and `AUTH_JWKS_URL`. What is not set is filled in for the public client of Wallfacer at latere.ai, which has no secret.

`AUTH_REDIRECT_URL` is where the service sends the browser back to, by default `http://localhost:<port>/callback` for the requested listen port. Wallfacer uses it only when the service gives no code. When Wallfacer listens on another port, because you chose it or because the port was taken, `/login` answers the error `redirect_sign_in_unavailable`, and the console says what to do instead. An explicitly set `AUTH_REDIRECT_URL` is used as given, whatever port the server is on. A service that signs programs in with a code, as latere.ai does, works on any port.

### Flags as environment variables

`LOG_FORMAT`, `LOG_LEVEL`, `ADDR`, `WALLFACER_HOME`, `DATA_DIR`, and `ENV_FILE` stand for the flags `-log-format`, `-log-level`, `-addr`, `-home`, `-data` and `-env-file` of `wallfacer run`. Every command that has the flag reads the variable too.

## Files and locations

With `-home` or `WALLFACER_HOME`, that folder takes the place of `~/.latere`.

Up to version 0.8.0 the folder was `~/.wallfacer`. If you have one, the first `wallfacer run` renames it to `~/.latere` and leaves a link in its old place, so your scripts, unfinished tasks and an earlier version still find it. When that is not possible, for example because Windows allows links only in developer mode, Wallfacer keeps using `~/.wallfacer` and says why when it starts.

| Path | Contents |
|---|---|
| `~/.latere/.env` | Credentials and runtime settings |
| `~/.latere/data/` | Task board state and events, and the [notes](notes.md) |
| `~/.latere/workspaces.json` | Workspace definitions |
| `~/.latere/hook-trust.json` | Which [hooks in repositories](workspaces.md#hooks-in-the-repository) you have allowed. It is in no backup |
| `~/.latere/worktrees/` | The [working copies](workspaces.md#the-working-copy-of-a-task) of the tasks |
| `~/.latere/prompts/` | [Instructions](#instructions) that you changed |
| `~/.latere/agent-sessions/` | Chat and Plan session history |
| `~/.latere/github.secret` | The connection to GitHub, unless it is in the keyring |
| `~/.latere/devices.json` | The [other devices](other-devices.md) that may use the console, without their keys |
| `~/.latere/linear.secret` | The key for Linear, unless it is in the keyring |
| `~/.latere/slack.secret` | The address in Slack that takes notifications, unless it is in the keyring |
| `~/.latere/server.json` | The organizations that this computer has joined, with their servers, and as whom |
| `~/.latere/server-….secret` | The token for each of them, unless it is in the keyring |
| `~/.latere/calendars/` | Your events, what is planned for them, and what was read from connected calendars |
| `~/.latere/calendar-….secret` | The addresses of calendars and connections to Google, unless they are in the keyring |
| `~/.latere/notices.json` | The notifications of the last two weeks, which the [Inbox](inbox.md) lists |
| `~/.latere/recording.json` | How recordings are transcribed, and how long they are kept |
| `~/.latere/speech-service.secret` | The transcription service, with its key, unless it is in the keyring |
| `~/.latere/backup.json` | The folder for [backups](backup.md), and how the last ones went |
| `~/.latere/before-restore-…/` | What a restored backup has replaced. You can delete it |
| `~/.latere/before-migration-…/` | What an [update](#after-an-update) has converted, as it was. You can delete it |
| `~/.latere/format.json`, `~/.latere/data/format.json` | In which form the files are stored |
| `~/.latere/moved.json` | Where this folder was before, if it was moved |
| `~/.latere/server.lock` | Keeps a backup from being restored while Wallfacer runs |
| `~/.latere/data/running/` | Which Wallfacer has these tasks, and its address while it runs |
| `~/.latere/latere-organizations.json` | The names of your organizations at latere.ai |
| `~/.latere/processes/` | Which agents run at the moment, so that none of them goes on when Wallfacer is killed |
| `~/.latere/tmp/` | Temporary files, while Wallfacer runs. If it is killed, the next start deletes them |
| `~/.config/latere/auth-token.json` | The sign-in at latere.ai, shared with the `latere` command. `XDG_CONFIG_HOME` names another folder for `~/.config`, and `LATERE_AUTH_TOKEN_FILE` another file |

### After an update

When a new version stores something in another form, it converts your tasks, chats and settings once, the first time you start it. A folder that has tasks outside of `~/.latere`, set with `-data` or `DATA_DIR`, is converted when you first start with it.

Each file that was changed is kept as it was in `before-migration-` and the time, in the same folder. Delete it when everything is as you expect.

Stop the earlier version before you start the new one. While it runs at the same address, the new one does not start.

If something cannot be converted, Wallfacer does not start and says which file it is about. Start it again after you have repaired that; what is converted already stays so.

To go back to the earlier version:

1. Stop Wallfacer.
2. Copy what is in `before-migration-…` to where it was. Of the settings it has only the lines that were changed: add them to your `.env`.
3. Delete `format.json` in `~/.latere` and in `~/.latere/data`, so that the next update converts the files again.
4. Install and start the earlier version.

Tasks and chats that went on after the update are then as they were before it.

From version 0.8.0 or before, the [working copies](workspaces.md#the-working-copy-of-a-task) of tasks that have begun are converted as well, and the earlier version cannot go on with them. Accept or cancel these tasks before you go back.

## Keyboard shortcuts

Press `?` for this list. Keys without `Cmd` or `Ctrl` do nothing while you write in a field or while a dialog is open.

### Everywhere

| Key | Action |
|---|---|
| `Cmd+K` / `Ctrl+K` | Search and run commands |
| `Cmd+Shift+O` / `Ctrl+Shift+O` | New chat |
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
| `d` | Merge |
| `r` | Resume or retry |
| `p` | Plan |

### In Plan

| Key | Action |
|---|---|
| `d` | Dispatch the open spec |
| `b` | Break the open spec down |

### While writing

| Key | Action |
|---|---|
| `Enter` | Send a message in a chat or on a task, see **Send with** in the settings. `Shift+Enter` begins a new line |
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
