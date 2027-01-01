# Inbox

The Inbox lists what goes no further without you, in all your projects and workspaces, the newest first. The number beside **Inbox** in the sidebar says how much that is.

Each row says what it is about, why it waits and since when. A project is named where a workspace has several, and the workspace where you have several. Press a row to open it. A task opens over the list, and the way back leads to where you were. What is in another workspace opens that workspace.

The button at the end of a row is the usual next step:

| What waits | Button |
|---|---|
| A [task](board.md) that is ready, asks something or has failed | That of its card, such as **Merge**, **Done**, **Answer**, **Resume** or **Retry**, or its **Changes** where something is open |
| A [message](team.md#writing-about-a-task) about a task from your team | **Reply** |
| A task that somebody asks you to take | |
| [Hooks](workspaces.md#hooks-in-the-repository) of a repository that are not allowed yet | **Allow** |
| A [pull request](shipping.md) to merge, to update or to review | **Merge**, **Update** or **Review** |
| A branch whose checks fail | **Fix**, which starts a task that repairs it |
| A deployment that needs an approval | **Approve**, which opens it on GitHub |
| A release that was not made | |
| A [hook](workspaces.md#after-merging-and-after-release) that failed after a release | **Retry** |
| An [issue](#issues-and-errors) with your label | **Create task** or **Ignore** |
| An [error in production](shipping.md#in-production) | **Create task** or **Ignore** once an [agent has read it](#issues-and-errors), otherwise **Fix**, which opens a new task for it |
| A folder in which merging is paused | |
| [Notes](notes.md) with a proposal that you have not decided on | |

On a phone each entry is a card. That of a task has **Changes** beside its usual step.

Without a button, press the row and decide on its page. In a row of another workspace, only **Answer**, **Reply**, **Allow**, **Approve**, **Create task** and **Ignore** are there. The other steps are on the page that the row opens.

What usually goes on by itself is listed after ten minutes, such as work that is [merged by itself](automation.md) or a remote that does not answer. A pull request that waits for your review is listed once its workspace was open since Wallfacer has started.

Below all of these, **Notifications** lists what you were told in the last two weeks, such as that an event began, that a brief failed or that there was no backup. Such a notification shows at the top right and goes by itself. Here you find it again. Press one to open its page. They are not counted. What still waits is only listed above, and does not show at the top right: the number beside **Inbox** counts it.

To be told of new entries while you look at something else, and of all of them once a day, see [Settings › Notifications](configuration.md#notifications).

## Issues and errors

An agent can read the issues of your project and the errors of your released app before you do. It looks into the code and writes the task: what is wrong or wanted, where that is in the code, and how to see that it is done. The Inbox shows this task below the row.

![The Inbox with an error and an issue, each with the task that an agent has written](images/inbox.png)

- **Create task** puts the task into the backlog. It has the text of the agent, and the whole issue or error.
- **Ignore** takes the row away. An error comes back when it happens in a newer release.
- **Related task** names a task about the same subject. It says **Same as an existing task** if that task does all of it.

### Choosing what is read

The gear in the bar over the Inbox opens **Inbox sources** in the settings of the workspace. Each source has a choice of its own:

| Choice | What happens |
|---|---|
| **Off** | No agent reads the source. Issues stay where they are. Errors are in the Inbox with **Fix**. |
| **Ask me first** | The task waits in the Inbox until you create it or ignore it. |
| **Create task** | The task goes into the backlog, and you are told if [notifications](configuration.md#notifications) are on. If it is the same as an existing task, or a [rule](rules.md) of the organization does not let tasks start by themselves, you are asked. |

**GitHub issues** and **Linear issues** need the connection to [GitHub](configuration.md#github) or [Linear](configuration.md#linear) and a **Label**. Each open issue with this label is read. The choice becomes **Ask me first** when you enter the first label.

**Errors in production** needs a [source of errors](shipping.md#in-production). When you connect the first one, the choice becomes **Ask me first**. Errors that began before that are not read, and neither is an address that is down.

A new task waits in the backlog until you start it, or until [**Start**](automation.md#start) does.

### Which issues count

- The label was set by somebody who may write to the repository, or in Linear by a person and not by an integration. If a stranger changes the issue after that, set the label again.
- The issue is assigned to you or to nobody. On a board that you [share with a team](team.md), it has to be assigned to you.
- There was no task for it yet.

The row goes away when the issue is closed, loses the label, or is assigned to somebody else.

### Limits

The agent that reads has no tools. It cannot change a file, run a command or open an address. It uses the default model of the workspace, and what it costs is under **Triage** in [Usage](oversight.md#the-workspace).

In 24 hours, agents read up to 20 issues and 10 errors for each workspace. An issue that no agent has read after ten minutes is in the Inbox with its own text. If the limit of your account is reached, **Inbox sources** says so, and the agent tries again later.

With **Create task** and **Start** together, an agent that can run commands reads the text of an issue or an error before you do. The text of an error can contain what a stranger has typed. Use **Ask me first** if strangers can cause errors in your app.
