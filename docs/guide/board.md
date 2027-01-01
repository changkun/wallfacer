# Board

The board is where tasks are written, worked on by agents, checked and merged. Each task gets a working copy of its own, so an agent never touches your checkout or the base branch before you merge the result. [Concepts](concepts.md) explains tasks, specs and agents; [Getting Started](getting-started.md) leads through the first run.

![The four columns of the board](images/board.png)

## The state of a task

| Mark | The task |
|---|---|
| a dotted ring | has not started |
| a turning blue ring | is being worked on, or its result is being merged |
| a half-filled amber ring | waits for you |
| a purple disc with a branch in it | is merged |
| a green tick | is done, without changes to merge |
| a red cross | has failed |
| a grey line | was cancelled |

The marks are the same everywhere in Wallfacer. On the board a card has none when its column says the state already, so a mark on a card is something different: a task in **Waiting** with a red cross has failed.

## Columns

| Column | What is in it |
|---|---|
| **Backlog** | Tasks that have not started, and [routines](routines.md). |
| **In progress** | Tasks an agent is working on, and tasks whose result is being merged. |
| **Waiting** | Tasks that wait for you: the agent has finished, has a question or did not respond, or the task has failed. |
| **Done** | Finished and cancelled tasks. Under them stand the archived ones. |

The header of **In progress** names how many tasks may run at the same time; select it to change the number for this workspace. The number for all others is under **Settings › Execution**; see [Workspaces](workspaces.md).

A press on the name of a column folds it into a narrow strip, and another opens it again. A card can be dropped on the strip too. Your browser keeps which columns are folded.

Point at the number in the header of a column to see what its tasks have cost.

On a phone the board is one page. It begins with **Waiting**, then come **In progress**, **Done** and **Backlog**. A part without tasks is not there. A task that waits is a card with its next step, and every other task is a line that opens it. **Done** is closed; press it to open it. The backlog is in the order in which its tasks start. To start one, open it and press **Start**.

## What a card shows

Below its title a card has what you need to know in its state:

