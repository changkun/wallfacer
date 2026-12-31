# Shipping

This page explains how a finished task gets into your branch, through a pull request if your project uses them, and into a release.

## The Shipping page

**Shipping** in the sidebar shows what is finished and not released yet, in all projects.

1. **Waiting** is at the top: a branch that fails, a pull request to merge, checks that failed, a review, a deployment to approve, an [error in production](#in-production). Each has its button at the end of its row. The part is not there when nothing waits for you.
2. **What you can release** is next, counted in tasks, for example "9 tasks to release", with the button **Release…** and the commits below it. The tooltip of the number says how many commits there are. If your project makes no releases, the part has all commits.
3. **What is out** is below, in **Releases**.

![The Shipping page with what waits for you, the number of tasks to release and the commits below](images/shipping.png)

With several repositories, their names stand in a line. Press one to see it. The page opens with one that fails, or else with one that has something to release.

Between and below these three are the parts that your project has:

| Part | What it has |
|---|---|
| **Pending** | The tasks and pull requests on their way that need nothing from you, and those of others |
| **Deployments** | The last deployment to each environment |
| **Releases** | The versions. Press one to see how many features, fixes and other changes it has, if your messages begin with a kind such as `fix:`, its commits, the workflows that it started, and the [hooks](workspaces.md#after-merging-and-after-release) that ran after it. |
| **Errors** | The errors of the released app that are being repaired or are old, once you [connected a source](#in-production) |

The commits of a task are one row, wherever it stands. A row says only what is missing: **Not tested** or **Not approved** (see [Who approved a change](#who-approved-a-change)). The filter beside a heading shows only those.

A press on a commit opens what it changes, and so does its short name beside a deployment and in an open task. A press on a pull request that belongs to no task opens it for [your review](#reviewing-a-pull-request).

| Sign | Meaning |
|---|---|
| Green check | Passed, or ready |
| Red cross | Failed |
| Turning ring | Runs |
| Amber half | Waits for you |
| Dotted ring | Has not begun, or has no result |

What waits for you here is in the [Inbox](inbox.md) as well.

A row with a small arrow opens to its checks, with the end of the log of each that failed, and to its reviews. Checks, reviews, pull requests and deployments need a [connection to GitHub](configuration.md#github); commits, tags and releases do not.

The page of a commit begins with its task and the files that it changed, each with the size of the change. Press a file to see its changes. A new Markdown file is shown as it looks. Who approved the commit and its checks are beside them, or below on a phone.

The open task shows the same for its own work under **Shipping**, from its pull request to its release.

## Setup

Two choices say how a finished task gets into a release: **Merge** and **Release**. They are on the page **Shipping** of the [settings of the workspace](workspaces.md#changing-one); the gear on the Shipping page leads there. A command that has to pass before a merge, such as `make check`, is a [hook](workspaces.md#hooks).

**Merge** is how finished work gets into your branch:

| Choice | What happens |
|---|---|
| **Local** | It goes into your branch, and nothing is sent anywhere. This is the default. |
| **Push** | Wallfacer gets the newest commits of the remote, puts the work on top and pushes it. Your branch follows. Commits of yours that are not on the remote yet are pushed along. |
| **Pull request** | Wallfacer pushes the branch of the task and opens a pull request. You, or somebody else, merge it. The task is done when it was merged. |
| **Auto-merge** | The same, and Wallfacer has it merged as soon as the repository allows it. |

**Release** is when it is out:

| Choice | What counts as released |
|---|---|
| **None** | Wallfacer releases nothing. The task is finished once it is on its branch. |
| **Tag** | You press **Release…**, and Wallfacer makes the tag. If your project has a command for it, such as `make release VERSION={version}`, enter it, and Wallfacer runs that. What follows a release, such as `npm publish`, can be a [hook](workspaces.md#hooks). |
| **Every merge** | The project is deployed or published from its branch, and Wallfacer has nothing to do. |

If **Release** is **None** in a project that has versions already, the Shipping page has **Set up…** where **Release…** would be.

The setup holds for all repositories of the workspace. **Override** gives one of them its own. A repository without a remote always merges on this computer.

A push is never forced, and a tag is never moved or deleted.

### A suggested setup

When a repository takes pull requests only, has a merge queue, has version tags, or deploys most of its commits, Wallfacer suggests the setup that fits, for example "Pull request → Tag". The first time, and whenever there are version tags but no way to release, the suggestion is on the Shipping page. Later it is in the settings.

- **Use** saves it.
- **Change** opens the choices in its place, on the Shipping page. **Save** keeps them.
- **Dismiss** puts it aside.

### A setup for an organization

On a [Wallfacer server](configuration.md#wallfacer-web), an owner can suggest a setup to all members: on the page of the organization, under **Shipping**, with **Suggest**. It has the same two choices, and **Check**, a command that has to pass before a merge.

A member sees it in the settings and on the Shipping page of each workspace that shows a [board of the team](team.md), by the organization that the workspace belongs to. It changes nothing until they press **Use**. Read the commands before: they run on your computer. The check becomes one more [hook](workspaces.md#hooks) of the workspace, beside those that are there. If the organization suggests no release command, yours stays. When the owner suggests something else later, you are asked again.

## Pull requests

The work of a task goes into one pull request for each repository, with the title of the task and its commit message as text. After a change, **Update pull request** adds the new commits to it.

Its number, such as `#38`, stands on the card of the task and below the name of the open task. Press it to open the pull request on GitHub, also after it was merged.

- **Fix** gives the agent of the task the checks that failed, a conflict, or what the reviews ask for. What it changes goes into the same pull request. The switch **Fix** of the [automation](automation.md#the-switches) sends it by itself.
- **Merge** merges it. If the repository has a merge queue, the button is **Queue**. If checks or reviews are missing and the repository allows it, it is **Auto-merge**.
- **Update** brings in what is new on the branch, when the repository asks for that before a merge.
- **Reply** answers a review or a comment, and **Rerun** starts failed checks once more.
- **Fix** also stands on a pull request of somebody else that needs something. There a new task goes on with its branch, and **Update pull request** puts its work into the same one. This is not possible when the branch is in a fork.

If the pull request is closed without a merge, the task waits for you. **Create pull request** opens another one, and **Cancel** gives the work up. A task that you cancel leaves its pull request open; close it on GitHub.

### What others write on GitHub

Reviews and comments of others are shown without a visit to GitHub:

- In the open task, under **Changes**, a comment on a line is below that line, with all replies. A resolved one is folded to one line. Reviews, comments below the pull request, and comments on lines that have changed since are above the files, under **Pull request**.
- Under **Shipping** in the open task and on the page **Shipping**, a press on the review lists all of it.

**Reply** posts on GitHub in your name. New comments arrive within a minute while the page is open. Your own [comments for the agent](comments.md) stay on your computer. The agent gets only the reviews, with **Fix**, and no comments from below the pull request.

### A pull request that merges itself

Wallfacer adds it to the merge queue if there is one, or tells GitHub to merge it when everything the repository requires is there. If GitHub offers neither, Wallfacer merges it when no check failed or is still running, no review asks for a change and the repository allows it. A repository without any checks is given five minutes to report some.

When others are merged first and the repository wants the newest commits in each pull request, they are brought up to date one after the other.

### Reviewing a pull request

A pull request that belongs to no task opens on a page of its own. **Agent review** asks two agents to read it: one looks for problems, and another one checks what it found. Only you see the result.

The page begins with how many problems there are and what the pull request does. Each problem is a card with a few lines of the code:

- **Keep** makes it a comment of your review and folds the card to one line. Open the line to edit the comment with the pencil.
- **Drop** leaves it out.

What you do not decide is not posted. **Description**, **Comments** and **Changes** are below the problems. **Comments** has what others have written on GitHub, and what they wrote on a line is in the changes as well. In the changes, press **+** beside the number of a line to write a comment of your own.

At the foot you can write a text. Each of the three buttons posts your review to GitHub in your name, with the comments that you kept or wrote:

| Button | What the author sees |
|---|---|
| **Approve** | You approved the pull request |
| **Send back** | You requested changes. Needs a text or a comment |
| **Comment** | A review without a decision. Needs a text or a comment |

A comment on a line that GitHub does not show is named in the text instead.

- The agents cannot change files or start programs, and they do not run the code of the pull request.
- What you have written stays in your browser until you post it.
- After new commits, **Rerun** has the agents look at the pull request as it is now. A problem that they find again keeps your decision. One that they no longer find goes, unless you have edited its comment.
- GitHub lets nobody approve their own pull request, so yours has only **Comment**.

### A pull request for a single task

In a workspace that does not use pull requests, you can still have one for a single task. Press **Create pull request** in the task when it waits for you, in place of **Merge**. Wallfacer pushes the branch of the task and opens the pull request, and the task is done when that is merged. Later changes go into the same one.

If you close it on GitHub, **Retry merge** merges the work the way your workspace does.

## When the branch fails

If the checks of the branch fail, the top of the Shipping page has the first commit that fails and the tasks it can come from. You can also be [told](configuration.md#notifications) when it begins.

- **Fix** has an agent repair it: the one whose task caused it, if there is only one such task, and otherwise a new one. Other work is still merged meanwhile.
- **Revert** undoes the task that caused it. It is offered when only one can have.

## Reverting a task

**Revert**, in the menu of a finished task, undoes what the task has changed on its branch. It makes a new task that is merged like other work, through a pull request if your workspace uses them.

- If nothing that came later touches the same lines, the work is undone without an agent and merged at once.
- Otherwise an agent brings both together, and you look at the result before it is merged.

If the task went on after the merge and was merged again, all of its work is undone. While it is still at work, accept or cancel that first.

Later work stays. Only files are reverted: what the change did while it was in use, such as in a database, is not. To have the work again, revert the task that reverted it.

## Releasing

**Release…**, on the Shipping page, asks for the version and the commit. The version follows from the changes, if your commit messages say what they are:

| The release has | Version after v1.4.2 | Version after v0.4.2 |
|---|---|---|
| A breaking change, such as `feat!:` or a line `BREAKING CHANGE:` | v2.0.0 | v0.5.0 |
| A feature, such as `feat:` | v1.5.0 | v0.5.0 |
| Anything else | v1.4.3 | v0.4.3 |

You can choose another one. Only commits whose checks passed can be chosen; the newest is selected. Without checks, it is the newest commit that is on the remote.

Without a command, Wallfacer writes the notes: one line for each task, and one for each fix or feature that no task made. Chores, tests and similar commits are left out. You can change the text. Wallfacer then makes the tag with them and pushes it. With a command, it runs that in your folder and shows what it said if it fails.

A release made by a command waits until nothing is being merged in the repository, and merges wait until the release is over.

[**Release**](automation.md) in the automation does this for you after every merge, once a day or once a week, as soon as the checks of your branch have passed. The first release is always yours.

## Who approved a change

Who approved a change, and has anything checked it? Switch on **Approval**, on the page **Shipping** of the [settings of the workspace](workspaces.md#changing-one), and Wallfacer writes it at the end of each commit message:

```
Task: 5b1c9a52 Report of the month
Accepted-by: Ada
Tested: `make check`
Reviewed: by 3 agents, 2 of 3 passed
```

The name is the one that git has for you. **Accepted-by: automation** means that no person did. **Tested** has the commands of the [hooks](workspaces.md#hooks) that ran before the merge, and **Reviewed** the [review](workspaces.md#review). If you looked at [files that need you](automation.md#files-that-need-your-review), they are named too. Agents cannot write these lines: Wallfacer removes them from what an agent has written.

It is off at first, because the lines carry the title of the task, and everybody who can read the repository sees them.

On the Shipping page, a commit that nobody tested or approved says so in its row, and the page of the commit has everything that is recorded. The filter above the commits that wait for a release, and above those in **Releases**, narrows them:

| Filter | What it shows |
|---|---|
| **Automatic** | Approved by automation |
| **Untested** | Not tested |
| **Exceptions** | Merged with an [exception](rules.md#bypassing-a-rule) |
| **Unrecorded** | No record: commits from before, those that somebody made by hand, and those that Wallfacer makes when a spec is complete |

This is in git and nowhere else, so whoever can read the repository can read it, and nobody else. If GitHub squashes a pull request, it writes its own commit message and the lines may be missing there. The text of the pull request has them.

## In production

After a release, the Shipping page can also show the errors of your app. On the page **Shipping** of the [settings of the workspace](workspaces.md#changing-one), press **Set up…** beside **Errors** and choose where they come from:

| Source | What you enter | What counts as an error |
|---|---|---|
| **URL** | The URL of your app, or of its health check | It does not answer, or answers with an error, twice in a row |
| **Sentry** | Your organization and a token that can read issues and events; a project and an environment if you want only those | The unresolved issues of the last 14 days |
| **Command** | A command line, and the folder it runs in | [What it prints](#a-command-as-a-source) |

Wallfacer asks each source once before it keeps it. The token stays on your computer, and no agent gets it. For a self-hosted Sentry, enter the full URL of your organization.

![An error on the Shipping page, with the release and the task that it came with](images/production.png)

A new error stands at the top of the page. One that somebody repairs is under **Errors** at the end of the page, where **Sources…** also changes what is asked.

Each error names the release that it came with. If Wallfacer finds the line of code in your repository, it names the task that wrote this line as well: "Since v0.8.0, probably caused by …". Otherwise the opened row lists the tasks of that release.

- **Fix** opens the form for a new task with everything that is known about the error. Read it before you add it: a part of the text comes from the error, and that can hold what a stranger has typed.
- **Revert** undoes the task that the error is probably from. See [Reverting a task](#reverting-a-task).
- **Ignore** hides the error until it happens in a newer release.
- **Open** leads to the error at its source.

After that, the row shows the state of the fix: being fixed, fixed but not released yet, and then either not seen since or back after the fix. In the first hour after a release it shows neither, because people can still have the version before.

Errors that began before you connected the source are counted under **older**. You are not told of them.

When an address is down, that stands at the top of the page until it answers again. If this computer has no network, nothing counts as down.

The sources are asked every five minutes while the workspace is open, and every minute in the hour after a merge or a release. You can be [told](configuration.md#notifications) of new errors. They become tasks when you press **Fix**. An agent can also [read each new error](inbox.md#issues-and-errors) and write a task for it, which you then create in the Inbox.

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
