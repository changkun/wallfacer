# Plan Mode

Plan is the part of Wallfacer where work is written down before an agent does it. This page explains how specs are stored and what states they go through, how a spec becomes a task and learns that the task is done, and how the chat with an agent works. The user's view is in the guides [Plan](../guide/plan.md) and [Chat](../guide/chat.md).

A **spec** is a Markdown file, in a folder of a repository or in the data of the app, see [Where the files are](#where-the-files-are). The files are the only place where specs are stored: there is no database and no cache of them. Whoever changes a file, by hand, with an agent or with git, changes the spec.

| Package | What it does |
|---|---|
| `internal/spec` | Reads and changes specs. It knows nothing of HTTP or tasks |
| `internal/specplace` | Decides where the specs of a workspace folder are, and has those in the app |
| `internal/agentsession` | Runs the chat agent and stores the chats |
| `internal/handler` | `specs*.go`, `agentsession*.go` and `planning_undo.go` connect both to the board and the API |
| `internal/pkg/gitcommit` | Commits and reverts exactly the files or the edit it is given, so that the user's other changes stay as they are |
| `internal/pkg/mdlink` | Changes where the links of a Markdown text lead |

## A Spec

The header of the file is YAML. This is what the code reads from it (`internal/spec/model.go`):

```go
type Spec struct {
	Title                string
	Status               Status // vague | drafted | validated | testing | complete | stale | archived
	DependsOn            []string // paths of specs that come first
	Affects              []string // files and folders of the code that this is about
	Effort               Effort   // small | medium | large | xlarge
	Created, Updated     Date
	Author               string
	DispatchedTaskID     *string // the task that does the work
	ImplementationCommit *string // the commits that are being compared with the spec
	TestingPending       *string // why the comparison failed
	// ...
}
```

The path, relative to the folder of the workspace, is the name of the spec. Two folders can have a spec at the same path, so requests can name the folder in `workspace`. Without it, the first folder that has the path is used.

`BuildTree` reads all files into a tree:

- The first folder below `specs/` is the track, a group for specs that belong together.
- A folder with the same name as a spec holds its children. A spec without children is a **leaf**, and only leaves become tasks.
- Children are in the order in which the text of the parent links to them, the others after that by name.
- `README.md` is never a spec. `specs/README.md` is the roadmap. Where there is one, a new spec gets a row in it (`AddToRoadmap`) and every change of a status is in its row. Wallfacer does not make the file.
- A file without a header is shown as a document without a status.
- A file that cannot be read goes to `Tree.Errs`, and the rest of the tree stays usable.
- Archived specs are in `specs/.archive/` and keep the path they had before as their name.

`Place.Check` in `validate.go` checks the fields, the dependencies (no circle, nothing missing), and the links between specs and tasks. `wallfacer spec validate` prints its findings, and `/validate` in a chat those about one spec. The step **Validate** on the page does not run it: it only changes the status.

`GET …/specs/stream`, with `…` for the [address of the workspace](api-and-transport.md#the-address-of-a-workspace), sends the whole tree when a client connects. After that it reads the files every 3 seconds and sends the tree again when something changed.

## Where the Files Are

A spec is known by its **address**: the folder of the workspace and a path `specs/<track>/<name>.md`. Every link, comment, task, `depends_on`, project and request has that. A `spec.Place` turns it into a file: `Folder` is the folder that the specs are about, and `Dir` the directory with the files. Nothing outside of `Place` joins a path with `specs`, and functions that look for specs take places. So a spec that moves is still the same one.

`Keeper.Of` in `internal/specplace` is the only answer to where the specs of a folder are. The first of these counts:

1. The choice for this repository (`specs_of` of the workspace).
2. The app, when it has files for the repository.
3. `specs/` in the repository, when that is there.
4. The choice of the workspace (`specs`), which is the app when nothing is stored.

The app comes before `specs/`, because a folder that a pull brings would hide what the person has written. The choice of a repository could hide specs in the app too, so the server refuses it with `specs_in_app`. `workspace.Manager` puts both together: `SpecPlaces` for an open workspace, `SpecsSeenFrom` for the command line, which knows only the directory that it runs in. The console gets the result in `specs_at` of a workspace and computes no path of its own (`specIn`, `fileOf` and `inApp` in `stores/openWorkspace.ts`).

### Specs in the App

`~/.wallfacer/specs/<name>-<hash>/` has the specs of one repository for all workspaces with it. The hash is that of its path.

- **It is a git repository of the app's own**, with the settings that keep it apart from those of the person: no hooks, no signature, no list of ignored files. So the rounds of a chat, undo, the archive and saves in the editor are the same code as in a repository (`Place.Versioned`). Nothing in it is pushed.
- **`Keeper.Ready` makes it** when somebody is about to write. Looking for specs makes nothing.
- **`folder.json`** has the path and the first commit of the repository. When a repository has nothing in the app, and one with the same first commit is there whose path is gone, it has moved, and its directory is renamed. If two fit, none is taken.
- **An agent** gets the directory in its instructions (`whereSpecsAre`), and may write there. That of a task is told where to read them (`tellOfSpecs` in `internal/runner`).
- **An agent that was stopped or failed** leaves what it wrote without a commit in a repository, where the person sees it with git. In the app it becomes a round (`keepUnfinished`), so that Undo takes it back.
- **Nothing about them leaves the computer.** Comments on them are not shared (`keepsSpecs`), and the projects of a team board do not name them (`SharesSpecs`).
- **`Keeper.Forget`** deletes them with the last workspace that has the folder.

### The Move

`POST /api/workspaces/{id}/move-specs` moves the specs of one repository from the app into a folder of it. `spec.Move` compares before it writes: a file that is there with another text ends it with the list of these files. When a write fails, what was written before is deleted. Then the choice is stored for every workspace with the repository, the files are committed there, and the directory in the app is emptied in a commit. A crash in between leaves equal files in both places, and the next request finds them equal and goes on. Without specs in the app it does nothing and succeeds.

During the move the turn of the chat is taken in every open workspace with the repository, so that no agent writes a spec into a directory that is being emptied. The versions from before stay in the app.

## Spec States

```mermaid
stateDiagram-v2
    [*] --> vague
    vague --> drafted
    vague --> archived
    drafted --> validated
    drafted --> stale
    drafted --> archived
    validated --> testing
    validated --> stale
    validated --> archived
    testing --> complete
    testing --> stale
    testing --> archived
    complete --> stale
    complete --> archived
    stale --> drafted
    stale --> validated
    stale --> archived
    archived --> drafted
```

| From | Allowed next |
|---|---|
| vague | drafted, archived |
| drafted | validated, stale, archived |
| validated | testing, stale, archived |
| testing | complete, stale, archived |
| complete | stale, archived |
| stale | drafted, validated, archived |
| archived | drafted |

`StatusMachine` in `internal/spec/lifecycle.go` is the rule. Tests in the same package compare the diagram, the table and the comment in the structure above with it, so a new state has to be added here too. A person's change of status is checked against it.

Two steps are outside this table and move a spec from `validated` to `complete` directly. `File.Complete` does when a task is done and no drift tester is set up. `File.Finish` does after `/wrapup`, because the agent that wrote the outcome has looked at what was built.

`File` in `file.go` is the way to change a spec. `spec.Find` returns one, and each of its methods makes one change and one commit. If the commit fails, the change stays in the file and the failure is logged. `POST …/specs/transition` maps its actions to these methods. The commands of a chat take the same steps (`actOnSpec` and `dispatchSpecs` in `internal/handler`), with the same checks and the same push.

What a method does is a `Change` (`change.go`): functions of the text of specs, and new paths for files that move. No other code writes the status of a spec that is there. The change compares the status before and after, and puts the new one into the row of the spec in `specs/README.md` (`restateRows`), which the check of the specs compares. A cell that says more than the name of a status stays, and a roadmap without a table with a column Status is not written.

A change is made three times: to the files in the folder, to the last commit and to what is staged. The commit is the second of these. So it holds what the action did, and what the user has edited in the same files stays edited or staged (`gitcommit.Edit`). A spec that is in no commit yet, or has no header there, is changed in the folder alone. During a merge or a cherry-pick there is no commit.

## Dispatch

Dispatching makes tasks out of specs. A leaf has to be validated and without a task. A validated parent stands for all leaves below it, and these may be drafts.

1. `PlanDispatch` checks the specs, chooses the task IDs and looks up the dependencies. A spec that cannot go is left out and named with a reason. If the request named a parent, a single such leaf stops the whole dispatch, also one that is complete or has a task already.
2. `Link` writes the task ID into every spec, or into none.
3. `CreateTasks` creates all tasks, or none. If it fails, the specs are put back as they were.
4. The changed specs are committed.
5. If the request has `run`, the tasks start at once. They wait neither for a free place nor for the tasks they depend on.

A task gets the title of the spec, its text as the prompt, and in `SpecSourcePath` the path of the spec. It depends on the tasks of the specs in `depends_on`. `File.dependency` finds what is named there: by the path from the folder or beside the spec, in the folder of the spec, then in the others of the workspace, live or archived, and last by a path that leads out of the folder. `BuildTree` puts the key of the tree in place of the name, so the tree, the graph and the checks see the same. A name that leads nowhere refuses the spec, when it is validated and when it is dispatched (`MissingDependencyError`). A dependency that is neither complete nor on the board does not hold it back. The tree names those in `blocked_by`, and the console asks before it goes on.

Undispatching cancels the task and removes its ID from the spec, which is validated again. It is refused while the task is being committed.

## When the Task Is Done

The store calls `SpecCompletionHook` after a task was saved as `done`. The hook finds the spec that names the task.

**By default** the spec becomes `complete`. Nothing compares the code with it.

**With `WALLFACER_DRIFT_TESTER=1`** an agent compares the two first. The spec goes to `testing`, and an agent on the default model gets the spec, and the diff, as a [file](workspaces-and-config.md#long-material) when it is long, and says for each criterion whether it is met, and which files changed that the spec did not name. It does not decide. `ClassifyDrift` turns these counts into a level, so that the same answer always has the same result:

| Level | When criteria are listed | The spec | Specs that depend on it |
|---|---|---|---|
| minimal | 90% met, at most 1 unexpected file | complete | Unchanged |
| moderate | 70% met, at most 3 unexpected files | complete | stale |
| significant | Anything else | stale | stale |

A section `## Outcome` in the spec says how it was judged. Everything is in one commit. If the comparison fails, the spec stays in `testing` with the reason in `testing_pending`, and a person can mark it complete.

### Stale Specs

A spec is stale when what it describes may have changed. `SpreadStale` marks the specs that name the changed one in `depends_on`, and those whose `affects` overlap with its own. It goes one step along the chain and leaves archived specs alone.

The console can also ask for complete specs that are out of date without a task. These are the ones with a commit to a file in `affects` on a later day than `updated`. Dismissing a finding sets `updated` to today. What has changed in these files is the diff from the last commit before that later day to `HEAD` (`File.ChangesSince`); it is asked for one spec at a time, when a person opens it.

## Archive

`File.Archive` moves a spec and everything below it to `specs/.archive/` in one commit. It is refused while a task of one of them is open. `Unarchive` looks for that commit. It moves back what the commit archived and is still in the archive, and reads the status and the date that each spec had from the commit before. It does not revert the commit: that would have a conflict as soon as one of its files changed, and only the draft of one spec could come back. If the commit is not found, the spec comes back as a draft.

Both change the links that the move would break, in the same commit (`links`): those that lead to a moved file, in all Markdown files of the workspace folder, and those that stand in one. Outside of the specs, `git ls-files` says which files these are, so nothing that git ignores is read, and in a folder without git only the specs follow. A link that led nowhere before stays as it is, and so does what is in code. `depends_on` is not changed, because it names a spec by the path that it keeps.

An undo in the chat reverts a commit, and keeps edits that the user has not committed. If they do not fit on top of it, the revert stays, the edits are kept in git's stash, and the answer is 409 with this information.

The archive is a place to wait, not the place where ideas are kept. `/condense` (`commands_templates/condense.tmpl`) has the agent of a chat write them into `specs/ideas.md` and delete the files, and the ready text `/condense` of a task has the same done by a routine. The server has no part in it, for three reasons: which idea is worth keeping is a judgment and a person should see it, a round of a chat is a commit that can be undone already, and git has the full text. So a condensed spec is not in the tree any more, and `depends_on` must not name it.

- **30 days** are left between archiving and condensing, because `Unarchive` restores a spec exactly only as long as its file is there.
- **`specs/ideas.md` has the status `vague`**: it is a list of ideas without a design. As a document without a header it would be offered one. An agent is told of the file at its real place, and only when it is there (`Place.Ideas`).
- **A round that deletes archived specs makes no other spec stale** (`spreadStale`). It changes live specs only where they named the deleted ones.

## Comments on a Spec

A comment on a spec goes to the last chat about it. They are not in the repository. [Comments](comments.md) says how they stay with their lines, how an agent answers them, and what a team shares.

## The Chat

A chat is a conversation with an agent that works in the first folder of the workspace and can read and change files there. The agent has no working copy of its own: what it writes is in the user's folders at once. Chats are called threads in the code and are stored in `~/.wallfacer/agent-sessions/<data key>/threads/<id>/`.

`Runtime` holds the turns of an open workspace. **One message is answered at a time in a chat, and all chats are answered at the same time.** `Runtime.Begin` claims the turn of a chat before anything is read or written. Stopping an answer, following it and `busy` go by the chat. `Runtime.Hold` keeps every chat from beginning a turn, for work that moves the specs under all of them. An answer goes on when the page shows another workspace, and keeps its own open until it is stored. Closing a workspace stops all of its answers.

What happens with a message (`agentsession_send.go`, `agentsession_turn.go`):

1. The server answers 202 with `accepted`. The reply comes on `GET …/agent/messages/stream`. While another message of the chat is being answered, the answer is `waits`, see below.
2. If the message starts with `/`, the command is replaced by its template from `internal/agentsession/commands_templates`, or it is [carried out without an agent](#commands-without-an-agent).
3. For an archived spec, a rule is added that nothing may be written. What the agent has to know in the whole chat is not part of the message: `instructionsOf` lists it: `chat.md`, what holds for a workspace without specs or for one with specs, where the agent writes a [page](data-and-storage.md#pages) for the person and where the [drawings](data-and-storage.md#drawings) are, the folders of a workspace that has several, the goal of the project, where the notes are, and what became of the tasks that the agent proposed.
4. The paths of the [files](data-and-storage.md#files-of-a-person) that came with the message are put at the end of the prompt. A new process of the harness runs, with the session of the chat. If the harness lost the session, or the message goes to another one because its model was changed, it is asked with all instructions and the last 20 messages in the prompt.
5. After the reply, the specs that the turn has written are committed, see [Rounds and Undo](#rounds-and-undo), and the reply is stored.

An agent that goes on with its session is told only the instructions that it does not have in the same words. `ResumeInfo.Told` keeps a hash of each. A prompt that repeats them costs their tokens again with this message and, because they stay in the conversation, with every later one, and the model reads the part that did not change from its cache. They are all told again when Claude Code reports that it has shortened the conversation (`Output.Shortened`), and what came with a message that failed is told with the next one.

`internal/agentsession/chat.md` is part of the instructions in every chat. It says what the console makes of an answer: Markdown, a diagram, a place such as `main.go:12` as a link, and a proposed task.

A person can stop the agent. The part of the reply that was there is kept.

### How a Chat Begins

`GET …/agent/starts` names the commands that an empty chat offers. `Starts` in `starts.go` decides from what the server sees without an agent: whether there is code, how many files are not committed, and whether somebody has chatted in the workspace. With `?spec=<path>` they follow from the status of the spec. There are at most four, for which the console keeps the room free.

A command says in `CommandRegistry` how it is called, whether it needs a spec, and whether it needs words. The server alone refuses a command that has no spec (`chat_command_on_spec`). A message that is only a command is shown with its name, and names the chat without a question to a model.

### Commands Without an Agent

An agent has no key for the server, so it cannot change the board, and a change of status by its hand would pass by the lifecycle. A command that needs this is a step of the server (`chatSteps` in `agentsession_steps.go`, the steps in `specs_commands.go`). It takes the turn of its chat like a message, so it waits while the agent answers there.

- A step that returns a sentence is all that happens. The sentence is stored as a message with the role `system`, for `/dispatch` with the IDs of the new tasks. No agent is asked, so no model has to be ready. `/dispatch`, `/status` and `/validate` always end so, and have no template.
- A step that returns nothing leaves the message to the agent. `/wrapup` first checks that the spec can be finished, and `/condense` that there are archived specs.
- `/wrapup` has a second half (`finishSpec`). The agent writes only the section `## Outcome`. When that has changed, the server makes the spec complete and restates its row after it has decided what the agent wrote (`Writer.Settle`) and before the round is committed. So the commit has all of it without an edit of the user in the roadmap, and Undo takes it back. The specs that depend on it do not become stale by this: it is what they wait for.
- The harness of the chat has not seen any of this. `ResumeInfo.Steps` keeps what was done until the next message tells the agent.

### Tasks Out of a Chat

An agent proposes a task with a block of code whose info string is `task <title>`. The console divides an answer at these blocks (`frontend/src/chat/proposals.ts`); the server stores the answer as it was written and does nothing about them. So no text of an agent starts work, only a press.

`POST …/tasks` then carries `from_chat` with the ID of the chat and the name of the proposal, a hash of its title and its text. The server makes one task for each pair. A second press, also from another tab, gets the task that is there. One in the trash does not count. `GET …/tasks?chat=<id>` has the tasks of a chat with the archived ones, and every message to the agent says what became of them, with the working copy or the commits.

### Messages That Wait

`internal/agentsession/waiting.go` keeps the messages that were sent while the agent answered in their chat, in `waiting.json` beside the list of chats, with who sent each one. `answerNext` in `agentsession_send.go` runs whenever a turn has ended and hands over, in every chat where the agent is free, the message that was sent first there. It also runs when a workspace is opened, so the messages survive a restart.

- A message is written to its chat when the agent gets it, and stays in the file until its reply is stored, also one that never had to wait. Both have the same id. So a message that is in both when the workspace opens was with the agent when the server ended: it is not answered twice, and its chat says that the reply was stopped (`stopReply`), as after a stop by a person.
- A message that is refused when its turn comes stays in the list with the sentence for the person. It holds back its chat, because what comes after it may depend on it, but no other chat.
- An archived chat keeps its messages. They go on when the chat is brought back.
- `GET …/agent/sessions` lists them in `waiting` of each chat, and `DELETE …/agent/sessions/{id}/messages/{message}` takes one back until the agent has it.

### Creating Specs

The agent asks for a new spec with a line `/spec-new <path> title="…"` in its reply. `CreateRequestedSpecs` creates the file with a correct header, uses the text after the line as its content and adds a row in the roadmap, if there is one. Such a line inside a code block is ignored. So every new spec has a valid header, whichever agent wrote the text.

A vague spec whose text a round has written becomes `drafted` (`spec.DraftWritten`), in the commit of the round, so an undo takes both back. The outline that a new spec has is no text, and a turn that was stopped or failed changes no status.

With `/create <what it is about>`, the server creates the file before the agent is asked. Title and file name come from the first sentence (`internal/pkg/headline`), in the letters of any language. A path that is taken gets a number, and the agent gets the whole message, at the end of its request. The chat is about the new spec from then on.

The message that made a spec, or the reply, names it in `new_specs`. The console shows it as a link below, with its folder when the workspace has several, and opens it (`chat/newSpecs.ts`) while the chat is in sight.

`spec.HomeOf` decides in which folder of the workspace and in which track a new spec is: where most open specs are, or else where most specs are. The instructions for a workspace without specs name the same track for the first one. A path that the agent chose keeps its track, and is in the folder of the spec that the chat is about, or else in the one that has the track.

The agent works in the first folder. When the workspace has several, every chat is told all of them (`AboutFolders`), and a sandbox lets the agent of a chat about specs write into the others. It is given the whole path of a spec in another one, and for an archived spec the place of its file.

### Rounds and Undo

A turn that changed specs is a **round**. Its commit has the subject `<path>(plan): …` and the trailers `Plan-Round` and `Plan-Thread`. From these alone, `Rounds.Undo` finds the newest round of a chat that was not yet undone, and reverts it in a new commit. Commits of other chats in between stay. Tasks that the round had dispatched are cancelled. If the revert has a conflict, nothing changes.

The agents of several chats write in the same folders at the same time. What a turn has written is found by comparing the specs with what they were before it (`spec.Snapshot`), and that finds the files of the others too. `Writer` in `internal/agentsession/rounds.go` decides whose a file is, when the turn ends:

- It belongs to the turn whose steps name it: in the input of a tool that writes, or in a patch (`harness.ToolCall.Wrote`).
- A command that has its name counts too, but less than a tool that writes, because it may only have read the file.
- One that no step names, as when a script wrote it, belongs to the turn that ends last.
- What Wallfacer changes because of a round belongs to that round: a spec that it made, its row in the roadmap, a status.

What becomes `drafted` and which specs a project gets follow from the same decision. What a turn has written that was stopped or failed stays in the repository without a commit, and is in no other round.

Two chats that change the same file see each other's changes, like two people in one folder. What is in the file when the first of them ends is in the round of that one. Nothing keeps them apart: larger changes are tasks.

`Rounds` belongs to the runtime and holds one lock for the workspace. Files are compared, committed and undone under it, one round after another. The message of a commit is written before, without the lock, because a model can take a while.

### Chats About a Task

The first message that names a subject binds the chat to it: to specs or to one task. It cannot have both. A chat about a task improves the prompt of the task, while it is in the backlog or waiting. The agent can only read in it.

The agent puts a new prompt between a line `<task-prompt>` and a line `</task-prompt>`. `SplitTaskPrompt` takes the last such block and stores it on the task. A reply without one is an answer, and the prompt stays. This rule is appended to the template and is not a part of it, so that it holds also for a replaced template. The template has only what stays the same. The task and its prompt are an instruction of their own, which the agent gets again when somebody else has changed the prompt, and not after it has written it itself. A replaced template that has `{{.Prompt}}` gets it there. Each new prompt is a round with an event `prompt_round`, and undo brings back the one before. There is no commit, because the prompt is in the store.

While such a turn runs, the task is locked: it cannot be started or edited. When the task starts or is cancelled, and when it goes into the archive or the trash, its chats are archived. They come back when it returns to the backlog or from there, and when it goes on with a message, except those that the user archived.

## Where It Is in the Console

`frontend/src/plan` is the page with the list, the columns by status (`SpecColumns.vue`), the open spec and its comments, and `frontend/src/chat` the conversation, which the Plan page also uses. `useSpecRows.ts` decides which rows the list has, from the filter, the groups, the order and what is folded; `tree.ts` makes them, as the tree of a folder or in groups. How a person has the page shown is `plan/view.ts`. What it has in common with the board is in one place for both: the choice in the browser (`stores/display.ts`, one key for each page, with only what differs from the usual view), the menu with its drawings (`ui/ViewMenu.vue`, `ui/ViewDrawing.vue`), and the groups with their heads and what is folded of them (`ui/groups.ts`, `ui/GroupHead.vue`). `frontend/src/plan/map` draws specs and tasks as one graph from `GET …/graph`, which `internal/graph` computes on the server.
