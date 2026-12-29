# Shipping

This page explains how a finished task gets into your branch, through a pull request if your project uses them, and into a release.

## The Shipping page

**Shipping** in the navigation answers one question: what is not released yet? A large number says it, for example "154 commits since v0.8.0", with the state of your branch below and the button **Release…** beside it. If your project makes no releases, the number is the commits of the last 30 days.

![The Shipping page with what waits for you, the number of commits that are not released and the course of them](images/shipping.png)

What waits for you stands above the number: a branch that fails, a pull request to merge, checks that failed, a review, a deployment to approve, an [error in production](#in-production). Nothing is there when nothing waits.

With several repositories, press one to see it. The page opens with one that fails, or else with one that has something to release.

| Tab | What it has |
|---|---|
| **Unreleased** | When the commits came, colored by their kind if your messages begin with one, such as `fix:`. Below it are the tasks and pull requests on their way, those of others, and the commits. |
| **Releases** | The last deployment to each environment and the versions. Press a version to see its commits, the workflows that it started, and the [hooks](workspaces.md#after-merging-and-after-a-release) that ran after it. |
| **Activity** | [Who approved](#who-approved-a-change) each change, by release. If your project makes no releases, what **Unreleased** has above its commits is here. |
| **Errors** | The errors of the released app that are being repaired or are old, once you [connected a source](#in-production) |
| **Setup** | [How your project merges and releases](#setup), and the connections to GitHub and to the sources of errors |

A press on a commit opens what it changes. A press on a pull request that belongs to no task opens it for [your review](#reviewing-a-pull-request).

| Sign | Meaning |
|---|---|
| Green check | Passed, or ready |
| Red cross | Failed |
| Turning ring | Runs |
| Amber half | Waits for you |
| Dotted ring | Has not begun, or has no result |

A dot beside **Shipping** in the navigation says that a branch fails, or that an error in production waits for you.

A row with a small arrow opens to its checks, with the end of the log of each that failed, and to its reviews. The page of a commit shows its changes, its task, who approved it and its checks. Checks, reviews, pull requests and deployments need a [connection to GitHub](configuration.md#github); commits, tags and releases do not.

The open task shows the same for its own work under **Shipping**, from its pull request to its release.

## Setup

The tab **Setup** shows the two steps from a finished task to a release. Press one to change it. The settings of the [workspace](workspaces.md#changing-one) have the same steps under **Shipping**. A command that has to pass before a merge, such as `make check`, is a [hook](workspaces.md#hooks).

**Merge** is how finished work gets into your branch:

| Choice | What happens |
|---|---|
| **On this computer** | It goes into your branch, and nothing is sent anywhere. This is the default. |
| **Push** | Wallfacer gets the newest commits of the remote, puts the work on top and pushes it. Your branch follows. Commits of yours that are not on the remote yet are pushed along. |
| **Pull request** | Wallfacer pushes the branch of the task and opens a pull request. You, or somebody else, merge it. The task is done when it was merged. |
| **Auto-merge** | The same, and Wallfacer has it merged as soon as the repository allows it. |

**Release** is when it is out:

| Choice | What counts as released |
|---|---|
| **No releases** | Wallfacer releases nothing. The task is finished once it is on its branch. |
| **Version tag** | You press **Release…**, and Wallfacer makes the tag. If your project has a command for it, such as `make release VERSION={version}`, enter it, and Wallfacer runs that. What follows a release, such as `npm publish`, can be a [hook](workspaces.md#hooks). |
| **Every merge** | The project is deployed or published from its branch, and Wallfacer has nothing to do. |

The setup holds for all repositories of the workspace. **Override for a repository** gives one of them its own. A repository without a remote always merges on this computer.

A push is never forced, and a tag is never moved or deleted.

### A suggested setup

When a repository takes pull requests only, has a merge queue, starts a workflow from version tags, or deploys most of its commits, Wallfacer suggests the steps that fit. The first time, the suggestion stands at the top of the Shipping page, later in the tab Setup.

- **Use this** saves it.
- **Change…** opens it in the tab Setup, where you change it and press **Save**.
- **Not now** puts it aside.

### A setup for an organization

On a [Wallfacer server](configuration.md#wallfacer-web), an owner can suggest a setup to all members: on the page of the organization, under **Shipping**, with **Suggest to members**. It has the same two steps, and before them **Check**, a command that has to pass before a merge.

A member sees it in the settings and on the Shipping page of each workspace that shows a [board of the team](team.md), by the organization that the workspace belongs to. It changes nothing until they press **Use this**. Read the commands before: they run on your computer. The check becomes one more [hook](workspaces.md#hooks) of the workspace, beside those that are there. If the organization suggests no release command, yours stays. When the owner suggests something else later, you are asked again.

## Pull requests

The work of a task goes into one pull request for each repository, with the title of the task and its commit message as text. After a change, **Update pull request** adds the new commits to it.

- **Send to agent** gives the agent of the task the checks that failed, a conflict, or what the reviews ask for. What it changes goes into the same pull request. Two switches of the [automation](automation.md#the-switches) send it by themselves.
- **Merge** merges it. If the repository has a merge queue, the button is **Add to queue**. If checks or reviews are missing and the repository allows it, it is **Merge when ready**.
- **Update** brings in what is new on the branch, when the repository asks for that before a merge.
- **Reply** answers a review or a comment on a line, and **Run again** starts failed checks once more.
- **Continue in a task** stands on a pull request of somebody else that needs something. A new task goes on with its branch, and **Update pull request** puts its work into the same one. This is not possible when the branch is in a fork.

If the pull request is closed without a merge, the task waits for you. **Create pull request** opens another one, and **Cancel** gives the work up. A task that you cancel leaves its pull request open; close it on GitHub.

### A pull request that merges itself

Wallfacer adds it to the merge queue if there is one, or tells GitHub to merge it when everything the repository requires is there. If GitHub offers neither, Wallfacer merges it when no check failed or is still running, no review asks for a change and the repository allows it. A repository without any checks is given five minutes to report some.

When others are merged first and the repository wants the newest commits in each pull request, they are brought up to date one after the other.

### Reviewing a pull request

A pull request that belongs to no task opens on a page with its description and all of its changes. Press the number of a line to comment on it. Beside the changes you write a text and choose what your review does: **Comment**, **Approve** or **Request changes**. **Post** sends all of it to GitHub as one review in your name.

**Review with agents** asks two agents first. One looks for problems, and another one checks what it found. What holds up becomes a part of your review, each problem as a comment on its line. A problem in a line that GitHub does not show is named in the text instead. Change or remove what you do not want to say. Only you see any of it before you post.

- The agents cannot change files or start programs, and they do not run the code of the pull request.
- What you have written stays in your browser until you post it.
- After new commits, **Review again** has the agents look at the pull request as it is now. What they found before goes, unless you have changed it.
- GitHub lets nobody approve their own pull request, so a review of yours can only comment.

### A pull request for a single task

In a workspace that does not use pull requests, you can still have one for a single task. Press **Create pull request** in the task when it waits for you, in place of **Merge**. Wallfacer pushes the branch of the task and opens the pull request, and the task is done when that is merged. Later changes go into the same one.

If you close it on GitHub, **Merge** merges the work the way your workspace does.

## When the branch fails

If the checks of the branch fail, the top of the Shipping page has the first commit that fails and the tasks it can come from. You can also be [told](configuration.md#notifications) when it begins.

- **Fix it** has an agent repair it: the one whose task caused it, if there is only one such task, and otherwise a new one. Other work is still merged meanwhile.
- **Revert** undoes the task that caused it. It is offered when only one can have.

## Reverting a task

**Revert**, in the menu of a finished task, undoes what the task has changed on its branch. It makes a new task that is merged like other work, through a pull request if your workspace uses them.

- If nothing that came later touches the same lines, the work is undone without an agent and merged at once.
- Otherwise an agent brings both together, and you look at the result before it is merged.

If the task went on after the merge and was merged again, all of its work is undone. While it is still at work, accept or cancel that first.

Later work stays. Only files are reverted: what the change did while it was in use, such as in a database, is not. To have the work again, revert the task that reverted it.

## Releasing

**Release…**, on the Shipping page, asks for the version and the commit. The next versions are offered. Only commits whose checks passed can be chosen; the newest is selected. Without checks, it is the newest commit that is on the remote.

Without a command, Wallfacer writes the notes from the titles of the tasks, which you can change, makes the tag with them and pushes it. With a command, it runs that in your folder and shows what it said if it fails.

A release made by a command waits until nothing is being merged in the repository, and merges wait until the release is over.

[**Release**](automation.md) in the automation does this for you after every merge, once a day or once a week, as soon as the checks of your branch have passed. The first release is always yours.

## Who approved a change

Who approved a change, and had anybody tested it? Switch on **Record approval in commits**, in the settings of the workspace, and Wallfacer writes it at the end of each commit message:

```
Task: 5b1c9a52 Report of the month
Accepted-by: Ada
Tested: by an agent, `make check`
Reviewed: by agents, 2 findings
```

The name is the one that git has for you. **Accepted-by: automation** means that no person did. There is a line for the test and the review only if they saw the work as it was merged. If you looked at [files that need you](automation.md#files-that-a-person-always-looks-at), they are named too. Agents cannot write these lines: Wallfacer removes them from what an agent has written.

It is off at first, because the lines carry the title of the task, and everybody who can read the repository sees them.

**Activity**, a tab of the Shipping page, lists what is on the branch under the first release that has it: each change with who approved it, and with signs for a test, a review and an [exception](rules.md#bypassing-a-rule). A press on one opens its changes. You can narrow it to what no person approved, was not tested, has an exception, or is not recorded. The last are commits from before, those that somebody made by hand, and those that Wallfacer makes when a spec is complete.

This is in git and nowhere else, so whoever can read the repository can read it, and nobody else. If GitHub squashes a pull request, it writes its own commit message and the lines may be missing there. The text of the pull request has them.

## In production

After a release, the Shipping page can also show the errors of your app. Open the tab **Setup**, press **Set up…** beside **Error sources** and choose where they come from:

| Source | What you enter | What counts as an error |
|---|---|---|
| **URL** | The URL of your app, or of its health check | It does not answer, or answers with an error, twice in a row |
| **Sentry** | Your organization and an auth token that can read issues and events; a project and an environment if you want only those | The unresolved issues of the last 14 days |
| **Command** | A command line, and the folder it runs in | [What it prints](#a-command-as-a-source) |

Wallfacer asks each source once before it keeps it. The token stays on your computer, and no agent gets it. For a self-hosted Sentry, enter the full URL of your organization.

![An error on the Shipping page, with the release and the task that it came with](images/production.png)

A new error stands at the top of the page. One that somebody repairs is in the tab **Errors**, where **Sources…** also changes what is asked.

Each error names the release that it came with. If Wallfacer finds the line of code in your repository, it names the task that wrote this line as well: "Since v0.8.0, probably caused by …". Otherwise the opened row lists the tasks of that release.

- **Fix it** opens the form for a new task with everything that is known about the error. Read it before you add it: a part of the text comes from the error, and that can hold what a stranger has typed.
- **Revert** undoes the task that the error is probably from. See [Reverting a task](#reverting-a-task).
- **Ignore** hides the error until it happens in a newer release.
- **Open error** leads to the error at its source.

After that, the row shows the state of the fix: being fixed, fixed but not released yet, and then either not seen since or back after the fix. In the first hour after a release it shows neither, because people can still have the version before.

Errors that began before you connected the source are counted under **older**. You are not told of them.

When an address is down, that stands at the top of the page until it answers again. If this computer has no network, nothing counts as down.

The sources are asked every five minutes while the workspace is open, and every minute in the hour after a merge or a release. You can be [told](configuration.md#notifications) of new errors. They become tasks when you press **Fix it**, or by themselves with [Create tasks from errors](automation.md#creating-tasks-from-errors).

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
| You change the setup | It holds from the next merge on. A pull request that is open is followed to its end. |
| A push is refused, for example by a protected branch | The task waits and says so. Choose **Pull request** in the setup, then press **Create pull request** in the task. |
| Somebody merges the pull request of a task that you have not merged yourself | What was merged is done. Changes that were not in it wait for you. |
| A source of errors does not answer | The page says so, and shows what the source said last. |
| The connection to GitHub ends | Work in pull requests waits, and the page says why. It goes on after you connect again. |
| Two workspaces have the same repository | It has one line and one release at a time. Each workspace follows its own setup. |

## See also

- [Board](board.md#merging): what a task says while it is merged
- [Rules](rules.md): what an organization can require
- [Automation](automation.md): sending checks and reviews to the agents by themselves
- [Git operations](../internals/git-worktrees.md): each step in detail
