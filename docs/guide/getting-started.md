# Getting Started

This page leads from the installation to a first answer about your project and a first finished task. It takes about ten minutes.

## What you need

- macOS, Linux or Windows.
- **Git**. A folder without git works too, but without branches, merging and pushing. On Windows, install [Git for Windows](https://gitforwindows.org): with an API key of Latere, the commands of an agent run in the shell that comes with it.
- **One account** for the models that your agents use. With an API key of Latere there is nothing else to install. For most others, Wallfacer uses the program of the provider:

| Account | What to install |
|---|---|
| Latere, with an API key | Nothing |
| Latere, with a sign-in, on macOS or Linux | The `latere` command; see [The agent at latere.ai](configuration.md#the-agent-at-latereai) |
| Claude, with a subscription or an API key | Claude Code: `npm i -g @anthropic-ai/claude-code` |
| OpenAI, with a ChatGPT plan or an API key | Codex: `npm i -g @openai/codex` |
| Grok Build | [Grok Build](https://docs.grok.com/build/overview) for the terminal |
| Google, xAI and other providers, or models on this computer | [OpenCode](https://opencode.ai/docs/) or [Pi](https://pi.dev) |

You can add others later. After that you only choose models; see [Configuration](configuration.md#models).

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh
```

The script puts the newest release into `/usr/local/bin`, or into `~/.local/bin` when it may not write there. `WALLFACER_INSTALL_DIR` names another folder and `WALLFACER_VERSION` another release. You can also download the program from the [releases page](https://github.com/changkun/wallfacer/releases). It is a single file, with the console and this guide inside: rename it to `wallfacer` (on Windows `wallfacer.exe`), move it to a folder on your `PATH`, and on Linux and macOS make it executable with `chmod +x`.

To update, stop Wallfacer, run the same command again, and start it. Your tasks and settings stay. When there is a newer version, [Settings › This computer](configuration.md#this-computer) says so and shows the command for the folder in which your Wallfacer is.

## Start

```bash
wallfacer run
```

The console opens in the browser at `http://localhost:8080`. `-addr :9090` chooses another port, and `-no-browser` opens nothing. If something does not work, `wallfacer doctor` checks the setup: a line with `[!]` names something to fix, and one with `[ ]` something optional that is missing.

1. **Open the folder** the agents should work in. If you start Wallfacer in your project, the first page shows it with its branch, and **Open** opens it. If your account is connected already, an agent then looks through the project and proposes three tasks in the [chat](chat.md). **Other folder** opens another one, and no agent starts. The folder becomes your first [workspace](workspaces.md). More folders and workspaces can follow later.
2. **Connect your account**, unless you already use its program on this computer: then its sign-in is used. **Settings › Models** has a row for each account. Press it to sign in, to enter an API key, or to see how to install a program that is missing. **Test** asks an agent a short question and says whether it works.

## The first answer

The console opens on the page of your first [project](projects.md), with a chat. Ask something about your project, or press one of the lines below the field:

- **Explain project** says what it does, draws its parts and shows where to begin.
- **Find bug** looks for one that is real and says how it comes to it.
- **Next steps** names three things that are worth doing, with the reason.
- **Review changes** is there when something is not committed yet.

The names of files in an answer are links. When something should be changed, the agent proposes tasks below its answer. **Start** has an agent do one, in a copy of your project, and the line then says how far it is. Press it to look at the changes.

## The first task of your own

![The board](images/board.png)

1. Open the **Board**, press `n` and write what should be done, as you would tell a colleague: what is wrong, where, and how to see that it is right. `@` offers the files of the project.
2. Press **Backlog** in the field, choose **Now** and press **Start**. Wallfacer makes a copy of the project for this task and starts the agent in it. Your own files do not change.
3. Open the card to watch. **Activity** shows each step.
4. When the agent has finished, the card moves to **Waiting**. Look at **Changes**. If something is not right, click the number of a line to comment on it, or write to the agent; it goes on where it stopped. **Review** lets a second agent check the result.
5. Press **Merge**. The changes are committed and merged into your branch. The board shows how many commits your branch is ahead of the remote, with a button to push them.

If a task fails, its card says why; **Resume** and **Retry** try it again.

## Signing in

Everything above works without an account, and Wallfacer asks for none. To share [comments on specs](comments.md#in-a-team) with others, or a board with your team, connect the computer to a server that one of you runs: enter its address in **Settings › Organizations**. [Connecting to a server](plan.md#connecting-to-a-server) has the steps.

If you have an account at latere.ai, sign in from the menu at the bottom of the sidebar: it shows a code, which you confirm on the page of latere.ai. Without the console, run `wallfacer auth login` in a terminal. With this sign-in, the [agent at latere.ai](configuration.md#the-agent-at-latereai) can work on your tasks without an API key.

There is one sign-in for the computer. The console, `wallfacer auth login` and the `latere` command share it, and whoever signs in or out with one of them does so for all. **Sign out** ends the sign-in; `latere logout` also disconnects the computer from Latere and deletes the model keys that the `latere` command has made.

You see all your workspaces, whoever is signed in. A workspace can belong to one of your organizations at latere.ai: choose it as **Owner**, under **Team** in the settings of the workspace.

## Where things are kept

Everything Wallfacer stores is in `~/.latere/`: the settings and keys in `.env`, tasks and their history in `data/`, the copies of the project in `worktrees/`. [Configuration](configuration.md#files-and-locations) lists the rest. The sign-in to latere.ai is where the `latere` command keeps it, in `~/.config/latere/`.

## Where to go on

- [Concepts](concepts.md): how workspaces, tasks, specs and agents fit together
- [Board](board.md): everything you can do with a task
- [Automation](automation.md): let Wallfacer start and merge tasks by itself
- [Configuration](configuration.md): settings, commands and shortcuts
