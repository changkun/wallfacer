# Contributing to Wallfacer

This guide is for developers and contributors working on Wallfacer itself. If
you only want to *use* Wallfacer, start with the [User Manual](docs/guide/usage.md).

## Orientation

- **[Technical Internals](docs/internals/internals.md)** maps the codebase:
  architecture, packages, the life of a task, storage and the HTTP API. Read it
  first.
- **[AGENTS.md](AGENTS.md)** holds the rules for code, tests, commits and
  writing. They apply to people and to coding agents.
- **[Development Setup](docs/internals/development.md)** has every command, the
  checks and how a release is made.
- **[Specs](specs/README.md)** lists what is being designed.

## Build and test

```bash
make server         # build and run the server with the console built last
make build          # format, check and build everything, console included
make test-all       # every check but the browser ones; run it before you push
make ui-test        # every screen of the console on demo data in a browser
```

A plain `go build` skips the checks, and CI runs them.

## Sending a change

- Every bug fix has a test that fails without the fix.
- A commit holds one logical change. Its first line is
  `scope: what is now true`, for example `runner: a stopped task keeps its
  worktree`, and a description follows after an empty line.
- A change of a route, a flag, a variable, a stored field or a screen changes
  its document too: [`docs/guide/`](docs/guide/) for users,
  [`docs/internals/`](docs/internals/) for contributors.
- After a change of a route, `make api-contract` writes the types that the
  console and its tests are checked against. [Adding a
  Route](docs/internals/api-and-transport.md#adding-a-route) has the steps.

## Writing

Every sentence Wallfacer emits or carries is written for one reader, and the
register follows the reader:

- User, a person or a coding harness: CLI output, API error `message`, the
  frontend copy, the User Manual under `docs/guide/`. Short and plain: what
  happened and what to do next, naming a command or a page, never a package,
  a function, a table, or a Kubernetes object.
- Contributor, someone changing Wallfacer: specs, this file, package
  documentation, commit messages, source comments. Precise, in the project's
  own terms, with the reason a design is what it is.
- Developer, someone debugging a running system: logs, traces, task events,
  startup failures. Exact and complete: object, operation, observed value,
  expected value, and the underlying error.

Copy on a screen uses the words that other software uses for the same thing:
"Start command: not set" with the button "Add", not "How the app starts: not
said yet" with "Say it now". Before you rewrite a sentence there, try to delete
it: a title needs a help text only where a person could choose wrongly without.

An error has one code, one fixed user sentence in `message`, and one
developer detail in a separate field shown only on request. The canonical
statement, worked examples, and the review checklist are in the registers
document in pkg:
https://github.com/latere-ai/pkg/blob/main/docs/writing/registers.md
The rule applies to new text and to reviews; existing text is fixed as it is
touched.
