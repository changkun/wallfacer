SHELL            := /bin/bash

# Load .env if it exists
-include .env
export

.PHONY: build build-binary server frontend-build api-contract fmt hooks check lint-js lint-truncate lint-dead test-all lint-all test-frontend e2e-lifecycle e2e-dependency-dag ui-test demo-answers demo-test site site-dev site-test site-deploy web-run

# Full build gate: fmt + frontend assets + the shared bar and the repo's own
# checks + binary.
build: fmt frontend-build lint-all build-binary

# Build the wallfacer Go binary.
# Pass VERSION= to embed a version (e.g., make build-binary VERSION=0.0.6).
VERSION ?=
LDFLAGS := -s -w
ifneq ($(VERSION),)
LDFLAGS += -X latere.ai/x/wallfacer/internal/cli.Version=$(VERSION)
endif

build-binary: frontend-build
	go build -trimpath -ldflags "$(LDFLAGS)" -o wallfacer .

# Build and run the Go server natively.
server:
	go build -o wallfacer . && ./wallfacer run

# Regenerate derived API artifacts from the contract definition.
# Run this after editing internal/apicontract/routes.go.
# Staleness is enforced automatically by the tests in internal/apicontract/generate_test.go.
# The route registration test verifies every contract route has a handler.
api-contract:
	go run scripts/gen-api-contract.go
	go test ./internal/edge/ -run TestContractRoutes_AllRegisteredInMux -count=1

# Build the Vue frontend SPA into frontend/dist/ for embedding. The binary
# embeds all:frontend/dist, so the tracked frontend/dist/PLACEHOLDER.txt keeps
# a plain `go build` and `go test` compiling on a clone that has not built it.
frontend-build:
	cd frontend && bun install --frozen-lockfile && bun run build

# Format all Go source files in place.
fmt:
	gofmt -w .

hooks:                                                                   ## Install git hooks (the pre-commit delegates to lateregate)
	git config core.hooksPath .githooks
	@echo "installed git hooks (core.hooksPath=.githooks)"

# ---- The shared bar -------------------------------------------------------
# Every Go gate lives in lateregate, pinned as a tool in go.mod: formatting,
# modernizers, golangci-lint against the shared config, vet and the suite, the
# race detector, the hermetic and clean-TMPDIR runs, per-package coverage,
# govulncheck, the cgo and outbound-client scans. `make check` is a name for
# `go tool lateregate` and nothing else; `go tool lateregate list` prints the
# plan. Decisions and dated waivers live in .lateregate.yaml, and only the
# bar honours them: `go tool lateregate <gate>` runs one gate as if nothing
# were waived, which is why no target here names a single gate.
check:
	@go tool lateregate

# ---- This repository's own checks ----------------------------------------
# Type-check the Vue frontend (vue-tsc --noEmit).
lint-js:
	cd frontend && bun run typecheck

# Guardrail against byte-index truncation of strings, which can cut inside a
# multi-byte UTF-8 sequence and surface as U+FFFD in API responses and logs.
lint-truncate:
	@./scripts/lint-truncate.sh

# Code that nothing uses: functions of the server that no program reaches, and
# files, exports and packages of the console. What may stay is allowed with its
# reason, in scripts/lint-dead.sh and frontend/knip.jsonc.
lint-dead:
	@./scripts/lint-dead.sh
	cd frontend && bun run unused

# Run Vue SPA unit tests under frontend/.
test-frontend:
	cd frontend && bun run test

# ---- The website ----------------------------------------------------------
# https://changkun.de/tools/wallfacer/ is the folder site/dist, see
# site/README.md. The server hands out files and needs no restart.

site:                                                                    ## Build the website into site/dist/
	cd site && bun install --frozen-lockfile && bun run build
	cd frontend && bun install --frozen-lockfile && bun run build:demo --logLevel error

site-dev:                                                                ## Show the website on http://localhost:8480 while editing it
	cd frontend && bun install --frozen-lockfile
	cd site && bun install --frozen-lockfile && bun run dev

site-test:
	cd site && bun install --frozen-lockfile && bun run check && bun run test

# GitHub builds and publishes what the branch `website` points to, see
# .github/workflows/website.yml. No key of the server is needed here.
SITE_REF ?=
site-deploy:                                                             ## Publish the website of the newest release, or of SITE_REF=
	git fetch --quiet --tags origin
	ref="$(SITE_REF)"; \
	ref="$${ref:-$$(git tag --list 'v*' --sort=-v:refname | grep -v -m1 -e -)}"; \
	git cat-file -e "$$ref:.github/workflows/website.yml" || { \
	  echo "$$ref has no workflow for the website: start the one of main at GitHub, with $$ref" >&2; exit 1; }; \
	git push --force origin "$$ref^{commit}:refs/heads/website"

# The shared bar plus the frontend typecheck and the guardrails.
lint-all: check lint-js lint-truncate lint-dead

# Everything CI runs: the whole shared bar, the frontend suite and typecheck,
# and the repo-specific guardrails.
test-all: check test-frontend lint-js lint-truncate lint-dead site-test

# End-to-end: task lifecycle (create, run, archive) for both Claude and Codex.
# Requires a running wallfacer server with valid credentials.
# Usage:
#   make e2e-lifecycle                  # both agents
#   make e2e-lifecycle SANDBOX=claude   # claude only
SANDBOX ?=
e2e-lifecycle:
	sh scripts/e2e-lifecycle.sh $(SANDBOX)

# End-to-end: dependency DAG (8 tasks with fan-out/fan-in, conflict resolution, autoimplement).
# Requires a running wallfacer server. Pass WORKSPACE= pointing at a fresh git repo.
# Usage:
#   WORKSPACE=$$(mktemp -d) && git -C $$WORKSPACE init -b main && git -C $$WORKSPACE commit --allow-empty -m init
#   make e2e-dependency-dag WORKSPACE=$$WORKSPACE
e2e-dependency-dag:
ifndef WORKSPACE
	$(error WORKSPACE is required. Create a fresh git repo and pass its path.)
endif
	sh scripts/e2e-dependency-dag.sh $(WORKSPACE)

# Opens every screen of the console on demo data in a browser and checks it, see
# frontend/scripts/ui-shots/README.md. SKIP_BUILD=1 uses the ./wallfacer that is
# there.
#   make ui-test
#   SKIP_BUILD=1 make ui-test
ui-test:
	bash frontend/scripts/ui-shots/ui-test.sh

# The console runs on the website without a server, see frontend/demo/README.md. Its
# answers are recorded from the real server on the same demo data.
demo-answers:                                                            ## Record the answers for the demo of the website again
	bash frontend/scripts/ui-shots/demo.sh node record-demo.mjs --out "$(CURDIR)/frontend/demo/recording" --from "$(CURDIR)/frontend/demo"

demo-test:                                                               ## Open every page of the demo and play its stories in a browser
	bash frontend/scripts/ui-shots/demo-test.sh

# ---- wallfacer web, the server for several people ----

web-run:                                                                 ## Run wallfacer web locally
	go run . web -addr :8080

# A release is made with `go tool lateregate release v0.7.0`, which moves the
# notes of CHANGELOG.md into a section for the version, commits, tags and pushes.
# The tag starts .github/workflows/release.yml. See
# docs/internals/development.md.
