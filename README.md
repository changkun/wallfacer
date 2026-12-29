# Wallfacer

**Full autonomy when you trust it. Full control when you don't.** The [website](https://changkun.de/tools/wallfacer/) shows it in a short film.

[![CI](https://github.com/changkun/wallfacer/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/changkun/wallfacer/actions/workflows/ci.yml)
[![Frontend](https://github.com/changkun/wallfacer/actions/workflows/frontend.yml/badge.svg?branch=main)](https://github.com/changkun/wallfacer/actions/workflows/frontend.yml)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/changkun/wallfacer?display_name=tag&logo=github)](https://github.com/changkun/wallfacer/releases)
[![License](https://img.shields.io/github/license/changkun/wallfacer)](./LICENSE)
[![Stars](https://img.shields.io/github/stars/changkun/wallfacer?style=social)](https://github.com/changkun/wallfacer/stargazers)
[![Last Commit](https://img.shields.io/github/last-commit/changkun/wallfacer)](https://github.com/changkun/wallfacer/commits/main)

Wallfacer is an autonomous engineering platform. Agents write code faster than anyone can read it, so it brings the engineering around the code as well. Talk an idea through in a chat, write it down as a spec and split it into tasks. Agents carry them out side by side, other agents check the result, and what passes is merged and pushed. You decide how much of this happens by itself: each step has a switch.

It is open source and runs on your computer, with the accounts you already have: Claude, OpenAI, Cursor or another provider. You choose a model, and Wallfacer runs it. Most of Wallfacer was built with Wallfacer.

| ![The board, with a column for each state of a task](./assets/overview-board.png) |
|:--:|
| *The board: every task in the column of its state, each with an agent of its own* |

| ![An open spec beside the list of all specs](./assets/overview-spec.png) |
|:--:|
| *The plan: specs you write together with an agent, before there is code* |

## Quick start

```bash
curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh
```

```bash
wallfacer run
```

You need Git and one account for the models, such as a Claude subscription or an OpenAI API key. `run` opens the console in the browser, where you choose the folder to work in. **Settings › Models** says what an account still needs. If something does not work, `wallfacer doctor` checks the setup. [Getting Started](docs/guide/getting-started.md) leads from there to the first finished task.

## How it works

1. **Write a task.** Say what should change and how to see that it is right.
2. **An agent works on it** in its own copy of the project, on its own branch. Your files stay as they are, and many tasks can run at once.
3. **Look at the result.** The diff, every step of the agent, a summary, the cost and the time are all there. Comment on a line or write to the agent, and it goes on. A second agent can test the result, or several can review it.
4. **Merge it.** Wallfacer commits the work and puts it into your branch.

Larger work starts as a [spec](docs/guide/plan.md), which an agent can improve, split into parts and turn into tasks that wait for each other. [Agents and workflows](docs/guide/agent-graph.md) set who works on a task, who checks the work, and with which model. [Routines](docs/guide/routines.md) start tasks on a schedule, and [automation](docs/guide/automation.md) starts, tests, submits and repeats them without you.

## Documentation

- [User guide](docs/guide/usage.md): all pages in the order in which to read them, from [Getting started](docs/guide/getting-started.md) on. The [website](https://changkun.de/tools/wallfacer/docs/) and the console, under Docs, have it too.
- [Configuration](docs/guide/configuration.md): settings, commands, variables and shortcuts.
- [Internals](docs/internals/internals.md): the architecture, the [HTTP API](docs/internals/api-and-transport.md), and how the parts work.
- [Contributing](CONTRIBUTING.md): build, test and send a change. [Known problems](BUGS.md) and the [design documents](specs/README.md) say what is open and what is planned.

## Status

Wallfacer is not at 1.0 yet. Commands, settings, the HTTP API and the files under `~/.wallfacer/` can change between releases; the [changelog](CHANGELOG.md) says what did.

## License

[MIT](LICENSE)
