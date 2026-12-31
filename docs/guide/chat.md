# Chat

In a chat you talk with an agent that reads the code in all folders of the workspace, answers questions, writes specs and takes them through their life. The same chats are in several places:

- a page of its own for a chat that belongs to no project;
- the page of a [project](projects.md), with the chats of this project beside its work;
- the **chat window** over the other pages: the chat button in the bar or the key `c` opens and closes it. Over a spec it opens with the last chat about this spec, or a new one;
- the start page of [Plan](plan.md), while the workspace has no specs.

A chat goes on when you leave the page, and every place shows the same messages.

## Beginning

A new chat is the field for your message at the foot of the page, and above it a few ways to begin that fit your project, such as **Find bug** or **Next steps**. On the page of a project, **Recent** at the top has the chats, finished tasks, specs and notes that were changed last, and a press opens one. In a project in which nothing was done yet, **Get started** is there instead, with **New task**, **New note** and the guide. The tasks of the project are beside the chat under **Work**, with those that wait for you first. On a phone, **Work** is a tab next to **Chat**.

The page opens with this when you come back more than an hour after the last message, and on a phone each time. Before that it opens the chat that you were in.

While there are no such tasks, up to four ways to begin are below the field that fit your project: a review of your changes when there are some that are not committed, an explanation of the project while nobody has asked anything, a bug, what to do next, or a new spec. In a folder without code it is **New project**. When the chat is about a spec, the ways fit the state of the spec. One press sends the question. **New spec** waits for your words: write what should be built, or press **×** beside **New spec** to write something else. The ways to begin are gone while there is text in the field.

Without an account that is ready there is a button instead that leads to the settings where you connect one.

## Chats

**New chat** at the top of the sidebar, or `Cmd+Shift+O` / `Ctrl+Shift+O`, begins one from every page. It belongs to no project and has a page for itself. To begin one that belongs to a project, open the project and press the clock at the top right and then **New**, or search for **New chat in** and the name of the project. A chat is made with its first message, so an unused one leaves nothing behind. A chat gets its name from what you asked. Its name is in the bar over the page; **Rename** and **Archive** are in the menu at the right of the bar and, on a computer, on the row in the list, and **Clear**, which deletes all messages, is in the menu.

**Chats** in the sidebar lists the newest eight that belong to no project, and **All chats** below them leads to the list of all of them, as the clock at the top right of a chat does. The menu of a row has **Rename**, **Archive**, **Clear** and the projects that the chat can move to. A chat that you move is on the page of that project from then on.

The list is ordered by the last message. A turning ring marks the chat in which the agent is answering, a blue dot one with an answer you have not seen, and a gold one a chat that made a task which waits for you. The tooltip of a chat says what came of it, such as "2 tasks, 1 waiting". Archived chats are at the foot of the list, where they can be restored or deleted.

Chats belong to their workspace. They are stored under `~/.latere/agent-sessions/`, and are there again after a restart.

## Writing a message

**Enter** sends the message, **Shift+Enter** begins a new line. While there is nothing to send, Enter begins a line too. **Settings › General** changes this to **Cmd+Enter** (**Ctrl+Enter** outside macOS). An Enter that belongs to an input method, such as one for Chinese or Japanese, does not send.

