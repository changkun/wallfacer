# Inbox

The Inbox lists what goes no further without you, in all your projects and workspaces, the newest first. The number beside **Inbox** in the sidebar says how much that is.

Each row says what it is about, why it waits and since when. A project is named where a workspace has several, and the workspace where you have several. Press a row to open it. A task opens over the list, and the way back leads to where you were. What is in another workspace opens that workspace.

The button at the end of a row is the usual next step:

| What waits | Button |
|---|---|
| A [task](board.md) that is ready, asks something or has failed | That of its card, such as **Merge**, **Answer**, **Resume** or **Retry**, or its **Changes** where something is open |
| A [message](team.md#writing-about-a-task) about a task from your team | **Reply** |
| A task that somebody asks you to take | |
| [Hooks](workspaces.md#hooks-in-the-repository) of a repository that are not allowed yet | **Allow** |
| A [pull request](shipping.md) to merge, to update or to review | **Merge**, **Update** or **Review** |
| A branch whose checks fail | **Fix**, which starts a task that repairs it |
| A deployment that needs an approval | **Approve**, which opens it on GitHub |
| A release that was not made | |
| A [hook](workspaces.md#after-merging-and-after-release) that failed after a release | **Retry** |
| An [error in production](shipping.md#in-production) | **Fix**, which opens a new task for it |
| A folder in which merging is paused | |
| [Notes](notes.md) with a proposal that you have not decided on | |

On a phone each entry is a card. That of a task has **Changes** beside its usual step.

Without a button, press the row and decide on its page. In a row of another workspace, only **Answer**, **Reply**, **Allow** and **Approve** are there. The other steps are on the page that the row opens.

What usually goes on by itself is listed after ten minutes, such as work that is [merged by itself](automation.md) or a remote that does not answer. A pull request that waits for your review is listed once its workspace was open since Wallfacer has started.

Below that, **Notifications** lists what you were told in the last two weeks, such as that an event began, that a brief failed or that there was no backup. A notification shows at the top right and goes by itself. Here you find it again. Press one to open its page. They are not counted, and one about something that still waits is only listed above.

To be told of new entries while you look at something else, and of all of them once a day, see [Settings › Notifications](configuration.md#notifications).
