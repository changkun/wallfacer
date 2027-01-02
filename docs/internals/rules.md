# Rules and the Record

An organization says what it requires of the work in its repositories. The [server](auth-and-identity.md#people-and-organizations) keeps the rules, each computer holds them, and what was decided under them is in git. How it is used is in the [guide](../guide/rules.md), and why it is built like this in the [spec](../../specs/cloud/governing.md).

| Package | Does |
|---|---|
| `internal/rules` | what a rule says and allows, the rules that a computer has, and what was spent on work that they are about |
| `internal/look` | the files that a person looks at before work lands |
| `internal/record` | writes who accepted a change into its commit message, and reads it out of the history |
| `internal/server/directory` | the rules of each organization, and what each computer says of its spending |

The server knows rules and holds none. It has no code, so it cannot, and `parts_test.go` keeps everything that runs an agent out of it. This is why accounts are named in `internal/account` and not in `internal/harness`.

## One Place Answers

`rules.Book` is what a computer has. The handler and the runner get the same one, and nobody else keeps rules.

- `Book.Of(folders…)` returns the rules for some folders. They are empty when none of the folders has a repository that the rules are about, so no caller asks whether there is an organization. A repository is known by its address, in the form that `coordinator.NormalizeRemoteURL` gives it.
- `Book.Way(folder, branch, chosen, exceptions)` returns how work lands. The choice of the workspace is never changed; `Rules.Way` puts what is allowed in its place each time it is asked. Work that lands here, or on another branch than the main one of the remote, keeps its choice.
- `Rules.May(act)` says what the automation may begin: `Start`, `Judge` or `Accept`. `actOf` in `internal/core/board.go` names the act of each switch. What is on and does nothing is told to the console as `idle`.

A rule is asked at the place that acts, always anew, and never copied into a task: work that is accepted lands by the rules of the moment in which it lands. The console decides nothing. It is told `BoardRules` over the stream of the workspace, with the organization, the rules, and the ways that differ from the choice (`Lands`).

| Rule | Asked by |
|---|---|
| How work lands | `runner.LandsBy`, for a landing, a push by hand and the Shipping page. No rule is against a pull request that a person wants for a task |
| A review by an agent | `Task.WantsReview`, in the line: it is one of the [hooks](hooks.md#how-a-review-runs) before the work lands. `Task.LacksReview`, before a pull request is merged, and when the last review was not possible and a person accepts |
| Another person | `Board.MayMerge` and what the watcher does with a pull request |
| Files to look at | `Runner.ToLookAt`, see [below](#files-to-look-at) |
| Models | `Runner.Computer(folders…)`: `harness.Computer.Only` has the accounts that may be used |
| Releases | the handler of the release |

When rules change, `RulesChanged` wakes the watchers and tells the console. A turn that runs is not broken off.

There is no rule on money. An organization can have stored one before there was a release with rules: the names `task_cost` and `month_cost` among those without an exception are dropped when rules are read (`retired`), and the amounts are fields that nothing reads.

## How the Rules Get Here

The server sends the frame `rules` over the connection of a computer, with nothing in it. The computer then asks with `PUT /api/edge/rules`. So nothing is lost when a frame is: it also asks when it connects and every ten minutes (`ruleKeeper` in `internal/edge/rulekeeper.go`). There is one for each [organization that the computer has joined](auth-and-identity.md#the-organizations-of-a-computer).

- The request says what the computer has: the number of its rules, its version, and what was spent. The answer has the rules with their number, and whether the person is an owner.
- The computer keeps the answer in `rules.json`, beside `server.json`, by the ID under which each server knows it. They hold without a connection and after a restart. What is there for an organization that the computer has left counts no more, and is removed when it leaves.
- A file that cannot be read is an error in the log, and the book is usable without rules until the server is asked.
- An owner sends the number of the rules that they have changed. If somebody else was faster, the answer is `rules_changed`, and nothing is written over.

## Exceptions

A refusal that a person can go past has `excusable` in its details, with the rule and a sentence that says why. The console asks for a reason and sends the same request again with `anyway`, a list of rules and reasons (`frontend/src/rules/anyway.ts`). `Rules.ExceptionFor` makes the text, such as "not by a pull request", so that the console cannot say something else about it.

`Task.Exceptions` keeps them until the work has landed. `Rules.Without(exceptions)` returns the rules that are left, and all callers use that, so a place that forgets exceptions cannot be written by accident. Only the handlers of what a person does take `anyway`; the automation calls the runner past them.

There is none for models, because what was read cannot be taken back, and none for the way work lands while another person has to approve it: that one is given on the host.

## Spending

`spent.json` is a ledger beside `rules.json`: for each organization and month what agents have used on work that the rules are about. Tasks cannot be the source, since one that is deleted takes its cost along.

- `Book.Spend(usd, tokens, folders…)` is called where the usage of a run is written down: for the turns, reviews and short answers of tasks (`recordUsage`), for those of pull requests, for the turns of a chat, and for write-ups of notes. With folders that no rule is about it does nothing.
- An agent that names no price adds its tokens as `unpriced`.
- A month is one of UTC, so that all computers of a person mean the same.
- The ledger has a name of its own, a random ID. The server keeps a row for each name and month (`member_spending`), and a later report replaces the earlier one. So a computer that joins again under another ID is not counted twice, and one that lost its ledger does not take away what it has said.
- While `spending_hidden` is set, nothing is added and nothing is told, so what was spent in that time stays unknown when the switch is turned back. The server deletes its rows when the switch is set, and stores none that a computer still sends.
- Neither file is in a [backup](data-and-storage.md#backups). An old ledger that is put back would take back what was spent since, and the same one on two computers would be counted once.
- `Directory.Spenders` gives an owner all members, and anybody else only themselves. The rows of somebody who leaves are deleted. Months older than twelve are dropped on both sides.

The ledger limits nothing. What it adds up is shown to the members and the owners, and that is all.

## Files to Look At

`look.Paths` are patterns as in a `.gitignore` file, of the workspace and of the rules together. `LookAt` of `place.Work` lists the changed files of a task that they name, each with a print of its change. A person who accepts sends the prints of what they were shown. The landing compares them with what is there when it is the turn of the task (`look.Missing`), and a change that was not shown goes back to the person: one that an agent made on the way, for example after a conflict.

## The Record

`record.Entry` is a group of lines at the end of a commit message that begins with `Task:`. The last commit of a landing has all of them, and those before it only the task. The entry is made when the commit is, from the task as it is then: who accepted it (`Landing.By`), the commands of the hooks that ran before the landing, and what the last review came to.

- `record.Without` removes such a group from what an agent wrote, always. A line that merely looks like one, without `Task:` before it, stays, because a person can have written it.
- An exception is written with a whole entry, also where the workspace keeps no record.
- `record.Read` goes through the first parents of a branch, or of the part of it that a release has, and gives one `Change` for each landing. A merge has the entries of the commits that it brought. Nothing is stored, so what somebody rewrites in git is what the page shows.

The rows of the page Shipping have it from the computer that shows them (`GET …/shipping`, `GET …/shipping/changes`), and mark only what is missing. Nothing of the record goes to the server.

## What the Host Holds

`GET …/rules/holders` compares the rules with the ones of GitHub for the main branch and for tags (`internal/github`, `hostRules`). A rule is `host`, `wallfacer` or `unknown`. With several repositories the weakest answer counts. It is for the person who reads it; nothing depends on it.

## Tests

`internal/runner/outside_rules_test.go` and `internal/handler/rules_test.go` change the rules of a book while tasks run, and look at what lands. `internal/edge/rulekeeper_test.go` has a server that answers. `internal/server/directory` runs against memory and PostgreSQL.
