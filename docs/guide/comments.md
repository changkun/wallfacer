# Comments

Say what should be different at the place where it is: beside the lines of a spec, of code, or of the changes of a task. An agent does what your comment asks and answers it where you wrote it.

## Writing a comment

| On | How | Who gets it |
|---|---|---|
| A spec, in [Plan](plan.md) | Select some text and press **Comment** | The last chat about this spec, or a new one |
| Code, in the [editor](files.md#comments-on-code) | Press **+** beside the number of a line. When several lines are selected, the comment is on all of them | The task that wrote the lines, or a new one |
| The changes of a task, under [Changes](oversight.md#the-changes) | Press the number of a line | This task |

**Send to agent** in the field says what becomes of the comment:

- Ticked, as it is each time at first, the agent gets the comment at once. If it is at work, it reads the comment after what it does now.
- Without the tick, the comment stays at its line and nobody works on it. This way you can write several and [send them together](#sending-comments).

Comments stay when you close the page. You can change or remove one until an agent has it.

![A comment below a line of a file in the editor, and the button that sends it](images/file-comments.png)

## Sending comments

One button, **Send** with their number, gives all comments that stayed at their lines to an agent. In Plan these are the comments on the spec that you see, also those on removed lines; in the editor all on code, also in other files. Where the agent can be chosen, a menu stands beside the button. Comments on the changes of a task go with your next message to it: its button then says **Send with 3 comments**.

- **On a spec**, the chat about it goes on. Choose **a new chat** in the menu when the old one is about something else. Without a chat about it, a new one begins.
- **On code that a task wrote**, this task goes on, also when it is done: it knows why the lines are as they are. It works in a new copy, and you accept the result once more.
- **On other code**, all comments become one new task, such as "Comments on backup.go". It starts at once when there is room for one more, and otherwise when another task ends.

When a message has not been read yet and you take it back, its comments are not sent any more either.

## Answers

What the agent did, or why it did nothing, is below each comment. The comment itself says how far it is:

| It says | What it means |
|---|---|
| Not sent | Nobody works on it |
| Starts next | Its task begins when another one ends |
| In the backlog | Its task has not begun |
| Sent | The agent has it and has not answered. A press opens the chat or the task |
| Not merged | The agent has answered, and its change is not in the file yet. A press opens the task |
| Resolved | You are done with it |

An answer does not close a comment. Press **Resolve** when you agree, or **Reply** when you do not. A reply has the same tick, **Send to agent**. It is off at first where others of your team have written, because their words would go to the agent too. **Resolved** beside a spec shows those that are done; in a narrow window their number stands below the text. In the editor their signs are grey.

## When the lines change

A comment moves with its lines, also when the agent has rewritten them. When they are gone, the comment is kept with the words that it was about:

- of a spec, below its text
- of code, in the list **Comments** below the [files](files.md#comments-on-code)
- of the changes of a task, above the files

In the editor, comments are hidden while the text is not saved.

## In a team

Comments on specs can be shared with everybody who works on the same repository, over a [server of your own](plan.md#running-a-server). That happens by itself once the computer is [connected](plan.md#connecting-to-a-server) and the workspace belongs to an organization. If the connection is switched off, the notice under a spec says so, and **Connect** shares them. Comments that you wrote before stay yours.

- The others see your comments and what your agent says about them, as "Kim's agent".
- **Your agent gets only what you send.** Comments of others do not go with them, because an agent works with all of your rights. Read one first, and press **Send** below it.
- A shared comment cannot be changed or removed. Answer it, or resolve it.
- A shared comment can have 20,000 characters, and so can the lines that it is on. When a thread has no more room, begin another one on the same lines.
- An answer of an agent that is longer is cut, and says so at its end. The chat of the agent has all of it.
- That a comment is with an agent is shown only on the computer that sent it. Two of you can send the same one, and two agents then work on it.

Comments on code and on the changes of a task quote your code, so they stay on your computer.

[Who gets a comment](plan.md#who-gets-a-comment) says how Wallfacer checks who can read the repository.
