# Working in this repository

Wallfacer is a Go server and command line (`internal/`, `main.go`) with a Vue 3
console (`frontend/`). [Technical Internals](docs/internals/internals.md) maps
the packages, and `make check` runs every Go gate.

The code already here is not a standard. Much of it was written quickly and
repeats its own weak spots, so matching the surrounding style spreads them. The
rules below decide; where nearby code breaks one, follow the rule and say in the
commit what was left as it was.

## Work

- If there is no test, the bug is not fixed. Every bug fix includes a test that
  fails without the fix and passes with it.
- Commit often, one small scope at a time. Moving code and changing what it does
  are two commits.
- Push to main once a full batch of work is complete and verified.
- Clean up leftovers in follow-up commits: code without a caller, replaced
  files, documents that describe what is gone.
- For a big feature, write the spec first, then implement.
- A feature is never removed as part of a cleanup.
- Related projects and shared packages are in `../`.

## Go

- **One implementation of each thing.** Search before writing a helper. Two
  functions that answer the same question will come to disagree; keep one.
- **A function has one job.** A function that needs section comments is several
  functions. Give the sections names.
- **Every error is handled once.** Return it with what was being attempted, or
  log it where the work ends. `_ =` on a call that writes state needs a comment
  that says why losing the write is harmless.
- **Failed requests** are answered through one function with a stable code, one
  fixed sentence for the person reading, and the cause in a separate field.
  `err.Error()` is never the sentence.
- **State has one owner.** A field that mirrors another package's state goes
  stale. Ask the owner, or subscribe to it.
- **A server holds several workspaces at once.** Code that acts on a task takes
  the task's workspace, not the one on screen.
- **No code for tests in production files.** Test doubles live in `_test.go` or
  in a `…test` package, and production code has no hook that only a test sets.
- **A comment says what the code cannot:** a reason, a limit, a promise to the
  caller. It does not retell the next line, the history of a change, or what an
  earlier version did.

## Tests

- Test through what callers use: an HTTP request, a command, an exported
  function. A test of an internal helper breaks when the code improves.
- Break the code and watch the test fail before trusting it.
- Wait for a condition, never for a duration. Clean up every goroutine, process
  and file; the suite fails on what is left in the temporary directory.
- A test never starts a real agent, browser or sign-in, and never reads the home
  directory.

## Writing

- User documentation uses the reader's words and a neutral tone, without first
  or second person. Code comments and internal documents are precise and go
  into depth.
- Every sentence is written for one reader (user, contributor, developer), and
  the register follows the reader. An error has one code, one fixed user
  sentence in `message`, and one developer detail in a separate field. The rule
  and the review checklist:
  https://github.com/latere-ai/pkg/blob/main/docs/writing/registers.md
