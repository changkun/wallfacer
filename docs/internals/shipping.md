# Shipping and GitHub

How the server follows accepted work until its users have it: through a pull request, past the checks of the branch, into a release, and what comes back from there. How work gets onto a branch is described in [Working Copies and Git](git-worktrees.md#commit-pipeline). What a person sees is in the [guide](../guide/shipping.md).

| Package | What it does |
|---|---|
| `internal/shipping` | Puts together what git, the tasks and the host say. Decides what holds work up, what is sent to an agent and what may be merged. It starts nothing. |
| `internal/github` | The connection of the person, one question about a whole branch, and single actions on pull requests and checks |
| `internal/pullreview` | Has two agents read a pull request, and keeps what they found. It asks the [place](architecture.md#the-border-to-the-code) what the commits change, knows a prompt, and knows neither the board nor the host. |
| `internal/issues`, `internal/linear` | What a task needs of a place with issues, and Linear as one of them, see [A Task for an Issue](#a-task-for-an-issue) |
| `internal/release` | Finds the releases among the tags, says which version comes next, and decides whether one can be made |
| `internal/production` | Asks the sources of a workspace what is wrong in production, and keeps what they said. It knows no tasks. |
| `internal/runner` | Lands work, also through a pull request, and takes it back |
| `internal/core/shipping*.go`, `internal/core/automation_host.go` | What Shipping shows and does, and the watcher that acts by itself |
| `internal/core/pull_review.go` | The review of a pull request |
| `internal/core/production.go` | The watcher for production |
| `internal/handler` | The routes of all of it, in files with the same names |

Only the server for one person has these routes and a connection. A server for several people has neither.

## The Choices

`shipchoice.Shipping` has the two choices of a workspace, with the release command. They are stored in the record of the workspace, and a folder can have its own. `Workspace.ShippingFor` answers which holds for a folder. They are never read from the repository, because an agent can change every file in it, and could then decide how its own work lands or which command runs.

A person can want a pull request for one task (`pull_request` when they accept it). `Landing.InPull` has the folders until the pull request is open, and `PullRef.Wanted` says it from then on, so that later changes go there as well. `Task.WantsPull` answers for both, and `runner.LandsBy` asks it after the choice and the rules. The same holds for a task that goes on with the pull request of somebody else. Once a pull request is closed without a merge, the choice of the workspace counts again.

`Source.Propose` compares the choices with what the host and the workflow files say, and suggests others. Version tags without a workflow for them are enough to suggest a release by tag while the choice is none, because somebody has released that way. Nothing is changed without a press.

An organization at a server can propose choices as well. The computer asks the server for them (`GET /api/edge/shipping`) when somebody looks for the proposals of a workspace that is shown to that organization, and keeps nothing. After three seconds without an answer the proposals of the repositories come alone. `shipchoice.Suggested` is what it proposes: the choices, and a check, which becomes one more [hook](hooks.md#before-work-lands) of whoever takes it. The commands run with the rights of that person, who has read them, so `Suggested.Proposal` refuses characters that do not show, at the server and again on the computer. `Shipping.Over` keeps the release command of the workspace where the organization names none.

## The Connection

`github.Connection` signs the person in with the device flow of a GitHub App and keeps the pair of tokens in the keyring, or in a file that only the person can read. It is apart from the sign-in to a server.

- **Each renewal ends the pair before it.** So only one runs at a time, and the new pair is stored at once. If that fails it is stored with the next request, because losing it would end the connection.
- **A connection belongs to one app at one address.** After another app is set, it is of no use and counts as missing.
- **The tokens go to no agent.** They are in no environment, no prompt and no answer of the API. What an agent needs to know, the server asks for and writes into a message.

## One Question for a Branch

`Connection.State` asks for all that the pages show with a single query: the last commits with their checks, the open pull requests, the rules of the branch, the merge queue, the deployments and the newest release. `shipping.States` keeps the last answer for each branch and gives it to everybody who asks within its time. How many questions are asked therefore depends on the number of repositories, and not on tabs.

If the host does not answer, the last answer stays with the time from which it is and the reason. A page shows it as old, and nothing is treated as failed. If the host says that it takes no more questions for a while, none is asked until then.

Reviews are in the answer only for pull requests that are asked for by their ID, since they make the query expensive. These are the ones of the tasks (`pullsIn`), and one that a person wants to continue.

## Which Commit Belongs to Which Task

A task stores for each repository the commits before and at the end of its work on the branch. When a host squashes or rebases a pull request, that is the commit the host made of it, so everything below asks git only whether one commit contains another:

- A task is **released** by the first tag that has its commit.
- It is **deployed** to an environment when the last deployment there has its commit.
- A branch **fails because of** the tasks with a commit after the last one that passed, up to the first that failed (`shipping.Failing`). A commit whose checks have no result is among the suspects.
- A file was **changed by** the task whose commit is the newest one of that file (`shipping.Touched`, `GET …/files/touched`), among the last 300 commits. One that somebody changed after the task, or that has changes without a commit, has no task, so no task answers for the work of another.

## What the Watcher Does

`lookAtHost` in `internal/core/automation_host.go` looks every two minutes at each repository that has work in a pull request, or for which `repair` is on.

1. **It follows pull requests**, whatever the switches say, because the work in them was accepted. One that was merged or closed puts its task back into the line, and the landing that follows asks the host itself what became of it. The watcher only wakes it.
2. **It merges** those that merge themselves, see below.
3. **It writes to the agents**, when `repair` is on. See [What the Host Says](automation.md#what-the-host-says).

The lock `telling` of the board is held for each repository meanwhile, and by the routes behind **Fix** on a failing branch, on the pull request of a task and on one of somebody else. Two of them therefore never make two tasks for the same thing.

### Pull Requests That Merge Themselves

The host is asked once for each last commit, and only for a commit that a landing has pushed (`PullRef.Head`, `PullRef.Asked`). What somebody else pushed to the branch is not merged by itself, since nobody here has accepted it.

`Source.MergeItself` picks the way: the merge queue, or the host's own "when ready". In a repository without rules the host would merge at once, even with a failed check. There the server waits until all checks have passed and no review asks for a change. A commit without checks is merged after five minutes, because right after a push none are there yet.

If the repository wants the newest commit of the branch in each pull request, `Source.ToUpdate` names one at a time and its task goes through the line. Updating all of them would run all checks again after each merge.

## The Pull Request of Somebody Else

`Runner.TakeOver` begins the working copy of a new task at the last commit of the pull request. The branch of the task has a name of its own on this computer: the person may have a branch with the name of the other, and the branch of a task is deleted when it is done. `PullRef.Branch` has the name on the host, and every push and every question about the pull request uses it (`branchThere`).

## The Review of a Pull Request

`pull_review.go` in `internal/core` and `internal/handler` shows a pull request that has no task, starts the agents that read it, and posts the review of the person. The reasons are in [the spec](../../specs/intent/pull-review.md); this is what is easy to break:

- **No agent runs in a checkout of the pull request.** The programs of the agents start what the settings in their folder name, and the author has written those. An agent gets text in a prompt, works in an empty folder, and has no tools (`Runner.Answer`). To see more it answers with files and words it wants, and `pullreview` takes them out of git at the commit.
- **The commits are fetched by their hashes** (`gitremote.FetchCommits`), so no branch and no `FETCH_HEAD` of the person changes.
- **The rules of the repository come from the target branch.** They are in the files that the programs for agents read (`ruleFiles` in `internal/codebase`), and the same text is given once. Those in the pull request are a part of what is reviewed.
- **The second agent answers on another account when there is one** (`AnswerTurn.Second`). It gets each finding with the files that the first one had asked for, and says for each whether it holds. When it gives no answer, the findings stay and `Reading.Problem` says why nobody checked them.
- **`Shelf` keeps one reading for each pull request**, in `pull-reviews` beside the tasks. A new one takes the place of the last, a review that was posted removes it, and `Tidy` removes it after 60 days. It also ends those that were at work when the server stopped.
- **What the person writes is in the browser**, in `frontend/src/shipping/review/draft.ts`. A reading is put into it once, known by the time it ended. A comment stands on a line and on the text of that line, so after new commits one whose line has changed is posted with the text.
- **A review names the commit that the person has seen** (`commit_id`). GitHub shows its comments as outdated when there are newer ones.

## A Task for an Issue

`internal/issues` says what a task needs of a place where people keep what there is to do. `Tracker` lists the open issues of a source, reads one, and knows the addresses of its pages. `github.Tracker` and `linear.Connection` are trackers. Their errors are of the kinds in `internal/issues`, so that `internal/handler/issues.go`, which has the two routes, need not know which one answers.

| | GitHub | Linear |
|---|---|---|
| Source | A repository, `owner/name` | The key of a team, `ENG` |
| Name of an issue | Its number, `12` | `ENG-123` |
| Which sources a workspace has | The repositories that its folders come from | `linear_teams` of the workspace, or all teams of the person |
| Who closes an issue | GitHub, by a line in the commits | The watcher `issues`, by a request (`issues.Closer`) |

`Board.IssuePlaces` puts the trackers of a workspace together. A further tracker is a package with a connection, an entry there, and a value of `store.Tracker` that `namesIssue` can check.

`Task.About` is what the task is for: its kind (an issue, or an [error](#what-comes-back-from-production)), the tracker, the source, the name, the title and the address. An issue without a tracker is on GitHub. A client sends it with the task, so `CheckAbout` reads it like any other input.

- **What people wrote is quoted.** `issues.Prompt` puts `> ` before every line that comes from a tracker, so that no line can pass for one of the person or for the end of the quote. It takes 32 KB of the text and the newest 16 KB of the comments. The person sees all of it in the form before an agent does. No route makes a task out of an issue by itself.
- **One tracker does not hold up the other.** The list has what could be read, and names in `unread` what could not, with the reason. It fails only when nothing could be read. A tracker that the person has not connected is not named beside another one.
- **An address counts for the workspace of Linear that the key is for.** Two of them can have an issue of the same name, and the key would read the wrong one.

### Closing It

**On GitHub** the commits say it. `shipping.Closing` compares the repository of the issue with the one that the work lands in, and the branch with the default branch there. For a pull request the line is in its text (`PullText`). For any other way `finish` in `landing_message.go` puts it into the last commit, after the work was put on the newest commit of the branch and before the hooks of the workspace run, so what they see is what lands. If a commit of the work has the line already, nothing is changed. A landing that is tried again therefore writes it once. Work in one repository does not mention an issue of another, because those who read the first may not be allowed to know the second.

**In Linear** the watcher `issues` (`internal/core/automation_issues.go`) does it, once for each landing.

- **What is left to do is kept with the task.** One that is done says that its issue is open (`Task.LeavesIssueOpen`) until it has an `IssueOutcome`: closed, or why not. There is no list beside it that could be lost with a restart. When the task goes on after it was done, the outcome goes, and the next landing gets its own.
- **One question covers every way to land**: does the default branch at the remote have the work (`shipping.IsOnDefaultBranches`)? After a push and after a merge it does at once, and after a landing on this computer when somebody has pushed the branch. In several repositories all have to have it. A target that is not the default branch never counts, as on GitHub.
- **A refusal that stays ends it.** The kinds of errors that only a person can change (`isRefusedForGood`), among them a missing key, become the sentence of the outcome. After any other error the next look asks again. `Closer.Close` leaves an issue alone that is closed, so it does no harm when the answer to the first request was lost.
- **The board stays open for it** until a day after the landing. After that it is looked for again when somebody opens the workspace.

GitHub answers the question for issues with pull requests among them, and with 403 or 404 when the app of the connection may not read issues.

## Taking Work Back

`Runner.TakeBack` builds the inverse of what a task has changed on the present tip of the branch, in the working copy of a new task. `place.Copy.Undo` makes one commit that leads from the end of its work back to the state before it, and picks that onto the tip. This gives the same result for one commit, for many, and for a merge.

- **No conflict**: the new task is accepted at once and never starts an agent.
- **A conflict**: its agent gets the files, and the person sees the result before it lands.
- **Nothing is left to undo**: no task is made.

The first task stays done. The new one names it in `takes_back`.

A task that landed several times is undone as a whole: `Task.Landings` has each landing, and the last one is undone first. If one of them conflicts, the working copy goes back to the tip and the agent does all of it. A cancelled task can have landed as well, when it went on and was given up. While a task is at work again the request is refused (`task_at_work_again`), because it is not known yet what belongs to its work.

The page gets one `shipping.Work` for each landing (`WorkOfTasks`). So the commits of the first one stay with the task while it goes on, and a task that landed twice counts once.

## What Is Not Released

`release.History` reads the commits after the newest tag with one `git log` and gives the page the newest 500 of them. `record.Changes` makes changes of them: the commits that came onto the branch as one step, or that belong to one task, are one row, with what their messages say about who accepted it. The same function makes the rows of a release, so a change has one title and one form wherever it stands.

- **The number of commits is counted by git** (`git rev-list --count`), so it is right however long the list would be. The heading of the page counts tasks. It counts them in the rows that the page has, so among the newest 500 commits, and falls back to commits where no task made any of the rows.
- **The rest of the rows** comes from `GET …/shipping/changes`, with `from` as the commit that the part begins with. `release` names a version, and `only` narrows the rows by their record.
- **Older versions** come from `GET …/shipping/releases`, with `before` as the tag that is known already.

A kind is what stands before the colon in the subject of a commit: the word in `fix(cli): …`, or the first part of a path. Nothing is assumed about which kinds a repository has. The four most frequent ones have a name (`release.Kinds`) and the rest is one part. If fewer than half of the commits name a kind, all are counted together. The console gives the kinds their colors by that order, see `frontend/src/shipping/kinds.ts`.

`release.Commit.Breaks` tells whether others have to follow a commit: by a `!` before that colon, or by a line `BREAKING CHANGE:`.

What a release begins with is said in one place, `shipping.Source.Draft`: for a commit, the version that follows from what came with it and before it, and the notes. The dialog gets it from `GET …/shipping/release`, with `commit`, each time another commit is chosen. A [release without a person](automation.md#releases-without-a-person) is made with the same.

- **The version** has the first number raised when others have to follow a change, the middle one for a feature (`feat`, `feature`), and the last one for everything else (`release.Version.After`). Below 1.0.0 the middle one stands for the first as well. It is empty before the first release.
- **The notes** have a line for each piece of work, the newest first. A task that was merged twice has one line. A commit without a task or a record is left out when its kind changes nothing for the users (`release.IsHousekeeping`), unless there is nothing else.
- **Only words that are in use everywhere are read as kinds** there, and only they are taken off a title (`release.Sentence`). The other kinds are the parts of a repository, and say nothing about its users.
- **It is a request of its own**, because the page is asked for every 30 seconds and has up to 500 commits that could be released.

A task whose commits a part would cut is read to its end, so a change never has two rows.

## Making a Release

`release.Tag` looks whether the release can be made, and then has the [place](architecture.md#the-border-to-the-code) make an annotated tag and push it (`MakeTag`). If the remote does not take the tag, it is deleted here again. `release.Command` runs the command of the workspace in the person's folder, which has to be on the commit and without changes, and then looks for the tag on the remote. What the command said is no proof.

A command can commit and push, so it holds the line of the repository (`Runner.HoldRepository`): it waits for the landing at work, and the next landing waits for it. A tag alone holds nothing. There is one release at a time for each repository, also when it is in two workspaces.

`makeRelease` in `internal/core/shipping.go` does this for a press and for the [automation](automation.md#releases-without-a-person), and then has the [hooks after a release](hooks.md#once-work-is-with-others) begin.

## What Comes Back From Production

A `production.Desk` has the sources of one workspace, in `production.json` beside its tasks, and their last answers in memory. A source is an address, Sentry or a command of the person, behind the interface `reader`. The [place](architecture.md#the-border-to-the-code) of the code runs the command (`Print`). The rules are in [the spec](../../specs/intent/production.md); this is what is easy to break:

- **The texts of an error were written by strangers.** They reach an agent only in the prompt that `shipping.AboutProduction` writes, inside a fenced block that the text cannot close, and only after the person has added the task. No watcher makes a task of an error.
- **An answer is whole or not there.** A line that cannot be read makes the answer invalid. A missing error counts as gone, so half an answer would show repairs that nobody made.
- **A command seldom says when an error began.** `book.Seen` keeps when it was in an answer first, across restarts. Otherwise each answer would make it a new error, that came with the last release.
- **One question at a time for each source.** `asked.asking` is held during it. Whoever waits for it takes the answer that is there then, if it is new enough. The questions run in the context of the desk and not in that of a request, so a page that is closed stops none (`Desk.await`).
- **A limit is kept.** After a source has said until when it takes no questions, none is asked, whoever wants to know.
- **An address that missed once is in doubt** (`doubted`). It is asked again after a minute, whatever the interval, and a page never shows the first miss.
- **The key goes into one place**: an `envconfig.Secret` named `production-<source>`. It is in no answer of the API and in no log. `production.SecretNames` finds the names for a backup.

`Origins.Production` puts the answers together with the tags and the tasks. The line that an error names is looked up in the version that was in use when the error happened last, because its number is from there. `git blame` is slow in a large repository and always says the same for a commit, so `Origins` keeps the answers.

A task that is made from an error has `Task.About`. `repairsIn` takes the newest such task for each error and follows its commit into the releases. With several repositories, it is released when all that it landed in are.

The watcher looks each minute, and `Read` asks only the sources whose answer is too old. `Desk.Untold` marks what is new as told at the moment when it returns it, also while the notice is off. So switching the notice on later tells of nothing old.
