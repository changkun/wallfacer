# Data & Storage

This page tells you where Wallfacer keeps its tasks, what a task consists of, and what always holds when one is read or written. Read it before you add a field to a task, a file next to `task.json`, or a write method to the store.

Everything is a file. There is no database on a person's own machine. The package `internal/store` holds one workspace: all of its tasks in memory, and each one in a directory of its own on disk. Reads are answered from memory, and every change goes to disk first. The package comment in `internal/store/doc.go` is a good place to start reading, `internal/store/models.go` defines the data, and `internal/store/store.go` has the store itself.

Two kinds of data live elsewhere. The coordination server, which a team can share, keeps comments on specs in PostgreSQL through `internal/store/postgres` (see [Authentication & Identity](auth-and-identity.md)). Specs are Markdown files in the user's repository, or beside the data of the workspaces, and are described in [Plan Mode & Specs](plan-mode.md).

## Where the Files Are

`placeOf` in `internal/cli/place.go` decides it once for every command: the folder of `-home` or `WALLFACER_HOME`, else `~/.latere`, and in it `data/` and `.env`, unless a flag or a variable names another place for one of them. What is typed counts more than a variable. No other package looks for the home folder to find something of Wallfacer. On these pages `~/.latere` stands for that folder. [The Earlier Folder](#the-earlier-folder) says what becomes of a `~/.wallfacer`.

Each workspace has a storage key, called `DataKey` in the code: 16 hexadecimal characters that stay the same when the folders of the workspace change. Its tasks are in `~/.latere/data/<data-key>/`. [Workspaces & Configuration](workspaces-and-config.md) explains where the key comes from and what else is in `~/.latere`.

```
data/<data-key>/
└── <task id, a UUID>/
    ├── task.json              # the task itself
    ├── traces/                # the events of the task
    │   ├── 0001.json          # one event for each file
    │   ├── 0002.json
    │   └── compact.ndjson     # events that were packed into one file
    ├── outputs/               # of each turn of an agent
    │   ├── turn-0001.json     # what its program printed, one JSON object on each line
    │   ├── turn-0001.stderr.txt
    │   └── turn-0001.events.jsonl  # what the agent did, in the form of every program
    ├── turn-usage.jsonl       # tokens and cost, one line for each turn
    ├── commit-history.json    # every commit of the task, with its patch
    ├── oversight.json         # summary of what the agent did
    ├── oversight-test.json    # the same for the test agent of an earlier version
    ├── comments.json          # what was said about lines of its changes
    ├── hooks/                 # what each hook has printed, one file for each run, or for each agent in it
    ├── files/                 # what a person gave with the task and with messages to it
    ├── summary.json           # written when the task is done
    └── tombstone.json         # present only when the task is deleted
```

A file exists only when there is something to put in it. A directory with a UUID as its name and no `task.json` is skipped. A `task.json` that cannot be read is logged, and the other tasks still load. `Store.UnreadTasks` has the folders of these tasks from the start of the store, the answer about the workspace returns them as `unread_tasks`, and the board shows them.

What agents use for chats, their titles and commit messages included, for notes, for reviews of pull requests and for drafts of agents is counted in a separate place, `~/.latere/agent-sessions/<data-key>/usage.jsonl`, because it belongs to no task.

The [specs in the app](plan-mode.md#specs-in-the-app) are in `~/.latere/specs/`, one directory for each repository. They belong to the repository and not to a workspace.

Beside the tasks, `notes/` has the [notes](notes.md) of the workspace, `files/` the [files](#files-of-a-person) that nobody has sent yet, `comments.json` the [comments](comments.md) on specs and code, `whiteboards/` the [drawings](#drawings), `whiteboards-of-agents/` those that an agent works on now, `pages/` the [pages](#pages), `released.json` with the folder `released` the [hooks after releases](hooks.md#once-work-is-with-others), `automation.json` the [issues and errors](automation.md#issues-and-errors) that wait or were decided and the releases that were made by themselves, so that nothing is made twice, and `projects.json` the [projects](workspaces-and-config.md#projects) once there is more than the first.

### Files of a Person

A person can give files with a task, a routine, a message to an agent and a message in a chat. `internal/attachment` keeps them in two kinds of folders:

| Folder | Whose files | Until |
|---|---|---|
| `Waiting`: `data/<data-key>/files/<id>/<name>` | Nobody's yet. The console sends each file when it is chosen, because a task may start the moment it is created | seven days (`Sweep`) |
| `Folder`: `files/<name>` in the folder of the task or the chat | Those of the task or the chat, with its messages | the task or the chat is removed |

- **A request names the IDs.** One that is unknown refuses the whole request, before anything is stored.
- **Each owner has a link of its own.** `Folder.Add` makes a hard link, or a copy where the disk has none, so several tasks of one text and all tasks of a routine share the content, and removing one asks nobody. The files are read-only, because a change would show in all of them.
- **Names are unique in a folder**: the second `image.png` becomes `image-2.png`. `cleanName` drops folders, control characters and what Windows does not allow.
- **`Folder.Tell` puts the paths into the prompt.** They are absolute and outside of the working copy, so no file gets into a commit.
- **A file is what its first bytes say**, whatever it is called. HTML and scripts are served as plain text. Every answer has `nosniff` and a policy that lets nothing in the file run, because it comes from the origin of the console.

### Temporary Files

A server that is killed removes nothing, and in the temporary folder of the system nobody would do it later. So the server puts no file there. `internal/scratch` makes a folder in `~/.latere/tmp/` for each server that runs, and removes it when the server ends.

- **The next start removes what was left.** The folder of a server that runs is locked, and the lock ends with its process. Whoever starts removes every folder without a lock, after `executor.EndLeftovers` has ended the agents that worked there. Servers with other tasks can have the same `~/.latere`, so the whole of `tmp/` is never emptied. A folder without the file of the lock is from an earlier version, which may still be running with other tasks. It goes when it is a day old.
- **A repository can know of a file there.** The commits of a person are put on others in a working copy that git has in its list. `gitbranch.ForgetCopies` takes it out of the list before the folder is removed.
- **What is about a repository can be in its git folder**, where git does not look at it, if something removes it there. `internal/pkg/gitcommit` has the indexes of a commit in `.git/wallfacer-commit/`, and each commit empties that first. `internal/pkg/gittree` works in the git folder of a working copy, which goes with the task.

## The Task

`Task` in `internal/store/models.go` has every field with a comment. The console gets its TypeScript type from the same struct. The table shows how the fields group and what is easy to get wrong.

| Group | Fields | What to know |
|---|---|---|
| Identity | `ID`, `Title`, `TitleGenerating`, `Tags`, `Kind`, `FlowID`, `SpecSourcePath`, `NoteID` | `Kind` is empty for a task, `routine` for a routine and `part` for a [part](#parts) of a task. `FlowID` names the workflow, or one agent as `agent/<slug>`; an empty or unknown one means `implement`. |
| State | `Status`, `Archived`, `Position`, `CreatedAt`, `StartedAt`, `UpdatedAt`, `ScheduledAt`, `DependsOn` | Which status may follow which is in [Task Lifecycle](task-lifecycle.md). |
| Request | `Prompt`, `Files`, `Criteria`, `PromptHistory` | `Files` came with the prompt; a message has its own. Whoever tells an agent the prompt tells it their paths too. `Criteria` are the requirements that the person has written, one per line or as any other text. Every agent that changes files and the reviewers read them. |
| Run | `SessionID`, `FreshStart`, `Result`, `StopReason`, `Turns`, `ExecutionAttempt`, `Steps`, `Conversations`, `Environment` | `ExecutionAttempt` counts the attempts, also those whose record was dropped. `Steps` are the turns of the agents in this attempt, and `Conversations` where each agent goes on; `SessionID` is that of the agent that has changed the files last. See [Workflows](agents.md#workflows). |
| Agent | `ModelOverride`, `Sandbox`, `SandboxByActivity` | `ModelOverride` is the model that was chosen. The other two name a harness and come from the API, see [Choosing What an Agent Runs On](workspaces-and-config.md#choosing-what-an-agent-runs-on). |
| Evidence | `Evidence`, `Unchanged` | How many requirements have something to show and how many have not, or that nothing at all is shown; right while the task waits. `Unchanged` is that no file has changed, so that there is nothing to show. [Automation](automation.md#submitting) accepts nothing that was not checked. The entries are [next to the task](#records-next-to-the-task). A retry that starts afresh drops both. |
| Budget | `Budget`, `WorkedMS` | Nothing is stopped by a budget. A part of it that is zero is not set. Its tokens are all input tokens, also those that were read from the cache or written to it. `WorkedMS` is counted with or without a budget, see [The Budget](task-lifecycle.md#the-budget). |
| Messages | `Inbox`, `Told`, `Asked`, `Alone` | `Inbox` is what was said to the agent and is not answered yet, see [Messages](task-lifecycle.md#messages). `Told` names the news that it was given, so that none is said twice. `Asked` has the questions to other tasks that are open, and `Alone` counts the turns in a row that no person started, see [Messages Between Tasks](task-lifecycle.md#messages-between-tasks). |
| Failure and retry | `FailureCategory`, `AutoRetryBudget`, `AutoRetryCount`, `RetryHistory` | See [Auto-Retry](task-lifecycle.md#auto-retry). |
| Usage | `Usage`, `UsageBreakdown` | The totals of the task, and the same by activity. |
| Working copies | `WorktreePaths`, `BranchName`, `BaseCommitHashes`, `CommitHashes`, `SnapshotDiffs`, `CommitMessage`, `MountWorktrees` | The maps are keyed by the path of the folder. `SnapshotDiffs` is only for folders without git. `MountWorktrees` lets the agent see the files of related tasks, see [Worktrees & Git](git-worktrees.md#sibling-worktree-access). |
| Landings | `Merges` | Each time that work of the task has landed, with its commits. It is filled when the task is done. |
| Hooks | `Hooks`, `HookRounds` | The last run of each hook in each folder, and of the [review](hooks.md#how-a-review-runs), with the files that it ran on, see [The Runs](hooks.md#the-runs). `HookRounds` counts how often in a row they have failed on finished work. |
| Outside | `About`, `IssueOutcome` | `About` names the issue or the error that the task is for. `IssueOutcome` is what became of an issue that Wallfacer has to close itself, see [A Task for an Issue](shipping.md#closing-it). It belongs to the last landing and goes when the task goes on. |
| Routine | `RoutineIntervalSeconds`, `RoutineDaily`, `RoutineSetAt`, `RoutineEnabled`, `RoutineNextRun`, `RoutineLastFiredAt`, `RoutineSpawnFlow` | Set only when `Kind` is `routine`, which has either an interval or a time of day. See [Automation](automation.md#routines). |
| Parts | `Part`, `Plan`, `Parts` | `Part` is set on a part, the other two on the task that has parts, see [Parts](#parts). |
| Team | `Shared`, `Remarks` | `Shared` ties the task to a [board of a team](team-boards.md#how-a-computer-keeps-in-step) and is nil for one that is only here. `Remarks` is what the team has said about it, which no agent is told. |
| Owner | `CreatedBy` | Empty when nobody was signed in. See [Who Made a Task](#who-made-a-task). |

### Parts

The agent of a task, the *lead*, can split its work into parts that other agents do. A part is a task of the kind `part`, so its turns, messages, evidence, reviews, costs and copies are kept as those of every task. `Task.Part` has its name, the ID of the lead and how it is worked on. What it has to do is `Prompt`, what it has to show `Criteria`, and the parts that it comes after `DependsOn`.

A person works with the task and not with its parts, so a list that nobody thought about must not have them:

| Asks for | Gets |
|---|---|
| `ListTasks`, `ListTasksByStatus`, `TasksForPrincipal`, the archive, the trash, the search | tasks without parts |
| `PartsOf(lead)` | the parts of one task, in the order in which they were added |
| `ListWork`, `ListDeletedWork` | tasks and parts: for whatever looks after agents, copies and files |
| `GetTask` | either, by its ID |
| `CountByStatus` | both, because a part at work takes a place |

The lead does not list its parts. It has `Parts`, how many there are, how many are done and go on, and what all of them have used. The store counts them anew with each change of a part and when it is opened, and does not save the number. `Plan` has each time that the lead has split its work or changed how, with its reason.

**The store calls the lead.** Whenever a part or its lead changes, `call` (`internal/store/parts_call.go`) puts a message about `parts` into the inbox of the lead, brings one up to date that its agent has not read, or takes it back. The message has a line for each part that is over or stands still and of which the lead has not heard; `Told` has the names of that news. A lead gets it when a part cannot go on without it, and when none goes on. It gets one that names what is left when it has ended its turn although parts are open of which none goes on. When it leaves those as they are again, the task needs its person.

| Function | What it says of a part |
|---|---|
| `goes` | It goes on without a word from its lead: it is at work, is merged, can begin, is tried again after a failure, or a message waits for it. `Parts.Going` counts these, and `Task.WaitsForParts` is a lead that waits while there are any |
| `canBegin` | It waits for nothing but room |
| `stands` | It does not go on until the lead does something about it |

What a lead writes to a part has it go on, also when the part has failed or was stopped, and is no turn that counts as one without a person: that of the lead does. `SplitWork` is one change of the plan. It adds parts, changes those that are not over, cancels others, and keeps the change in `Plan`.

A part shares what becomes of its lead: deleting, restoring and cancelling the task does the same to its parts, and they are archived with it without a mark of their own. When a task begins again from nothing, its parts are cancelled and `Dropped`. They count for the costs only.

### Activities

An activity names the kind of work an agent did for a task. Costs are recorded by activity, and a request to the API can name a harness for each. The type is `SandboxActivity`.

| Activity | Harness can be named for it | What it is |
|---|---|---|
| `implementation` | yes | the work itself |
| `title`, `oversight`, `commit_message` | yes | short texts about the task |
| `agent-session` | accepted, but the chat has its own model | a round of the chat |
| `review` | no | the reviewers, and the answers of the author in a debate |
| `hook` | no | an agent that follows the instruction of a hook |
| `refinement`, `testing`, `test`, `oversight-test` | no | older records only |

### Records Next to the Task

These types are in `internal/store/models.go` too, except where noted.

| Record | File | Written |
|---|---|---|
| `TurnUsageRecord` | `turn-usage.jsonl` | after each turn |
| `TaskOversight` | `oversight.json`, `oversight-test.json` | when a summary is requested, ready or failed (its `Status` says which) |
| `TaskCommit` (`commit_history.go`) | `commit-history.json` | after each turn, and before the work reaches its target, so that the patches survive the removal of the working copy. A commit that a rebase or an amend has written anew takes the place of the earlier one |
| `TaskSummary` | `summary.json` | when the task becomes done, before anybody hears of it |
| `evidence.Entry` (`internal/evidence`) | `evidence/evidence.json`, with the pictures beside it under names made of their content | after a turn in which the agent has handed in [evidence](task-lifecycle.md#evidence), in place of the last |
| `Tombstone` | `tombstone.json` | when the task is deleted |

Two records are part of `task.json`. A `RetryRecord` keeps the prompt, the status, the cost and up to 2,000 characters of the result of an attempt that was started over. `ExecutionEnvironment` notes the harness, the model, the address of the model service and what the person had chosen when a run starts. A later run stays on that harness while the choice is the same.

## Reading and Writing

### What Always Holds

- **A change is on disk before anyone sees it.** `mutateTask` copies the task, lets the caller change the copy, and saves the copy. Only then does the copy replace the task in memory. When the change or the save fails, nothing has changed.
- **Readers get copies.** `GetTask`, `ListTasks` and the others return deep copies, so a caller cannot change the store by accident. `scripts/gen-clone.go` writes the copying function. Run `go generate ./internal/store` after you change a field.
- **A file is replaced as a whole.** The new content goes to a temporary file in the same directory, which is then renamed (`internal/pkg/wholefile`). A crash of the server leaves the earlier version intact. Windows does not replace a file that somebody reads at the moment, and nobody can read one while it is replaced. So there both are tried again for up to five seconds, which is why such a file is read with `wholefile.Read`. The same holds for what is moved: `wholefile.Rename` waits until nobody has the file open, or a file in the folder. Only two places use `os.Rename`, because they have another way when the move fails: the folder of a task that is removed, and a file that another computer sends twice at the same time.
- **What a loss of power must not take is synchronized.** The system writes a file to the disk some seconds after its rename, and one that is new can be empty after a loss of power. `wholefile.WriteSync` waits for the disk, which takes some milliseconds, and is used in three places: for `workspaces.json`, for the first `task.json` of a task, and for `compact.ndjson` before the single files of the events are removed. A later `task.json` is not waited for, because a task changes often. The usual file systems then have the version before it.
- **A folder that is not there is empty; a file in its place is an error.** `internal/pkg/folderlist` reads it so on every system. Windows alone would call such a folder missing, and what a person has written would seem to be gone.
- **One lock guards everything.** `Store.mu` is a read-write lock. A function given to `mutateTask` runs under it and must not call the store.
- **Indexes follow the task.** The list of tasks by status and the search text are updated in the same step as the task (`applyLocked`).

```mermaid
flowchart LR
    C["mutateTask(id, fn)"] --> K["copy the task"]
    K --> F["fn changes the copy"]
    F --> S["save task.json"]
    S --> M["replace the task in memory,<br/>update the indexes"]
    M --> N["notify subscribers"]
    F -. error .-> X["nothing changed"]
    S -. error .-> X
```

To add a write method, call `mutateTask` with a function that changes the fields. Use `applyLocked` when several tasks must change together, and notify afterwards. `CreateTasks` works this way: it creates all of the tasks it is given or none.

### The Storage Backend

The store reaches the disk through the interface `StorageBackend` in `internal/store/backend.go`. It knows three things: tasks, events, and named files of a task, which it calls blobs. `FilesystemBackend` in `backend_fs.go` is the only implementation. `turn-usage.jsonl` is the exception. The store appends to it directly.

### One Server for Each Data Folder

A server keeps the tasks of its data folder in memory and writes them from there, and it takes a task in progress that it finds at its start for one of a crash. Two servers with the same tasks would write over each other and put two agents to work in one working copy. So a server has its data folder alone, from the beginning of its start until all of its work has ended. `internal/running` holds this, in the folder `running` of the data folder:

- `server.lock` is locked as long as the server runs. The system releases the lock of a process that dies.
- `address` has the address of the console, from the moment the server listens until it begins to end.

`running.Take` gives the folder to a new server. When another one has it and answers at its address, it fails with `Elsewhere`, and `wallfacer run` opens that address and ends. Otherwise the other server is starting or ending, or was killed a moment ago and the system still holds its lock. So `Take` tries again for 15 seconds, and then fails with `ErrBusy`. It comes before everything else that reads or changes the folder, so that a new version can wait for the server that it replaces before it [converts](#what-earlier-versions-have-stored) anything.

A disk that has no locks is no reason not to start: the log then warns, and nothing keeps a second server away. The lock covers the data folder only. Two servers with the same settings and other data (`-data`) share the chats of the settings folder, and nothing keeps them apart there.

### Telling Others About a Change

After each change the store publishes a `TaskDelta`: the whole task, or its ID when it was deleted. Every delta has a number that is one higher than the last. The hub comes from the shared package `latere.ai/x/pkg/pubsub`. Everybody who hears of a change gets the same copy of the task, so nobody writes to it.

- A reader that was away for a short time asks for all changes since a number. The hub keeps the last 512. When the number is older than that, the reader must fetch all tasks again.
- A subscriber has room for 256 waiting changes. When it falls further behind, its channel is closed, so it knows that it missed something and can start again.
- A watcher that only needs to know that something changed uses `Store.Watch`. Many changes in a row arrive as one signal.

The numbers start again each time the store is opened. `OpenID` identifies one opening, and a number means something only together with it. [API & Transport](api-and-transport.md) describes how the browser uses both.

## Drawings

`internal/whiteboard` keeps the drawings of a workspace in `whiteboards/<id>/`. `drawing.excalidraw` is what Excalidraw writes into a file, and `about.json` has the name and when the drawing was made. The list is sorted by the time of the first file, so nothing else has to be written when a drawing is saved.

- **A workspace always has a drawing.** While the folder is empty, the list answers with one whose ID is `first` and that has no file. The first save writes it.
- **A save names the version that it started from** with `If-Match`, the `ETag` of the answer before. When another one was saved since, it gets 409 `drawing_changed`. The console then reads the drawing, joins both by shape (`frontend/src/whiteboard/merge.ts`) and saves again.
- **An agent works on a copy** (`whiteboard.Copy`), in `whiteboards-of-agents/<chat>/`. It reads a drawing, thinks, and writes the whole of it: in the file of the person that would remove what was drawn in between, and nobody could tell this from what the agent meant to remove. `Copy.Tell` names the folder in chats and not in tasks, and it is in `Request.Writable`. `Copy.Make` fills it before each answer.
- **What the agent changed is taken over after its answer** (`Copy.Take`), also when no window is open. A drawing that the person has saved since the agent began is there twice then: the agent's version keeps the name, and the person's gets a folder of its own, with `beside` in its `about.json`. The chat says so. A file that Excalidraw could not open is not taken, and the chat says that too.
- **The console reads the open drawing again when an answer ends.** Shapes that nobody has changed in this window are taken as they come, since an agent may count their versions anew, and all of it can be undone. What was not saved yet goes beside the agent's version with `POST …/beside`, into the drawing that the server has just made if there is one: `If-Match` names the version that it goes on from.
- **Two windows that have changed the same shape** cannot be joined. The one that saves later puts its drawing beside the other in the same way (`disagree` in `merge.ts`).
- **What a browser keeps** is a draft of what is not saved yet, by the address of the drawing, and the shapes that a person has added.

## Pages

`internal/page` keeps what agents make for a person to look at in `pages/`: HTML files and pictures, with the names that the person reads. The console calls them artifacts, and shows them on a page of their own (`frontend/src/files/ArtifactsPage.vue`). They are no part of a project, so nothing about them is in a repository.

- **An agent is told where the folder is** by `Folder.Tell`, one text for chats and tasks. In a chat it stands before everything that changes from message to message, so the provider can keep it in its cache. In a task it is in the first prompt of a conversation. The chat about the prompt of a task is not told, because its agent only reads.
- **A page is linked by its name.** The agent is asked to write the name between backticks. The console makes a link of a name, or of a whole path, that is in the list of the pages (`usePagesIn` in `frontend/src/files/pages.ts`). It reads the list when a text names a file of such a kind, and again when the text names one more, because the page can be new. `@` puts the same name into a message.
- **The folder is made before an agent starts** and is in `Request.Writable`. Codex lets its agent write only into folders that it was given, and takes one only when it is there.
- **What belongs to a page is no page.** `Folder.List` marks as `Part` what is in a folder with an `index.html`, and pictures in a folder with a web page. The parts are in the answer all the same, because one that is opened from the list of the files is shown by a browser too.
- **A web page in a repository is a file like any other.** No folder of a repository is read for the list. Files asks for the address of such a page when it opens the file (`…/explorer/page`, `usePageOf` in `frontend/src/files/pageOf.ts`).
- **The explorer opens files of the folder** beside those of the workspace (`opensFilesOf`), for the source of a page. It makes no commit there, also when the data of Wallfacer lie in a repository, as they do for a person who keeps the home folder in one.

The addresses at which a browser shows a page are in [API & Transport](api-and-transport.md#pages).

## Limits on What Is Kept

| What | Default | Setting |
|---|---|---|
| Records of earlier attempts in a task | 10 | `WALLFACER_RETRY_HISTORY_LIMIT` |
| Earlier prompts in a task | 20 | `WALLFACER_PROMPT_HISTORY_LIMIT` |
| Output of one turn, stdout and stderr each | 8 MB | `WALLFACER_MAX_TURN_OUTPUT_BYTES` |
| Days until a deleted task is removed | 7 | `WALLFACER_TOMBSTONE_RETENTION_DAYS` |
| Evidence of a task | 40 requirements beside those that were given (an agent is told 12), 2 KB of each output, 5 MB for each picture | |

The first two are applied when a task is saved and when it is loaded, and the oldest entries go first. Zero turns such a limit off. The full list stays in memory until the store is opened again.

An output that is too long is cut at the end of a line. A last line of the type `truncation_notice` says so.

## Events

What happened to a task is a list of events that only grows. An event has a number, a type, a time, data that depends on the type, and the person who caused it when someone was signed in (`ActorSub`, `ActorType`).

| Type | Data |
|---|---|
| `state_change` | the status before and after, and the trigger |
| `output` | the answer at the end of a turn, with its stop reason and session |
| `message` | a message to the agent, when it is given to it: its ID, sender, topic and text |
| `letter` | a message that the agent has written to another task (`to`) |
| `error`, `system` | a message |
| `span_start`, `span_end` | a phase and a label that mark the beginning and end of a piece of work |
| `prompt_round`, `prompt_round_revert` | a change of the prompt that was made in the chat, and its undoing |

The trigger of a `state_change` says who or what caused it: `user`, `feedback`, `auto_promote`, `auto_retry`, `auto_test`, `auto_submit`, `sync`, `recovery` or `system`. A task that was made by itself has `issue` or `error`, by what it is for.

`ComputeSpans` pairs the beginning and end of each span, and the timeline of a task is drawn from the result. A span without an end is returned with an empty end time. When the same phase and label begin twice, the later beginning counts. The steps of a landing have the phase `commit`, and the name of the step (`store.LandingStep`) or `cleanup` as the label. The timeline shows them as one row (`frontend/src/task/open/spans.ts`).

Each event is a file in `traces/`. When a task becomes done, failed or cancelled, its events are packed into `compact.ndjson` in the background and the single files are removed. If the task starts again, new events are single files with higher numbers, and both are read together. `Store.Close` waits until this packing has finished.

The events of tasks that have ended or are archived are read from disk only when somebody asks for them.

- **A history that cannot be read is an error, never an empty one.** The task and the workspace open all the same. Until the history can be read, `GetEvents` and `InsertEvent` fail and nothing is packed: a new event would get the number of an old one, and packing would write over the file that has the others. Each question tries again.
- **An event has at most 32 MiB** (`longestEvent`). `internal/pkg/jsonlines` leaves out a line of `compact.ndjson` that is longer or cannot be read, and goes on with the next one.
- **What a program printed is kept without its middle.** `InsertEvent` cuts each text of an `error` or `system` event to its first and last 32 KiB, because a hook of a repository can print megabytes. What a person or an agent has said is kept whole.

## Deleting and Restoring

`DeleteTask` writes `tombstone.json` and leaves everything else in place. The task disappears from the board and the search, and tasks that depended on it lose this dependency. `RestoreTask` removes the file and brings the task back. The [parts](#parts) of a task are deleted and restored with it. When one of the files cannot be written, those that were are removed again, and nothing is deleted.

The presence of the file is what counts. A tombstone that cannot be read still means that the task is deleted, because a deleted task that came back could be started by the automation. Such a task is never removed for good, because nobody can tell when it was deleted.

`PurgeExpiredTombstones` removes the directories of tasks that were deleted longer ago than the limit above. It runs when a workspace is opened, so a server that keeps one workspace open does not remove anything in between.

## Who Made a Task

`Task.CreatedBy` is the ID of the person who was signed in at latere.ai when the task was made, and empty when nobody was. It is what a list of one's own tasks goes by. Nothing is hidden by it: the tasks and workspaces of a computer are for whoever may use its server. To whom a workspace belongs is in its [record](workspaces-and-config.md), and decides what goes to others and not who sees it here.

## Task Search

The store keeps the title, the prompt, the tags and the summary text of every task in lower case in memory, so that a search does not read the disk.

A search has at least two characters. Each word that starts with `#` must equal a whole tag. `#"two words"` stands for a tag with a space. Every other word must occur in the title, the prompt, the tags or the summary, or be the beginning of the ID. One with up to three letters counts only at the beginning of a word, since "re" is in "there" as well; `internal/pkg/wordplace` has this rule for all searches of the server, and `lib/wordPlace.ts` for those of the console. All words must match. The answer has at most 50 tasks, the last changed first, and includes archived ones.

## Costs

Usage in the settings reads two sources: the turns in `turn-usage.jsonl` and the chat rounds in `usage.jsonl`. `internal/analytics` adds them up. A cost belongs to the local day of its turn. A task that works on several folders counts under the first one.

`summary.json` holds the final cost and the durations of a task that is done. It lets a list of finished tasks be shown without reading the tasks themselves.

## Backups

`internal/backup` saves the whole of `~/.latere` in one zip and puts it back. `wallfacer backup`, `wallfacer restore` and **Settings › This computer** use it. The reasons are in `specs/local/backup.md`.

**A new file is saved by default.** `leftOut` in `place.go` names what stays out: what can be made again, what belongs to this computer, and secrets. Whoever adds a file with a secret to the folder either gives it the ending `.secret`, which `envconfig.Secret` does, or names it there. Only then is it in no backup. For a secret in the keyring, add its name to `SecretNames` in `internal/edge/secretnames.go`; the keyring cannot be listed, so `--with-secrets` would miss it.

**Of `.env` only known settings are saved.** `envconfig.Portable` takes those that it knows and that open no account. A line that Wallfacer does not know can be a secret of the person.

**Consistent while the server runs.** Files are replaced as a whole or only grow, so each one can be read at any time. Two files can be from moments that lie seconds apart, as after a crash. Packing the events of a task removes files while they are read; a folder in which that happens is listed again, until everything in its list was there.

**Complete or absent.** The zip is written beside its place as `.….part`, synchronized and renamed. The number `format` in its first file grows when an earlier version could not restore it correctly. That version then refuses it.

**The daily one.** `backup.Keeper` belongs to the server. It looks every minute whether there is one of this day, keeps the latest seven, tries again an hour after a failure, and tells the person once a day. Its state is in `~/.latere/backup.json`.

**The files** of both kinds of backup, that of a computer and that of a server, are written, named and deleted by `internal/pkg/backupfile`.

### Restoring

`Restore` checks the list of files, unpacks beside the present ones, and only then moves: what is there into `before-restore-<time>/`, what was unpacked into its place. If a move fails, those before it are taken back. What a backup leaves out is not touched, so the working copies stay where git knows them.

The server holds a shared lock on `~/.latere/server.lock` from its start to its end (`internal/pkg/folderlock`), and `Restore` needs it alone. The system releases the lock of a process that dies, so the file being there says nothing. A backup and other servers with tasks of their own share the lock, so it says nothing about a second server; see [One Server for Each Data Folder](#one-server-for-each-data-folder).

### A server for several people

`wallfacer web backup` and `wallfacer web restore` are `Save` and `Restore` in `internal/store/postgres/backup.go`. The zip has `wallfacer-server-backup.json` first, with the version of the tables and their columns, and then one file for each table in the text format of `COPY`. Both directions pass the rows on without keeping them.

- **One moment.** All tables are read in one transaction with `REPEATABLE READ`. It first locks `schema_migrations`, so an update of the tables waits until the backup is done.
- **All or nothing.** `Restore` makes the tables with the migrations up to the version of the file, fills them, and runs the later migrations, all in one transaction. It runs the SQL of the migrations itself, because golang-migrate commits after each. So a migration must be able to run in a transaction. An older file becomes what an update makes of the database that it was made of, which `TestBackup_OfEachVersion` checks for every version.
- **A new table** belongs into `savedTables`, after the tables that it refers to, or into `unsavedTables` with the reason. `TestBackup_KnowsAllTables` fails otherwise. `edge_joins` is left out: its codes are there as they are and open the way for a computer, for ten minutes.
- **The daily one** is made by the process that serves (`internal/server/daily.go`). What is in the folder says whether a day has one, because another process may have made it.

## The Earlier Folder

Up to version 0.8 the folder was `~/.wallfacer`. `internal/homefolder` finds the one to use, and moves the earlier one.

| In the home folder | Used |
|---|---|
| `~/.latere` in which a Wallfacer has worked (`IsUsed`) | It. When `~/.wallfacer` has something too, the log names it |
| `~/.wallfacer` alone, or beside an empty `~/.latere` | `wallfacer run` moves it to `~/.latere`. All other commands use it where it is |
| `~/.wallfacer`, and a `~/.latere` with the files of another program | `~/.wallfacer` |
| Neither | `~/.latere` |

`Settle` moves it before the server reads anything, and only when neither `-home` nor `WALLFACER_HOME` names a folder:

1. It takes the [lock of a restore](#restoring) and that of the [folder of the tasks](#one-server-for-each-data-folder), and asks at the address for a server of version 0.8, which holds none. It ends the agents that a server has left behind.
2. It tries whether a link can be made there. Windows refuses that without developer mode.
3. It writes `moved.json`, which says where the folder was, renames the folder, and makes the link `~/.wallfacer`.

When one of these fails, the earlier folder stays and is used, and the log says why. Nothing is copied. `moved.json` stays, and no backup has it: each start makes the link again when it is missing, also after one that was cut off before step 3 was done.

**Paths that are stored do not change.** The tasks have those of their working copies, git has them for the worktrees of version 0.8, and scripts have them too. All of them lead through the link. So code that asks whether a path is in a folder of Wallfacer uses `relpath.Contains`, which follows links, and does not compare the text.

**Names that are made from the path** come from `homefolder.Known`, which returns the path that the folder had first. These are the entries in the keyring for GitHub, Linear, Slack, calendars and organizations.

## What Earlier Versions Have Stored

Only `internal/migrate` knows the forms of earlier versions. It converts everything once, at the first start of a new version, and all other code reads the present form alone. The reasons and the list of what is converted are in `specs/local/stored-format.md`.

`edge.Convert` runs it, before the server reads anything and before `wallfacer backup` does. `wallfacer auth` converts only which organizations the computer has joined. `wallfacer doctor` changes nothing and says when a conversion is due.

**What says that it is done.** `format.json` in `~/.latere` and in the folder of the tasks has the number of the form, which is `format` in `migrate.go`. A lower or missing number starts the conversion, and a higher one ends the start with `ErrNewer`. The settings and `server.json` have no number, because `--env-file` can name another file at each start. They are converted when they have something of an earlier form. The drawings are, when there is a file `whiteboard.json`.

**What always holds:**

- **Each step looks at what is in a file**, not at the version that wrote it. Doing it again changes nothing, so it can be cut short. The number is written last.
- **What is replaced or removed is kept** in `before-migration-<time>/` in the same folder, at its path. Of the settings only the lines that went are there, because the others can be keys. What goes from the keyring of the system is not kept, because whoever uses it wants no secret in a file. No backup contains this folder, and nothing deletes it.
- **A failure ends the start.** The rest of the server cannot read an earlier form. Only what is in a locked keyring waits for the next start.
- **It has the folder alone**, by the [lock that a restore takes](#restoring). While another Wallfacer runs, it ends with `ErrInUse`. Up to version 0.8 a server holds no lock, so `edge.IsServed` asks at the address where this one would listen, with the key of the folder. `wallfacer restore` asks too. One that listens elsewhere is not noticed.
- **The steps name fields as text** and do not use the types of other packages, because those change later and the earlier forms do not.

To change a form:

1. Change the type and the code that reads it. Do not read both forms there.
2. Raise `format`, and add a step that goes from the last form to the new one. Skip it for a folder whose number says that it has the new form.
3. Add a test in `internal/migrate` that writes a file of the last form, runs `migrate.Run` and compares the files.

A field that is added needs none of this when its zero value is right for what is stored already.

`frontend/src/convert.ts` does the same for what a browser keeps for the console. Its number is `wallfacer-format` in the storage of the browser.

The tables of a server have [numbered migrations](#a-server-for-several-people) of their own. What a computer and a server of a team send each other is not converted, because the two can have different versions at the same time.
