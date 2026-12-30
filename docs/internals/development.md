# Development Setup

This page explains how to build Wallfacer from its source, how to work on the server and on the console, what the checks are, and how a release is made. The conventions for code and commits are in [AGENTS.md](../../AGENTS.md).

## What you need

- Go 1.27 or newer
- [Bun](https://bun.sh), which installs, builds and tests the console
- one of the programs `claude`, `codex`, `cursor-agent`, `opencode` or `pi`, with a sign-in or key for it, to run real tasks

## Build and run

```bash
git clone https://github.com/changkun/wallfacer.git
cd wallfacer
make build-binary      # the console, then the program with the console inside
./wallfacer run
```

The console is a part of the program: `make frontend-build` writes it to `frontend/dist/`, and `go build` embeds that folder. A plain `go build .` on a fresh clone works, but its server has no console, and says so in the log. `make server` builds the program and starts it with the console that was built last.

The first start creates `~/.wallfacer/.env`. Keys go into that file or into **Settings › Models**, see [Configuration](../guide/configuration.md#models).

## Working on the console

After a change under `frontend/src/`, build again and restart:

```bash
make frontend-build && make server
```

To see the console without your own tasks, and without starting a real agent:

```bash
frontend/scripts/ui-shots/demo.sh bash
```

This starts the server on demo data, with a home folder of its own and an agent that ends at once, until you close the shell. The [README beside it](../../frontend/scripts/ui-shots/README.md) also explains the browser checks and how the pictures of the guide are made.

The development server of Vite reloads a page as you edit it. Start `AUTH_URL=https://auth.latere.ai wallfacer run` on port 8080, sign in there, and open `http://localhost:5173` after `cd frontend && bun run dev`. The sign-in is needed because the key of the server is only in the page that the Go server hands out. `WF_PROXY` names another address than `http://localhost:8080`.

## Generated files

| After a change to | Run | It writes |
|---|---|---|
| a route in `internal/apicontract/routes.go`, the body or the answer of a handler, or a type marked `//ts:export` | `make api-contract` | `docs/internals/api-contract.json`, and `types.gen.ts` and `routes.gen.ts` in `frontend/src/api` |
| the fields of `Task` in `internal/store/models.go` | `go generate ./internal/store/` | `internal/store/tasks_clone_gen.go` |

A test fails when one of the first two is out of date.

## Checks

| Command | What it runs |
|---|---|
| `make check` | all checks of the Go code |
| `make test-frontend` | the tests of the console |
| `make lint-js` | the type check of the console |
| `make lint-truncate` | a search for text cut at a byte, which can split a character |
| `make lint-dead` | a search for code that nothing uses, or only a test: functions of the server, and files, exports and packages of the console. What may stay is allowed with its reason, in `scripts/lint-dead.sh` and `frontend/knip.jsonc` |
| `make test-all` | all of the above; run it before you push |
| `make ui-test` | every screen on demo data in a real browser |
| `make demo-test` | every page and story of the demo of the website in a real browser, see `frontend/demo/README.md` |
| `make build` | formats the code, runs all but the tests of the console, and builds |

On GitHub, `ci.yml` runs the Go checks on Linux, macOS and Windows, and `frontend.yml` the others, `make ui-test` and `make demo-test` included.

The Go checks are a tool of their own, `lateregate`, which several projects share. Its version is in `go.mod`, so nothing has to be installed. `go tool lateregate list` prints which checks run here and why others do not. `go tool lateregate <check>` runs one of them. What this repository decided about them is in `.lateregate.yaml`. An exception there has an end date, and the check runs again after it.

`make hooks` installs two Git hooks. Before a commit, the staged Go files are checked for format. Before a push, the changed packages are checked with golangci-lint, and a release tag without notes is refused.

### Tests never touch your account

A test must not read your sign-in, your settings or `~/.wallfacer`, and must not start a real agent, which could spend money on your account. `testenv.RunIsolated` in `internal/testenv` takes care of both. It points the home folder at a temporary one and removes every folder from `PATH` that holds an agent program. A package whose tests could reach either calls it from `TestMain`. Tests in `internal/testenv`, `internal/handler`, `internal/edge` and `internal/cli` fail when the protection is missing. A test that needs an agent gives the path of a stand-in. One that needs a git repository gets it from `testrepo`, and one that waits for something uses the limit of `testwait`, both in `internal/testenv`.

### Tests that do not run by themselves

Some tests are skipped or left out of a usual run, so a green run does not cover them:

| Test | Runs when |
|---|---|
| The PostgreSQL storage: `internal/store/postgres`, the comment store in `internal/coordinator`, the people in `internal/server/directory`, and two processes at one database and the backup in `internal/server` and `internal/cli` | `WALLFACER_TEST_DATABASE_URL` names a PostgreSQL server and a user who may create databases. Each test makes one of its own and deletes it. |
| A real run of Cursor, OpenCode and Pi, in `internal/harness` and `internal/executor` | you name the build tag, for example `go test -tags cursor_integration ./internal/harness/`. The others are `opencode_integration` and `pi_integration`. They cost tokens. |
| `make e2e-lifecycle`, `make e2e-dependency-dag WORKSPACE=<new repository>` | you start them, with a server running. They run real agents. |
| `scripts/e2e-auth-flow.sh` | you start it, with `wallfacer run` on this computer. It asks for an email address and the code that is sent there. |

```bash
WALLFACER_TEST_DATABASE_URL='postgres://user:pass@localhost:5432/postgres?sslmode=disable' \
  go test ./internal/store/postgres/ ./internal/coordinator/ ./internal/server/... ./internal/cli/
```

## The website

<https://changkun.de/tools/wallfacer/> is a folder of files that `make site` builds from [site/](../../site/README.md): the start page, this documentation and the changelog. It is not part of the program. `make site-dev` shows it while you edit, and CI builds it and follows its links. A release publishes it, and `make site-deploy` does so at any other time; see [Publishing](../../site/README.md#publishing).

## Making a release

Write what changed for the users under `Unreleased` in `CHANGELOG.md` while you work. Then:

```bash
go tool lateregate release v0.7.0
```

It refuses while the checks on GitHub are not green. It moves the notes into a section for the version, commits, tags, and pushes both. A pushed tag that begins with `v` starts `.github/workflows/release.yml`:

```mermaid
flowchart LR
    verify["verify: type check, build"] --> binary["binary: Linux and macOS on amd64 and arm64, Windows on amd64"]
    binary --> release["release: GitHub release"]
```

- The text of the release is the section of `CHANGELOG.md` for the tag. Without such a section the workflow fails.
- The programs come with checksums and a list of all dependencies, both signed.
- A tag with a suffix, such as `v0.7.0-rc.1`, becomes a pre-release.

The version is put into the program when it is linked, as `internal/cli.Version`. A build without one calls itself `dev`.