**Auto**, beside the button that sends, uses the [default model](configuration.md#models) of **Settings › Models**; its tooltip names it. Press it to choose another model for the next messages. The button is then the logo of that one. On a phone it is there while you write.

The list has the newest models below the program that runs them, such as Claude Code or Codex, or below the name of the account where Wallfacer runs them itself. A certain version, such as Opus 4.8, is behind **Older**, where you can also enter a name. **OpenCode** and **Pi** open a page of their own: choose the default model of the program, or enter one of a [provider that you use with it](configuration.md#other-providers). A program that cannot be used yet stands at the end; the tooltip has the reason. If you change the model within a chat, the new one is told what was said so far. Text that you have not sent is kept for each chat, also when you leave the page or reload it.

- `@` offers the files and the [artifacts](artifacts.md) of the workspace and puts the one you choose into the message.
- `/` at the beginning of a message offers the commands below that fit what the message is about.
- **+** at the left of the field has the same as **Mention** and **Command**. In a narrow window and on a phone, **@** and **Aa**, the tools for the format, are buttons beside it while you write.
- Drop files on the text, paste a picture, or press **+** and **Files…** to give the agent files with your message; see [Files and pictures](board.md#files-and-pictures). They are deleted with the chat.

### What goes with a message

When a drawing, a file or a note is open, the chat button opens the window with it attached. What it is and its name stand in the field, above your text, for example **File: README.md**, and the **×** beside it takes it off again. In a window that is open already, press **+** and **This drawing**, **This file** or **This note**. It goes with one message, as it is when you send it: a drawing as a picture and its words, and a file or a note by its name, which the agent then reads.

On [Plan](plan.md) the message is about the spec that is open. Its name is in the field too: press it to open the spec, and **×** to take it off.

### Formatting a text

The field shows Markdown the way it will be read while you type: `**bold**` is bold, `- ` begins a bullet, `#` a heading, `- [ ]` a box that you can tick. Move the cursor into a formatted word to see and change its marks. The tools do the same without the marks: they appear over a text that you select, and each has a [key](configuration.md#while-writing).

- **Enter** goes on with a list, and ends it on an empty item. In a chat, where Enter sends, that is **Shift+Enter**.
- Paste an address over a selected word to make it a link.
- **Aa**, or **+** and **Formatting**, keeps the tools above the text, and hides them again. This is for the one field in which you press it, and the next field of the same kind, such as that of a chat, begins as you left it. An open note has the tools from the beginning, and **Aa** hides them there.

You can also speak. The microphone in the field is there once [something is chosen that writes down what is said](configuration.md#recording). Press it, speak for up to five minutes and press it again: the text comes in where the cursor is, and you can change it before you send it. `Esc` gives up. The sound is not kept.

The agent gets the text in Markdown, exactly as it was typed. Tasks, replies, comments and instructions are written in the same kind of field.

## What a message is about

What the message is about stands in the field, above your text. When nothing is there, it is the workspace as a whole.

- **A spec**: the commands work on it. On Plan it is the spec that is open there, or selected in the map; elsewhere it is the one the chat was about last. To choose another one, press **+** and **Spec…**. A message that was about another spec than the one in the field says so itself. A message that you have begun stays about the same spec, also when you open another one.
- **A task**: a chat about the text of one task. Open the task on Plan and then the chat window; the chat is made with your first message. The agent can answer a question about the task, and the text changes only when the agent proposes a new one.

A chat about a task cannot be about a spec as well.

## What the agent does on the board

The agent knows the tasks of the project and their state. When something should be done, it writes changes of the board into its answer, each as a row. A new task is a row that begins with **Task**:

- A press on the line shows what the agent of the task will be told.
- **Start** makes the task and starts it. The agent works in a copy of your project, and you look at the result before it is merged, as with every [task](board.md). A task that comes after another one starts when that one is merged.
- **Add** puts it into the backlog.

After that the row shows the state of the task, and a press opens it. The details of the task name the chat it comes from. When you go on with the chat, the agent knows what became of its tasks and can look at their changes.

For tasks that are on the board already, the agent can write these changes, each with a button of its own:

| Change | Button |
|---|---|
| Start a task of the backlog | **Start** |
| Send a message to the agent of a task; a press on the row shows the text | **Send** |
| Have a task wait for another one | **Apply** |
| Move a task to the top of the backlog | **Apply** |
| Stop the agent of a task; its changes are kept | **Stop** |
| Cancel a task; its changes are discarded | **Cancel task** |

A change that is not possible has the reason in its row, and the agent is told with your next message. The agent of a chat cannot merge, release, delete, or change settings, and it can only change tasks of the project that the chat belongs to.

### Ask first or on its own

The button beside the model says how the changes are made:

- **Ask first**: nothing happens until you press a button. Every project begins with this.
- **On its own**: the changes are made as soon as the answer is complete. New tasks start at once, or when the task that they come after is merged. **Cancel task** still needs your press. The **Activity** of each task says that the agent of the chat changed it.

The choice belongs to the project and holds for all of its chats. On a [shared board](team.md) it is yours alone: the others choose for the agents on their own computers. Where the organization does not allow automatic starts, the agent always asks first.

### When a task ends

You need not ask what became of a task. When a task of the chat waits for you or has failed, the agent of the chat says what you have to know or decide, and what it recommends. When the last open task of the chat has landed, it says so. The answer stands below the names of the tasks that it is about, about a minute after they stopped.

- The next answer of this kind comes when you have read the last one, or after an hour. After as many in a row as a task may go on [without you](board.md#messages-between-tasks), the agent waits for your next message.
- Your own messages go first. An answer about tasks that is being written then stops, and the agent comes back to it later.
- It says nothing about a task that you follow yourself: when the last message to the task is yours, you are told in the task only.
- It changes no files. In **On its own** it can answer a question of a task from what you have said in the chat.

You can also ask the agent to change files directly, here in the chat. A task begins with what is committed, so changes that you have not committed are best repaired in the chat.

## Places in the code

A place such as `src/parse.ts:41` in an answer is a link. It opens the file in the editor, at that line.

## Diagrams

An agent can answer with a diagram. A press on it shows it large. There you move it with the mouse, a finger or the arrow keys, and change its size with the buttons, with two fingers, or with **+** and **-**; **0** shows all of it again. The same works for diagrams in comments, specs and other texts. Pictures of other websites are not loaded in what an agent or a person writes, neither in the text, where they are a link, nor in a diagram.

## Commands

These work anywhere. A chat about a spec does not offer `/begin`:

| Command | What it does |
|---|---|
| `/explain [part]` | explains the project, or a part of it |
| `/find-bug [part]` | looks for one bug that is real |
| `/next [subject]` | names three things that are worth doing next |
| `/review [what to look for]` | reviews the changes that are not committed |
| `/begin [idea]` | begins a new project with a few questions |
| `/create <what it is about>` | writes a new spec, whose title is the first sentence; the field shows **New spec** for it |
| `/condense [which specs]` | keeps the ideas of archived specs and deletes their files, see [Condensing the archive](plan.md#condensing-the-archive) |

These work on the spec that the message is about. The list has those that its status allows: a complete spec, for example, cannot be dispatched.

| Command | What it does |
|---|---|
| `/summarize [words]` | sums the spec up |
| `/refine [feedback]` | brings the spec up to date with the code |
| `/validate` | checks the form of the spec: its header, and that what it names is there |
| `/impact` | finds the code and the specs that the spec affects |
| `/status <state>` | changes the status of the spec, such as `/status stale` |
| `/break-down [design\|tasks]` | divides the spec into smaller specs or tasks |
| `/review-breakdown` | checks how the spec was divided |
| `/dispatch` | puts the spec on the board as a task |
| `/review-impl [commits]` | checks the code against the criteria of the spec |
| `/diff [commits]` | compares what was built with the spec |
| `/wrapup` | writes into the spec what came of it, and makes it complete |

Without a spec the message is not sent, and you are asked to attach one.

Wallfacer carries out `/validate`, `/status` and `/dispatch` itself, much as the buttons under [Plan](plan.md) do. `/validate` only checks: the status changes with `/status validated` or the button **Validate**. They cost nothing and need no model. The chat says in a line what was done, or why it was not possible, and the agent hears of it with your next message.

## While the agent answers

The last line says what the agent is doing now, for how long, and how many tokens the answer has used so far. Its steps are above it: a press on a step shows its details, a press on a file name opens the file. When the answer is complete, the steps are folded into one line. **Stop** ends the answer and keeps what has arrived. You can reload the page; the answer goes on.

The agent answers one message at a time in a workspace. A message that you send meanwhile, in the same chat or another one, waits above the field. It says what it waits for, and you can cancel it. The pencil puts it back into the field, where you can change it and send it again. The messages are answered in the order in which you sent them, each with the spec and the model it was sent with. The server keeps them: you can close the page, and after a restart of the server they are answered too. An answer that was being written when the server ended is not continued: the chat says that the reply was stopped, and you can ask again.

If a message cannot be answered when its turn comes, for example because the task it is about was started meanwhile, it stays above the field with the reason, and the ones after it in this chat wait until you cancel or change it.

If the agent cannot start or ends with an error, the chat shows the reason. **Retry** sends your last message once more, with the model that is chosen now.

Each workspace has an agent of its own. An answer goes on while you look at another workspace, and so do the messages that wait there.

## Taking a change back

An answer that has changed specs, or the text of a task, has the button **Undo**. The last change of a chat can be undone first, then the one before it. For specs this makes a new commit that reverts the first one, so both stay in the history. If your own edits are in the way they are put into the git stash, and the notice says so.

## Costs

The heading of a chat shows what it has cost; point at it for the tokens. The costs of all chats together are in [Usage](oversight.md#the-workspace).

## See also

- [Plan](plan.md): the specs that chats write
- [Board](board.md): where dispatched specs become tasks
- [Configuration](configuration.md): the models, the accounts and other settings