| Column | On the card |
|---|---|
| **Backlog** | What the task is blocked by, or when it starts. |
| **In progress** | What the agent does at this moment, such as "Reading week.go", "Running go test ./..." or "Thinking", and for how long it has worked. A light moves over these words while it works. Point at the title to read all of it, with the folders of a file. While one of your [checks](#checks) runs or a conflict is resolved, the card says that instead. A thin bar is there if the task has a budget, and shows how much of it is used. |
| **Waiting** | The question of the agent, or one sentence of its answer: the last one, or the first one where it ends with a list. If something has failed, that is there instead. "2 of 3" means that two of three [requirements](#checks) are checked. The time is how long the task has waited for you. |
| **Done** | The size of the change, and the pull request it was merged with, or the branch if there was none. |

The model, the project, a tag or the person is there only if it differs between your tasks. Point at the title to see when the task was created or changed. **View** has [larger cards](#showing-the-board-your-way) with more on them.

A waiting task has no **Merge** button on its card while something is [open](#what-is-open), such as a failed check, a question or a merge that was stopped. Open the task and deal with that first. To merge it all the same, use the menu **⋯**. A task without changes always has **Done**, also when its agent ends with a question.

If Wallfacer cannot read the file of a task, for example because the computer lost its power while the file was written, a line above the columns says so and names the folder of the task. The other tasks are not affected. A [backup](backup.md) may have the missing one. The line goes away when the folder is moved elsewhere and Wallfacer is started again.

## Writing a task

Press `n` or **New task** at the top of the Backlog. What you type is kept until the task is added, also when you close the dialog or reload the page.

Write what the agent should do and press **Add**, or Cmd+Enter (Ctrl+Enter). The task is then in the backlog. When you have chosen **Now** as its schedule, the button is called **Start**, and an agent begins with the task at once.

`/` at the beginning of the text offers texts that are ready, such as **Fix a bug with a test**: choose one and write over the part that is selected. `@` offers the files and the [artifacts](artifacts.md) of the workspace. The buttons below the text do the same: **+** has the ready texts, [files and pictures](#files-and-pictures) and [an issue](#a-task-from-an-issue), **@** the files and artifacts, and **Aa** shows the tools that [format the text](chat.md#formatting-a-text).

When the text has several paragraphs, the switch **Split** makes a task of each. All of them are added, or none.

**Auto**, beside the button, is the model that the agents use: the [default model](configuration.md#models) until you [choose another one](chat.md#writing-a-message), whose logo is then there. Before it is when an agent begins. **Backlog** means that the task only waits there; press it to change that:

| Schedule | When an agent begins |
|---|---|
| **Backlog** | When you start the task from the backlog, or the automation does. |
| **Now** | As soon as you press **Start**. If as many tasks run as the limit allows, it begins when another one ends. A task that is blocked by unfinished tasks cannot begin now. |
| **Date** | At a date and time. The [schedule](schedule.md) shows what is coming. |
| **Repeat** | Again and again: the task becomes a [routine](routines.md). |

Your browser keeps your last choice between **Backlog** and **Now** for the next task.

**+** also adds what most tasks do not need. What is set stands under the text, a row for each; press a row to change it. On a phone the text is at the foot of the window, and all of this is above it:

| Option | What it does |
|---|---|
| **Tags** | Words to filter by. `priority:high` is shown first on the card. |
| **Blocked by** | Tasks whose work has to be merged first. |
| **Requirements** | What has to be true when the task is done. |
| **Budget** | How much time and money you think the task may take. |
| **Workflow** | The agents that work on it, or one agent alone; see [Agents and workflows](agent-graph.md). Without one, the task has the default of the workspace. |

In a workspace with several [projects](projects.md), the first row is the project to which the task belongs.

**Requirements** are what has to be true when the task is done, one per line. The agent has to show how it checked each of them; see [Checks](#checks). Reviewers go by them too. You can leave the field empty: the agent then lists what your text asks for.

**Budget** is what you think the task may take: minutes of work, US dollars, or both. The agent knows it, can look at any time how much is used, and brings its work to an end when little is left. **Nothing stops when a budget is used up.** The open task shows what is used, as in "31 of 45 min". The card has a bar for it while an agent works, which changes its color when the budget is used up. The time is that in which agents work, all turns and tests together, and the cost is what they report; not every agent reports one.

A task is named by the first words of its text until a title has been found for it. You can change the text and the settings while the task is in the backlog, with **Edit** on its card. If the text was changed elsewhere while you wrote, for example in a chat about the task, yours does not replace it: the form shows both, and you choose which one stays.

### A task from an issue

A new task can begin with an issue: of a repository on GitHub that a folder of the workspace comes from, or of a team in Linear. This needs the [connection to GitHub](configuration.md#github) or [to Linear](configuration.md#linear). With both, the issues are in one list. Where the list finds nothing, it leads to the connection that is missing.

Press **+** and **Issue**. The list has the open issues that changed last, those that are assigned to you first. Type words, the name of an author, a number, or a name such as `ENG-123` to find one. A number or a name that is not in the list and the address of an issue work as well, also of one that is closed or in another repository or team. If the issues of one place cannot be read, the others are shown, and a line says which are missing and why. When all you have written is the address of an issue, **Import issue** puts its text in place of the address.

![The list of issues in the form of a new task](images/new-task-issues.png)

The text of the issue and its newest comments are added to what you have written. Read them before you add the task: in a public repository everybody can write an issue, and in Linear a program can make one from the message of a stranger. The text goes to an agent that can change files and run commands. You can shorten the text or add to it. Pictures in an issue come as links; add one [as a file](#files-and-pictures) if the agent should see it.

The issue is shown in a row of its own. **Close** is on at first: the issue is closed once the work is merged. While the task is in the backlog, **Edit** changes the choice, and the cross beside the issue makes the task one for no issue.

For an issue on GitHub, Wallfacer writes `Closes owner/name#12` into the pull request, or into the last commit when the work is merged without one, and GitHub closes the issue once that is on the default branch of the repository. Nothing is written when the work goes to another branch, or when the issue belongs to a repository that is not in the workspace.

An issue in Linear is closed by Wallfacer itself, under your name, once the work is on the default branch at the remote: after a push, when the pull request is merged, or when you push what was merged on this computer. This can take a minute. The issue gets the first state of its team for what is completed. Work that goes to another branch leaves it open. When Linear cannot be reached, Wallfacer tries again until it can, also after a restart.

Issues with a certain label can [come to the Inbox](inbox.md#issues-and-errors), each with a task that an agent has written.

An issue for which there is a task already says **Already a task** in the list. An open task links to its issue under **Details**. For an issue in Linear, **Details** also says that it is closed, or why it stays open. In that case the issue is under the name of the task too. If Linear has refused, or no longer accepts your key, close the issue there yourself.

### Files and pictures

Show the agent what you mean: a screenshot of what is wrong, a drawing, a log or a PDF. Drop files on the text, paste a picture into it, or press **+** and **Files…**. This works for a task, a [routine](routines.md), a [message to an agent](#writing-to-the-agent) and a message in a [chat](chat.md).

The files are listed with the text, pictures with a small view. A press on one opens it, and the cross takes it away again. Up to 20 files go with one text, each of up to 25 MB; a folder cannot be added.

The agent is told where the files are. They are kept with the task and are not in your project, so they do not get into a commit. Whoever reviews the work is told of them as well. An open task shows its files under **Overview** and those of a message with that message. They are deleted when the task is deleted for good.

When each paragraph becomes a task, every one gets all of the files. A task that is tried again keeps them.

Whether an agent can look at a picture depends on its model.

## Starting a task

Press **Start** on its card (▷), choose **Now** in the form, drag it into **In progress**, or let the automation start it. Wallfacer then makes a branch and a working copy for each folder of the workspace, starts the agent in it, and shows what the agent does while it works.

A task that waits for others, or for a date, is not started by the automation before its turn. You can start it yourself; Wallfacer first asks and names what is still open. No more tasks run than the limit allows. A task that you start beyond it is queued: its card says **Starts next**, and it starts when another task ends, before the ones that the automation would start. This also holds after a restart of Wallfacer.

## What you can do with a task

A card shows the next step as a button and the rest in its menu. The open task and the search offer the same actions.

| Task | Actions |
|---|---|
| in the backlog | **Start**, **Plan** (work on the text in a chat), **Edit**, **To top**, **Delete** |
| in the backlog, starts next | **Leave queue** in place of **Start** |
| running | **Stop**, **Cancel**, **Delete** |
| waiting | **Merge**, **Resume**, **Review**, **Sync**, **Cancel**, **Delete** |
| merging | **Leave queue** |
| failed | **Resume**, **Retry**, **To backlog**, **Sync**, **Cancel**, **Delete** |
| done | **Archive**, **Retry**, **To backlog**, **Delete** |
| cancelled | **Retry**, **To backlog**, **Archive**, **Delete** |
| archived | **Unarchive**, **Delete** |

- **Merge** commits the work and brings it onto its branch; see [Merging](#merging). In a workspace that ships by [pull request](shipping.md#pull-requests), the button is **Create pull request**, or **Update pull request** when one is open. A task whose agent has changed no file has **Done** instead: there is nothing to merge.
- **Leave queue** takes the work out of the queue again. The task waits for you as before. For a task in the backlog that starts next, it takes back the start.
- **Stop** ends the turn of the agent. Its changes stay, and the task waits for you.
- **Resume** goes on in the same session of the agent.
- **Review** has other agents look at the changes, in the way that you choose; see [Review](workspaces.md#review).
- **Sync** rebases the working copy on the base branch and merges nothing.
- **Retry** starts an agent on the task again. If as many tasks run as the limit allows, it **Starts next**.
- **To backlog** puts the task back without starting it, so that you can edit it first.
- **Cancel** ends the task and throws its changes away. The history stays.

**Resume** needs a session of the agent, **Review** and **Sync** a working copy; without one they are not offered.

You can also write to the agent of a task, whether it works, waits, has failed or is done; see [Writing to the agent](#writing-to-the-agent).

## Merging

Press **Merge** on a task that waits, and its work goes into its branch: the one that was checked out in your folder when the task started. Tasks for the same repository are merged one after the other, in the order in which you pressed it. The card says "2nd for main" while the task waits for its turn, and then what is done with it, such as "Rebasing" or "Checking".

How work is merged is a choice of the workspace: on this computer only, by a push to the remote, or by a pull request. [Shipping](shipping.md) explains them. A workspace can also have [hooks](workspaces.md#hooks), which must pass first, such as the command `make check`. They run on the work together with everything that was merged before it.

Work that waits to be merged is not lost and does not fail. If it cannot be merged, the others go on, and:

- **After a conflict or a failed check**, the agent of the task gets a message about it and goes on. The task is merged afterwards, in its old place. After three attempts, or when the agent finds nothing to change, it waits for you.
- **When you have to decide**, the task waits, and says why on its card and in full when you open it. Do what it says, then press **Retry merge** beside the reason. Where work goes into a pull request, the button is **Retry**.

| The card says | What you can do |
|---|---|
| **No commit message** | No agent could write one. **Retry merge** asks you for it. |
| **Uncommitted changes** | You have uncommitted changes in a file that the work changes too. Select **Commit and merge** in the task to commit the files that it names, and then merge the work. You can also commit or stash them yourself. Wallfacer changes nothing in them. |
| **Push rejected** | The remote does not take the push, for example because the branch is protected. If it takes pull requests only, choose them under [Shipping](shipping.md#setup). |
| **Pull request closed** | Someone closed it without merging. **Retry** opens another one. |
| **Needs review** | The work changes files that a person has to look at, by your [settings](shipping.md#setup) or a [rule of your organization](rules.md). Look at them under **Changes**, then merge. |
| **Conflict needs review** | An agent resolved a conflict and changed more than the files in conflict, or was unsure. Look at the changes, then select **Merge**. |
| **Unresolved conflict** | The agent could not resolve a conflict with what others merged, or left its markers, such as `<<<<<<<`, in the files. Wallfacer merges no such file, also when you ask for it. **Retry merge** has the agent try again. You can also write to it, or edit the files in the working copy yourself. |
| **Needs agent review** | Your organization wants a review by an agent first. |
| **Check failed** | The agent could not make a [hook](workspaces.md#hooks) or a [review](workspaces.md#review) pass, or it could not run. **Output** in the task has what it printed. When the reason is gone, press **Retry merge**; **Fix** has the agent try again. |
| **Changed since approval** | The [automation](automation.md#merge) approved the work, and the agent then changed it because of a conflict or a failed check, without checking [all of it](#checks) again. Look at the changes and merge them, or have the agent check the rest. |

When a task stays in the queue because of the branch itself, the reason is below the branch in the sidebar. See [Branches](workspaces.md#branches).

## The states of a task

The server knows seven states, and refuses every step that is not in this table.

| From | To |
|---|---|
| `backlog` | `in_progress` |
| `in_progress` | `backlog`, `waiting`, `committing`, `failed`, `cancelled` |
| `waiting` | `in_progress`, `committing`, `cancelled` |
| `committing` | `done`, `in_progress`, `waiting` |
| `failed` | `in_progress`, `backlog`, `cancelled` |
| `done` | `in_progress`, `cancelled` |
| `cancelled` | `backlog` |

```mermaid
stateDiagram-v2
    backlog --> in_progress : start
    in_progress --> waiting : agent pauses / finishes
    in_progress --> backlog
    in_progress --> failed
    in_progress --> cancelled
    waiting --> in_progress : message / review
    waiting --> committing : mark as done
    waiting --> cancelled
    committing --> done : on its branch
    committing --> in_progress : conflict / failed check
    in_progress --> committing : resolved
    committing --> waiting : taken out / you decide
    failed --> in_progress : message / resume
    failed --> backlog : retry
    failed --> cancelled
    done --> in_progress : message
    done --> cancelled
    cancelled --> backlog : retry
```

A task that is done goes on when you write to its agent. It never goes from `in_progress` to `done` directly. It always waits first, for you or for the automation that merges finished work. [Task Lifecycle](../internals/task-lifecycle.md) and [Git Worktrees](../internals/git-worktrees.md) describe what happens inside. The console calls `committing` **Merging**.

An agent works for as long as its task takes. One that has printed nothing for two hours is stopped, because it hangs: the task then waits and says "No response", what was done stays, and **Resume** lets it go on. An agent that was at work when Wallfacer restarted is stopped too: its task says "Interrupted", and **Resume** lets it go on in the same conversation. You can end its turn yourself with [**Send now**](#writing-to-the-agent) beside a message, or stop the task with **Cancel**.

A failed task says why on its card: the working copy could not be set up or brought up to date, the agent stopped unexpectedly or reported an error, or there was no access to the model. Some of these are tried again by themselves; see [Automation](automation.md).

## The open task

A click on a card opens the task as a panel at the right. The board stays in use beside it: press another card to see that one. Drag the left edge of the panel to change its width; a double click there brings back the usual one. Under its name is one line with its state, its [pull request](shipping.md#pull-requests), the logo of the model, its spec, the time and the cost, and under that the tabs. The actions are at the right of the name. The button **Full width** beside them gives the task all of the page, for example to read its changes, and **Side panel** in the bar brings the board back. In a narrow window and on a phone a task always has all of the page. On a phone the actions are in the **⋯** menu at the top, and the main one is at the bottom.

The panel can also stand elsewhere, for example when it covers what you want to see. Drag it by its head to the left, and it floats over the page, which has its whole width again. It stays there for the next task until you reload the page. To put it back, let it go near the right edge or double-click its head. `Esc` during the drag takes the move back.

The cross or `Esc` closes the panel. At full width the way back is at the left of the bar, such as **‹ Board** or **‹ Shipping**. It leads to the page on which you opened the task, and you find that as you left it. The address of the page names the task and the tab, so you can send it to somebody or come back to it.

![A task, open at its overview](images/task-detail.png)

| Tab | What it shows |
|---|---|
| **Overview** | Where the task stands, and what is left to do. See below. |
| **Activity** | What has happened to the task from its beginning: what you asked for, your messages, what the agent did and said, checks, merges. See [One task](oversight.md#one-task). |
| **Changes** | The commits of the task and all changes against the base branch, file by file. On a phone, press a file to see its lines. |
| **Preview** | Your app, started from the working copy of the task. See [Preview](preview.md). |

A task in the backlog has only **Overview** and **Activity**.

The overview begins with what matters in the state of the task:

| The task | What stands first |
|---|---|
| is in the backlog | its text, what it is blocked by, and its requirements |
| is being worked on | what the agent does now, and what it wrote last |
| waits for you | the question of the agent if it has one, the result in the words of the agent, and what is [open](#what-is-open) |
| is done | the result, and where it went: the pull request, the commit, the release |
| has failed | the reason, with **Resume** as the next step |

Below that are the [checks](#checks) in one line, the **Task** itself and the **Details**, which open when you press them. The details have the model, the project, the workflow, the tags, the issue, the tokens, the folders, the branch and the dates.

### What is open

If the agent has asked you something, its question stands first. **Reply** leads to the field for your answer. On a phone, the field is at the bottom of the window.

While a task waits, **Open** lists what is left, one line each: a merge that was stopped, a check that failed, a problem that a review found, a requirement that was not checked. Press a line with an arrow or with "…" to see the rest.

- **Fix** sends this one line to the agent, which goes on with it. **Fix all** sends all of them.
- **Rerun** runs a check again that could not run.
- **Retry merge** merges again after the merge was stopped. See [Merging](#merging).
- **Resume** lets an agent go on that was paused after its [turns without you](#messages-between-tasks).

**Merge** is always at the top of the task. It is the dark button only when nothing is open; until then you can still use it.

### Checks

What is not open is one line, such as "5 checks passed, 2 requirements checked". It opens to a line for each requirement, each [hook](workspaces.md#hooks), and the review. Press one of them to see what there is for it.

An agent that has changed files shows how it checked each requirement: those that you have written, those under the heading "Acceptance" of the spec, and what the agent has found in the text of the task and your messages.

| Beside the requirement | What there is |
|---|---|
| **Screenshot** | A picture of something that is seen on a screen |
| **Test** | A command that runs a test, and what it printed. For a fault, there is also what it printed before the change |
| **Output** | Another command, and what it printed |
| **Not checked** | Nothing. The reason is beside it if the agent has given one. A test that fails is not a check either: its last line is the reason |
| **Outdated** | The agent has changed files since, and has not checked it again. It counts as not checked. What others have merged meanwhile does not matter, unless there was a conflict |

What the agent shows counts as checked and not as passed, because Wallfacer has not run it. Wallfacer checks that something was handed in for each requirement, not that it is right. If something is missing or from before the last change when the agent is done, Wallfacer asks for it once. What is still missing is **Not checked**, and the card of the waiting task shows how many are checked, such as "1 of 3", or "Not checked" if the agent has shown nothing at all. [Automation](automation.md#merge) never merges such a task. You can merge it all the same, or write to the agent what it should check.

An agent sees your app only if it can start it. It is given the start commands of the [preview](preview.md). The pictures and outputs stay on this computer and are never part of the commit. Only the last ones are kept.

A hook has its command or its name, and **Passed**, **Failed**, **Error** or **Stopped**. Its line opens to the output, also while it runs, or to what its agent has found. **Rerun** runs this hook once more while the task waits. If one has not passed, the card has it too, for example "make test failed".

A [review](workspaces.md#review) that passed says how it ended, with several reviewers for example "2 of 3 passed". If it failed, each problem is a line under **Open**: the file and the line, one sentence, who found it, and what the agent answered. In the changes, a problem stands at its line.

### Writing to the agent

You can write to the agent at any time, unless the task is cancelled. The field is at the bottom of the open task and stays there, whichever tab you read. A text that you have begun stays in it. In **Changes** you can also write a [comment](comments.md) on a line. The agent gets it at once, unless you take the tick at **Send to agent** away. Comments that wait are sent with your next message. The field shows how many there are: press the number to go to one of them.

| The task | When the agent reads the message |
|---|---|
| waits for you, or has failed | at once; the agent goes on in the same session |
| is being worked on | after the present turn |
| is in the backlog | with the text of the task, when it starts |
| is merging | after the merge; if it fails, the agent reads the message with the reason |
| is done | at once; see [Going on after the merge](#going-on-after-the-merge) |

Until then the message stands above the field, and the card says that there is one. You can change it with the pencil or **Remove** it. **Send now** ends the present turn, so that the agent reads it at once. A message is kept when you close the page or restart Wallfacer.

### Going on after the merge

A task that is done keeps its conversation. Write what else you want, and its agent goes on in the same session, with a new working copy of the branch as it is now. When you press **Merge**, it is merged a second time. This can be repeated.

**Activity** shows each merge, and **Details** lists them. **Changes** has all commits of the task, and below them the files that have changed since the last one. Tasks that waited for this one do not wait again. If you cancel it now, only the new changes are thrown away.

### Messages between tasks

Agents that work at the same time know of each other. Each one can read which tasks there are, what they are for, and which files they have changed. It can also write to another task of the same workspace, for example to ask whether a function will be renamed. You set nothing up for this, and it works between different models. In a workspace with several [projects](projects.md#what-agents-know-of-each-other), an agent reads the work of its own project, and of the others only which tasks there are.

- **A question** is read when the present turn of the other agent ends. If that task waits for you, it goes on for the answer, as soon as there is room for one more task. The answer comes back in the same way.
- **The task that asked** waits meanwhile. Its card says "Waiting for" and the name of the other task. The automation does not merge it until then. You can still write to it or press **Merge**.
- **A task that is done, has failed or was cancelled** does not answer. Wallfacer says so in its place, and names the commit when the work is merged.
- **The same file.** When two tasks at work change the same file, both agents are told the next time that they work. This is often enough to avoid a conflict later.

Messages stand under **Activity** on both tasks, each with a link to the other one.

So that two agents do not talk without end, a task goes on by itself at most five times in a row. Then its card says "Paused after 5 turns". Press **Resume** in the task or write to the agent, and it goes on and reads what has come in. Another number can be set [for the workspace](workspaces.md#in-the-file).

### Commits

The list of commits stays after the working copy is gone, and keeps commits that the agent has rewritten since. Each entry opens to its patch; a patch over 2 MiB is cut, and says so. Changes that are not committed are in the files below the list.

### Shipping

Once the work is on its way, the task shows how far it is: its pull request with the checks and reviews, the branch, and the release that has it. [Shipping](shipping.md) explains what you can do there.

## Finding a task

The field in the bar over the page filters the board while you type; `/` takes you to it, and Escape clears it. Every word has to be in the title, the text or the tags, or begin the ID of the task; one with up to three letters has to begin a word there. `#bug` shows the tasks with that tag, `#"needs review"` is a tag with a space in it. A press on a tag of a card does the same, except on a phone.

**Cmd+K** (Ctrl+K) opens the search. Before you type, it shows the tasks that wait for you, each with the reason, what is running, what was changed last, and a few actions such as **New task**. Type a few letters to find tasks, [projects](projects.md), chats, specs, [files](files.md), [artifacts](artifacts.md), routines, [agents and workflows](agent-graph.md), [notes](notes.md), [events](schedule.md), docs, pages, commands and other workspaces. Archived tasks, the summaries of their work and the text of the docs are searched too. What contains your words comes first, with the words marked. Up to three letters are looked for at the beginning of words only: "re" finds "report", and not "there". From four letters on, a name that only has them in order is found as well, further down.

Notes are found by their title, their people and all of their text, events by their title, place and people. An event opens in its week. Those to come are listed first, then the past ones. A series is found once, with its next event. Your own events are found from a year back to a year ahead, those of a connected calendar up to 60 days ahead. A calendar that you have hidden is left out.

Choose a type below the field, such as **Specs**, to see only that. The left and right arrow keys change the type as well, once the cursor is at the end or the start of your text. The up and down arrows choose a row and Enter opens it. **Alt+Enter** or the **…** button opens the other actions of a row; for a task they are the same as on its card. On a phone the field is at the foot, the types come once you type, and a row only opens what it names.

An `@` at the start of the filter takes you to the search too.

## Showing the board your way

**View**, in the top bar, changes how the tasks are arranged. It shows each arrangement as a small drawing of your board: every block is a task, in the color of its status. A press changes the board at once and changes no task. Your choice is kept in this browser, for you alone.

| Arrangement | What it is |
|---|---|
| **Columns** | Cards in a column for each group, at first for each status. |
| **List** | One line for each task, under the heads of the groups. |
| **Lanes** | A column for each status, and across them a lane for each group, for example for each project. It is offered when there is something to group by. |

| Choice | What it does |
|---|---|
| **Group** | What the tasks are grouped by: their status, [project](projects.md), person, tag or model. Only what divides your tasks is offered. A list can also have no groups. |
| **Order** | **Manual**, or first those created last or changed last. |
| **Cards** | **Small**, or **Large** with the text, the spec, the cost and all notes about the task. |

The menu **…** of **Done** has which finished tasks are shown: **All**, those of the past **Week**, or **None**. While some are not shown, the head of the column has their number; press it to see them again.

On a phone the board has [one arrangement](#columns) and no menu **View**. A card has no menu either: open the task for its other actions.

A task with several tags is in the group of its first one. `priority:` is no group.

**Manual** lets you drag the tasks of the backlog into order. **To top** in the menu of a card puts it before all others, also those that the filter hides. With the focus on a card, `Alt+↑` and `Alt+↓` (`Option` on a Mac) move it by one place.

You can also drag a card into another group. In a column of a project or a tag, the task gets that project or tag. In **In progress** it starts. A card cannot be dropped where this means nothing, for example into **Done** or under another model.

## Automation

The button in the bar over the page opens the switches of the automation. Each of them lets Wallfacer do one part of the work by itself. [Automation](automation.md) explains them and their limits.

## Archive and trash

**Archive** takes a finished or cancelled task off the board. In the menu **…** of **Done** it does so for the whole column, but only for the tasks that are shown. On a phone this is **Archive all**, below the finished tasks. Archived tasks are under **Archived**, right below the last finished one, and the search finds them.

**Delete** moves a task to the trash. **Trash**, beside **Archived**, opens it. There you can restore the task until the time shown beside it, seven days unless `WALLFACER_TOMBSTONE_RETENTION_DAYS` says otherwise. The changes of a task that was not finished are not kept.

## See also

- [Plan](plan.md): author and dispatch specs that become board tasks
- [Chat](chat.md): talk with an agent about the project, and have it write specs and tasks
- [The map of the plan](plan-map.md): specs and tasks, and what depends on what
- [Agents and workflows](agent-graph.md): define agents and build the workflows that tasks run
- [Automation](automation.md): what starts, retries and merges by itself, and when it stops
- [Oversight](oversight.md): summaries, usage, cost, and timing analytics
- [Workspaces](workspaces.md): folders, working copies and the settings of a workspace
- [Configuration](configuration.md): environment variables and the settings
- [API & Transport internals](../internals/api-and-transport.md): the HTTP API behind every board action
