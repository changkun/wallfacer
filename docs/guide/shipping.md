# Shipping

This page explains how work gets from a task you accepted to the people who use it: onto its branch, through a pull request if your project uses them, and into a release.

## Two choices

**How it ships**, at the end of the [Shipping page](#the-shipping-page), says how the work of a workspace ships. The settings of the [workspace](workspaces.md#changing-one) have the same under **Shipping**. It is two sentences that you change by pressing their words.

**Work lands …**

| Choice | What happens with accepted work |
|---|---|
| **on this computer** | It goes onto your branch, and nothing is sent anywhere. This is the default. |
| **by a push** | Wallfacer gets the newest commits of the remote, puts the work on top and pushes it. Your branch follows. Commits of yours that are not on the remote yet are pushed along. |
| **by a pull request** | Wallfacer pushes the branch of the task and opens a pull request. You, or somebody else, merge it. The task is done when it was merged. |
| **by a pull request that merges itself** | The same, and Wallfacer has it merged as soon as the repository allows it. |

The field after it takes a command that has to pass before anything lands, for example `npm test` or `make check`.

**A release is …**

| Choice | What counts as released |
|---|---|
| **Nothing is released** | The work is finished once it is on its branch. |
| **Each landing is released** | The project is deployed or published from its branch, and Wallfacer has nothing to do. |
| **A tag is a release** | You press **Release**, and Wallfacer makes the tag. If your project has a command for it, such as `make release VERSION={version}`, enter it, and Wallfacer runs that. |

The choices hold for all repositories of the workspace. **Different for a repository** gives one of them its own. A repository without a remote always lands on this computer.

When a repository takes pull requests only, has a merge queue, starts a workflow from version tags, or deploys most of its commits, Wallfacer proposes the choices that fit. **Ship like this** takes them, and **Not now** puts the proposal aside.

A push is never forced, and a tag is never moved or deleted.

### How an organization ships

On a [Wallfacer server](configuration.md#wallfacer-web), an owner can say how the organization ships: on its page, under **Shipping**, with the same two sentences. **Propose it** offers that to the members.

A member is offered it in the settings and on the Shipping page of each workspace that shows a [board of the team](team.md), by the organization that the workspace belongs to. It changes nothing until they press **Ship like this**. Read the commands before: they run on your computer. Where the organization names no command, yours stays. When the owner proposes something else later, you are asked again.

## The Shipping page

**Shipping** in the navigation answers one question: what do the people who use your project not have yet? The heading says it, for example "3 tasks are not released", with the release since which they wait and whether the checks passed. If your project makes no releases, the heading says how much came onto the branch in the last seven days.

![The Shipping page with what is not released, what needs you and what the next release has](images/shipping.png)

The first time, the page asks how your work reaches the people who use it, with the sentences from above as they fit your repository. Change them if you like and press **Ship like this**. **Not now** puts the question aside.

Below the heading:

| Part | What it shows |
|---|---|
| **Needs you** | What goes on only after you press something: a pull request to merge, checks that failed, a review, a deployment to approve, an [error in production](#in-production). |
| **In the next release** | What came onto the branch after the last release. A press on a commit opens what it changes. |

What needs nobody is in one line each, and opens on a press:

| Line | What it shows |
|---|---|
| **On the way** | Accepted work and pull requests that go on by themselves or wait for somebody else. A press on a pull request that belongs to no task opens it for [your review](#reviewing-a-pull-request). |
| **Released** | The last versions, how far the workflows are that they started, and the last deployment to each environment, if your project reports them to GitHub. |
| **In production** | How the released app does, if you [connected a source](#in-production). |
| **Record** | Who accepted [each change](#the-record). |
| **How it ships** | The two sentences from above, to change them here. |

With several repositories, the heading counts all of them, and each has its own part with its own **Release**.

A dot beside **Shipping** in the navigation says that a branch fails, or that an error in production waits for you.

A row with a small arrow opens to its checks, with the end of the log of each that failed, and to its reviews. The page of a commit shows its changes, its task, who accepted it and its checks. Checks, reviews, pull requests and deployments need a [connection to GitHub](configuration.md#github); commits, tags and releases do not.

The open task shows the same for its own work under **Shipping**, from its pull request to its release.

## Pull requests

The work of a task goes into one pull request for each repository, with the title of the task and its commit message as text. When you accept the task again after a change, the new commits are added to it.

- **Send to the agent** gives the agent of the task the checks that failed, a conflict, or what the reviews ask for. What it changes goes into the same pull request. The switches **Repair** and **Revise** of the [automation](automation.md#the-switches) send it by themselves.
- **Merge** merges it. If the repository has a merge queue, the button is **Add to queue**. If checks or reviews are missing and the repository allows it, it is **Merge when ready**.
- **Update** brings in what is new on the branch, when the repository asks for that before a merge.
- **Answer** replies to a review or to a comment on a line, and **Run again** starts failed checks once more.
- **Continue in a task** stands on a pull request of somebody else that needs something. A new task goes on with its branch, and **Done** puts its work into the same pull request. This is not possible when the branch is in a fork.

If the pull request is closed without a merge, the task waits for you. **Done** opens another one, and **Cancel** gives the work up. A task that you cancel leaves its pull request open; close it on GitHub.

### A pull request that merges itself

Wallfacer adds it to the merge queue if there is one, or tells GitHub to merge it when everything the repository requires is there. If GitHub offers neither, Wallfacer merges it when no check failed or is still running, no review asks for a change and the repository allows it. A repository without any checks is given five minutes to report some.

When others are merged first and the repository wants the newest commits in each pull request, they are brought up to date one after the other.

### Reviewing a pull request

A pull request that belongs to no task opens on a page with its description and all of its changes. Press the number of a line to comment on it. Beside the changes you write a text and choose what your review does: **Comment**, **Approve** or **Ask for changes**. **Post** sends all of it to GitHub as one review in your name.

**Have agents read it** asks two agents first. One looks for faults, and another one checks what it found. What holds up becomes a part of your review, each fault as a comment on its line. A fault in a line that GitHub does not show is named in the text instead. Change or remove what you do not want to say. Only you see any of it before you post.

- The agents cannot change files or start programs, and they do not run the code of the pull request.
- What you have written stays in your browser until you post it.
- After new commits, **Read it again** has the agents look at the pull request as it is now. What they found before goes, unless you have changed it.
- GitHub lets nobody approve their own pull request, so a review of yours can only comment.

### A pull request for a single task

In a workspace that does not use pull requests, you can still have one for a single task. Press **Open a pull request** in the task when it waits for you. This accepts the work in place of **Done**: Wallfacer pushes the branch of the task and opens the pull request, and the task is done when that is merged. Later changes go into the same one.

If you close it on GitHub, **Done** lands the work the way your workspace does.

## When the branch fails

If the checks of the branch fail, a notice stands at the top of the Shipping page with the first commit that fails and the tasks it can come from. You can also be [told](configuration.md#notifications) when it begins.

- **Fix it** has an agent repair it: the one whose task caused it, if there is only one such task, and otherwise a new one. Work goes on landing meanwhile.
- **Take back** undoes the task that caused it. It is offered when only one can have.

## Taking work back

**Take back**, in the menu of a finished task, undoes what the task has changed on its branch. It makes a new task that lands like other work, through a pull request if your workspace uses them.

- If nothing that came later touches the same lines, the work is undone without an agent and lands at once.
- Otherwise an agent brings both together, and you look at the result before it lands.

If the task went on after it had landed and landed again, all of its work is undone. While it is still at work, accept or cancel that first.

Later work stays. Only files are taken back: what the change did while it was in use, such as in a database, is not. To have the work again, take back the task that took it back.

## Releasing

**Release**, on the Shipping page, asks for the version and the commit. The next versions are offered. Only commits whose checks passed can be chosen; the newest is selected. Without checks, it is the newest commit that is on the remote.

Without a command, Wallfacer writes the notes from the titles of the tasks, which you can change, makes the tag with them and pushes it. With a command, it runs that in your folder and shows what it said if it fails.

A release made by a command waits until nothing lands in the repository, and landings wait until the release is over. Only a person releases; the automation never does.

## The record

Who accepted a change, and had anybody tested it? Switch on **Commits say who accepted the work**, in the settings of the workspace, and Wallfacer writes it at the end of each commit message:

```
Task: 5b1c9a52 Report of the month
Accepted-by: Ada
Tested: by an agent, `make check`
Reviewed: by agents, 2 findings
```

The name is the one that git has for you. **Accepted-by: automation** means that no person did. There is a line for the test and the review only if they saw the work as it landed. If you looked at [files that need you](automation.md#files-that-a-person-always-looks-at), they are named too. Agents cannot write these lines: Wallfacer removes them from what an agent has written.

It is off at first, because the lines carry the title of the task, and everybody who can read the repository sees them.

**Record**, a line at the end of the Shipping page, lists what is on the branch: each change with who accepted it, what had checked it, and the first release that has it. A press on one opens its changes. You can narrow it to what was accepted without a person, not tested, landed with an [exception](rules.md#doing-it-anyway), or has no record. The last are commits from before, those that somebody made by hand, and those that Wallfacer makes when a spec is complete.

The record is in git and nowhere else, so whoever can read the repository can read it, and nobody else. If GitHub squashes a pull request, it writes its own commit message and the lines may be missing there. The text of the pull request has them.

## In production

After a release, the Shipping page can also show how your app does for the people who use it. Press **Show errors of the released app…** at the end of the page and choose who says what is wrong:

| Source | What you enter | What counts as an error |
|---|---|---|
| **Address** | The address of your app, or of its health check | It does not answer, or answers with an error, twice in a row |
| **Sentry** | Your organization and a key that can read issues and events; a project and an environment if you want only those | The unresolved issues of the last 14 days |
| **Command** | A command line, and the folder it runs in | [What it prints](#a-command-as-a-source) |

Wallfacer asks each source once before it keeps it. The key stays on your computer, and no agent gets it. For a Sentry of your own, enter the address of your organization's page in place of its name.

![An error on the Shipping page, with the release and the task that it came with](images/production.png)

A new error stands under **Needs you**. One that somebody repairs is behind the line **In production**, where **Sources…** also changes who is asked.

Each error names the release that it came with. If Wallfacer finds the line of code in your repository, it names the task that wrote this line as well: "Since v0.8.0, probably from …". Otherwise the opened row lists the tasks of that release.

- **Fix it** opens the form for a new task with everything that is known about the error. Read it before you add it: a part of the text comes from the error, and that can hold what a stranger has typed.
- **Take back** undoes the task that the error is probably from. See [Taking work back](#taking-work-back).
- **Not now** hides the error until it happens in a newer release.
- **Open its page** leads to the error at its source.

After that, the row says how far the repair is: a task is for it, it is repaired and not released yet, and then either that the error is gone or that it happened again. In the first hour after a release it says neither, because people can still have the version before.

Errors that began before you connected the source are counted under **older**. They have no dot, and you are not told of them.

When an address is down, a red notice stands at the top of the page until it answers again. If this computer has no network, nothing counts as down.

The sources are asked every five minutes while the workspace is open, and every minute in the hour after a landing or a release. You can be [told](configuration.md#notifications) of new errors. Nothing is repaired without you.

### A command as a source

Any other service can be a source with a small script. It prints one line of JSON for each error that there is now, and nothing when all is well:

```json
{"id": "a81f", "title": "TypeError: week is undefined", "at": ["web/app.js:14"], "count": 41, "people": 12, "first": "2026-12-26T09:12:00Z", "last": "2026-12-26T10:40:00Z", "release": "v0.8.0", "url": "https://logs.example.com/a81f"}
```

| Field | What it is |
|---|---|
| `id` | A name that stays the same for the same error. Required. |
| `title` | What a person reads. Required. |
| `at` | The places in the code as `file:line`, the innermost first. The task is found with them. |
| `count`, `people` | How often it happened, and for how many people. |
| `first`, `last` | When it happened first and last. Without `first`, it began when Wallfacer saw it first. |
| `release` | The version that has it: a tag, `name@version` or a commit. Without it, the last release before `first` counts. |
| `url` | A page about it. |

An error that is not printed any more counts as gone. The command has 30 seconds. If it fails, the page says so and shows the end of what it printed.

## When something changes on the way

| What happens | What Wallfacer does |
|---|---|
| You choose another way for work to land | It is followed from the next landing on. A pull request that is open is followed to its end. |
| A push is refused, for example by a protected branch | The task waits and says so. Choose pull requests in the settings, then press **Done** again. |
| Somebody merges the pull request of a task that you have not accepted | What was merged is done. Changes that were not in it wait for you. |
| A source of errors does not answer | The page says so, and shows what the source said last. |
| The connection to GitHub ends | Work in pull requests waits, and the page says why. It goes on after you connect again. |
| Two workspaces have the same repository | It has one line and one release at a time. Each workspace follows its own choices. |

## See also

- [Board](board.md#landing): what a task says while it lands
- [Rules](rules.md): what an organization can require
- [Automation](automation.md): sending checks and reviews to the agents by themselves
- [Git operations](../internals/git-worktrees.md): each step in detail
