# Comments

A person comments on lines, and an agent answers there. This page tells you how a comment stays with its lines, which agent gets it, how its answer finds the way back, and what is different when a team shares it. How to use comments is in [Comments](../guide/comments.md) of the guide.

## Threads

A `Thread` (`internal/comments/folder.go`) is what people and agents say about lines of a file. There are two kinds of places for them, and one type for both:

| Threads on | Kept in | Address |
|---|---|---|
| the changes of a task | `comments.json` in the folder of the task | `…/tasks/{id}/comments` |
| the files of the workspace, code and specs | `comments.json` in the data of the workspace | `…/comments` |

A comment on a task as a whole is no thread. It is a [message](task-lifecycle.md#messages).

`Folder` reads the file and writes it again as a whole. There are tens of threads and not thousands, so nothing keeps them in memory. A file that cannot be read is an error, and it is not overwritten.

`Discussion` in `internal/core/comments.go` has the threads of either kind and what can be done with them, and `internal/handler/comments.go` answers the requests. Each answer has the whole list as it is now, because a line may have moved since the last one. `GET …/comments/stream` says only that something changed.

**The state of a thread follows from what was said** (`Thread.State`) and is stored nowhere: `open` while a person has said something that no agent had, `given` until the agent answers, then `answered`. `resolved` is the one thing that a person says apart. An agent cannot say it.

`Had` counts how far in the thread an agent has read. It goes by the position and not by the time or the ID, because the clocks of two computers differ.

## Where a comment is

`internal/comments/anchor.go` stores a hash of the lines with the lines around them and, in Markdown, the section. When the text has changed, `Find` looks for the place in this order:

1. The same lines between the same surroundings, if these are clearly more alike than at any other place.
2. Other lines between the same surroundings, in the same section. That is the usual case after an agent did what the comment asks for.
3. The same lines somewhere else, if they are there once and have enough words to be told apart.

When no place fits clearly, the thread has no lines, and the console lists it with the words that it was about. It is never put to a place that is only likely.

For the changes of a task, the text that is searched is the patch that the person sees. So the lines on the screen and those that the server knows are the same.

## To an agent and back

`POST …/comments/send` parts the threads by who gets them (`parcels` in `comments_files.go`), and each part is given once:

| A thread on | Goes to | How |
|---|---|---|
| the changes of a task | that task | with `POST …/tasks/{id}/feedback`, not here |
| a spec, `spec.Is` | the chat that had it, else the last chat about that spec, else a new one | as a message of the chat, which waits like any other |
| other files | the task that had it, else the one that wrote the lines, else one new task for all | as a message to the task, or as the prompt of the new one |

`shipping.WriterOf` finds the task that wrote lines: `git blame` names the commits, and the landings in the store say which task each is of. Lines that are not committed, that a person wrote or that several tasks wrote have no writer.

`comments.Ask` gives each thread a number and its words: the place, the lines as they are now, and what was said since an agent last read it. The words are kept with the message (`Asked`), so that everybody who opens it later reads the same. The person's own text stays apart from them. When a message is taken back, the person therefore gets their text, and `TakeBack` makes the threads open again.

**The number counts on over the life of a task or a chat** (`comments.Next`). Two messages that are read in one turn do not have the same number, and an answer that comes a turn later still finds its thread.

The answer comes back in the last text of the agent, which every program has:

```
--- comment 2
<what you did about comment 2>
```

`TakeAnswers` takes these parts out of the answer of a task, and the runner stores them before the task waits again. A chat keeps its answer as it was written, and the console shows the lines as headings. A thread that the agent does not mention gets an answer without a text: it has finished without a word about it. **That is no failure.** Agents do forget.

The work of a task is in a copy of the repository, so the lines beside the answer are the old ones until it is merged. The agent of a task is told so (`HowToAnswerInTask`), and `CommentThread.Task` names the task: the console links to it with **Not merged** until the task has a merge that is later than the answer.

An agent that is lost never answers: its task was cancelled or deleted, or its chat ended the turn without an answer. `freeComments` then makes the threads open again, before the list is read.

## What a team shares

Only threads on specs are shared, and only when the person has turned that on (`Host.SharesComments`). Threads on code quote code, which does not leave the computer.

`sharedComments` in `comments_shared.go` is a `Folder` with the threads of the [coordinator](auth-and-identity.md#coordination) added. The routes do not know which of the two a thread is from.

- **What was said is at the coordinator only.** `comments.json` keeps of a shared thread what is about this computer alone: how far an agent has read, and which chat has it (`Follow`).
- **An answer of an agent waits here** until the coordinator has it, so it is not lost while there is no connection. `answerTeam` hands it over, once at the start and whenever something changes. It goes out with `agent` set, under the name of its person.
- **A request waits for the coordinator** to say that it has the comment, for up to 5 seconds (`CommentRelay.Do`). Without a connection it fails at once, and nothing is stored: a comment that only looks shared would be worse.
- **The threads are of the team, the sending is of the person.** Who sends a thread gives their own agent the words of others. That happens only with a press on that thread, because an agent has all rights of its person.
- **A thread has a limit** (`internal/speccomment/limits.go`), because the coordinator sends all of it in one frame, and a frame of more than 1 MiB ends the connection of everybody who gets it. A person is refused before anything is sent: `comment_too_long`, `comment_lines_too_long` and `comment_thread_full`. An answer of an agent is cut to 20,000 letters where it is read (`Answers`), also in a thread that is not shared, and further when the thread has less room. When the thread has none, the answer stays on this computer, where the person sees it in the thread, and a warning is in the log.
- **Lines are counted below the header of a spec**, which has dates and states that differ between copies (`bodyOf`). A comment on the header stays here.
- **Whoever has the server key sees them,** also in a browser without a sign-in, because the connection belongs to the computer. Signing out ends it, and the threads of the team are dropped.

Two things are not known to others: that a thread is with an agent, and to which chat it went. Two people can therefore send the same one.

## In the console

`frontend/src/comments` has the store, the card, the form and the button that sends. Three screens place them: `task/open/ChangesTab.vue` below a line of a patch, `plan/CommentMargin.vue` beside the text of a spec, and `files/commentLines.ts` below a line of the editor.

The editor takes the boxes below lines from the page: `CodeEditor.vue` gives CodeMirror one empty element for each line and fills it with a `Teleport`. Nothing may render with Vue while the editor updates, because Vue then also runs its waiting watchers, and one of these may change the editor again.
