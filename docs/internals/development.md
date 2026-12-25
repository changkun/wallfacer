# Development Setup

This page explains how to build Wallfacer from its source, how to work on the server and on the console, what the checks are, and how a release is made. The conventions for code and commits are in [AGENTS.md](../../AGENTS.md).

## What you need

- Go 1.27 or newer
- [Bun](https://bun.sh), which installs, builds and tests the console
- the `claude` program and a sign-in or key for it, to run real tasks; `codex`, `cursor-agent`, `opencode` and `pi` are optional

## Build and run

```bash
git clone https://github.com/changkun/wallfacer.git
cd wallfacer
make build-binary      # the console, then the program with the console inside
./wallfacer run
```

The console is a part of the program: `make frontend-build` writes it to `frontend/dist/`, and `go build` embeds that folder. A plain `go build .` on a fresh clone works, but its server has no console, and says so in the log. `make server` builds the program and starts it with the console that was built last.

The first start creates `~/.wallfacer/.env`. Credentials go into that file or into the Harness tab of the settings, see [Configuration](../guide/configuration.md#harness-tab).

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

The development server of Vite, `make web-dev`, reloads a page as you edit it, but it shows the public website only. Whether a page is the console, and with which key it talks to the server, is written into the page by the Go server, which does not take part there.

## Generated files

| After a change to | Run | It writes |
|---|---|---|
| a route in `internal/apicontract/routes.go`, or a type marked `//ts:export` | `make api-contract` | `docs/internals/api-contract.json` and `frontend/src/api/types.gen.ts` |
| the fields of `Task` in `internal/store/models.go` | `go generate ./internal/store/` | `internal/store/tasks_clone_gen.go` |

A test fails when one of the first two is out of date.

## Checks

| Command | What it runs |
|---|---|
| `make check` | all checks of the Go code |
| `make test-frontend` | the tests of the console |
| `make lint-js` | the type check of the console |
| `make lint-truncate` | a search for text cut at a byte, which can split a character |
| `make test-all` | all of the above; run it before you push |
| `make ui-test` | every screen on demo data in a real browser |
| `make build` | formats the code, runs all but the tests of the console, and builds |

On GitHub, `ci.yml` runs the Go checks on Linux, macOS and Windows, and `frontend.yml` the others, `make ui-test` included.

The Go checks are a tool of their own, `lateregate`, which several projects share. Its version is in `go.mod`, so nothing has to be installed. `go tool lateregate list` prints which checks run here and why others do not. `go tool lateregate <check>` runs one of them. What this repository decided about them is in `.lateregate.yaml`. An exception there has an end date, and the check runs again after it.

`make hooks` installs two Git hooks. Before a commit, the staged Go files are checked for format. Before a push, the changed packages are checked with golangci-lint, and a release tag without notes is refused.

### Tests never touch your account

A test must not read your sign-in, your settings or `~/.wallfacer`, and must not start a real agent, which could spend money on your account. `testenv.RunIsolated` in `internal/testenv` takes care of both. It points the home folder at a temporary one and removes every folder from `PATH` that holds an agent program. A package whose tests could reach either calls it from `TestMain`. Tests in `internal/testenv`, `internal/handler` and `internal/cli` fail when the protection is missing. A test that needs an agent gives the path of a stand-in. One that needs a git repository gets it from `testrepo`, and one that waits for something uses the limit of `testwait`, both in `internal/testenv`.

### Tests that do not run by themselves

Some tests are skipped or left out of a usual run, so a green run does not cover them:

| Test | Runs when |
|---|---|
| The PostgreSQL storage: `internal/store/postgres` and the comment store in `internal/coordinator` | `WALLFACER_TEST_DATABASE_URL` names a PostgreSQL database that may be emptied. GitHub has none. |
| A real run of Cursor, OpenCode and Pi, in `internal/harness` and `internal/executor` | you name the build tag, for example `go test -tags cursor_integration ./internal/harness/`. The others are `opencode_integration` and `pi_integration`. They cost tokens. |
| `make e2e-lifecycle`, `make e2e-dependency-dag WORKSPACE=<new repository>` | you start them, with a server running. They run real agents. |
| `scripts/e2e-auth-flow.sh` | you start it, with a server in cloud mode. It asks for an email address and the code that is sent there. |

```bash
WALLFACER_TEST_DATABASE_URL='postgres://user:pass@localhost:5432/wallfacer_test?sslmode=disable' \
  go test ./internal/store/postgres/ ./internal/coordinator/
```

## The public site

`wallfacer web` is the server behind wf.latere.ai. What it does is in [Coordination](auth-and-identity.md#coordination). `make web-run` starts it on port 8080, and `make web-docker` builds its image.

## Making a release

Write what changed for the users under `Unreleased` in `CHANGELOG.md` while you work. Then:

```bash
go tool lateregate release v0.7.0
```

It refuses while the checks on GitHub are not green. It moves the notes into a section for the version, commits, tags, and pushes both. A pushed tag that begins with `v` starts `.github/workflows/release.yml`:

```mermaid
flowchart LR
    verify["verify: type check, build"] --> binary["binary: Linux and macOS on amd64 and arm64, Windows on amd64"]
    verify --> image["image: ghcr.io/changkun/wallfacerd"]
    image --> deploy["deploy: wf.latere.ai, then a check of the live site"]
    binary --> release["release: GitHub release"]
    deploy --> release
```

- The release is published last, so there is none when the site could not be updated.
- Its text is the section of `CHANGELOG.md` for the tag, followed by the result of the check of the live site (`tools/smoke/release.sh`). Without such a section the workflow fails.
- The programs come with checksums and a list of all dependencies, both signed.
- A tag with a suffix, such as `v0.7.0-rc.1`, becomes a pre-release.

The version is put into the program when it is linked, as `internal/cli.Version`. A build without one calls itself `dev`.

`make release-prod` updates the site from your own computer when the workflow cannot. It builds the image, pushes it and changes the running deployment, so it needs access to both.
