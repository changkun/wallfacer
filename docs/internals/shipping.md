# Shipping and GitHub

How the server follows accepted work until its users have it: through a pull request, past the checks of the branch, and into a release. How work gets onto a branch is described in [Working Copies and Git](git-worktrees.md#commit-pipeline). What a person sees is in the [guide](../guide/shipping.md).

| Package | What it does |
|---|---|
| `internal/shipping` | Puts together what git, the tasks and the host say. Decides what holds work up, what is sent to an agent and what may be merged. It starts nothing. |
| `internal/github` | The connection of the person, one question about a whole branch, and single actions on pull requests and checks |
| `internal/release` | Reads the releases from the tags, and makes one |
| `internal/runner` | Lands work, also through a pull request, and takes it back |
| `internal/handler/shipping*.go` | The routes, and the watcher that acts by itself |

Only the server for one person has these routes and a connection. A server for several people has neither.

## The Choices

`shipchoice.Shipping` has the two choices of a workspace, with the check and the release command. They are stored in the record of the workspace, and a folder can have its own. `Workspace.ShippingFor` answers which holds for a folder. They are never read from the repository, because an agent can change every file in it, and could then decide how its own work lands or which command runs.

`Source.Propose` compares the choices with what the host and the workflow files say, and suggests others. Nothing is changed without a press.

An organization at a server can propose choices as well. The computer asks the server for them (`GET /api/edge/shipping`) when somebody looks for the proposals of a workspace that is shown to that organization, and keeps nothing. After three seconds without an answer the proposals of the repositories come alone. The commands run with the rights of whoever takes the proposal after reading it, so `Shipping.Proposal` refuses characters that do not show, at the server and again on the computer. `Shipping.Over` keeps the commands of the workspace where the organization names none.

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

## What the Watcher Does

`lookAtHost` in `internal/handler/automation_host.go` looks every two minutes at each repository that has work in a pull request, or for which **Repair** or **Revise** is on.

1. **It follows pull requests**, whatever the switches say, because the work in them was accepted. One that was merged or closed puts its task back into the line, and the landing that follows asks the host itself what became of it. The watcher only wakes it.
2. **It merges** those that merge themselves, see below.
3. **It writes to the agents**, as far as the two switches allow. See [What the Host Says](automation.md#what-the-host-says).

The lock `telling` of the board is held for each repository meanwhile, and by the routes behind **Fix it**, **Send to the agent** and **Continue in a task**. Two of them therefore never make two tasks for the same thing.

### Pull Requests That Merge Themselves

The host is asked once for each last commit, and only for a commit that a landing has pushed (`PullRef.Head`, `PullRef.Asked`). What somebody else pushed to the branch is not merged by itself, since nobody here has accepted it.

`Source.MergeItself` picks the way: the merge queue, or the host's own "when ready". In a repository without rules the host would merge at once, even with a failed check. There the server waits until all checks have passed and no review asks for a change. A commit without checks is merged after five minutes, because right after a push none are there yet.

If the repository wants the newest commit of the branch in each pull request, `Source.ToUpdate` names one at a time and its task goes through the line. Updating all of them would run all checks again after each merge.

## The Pull Request of Somebody Else

`Runner.TakeOver` begins the working copy of a new task at the last commit of the pull request. The branch of the task has a name of its own on this computer: the person may have a branch with the name of the other, and the branch of a task is deleted when it is done. `PullRef.Branch` has the name on the host, and every push and every question about the pull request uses it (`branchThere`).

## Taking Work Back

`Runner.TakeBack` builds the inverse of what a task has changed on the present tip of the branch, in the working copy of a new task. `gitbranch.Undo` makes one commit that leads from the end of its work back to the state before it, and picks that onto the tip. This gives the same result for one commit, for many, and for a merge.

- **No conflict**: the new task is accepted at once and never starts an agent.
- **A conflict**: its agent gets the files, and the person sees the result before it lands.
- **Nothing is left to undo**: no task is made.

The first task stays done. The new one names it in `takes_back`.

A task that landed several times is undone as a whole: `Task.Landings` has each landing, and the last one is undone first. If one of them conflicts, the working copy goes back to the tip and the agent does all of it. A cancelled task can have landed as well, when it went on and was given up. While a task is at work again the request is refused (`task_at_work_again`), because it is not known yet what belongs to its work.

The page gets one `shipping.Work` for each landing (`workOf`). So the commits of the first one stay with the task while it goes on, and a task that landed twice counts once.

## Making a Release

`release.Tag` makes an annotated tag and pushes it. If the remote does not take the tag, it is deleted here again. `release.Command` runs the command of the workspace in the person's folder, which has to be on the commit and without changes, and then looks for the tag on the remote. What the command said is no proof.

A command can commit and push, so it holds the line of the repository (`Runner.HoldRepository`): it waits for the landing at work, and the next landing waits for it. A tag alone holds nothing. There is one release at a time for each repository, also when it is in two workspaces.

Only a press makes a release. No watcher calls these functions.
