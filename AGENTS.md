# Working in this repository

Wallfacer is a Go server and command line (`internal/`, `main.go`) with a Vue 3
console (`frontend/`). [Technical Internals](docs/internals/internals.md) maps
the packages, `make check` runs every check of the Go code, and `make test-all`
adds those of the console.

The code already here is not a standard. Much of it was written quickly and
repeats its own weak spots, so matching the surrounding style spreads them. The
rules below decide; where nearby code breaks one, follow the rule and say in the
commit what was left as it was.

## Work

- If there is no test, the bug is not fixed. Every bug fix includes a test that
  fails without the fix and passes with it.
- Commit often, one small scope at a time, as `scope: what is now true` with a
  description below. Moving code and changing what it does are two commits.
- Push to `main` directly once a full batch of work is complete and verified.
  This repository uses no pull requests.
- Commit as the person you work for: author and committer are the maintainer as
  `git log` names them, set with `git config user.name` and `user.email` before
  the first commit. No commit names an agent, neither as its author nor in a line
  such as `Co-Authored-By`, and none links to a session.
- Clean up leftovers in follow-up commits: code without a caller, replaced
  files, documents that describe what is gone.
- For a big feature, write the spec first, then implement.
- A feature is never removed as part of a cleanup.
- Related projects and shared packages are in `../`.

## Go

- **One implementation of each thing.** Search before writing a helper. Two
  functions that answer the same question will come to disagree; keep one.
- **What works without a request belongs in `internal/core`.** A method of
  `internal/handler` reads the request, calls the core once and answers. The
  automation, the agent of a chat and every client need the same function
  ([The layers](specs/shared/core-api-and-clients.md#the-layers)).
- **The core asks a place what git knows**
  (`internal/place`, [the border](docs/internals/architecture.md#the-border-to-the-code)).
  It runs no git and no program itself. `TestParts` lists the packages that still do
  so themselves. The list gets shorter and never longer.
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

## Console

`frontend/src/` has one folder per feature (`board`, `task`, `plan`, `chat`, …)
with its screens, stores, functions and tests together. Under them are `api/`
(the server), `lib/` (functions without a screen) and `ui/` (the console's own
parts), which import from no feature. A screen is built from `ui/`; what a
screen needs and it lacks is added there, not beside the screen.

- **Every text can be translated.** A template is written in plain English, a script
  writes `t('Inbox')`, and a new text gets its entry in `src/i18n/zh/`. The guide
  is in Chinese as well, in `docs/guide/zh/`, and so is the changelog, in
  `CHANGELOG.zh.md`: a change of one is a change of both. See
  `docs/internals/languages.md`.
- **Everything over the page is a layer.** `AppDialog`, `AppMenu` and
  `AppSelect` share one stack (`ui/layers.ts`) that owns Escape, Tab, the press
  outside and the focus. No component of the console listens for
  keys on the document or sets a `z-index` above 10.
- **Everything a person does that reaches the server is an action**
  (`useAction`): it runs once at a time and shows the server's sentence when it
  fails. No `catch` that only logs, and no control that looks saved before it is.
- **Everything loaded has four states**: loading, failed, nothing there, and the
  content (`useResource`, `LoadState`). A failed load is never an empty list.
- **Values are formatted once** (`lib/format.ts`) **and named once**
  (`lib/labels.ts`). No status, error code or other value of the server is shown
  as it is. The types of the server's answers are generated
  (`api/types.gen.ts`, `make api-contract`), never written by hand.
- **An icon is an `AppIcon`**, not a character or an emoji. A button that shows
  only an icon has an `aria-label`, and one that destroys something is red.
- **Shortcuts are listed once** (`ui/shortcuts.ts`): the listener, the help and
  the tooltips read the same table.
- **A label is one word where its place says the rest**: "Delete" in the menu of a
  task, "Tasks" below the heading "Parallel". Two words are the most
  (`frontend/tests/labels.test.ts`); what else must be known goes into a tooltip.
  One thing has one name on every screen.
- **A row with one line of text is at most 46px high**, on a phone too. The row has
  no padding above and below what a finger presses.
- **A screen says only what the person needs there.** A sentence that repeats the
  title, explains the design or praises goes. Before a screen is done, look at it
  once more and take something away.
- **A dialog opens no dialog.** What needs a second step is a page, a part of the
  same dialog, or a menu.
- **Nothing that is there moves when something loads.** What will come has its
  room before, by the one skeleton of `LoadState`; a control that is not possible
  now is disabled or absent, and does not appear under the pointer.
- **A button is wider than it is high, and has one of two looks**: ink for the step of the screen,
  a hairline for the others, and words where one stands in every row. What opens a part of the
  page only turns its arrow. No component gives a button a height, a padding or a ground
  ([Classes](specs/shared/console-redesign/tokens-and-primitives.md#classes)).
- **A row is pressed anywhere.** What it opens is one press on the whole of it;
  a button inside is for something else.
- **A badge is an exception**: something new, failed, or waiting for the person. A
  state that every row has is a word in grey.
- **No colored line at the left of a box.** A state is a dot or a word.
- **A color is a token, and is looked at before it is used**: on a real page, in light and in
  dark. Pages are warm or plain grey, never tinted; what must not be overlooked is gold
  ([How a color is chosen](specs/shared/console-redesign/tokens-and-primitives.md#colors)).
- A component over 400 lines is several components. A store holds what the
  server said; what a screen derives from it is computed.

## Tests

- Test through what callers use: an HTTP request, a command, an exported
  function. A test of an internal helper breaks when the code improves.
- Break the code and watch the test fail before trusting it.
- Wait for a condition, never for a duration. Clean up every goroutine, process
  and file; the suite fails on what is left in the temporary directory.
- A test never starts a real agent, browser or sign-in, and never reads the home
  directory.
- A test of the console mounts the component and uses it as a person would: it
  finds a control by its name, presses it, and reads what is on the screen.

## Writing

- User documentation uses the reader's words and a neutral tone. Code comments
  and internal documents are precise and go into depth.
- Every sentence is written for one reader: a user, a contributor or a developer
  who looks for a fault. [CONTRIBUTING.md](CONTRIBUTING.md#writing) says what
  each of them needs.
- **A screen uses the words of other software.** A setting, a state or a button
  is called what Linear, GitHub, Slack, VS Code or macOS call it: "Start
  command", "Not set", "Add", "Reconnect". Settings and states do not speak:
  never "say", "said", "told" or "the one of".
- **Delete before you rewrite.** A help text stays only where a person could
  choose wrongly without it.
