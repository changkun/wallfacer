---
title: "Ideas and Decisions From Archived Specs"
status: vague
depends_on: []
affects: []
effort: xlarge
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# Ideas and Decisions From Archived Specs

What is worth keeping of specs that are no longer here: ideas that were not built and why, things that were built and removed and what was learned, and decisions whose reason still holds. It is a list and not a plan. An idea that is taken up becomes a spec of its own and leaves this list.

Each entry has one of these states. They were compared with the code on 2026-12-28; compare again before you rely on one.

- **Open**: not built.
- **In part**: some of it is built, and the entry says what is not.
- **Removed**: was built and taken out.
- **Decision**: how it is, and why.

*From* names the specs that an entry comes from, by their path below `specs/.archive/`; `…/` stands for `local/spec-coordination/spec-coordination/`. The files are in git. The first command prints the commit that deleted a file and its whole path, the second its text:

```sh
git log -1 --diff-filter=D --name-only --format=%h -- 'specs/.archive/*undo-snapshots.md'
git show <commit>^:<path>
```

## Chat

### Go on with a chat in full after its session is lost
**In part.** When the session of the harness is gone, or the person changes to a model of another harness, the agent gets the last 20 messages, each cut to 500 characters. It no longer knows which files it read, what it changed and why. The context could be built again from the stored steps of every answer within a limit of tokens: the newest in full, older ones as text with one line for each tool call, the oldest only counted. Decide first how large the limit is; a share of the model's window is better than a fixed number.
*From* `…/spec-planning-ux/planning-chat-agent/session-persistence.md`

### Say when the agent has lost the conversation
**Open.** The server notices a lost session, asks again with the short history, and writes this only to its log. The person sees a worse answer and does not know why. One line in the chat is enough, and is useful whether or not the idea above is built.
*From* `…/spec-planning-ux/planning-chat-agent/session-persistence.md`

### A chat about specs that can write only in `specs/`
**Removed.** Containers held the agent of a chat to `specs/`. Today it has full rights, but only `specs/` is committed after an answer, so **Undo** does not take back code that it changed. Take this up when the harnesses can limit writing to one folder, or let a round cover code as well.
*From* `…/spec-planning-ux/planning-sandbox.md`

### One answer at a time in a workspace
**Decision.** All chats of a workspace write to the same folders. The number of a round, its commit, its undo and its cost assume that one agent writes at a time. Answers side by side need an answer to these four first, for example a working copy for each chat.
*From* `…/spec-planning-ux/planning-chat-threads.md`

### No agent loop of Wallfacer's own
**Decision.** A chat calls the harness once for each message and continues its session. The limit of the context, the tools and the shortening of long conversations are work that the harnesses do already and keep improving. The price is that a session belongs to one harness and can be lost.
*From* `…/spec-planning-ux/planning-sandbox.md`, `…/spec-planning-ux/planning-chat-agent.md`

### The agent decides whether a message becomes a spec, the server writes the header
**Decision.** Rejected were rules about the length or the words of a message, a spec for every first message, a button "save as spec", and a question in the middle of an answer. A wrong guess costs little, because a spec can be archived. The header comes from the server, so that it is always valid.
*From* `…/spec-planning-ux/chat-first-mode.md`

### Undo is a new commit and never a reset
**Decision.** The first version ran `git reset --hard HEAD~1`. With several chats, or a commit by a person, this destroys the work of others. A revert leaves all other commits alone, at the price of two commits in the history. A store of snapshots is not needed, because git has every version.
*From* `…/spec-planning-ux/undo-snapshots.md`

### Undo an older round, and redo
**Open.** Only the newest round of a chat that is still in effect can be undone. Since an undo is a revert, an older one could be undone on its own, and a redo would revert the revert. A design has to say what the person sees when a later round changed the same lines.
*From* `…/spec-planning-ux/undo-snapshots.md`

### Improve a prompt before its task starts
**Removed.** A switch had an agent rewrite the prompt of each new task, and a button did it once. The chat about a task replaced the button, because it takes several turns and each change can be undone. If the switch comes back, it should use that chat and its history, not a second path.
*From* `local/refinement-into-plan.md`

## Specs

### Compare finished work with its spec before the spec counts as complete
**In part.** An agent compares the changes of a finished task with the spec, and the result decides between complete and stale. It is behind `WALLFACER_DRIFT_TESTER` and off, because it costs one more agent for each task and nobody has tried whether its results can be relied on. Without it, a spec becomes complete although nobody has looked, and what was built differently is not written into it. Next would be a trial with real tasks, a way to repeat a comparison that failed, and the acceptance criteria of the spec in the criteria field of its task. Several ideas below wait for this one.
*From* `…/spec-state-control-plane/drift-pipeline.md`

### A comparison that failed is not a pass
**Decision.** When the comparing agent crashes or gives an answer that cannot be read, the spec stays in testing and says why. The server computes the result from the counted criteria and files and does not take over the opinion of the agent. A spec without criteria would score 0 of 0, which reads as perfect, so only its files are compared then.
*From* `…/spec-state-control-plane/drift-pipeline.md`

### A follow-up task that has only what is missing
**Open.** A result that differs from its spec is the normal case. The way on would be: correct the spec where the result is better, dispatch a task that names only the remaining difference, and repeat until the person says that it is close enough. The parts exist (`/diff`, `/refine`, the comparison above), but a dispatch always gives the whole text of the spec.
*From* `…/spec-planning-ux/dispatch-workflow.md`

### Ask which dependent specs are really affected
**Open.** When a spec changes in a chat, all specs that depend on it or name the same files become stale, also after the correction of a typing error. An agent could look at each and mark only those whose assumptions no longer hold.
*From* `…/spec-state-control-plane/chat-edit-fanout.md`

### Notice specs that change outside the chat, and between parent and parts
**Open.** An edit by hand, or one that comes with `git pull`, marks no dependent spec, and a changed parent marks nothing below it. The search for stale specs looks only at the files in `affects` of complete ones; it could compare the dates of the specs in `depends_on` as well. A git hook was rejected, because each user would have to install it. A validated parent whose parts are all complete also gets no next step.
*From* `…/spec-state-control-plane/periodic-scan.md`, `…/spec-document-model.md`

### Changed code marks no spec by itself, and staleness goes one step
**Decision.** A complete spec whose files have changed is only shown as possibly stale, and a person decides. Otherwise each renaming would make dozens of specs stale, and nobody would look at them any more. For the same reason a change reaches the direct dependents and not theirs. Shared files count beside `depends_on`, because authors forget to name dependencies.
*From* `…/spec-state-control-plane/propagation-algorithm.md`

### The index follows the specs
**In part.** `specs/README.md` gets a row for each new spec. When the server completes a spec, makes it stale or archives it, the row stays as it was. Generating the whole file is always right but loses the free text; generating marked parts, or rows that the server owns, keeps it.
*From* `…/spec-planning-ux.md`, `…/spec-archival.md`

### Give a task what its spec builds on
**Open.** A task could get the full prompt, the result and a summary of the changes of the tasks it depends on, and little about the rest. Today `board.json` shortens all others alike, to 500 characters of the prompt and 1,000 of the result, and a dispatched task gets its own spec without the design in the parent. Close to it are [messages between tasks](shared/messages-between-tasks.md) and question 8 of [sessions that spawn and fork](shared/sessions-that-spawn-and-fork.md).
*From* `local/spec-coordination/spec-coordination.md`

### How far an agent goes alone follows from the spec
**Open.** While a spec is vague or a draft, the person decides each step. Once it is validated, an agent could break it down, dispatch it and report, and come back when the work turns out different from the design. Automation begins at the backlog, so nothing dispatches a validated spec by itself. It needs the comparison above, because that is what hands the work back.
*From* `…/spec-document-model.md`

### Say what can begin now
**Open.** When a spec becomes complete, name the specs that waited for it and are ready. Today only `/wrapup` asks an agent to look, and the map of the plan shows it for a spec that one selects.
*From* `…/spec-document-model/impact-analysis.md`

### A summary above a spec that the reader did not write
**In part.** Whoever lets an agent write specs approves text that they have not read in full. A short summary was to stand above the text on the page of the spec. `/summarize` gives one in the chat only.
*From* `…/spec-planning-ux.md`

### What a spec has cost, to plan and to build
**Open.** The cost of the chat about a spec and of its tasks, added up along the tree, would show whether planning pays off. It was left out because one round can change several specs. A simpler rule is possible now: a message knows the spec it was about, and a task knows its spec.
*From* `…/spec-planning-ux/progress-cost-tracking.md`

### Dependencies between specs of several folders
**In part.** A dispatch and the map of the plan find a dependency in another folder of the workspace, but `wallfacer spec validate` checks one `specs/` folder and calls it missing, and a spec made from a chat always goes into the first folder. The plan was to write the name of the folder before the path. Take it up when people plan over several repositories.
*From* `…/spec-planning-ux/spec-explorer.md`

### Show which specs explain a file
**Open.** Whoever looks at code could ask for the specs that name the file in `affects`.
*From* `…/spec-archival.md`

### Prompts without the folder names of this repository
**In part.** Wallfacer works on other people's repositories, where `foundations/` or `local/` mean nothing. The system prompts are neutral; `/create` still writes to `specs/local/`, and a new index still has headings for Wallfacer's own folders.
*From* `…/spec-planning-ux/chat-first-mode/agent-system-prompts.md`, `…/spec-planning-ux/chat-first-mode/readme-autocreate.md`

### Specs are the only thing that orders work
**Decision.** There are no epics, phases, planning tasks or gate tasks. A group is a folder, an order is `depends_on`, and a check of the whole is one more spec that depends on all its siblings. The board stays flat. Projects separate goals and do not order steps.
*From* `local/spec-coordination/spec-coordination.md`

### Only specs without others below them become tasks
**Decision.** Dispatching a parent as one task was built first and taken back. Progress, the spread of "stale" and the count of what a change affects look at the leaves, so they were wrong when the task stood on the parent.
*From* `…/spec-planning-ux/dispatch-workflow.md`

### What can be computed is not written into a spec
**Decision.** Parent, children and track follow from the folders; progress and reverse dependencies are computed. A field for the track only repeated the folder and could contradict it, and was removed from 134 files.
*From* `…/spec-document-model.md`

### Validating is the word of a person, and testing is a status of its own
**Decision.** Validating says that the design is settled. It asks for no list and no signature. A warning about unanswered questions in the text was rejected, because such sections are often kept on purpose, and a warning that is often wrong is worse than none. Testing is not derived from the task, because then every list of specs would need the store of tasks, and work without a task would have no status.
*From* `…/spec-state-control-plane/explicit-validate.md`, `…/spec-state-control-plane/lifecycle-testing-state.md`

### Reading a spec is lenient, writing one is strict
**Decision.** A Markdown file without a header is shown as a document and never becomes a task. The strict check stays for everything that writes a spec or starts work from it, or broken headers get into the repository.
*From* `local/free-form-specs.md`

### A person archives, and the reasons are kept
**Decision.** Archiving after some months without a change was rejected: age does not show whether a spec is in use. Deleting without a trace was rejected, because later work rests on the reasons. Archived files left their folders because agents took them for current work. What was built and what was dropped has to be written down, because `archived` replaces the status before; this list is the place.
*From* `…/spec-archival.md`, `…/spec-archival/archive-relocation.md`

## Agents and fleets

### Steps that repeat, or wait for a result
**Open.** A fleet with a fixed order only goes forward. It cannot send work back when a test fails, or have one agent write tests and another the code in turns until they pass. This was put off because errors, stopping and conditions make it hard and nobody had a concrete case. It needs lines with a condition and a limit on repetitions. With both, the built-in Implement could be an ordinary fleet that a user copies and changes. Decide it together with [sessions that spawn and fork](shared/sessions-that-spawn-and-fork.md), where the agent chooses at run time and nobody arranges agents in advance.
*From* `local/agents-and-flows.md`, `local/agents-and-flows/flow-engine.md`, `shared/agent-abstraction.md`

### Agents, fleets and prompts that belong to a repository
**Open.** All three are files in the home directory of one person. Files in the repository that come before the personal ones would give a team the same agents, reviewed like code. One question comes first: a prompt from a repository or from a stranger runs with the rights of the user.
*From* `local/agents-and-flows.md`, `shared/extensible-prompts.md`

### Keep the fleet that a task was started with
**Open.** A task has only the name of its fleet. A retry or an answer uses the fleet as it is then, and Implement when it was deleted, and one cannot see later with what a result was made. A copy of the fleet and its agents on the task settles both.
*From* `local/agents-and-flows/flow-engine.md`

### Several models answer the same question
**Open.** A fleet would give one task to several models and compare or combine the answers. It costs several times as much for each task, so it needs a case where the better result is measured.
*From* `local/agents-and-flows.md`

### A line between agents means "can hand work to"
**Decision.** The first screens drew a fleet as a pipeline of steps, which confused people. A fixed order is one of the ways to work together, and one choice replaces three switches that could contradict each other. Lines cannot be drawn by hand, because the library that runs these fleets has no rule for single pairs, and a drawing must not show what the run does not follow.
*From* `local/unified-agent-graph-ui.md`, `local/agent-graph-e2e-design.md`

### Built-in agents and fleets are copied, never changed
**Decision.** Whoever changed a built-in one would stay on its old text after every update and not know it. A copy behaves exactly like its original until something in it is changed.
*From* `local/agents-and-flows.md`

### A field that has no effect is a fault
**Decision.** The prompt of an agent could be edited before anything read it, and only a user found this. A field is shown when it does something, and where it has an effect only in some cases, the screen says so beside it.
*From* `local/agents-and-flows/refinements.md`

### A new built-in agent is a row in a table
**Decision.** All agents go through the same sequence: start, read the events, book the use, read the answer. They differ in a few values. The use is booked before the answer is read, so that a run whose answer is useless still appears in the cost.
*From* `shared/agent-abstraction.md`

## Running agents on a computer

### No containers
**Removed.** Each task ran in a Podman or Docker container. It was the largest hurdle for new users: a runtime had to be there, pulls failed, and the image drifted from the installed programs. It gave no limit on the network. A working copy for each task already keeps tasks apart. For the day that tasks run in containers or on other machines again:

- Tasks must not share a container. Sign-in files, sessions and temporary files of one task reached the next.
- Stopping an agent must not stop the container, which has to live until the title, the summary and the commit message are written.
- Every way in which a task ends has to stop it, also the short ones.
- Caches of packages are off unless somebody asks for them, and separate for each workspace.
- A terminal inside the container of a task was useful. Only what starts the shell differs from the normal one.
- Snapshots of prepared containers and frozen processes were designed for a faster start and never built.

*From* `shared/host-default.md`, `foundations/container-reuse.md`, `shared/overlay-snapshots.md`, `local/terminal-container-exec.md`

### Hold an agent in its working copy
**Open.** An agent has all rights of the user; only Codex and Cursor lock themselves in. A limit set by the operating system (Seatbelt on macOS, Landlock or Bubblewrap on Linux) would protect the other files without an image. It was left out on purpose, and the guide warns instead. Take it up when agents work unattended on text of strangers, on a shared computer, or when [host mounts](local/host-mounts.md) need paths that are really read-only.
*From* `shared/host-exec-mode.md`, `local/workspace-model.md`

### A hard limit on CPU and memory
**Open.** Agents run with low priority and `WALLFACER_MAX_AGENTS` limits how many run. Neither stops one build from using all the memory. A limit has to cover the whole group of processes, because the load comes from builds and tests. Linux has cgroups for this, macOS nothing like it.
*From* `local/agent-resource-governance.md`

### An agent that asks before it runs a command
**Open.** The programs are started with their questions switched off, because nobody is there to answer. The rebuilt Topos ends the turn at a call that needs approval and goes on when the answer is given, which fits a task that waits for its person. [The hosted executor](cloud/latere-integration/topos-remote-executor.md) plans it for hosted runs. A local run needs a program that can stop and go on in this way.
*From* `shared/topos-native-harness.md`, `local/topos-live-agent-events.md`

### A program that stays up between turns
**Open.** Each turn starts a new process. `opencode serve` with `opencode run --attach` would start faster, and `pi --mode rpc` could bring a message into a running turn. The price is a background process that has to be started, watched and ended. `OPENCODE_SERVER_PASSWORD` is read for this and has no other use yet.
*From* `shared/harness-abstraction/opencode.md`, `shared/harness-abstraction/pi.md`

### Codex that goes on with its session
**Open.** Codex gets the whole request again in each turn, because `codex exec` had no stable option to resume when its adapter was written. Look at a newer version: it would save tokens and keep what the agent has learned.
*From* `shared/harness-abstraction/claude-and-codex-migration.md`

### Which programs can be added
**Open.** A program must print its session, its text, the start and end of each tool, and the tokens used, in a form that can be parsed. Goose does and waits until somebody asks. Aider and Crush print plain text only. The real output of Cursor, OpenCode and Pi differed from their documentation, so start from a recording of the real program.
*From* `shared/harness-abstraction.md`

### The model and the version that really ran
**In part.** An account can answer with another model than the one asked for, so only what the program reports counts, and an unknown name is shown as it is. Not every program reports it. The version of the program is not kept either: a finished task does not say which one did the work, so a difference in result or cost cannot be explained.
*From* `local/chat-model-transparency.md`, `shared/host-default.md`

### What starts an agent knows nothing about tasks
**Decision.** It can start and list processes, and gives back a handle to read, wait and stop. Time limits, commits and states stay outside. Two rules came from mistakes. Output and errors are separate streams: joined into one, they blocked the agent when nobody was reading. What a person watches live is separate from what the server reads, so that a slow browser cannot hold up an agent.
*From* `foundations/sandbox-backends.md`

## Topos and accounts

### Not one harness for everything
**Decision.** A plan of October 2026 was to run every agent on Topos and to remove the other programs and the fleets made by users. It was dropped: people use the accounts they pay for, and a Claude subscription works in Claude Code only. [Models, not programs](shared/models-not-programs.md) hides the program instead. One test of the plan is worth keeping for each new part: does Wallfacer hold a second copy of something that the platform or the program already owns?
*From* `shared/platform-native.md`, `shared/topos-native-harness.md`

### Move to the rebuilt Topos
**Open.** Wallfacer uses Topos v0.7.0. The rebuilt library was read at v0.10.1 on 2026-10-02; check each point again.

- It gives sessions that survive a restart, a change of model within a session, tokens and cost of each request, approvals, a tool to fetch web pages, and the same events locally and hosted.
- It has to happen all at once. The fleets that share out work and the debate of the review (`internal/adversarial`) use the old interface, and a build holds only one version.
- There is no package for embedding. Wallfacer has to put together the session store, the model connection, the tools and the runner.
- Its checkpoints commit each turn to private refs in the user's repository. Keep them off until something reads them.
- It has about one release a day and promises no stability. Only one package may import it, and each new version is a reviewed change.

*From* `shared/topos-native-harness.md`, `local/topos-runtime-integration.md`

### Sign-ins under the names of other programs
**Open.** `internal/oauth/provider.go` signs in at Claude and OpenAI with client ids that are registered for other programs. That was thought acceptable while the credential goes only to the provider's own program. Whether Wallfacer needs registrations of its own was not settled with either provider. Settle it before such a credential feeds another program.
*From* `shared/platform-native.md`

## Checking the work

### Open attacks of a review wait for a person
**Decision.** The first version sent them back to the agent up to two times. This was removed, so that the outcome is a fixed barrier and not a loop that ends when its retries are spent. A failed test does go back by itself. Before somebody makes the two alike, find out how often a critic is wrong.
*From* `local/review-supersede-test.md`

### What the first review got wrong
**Decision.** That a review was running was not recorded, so the watcher started it again and again and spent tokens each time. A check that runs by itself has to reserve its task first, and needs a limit and a breaker. Critics that saw only the patch could not judge it: they need the code and the tests, in a copy that is thrown away. The records of a debate stay outside the working copy, or they end up in a commit.
*From* `local/review-adversarial-verification.md`

### A critic from another model than the author
**Open.** A critic of the same model has the same blind spots. Another one would find other faults, but its program has to be able to read the code and run the tests in the copy.
*From* `local/review-adversarial-verification.md`

### Criteria are text and block nothing
**Decision.** They are free text that the testing agent interprets. Lists of assertions and commands were left out on purpose, and what happens after a failed test is decided by the automation. The search of tasks does not cover them yet, which is a small addition.
*From* `local/test-criteria.md`, `local/validation-barrier.md`

## Work that repeats

### A routine that knows its earlier runs
**Removed.** An agent that proposed ideas had its own kind of task, routes and settings, and a memory of what was refused. A routine with an ordinary prompt replaced it, and the memory was lost: a run can propose what was already refused. Giving a run the titles and outcomes of earlier ones would bring this back for every routine. An agent that needs its own routes and settings should first be tried as a prompt.
*From* `local/remove-idea-agent-subsystem.md`, `local/routine-tasks/ideation-migration.md`

### Limits for a routine
**Open.** A highest number of open tasks, a pause after repeated failures, the cost of each routine on the usage page, and cron expressions. A run does not wait for the one before it, so a short interval leads to several tasks at once, and a routine whose runs all fail goes on spending. The first two are worth building when people leave routines alone for days.
*From* `local/routine-tasks.md`

### Failed tasks go on after a new sign-in
**Open.** When a sign-in runs out, tasks fail one after the other, and each has to be retried by hand afterwards.
*From* `local/oauth-token-setup.md`

## Tokens and cost

### Cost known in advance, and turns that stand out
**Open.** Three uses of figures that are recorded already: an estimate while a task is written ("$0.50 to $2.00, from 12 similar tasks"), a mark on a turn that cost several times what was expected, and what the month will come to. An older part of the idea paused a task on such a turn; [budgets](local/budgets.md) decides against that.
*From* `shared/token-cost-optimization.md`

### How well the cache works
**Open.** Missing are the share of the input that came from the cache in each turn, and a mark with the probable cause when it falls within a session. The programs control the cache and not Wallfacer. A first step costs little: measure whether a continued session reads from the cache in its first turn. Each message to a task depends on it, and nobody has checked.
*From* `shared/token-cost-optimization.md`

### Shorter output of commands, and a fresh session after some turns
**Open.** The output of tests and `git status` can be shortened before the agent reads it; the tool RTK claims 60 to 90 percent fewer tokens on such commands. A new session after 10 to 20 turns would make the cost predictable and lose what was said. For both, nobody knows whether agents work worse, so measure that first.
*From* `shared/token-cost-optimization.md`

### Smaller additions to cost
**Open.** The cost of a group of tasks, such as those of one spec or project. A discount that an organization has negotiated, applied only where a cost is shown. Fewer or smaller tasks while the limits of a provider are tight, with the hours as a setting.
*From* `shared/token-cost-optimization.md`

## Files and panels

### Files that shows what git and the tasks changed
**Open.** The tree shows names only. Planned were a mark at files that are changed or new, a search by name inside the tree, and the choice of a task whose working copy is shown in place of the folder. With the last, a person could read whole files of a task before it is done, where **Changes** has only the changed lines, and see the pages it wrote before they land.
*From* `foundations/file-explorer.md`, `local/static-artifacts.md`

### Create, rename and delete files
**Open.** The editor changes files that exist. Deleting needs the same care as in the editor: say what is lost, and refuse what belongs to git.
*From* `foundations/file-explorer.md`

### Pictures, PDF, sound and video in the editor
**Open.** A file that is not text is shown only with its size. This needs a route that sends the file in parts, so that a video can be moved forward. An SVG or HTML file from a repository can hold scripts, so it must not run with the rights of the console.
*From* `local/file-panel-viewer.md`

### Panels side by side and in tabs
**In part.** The terminal can be docked to every edge. Panels that share an edge make sense only with a second one that can be docked, such as Files. Before that, decide what Files does on Plan. The page in the middle is never part of a split, and a panel that moves must keep its connection.
*From* `local/dockable-panel-workspace.md`

### Files of a workspace that is on another computer
**Open.** Files and the editor read the disk of the server directly. An interface with four operations (list a folder, read, write, describe) would cover a workspace elsewhere. It was left until there is one.
*From* `foundations/file-explorer.md`

## Seeing the work

### The map: what an agent is doing, and more to do from there
**Open.** A running task has a ring that spreads. Its current tool, turns and tokens were to be shown there, so that one sees which agent is stuck; that needs a small stream of these facts for all running tasks. The agents of a fleet could open under their task. A person could add a spec after another one, or break one up, where the gap is seen. Dragged nodes lose their place when the graph changes, and the arrangement does not try to reduce crossings.
*From* `local/mission-control.md`, `local/map-mission-control.md`

### How the map of the plan is made
**Decision.** The server lists the possible actions of each node, because rules worked out a second time in the console would drift. The graph is SVG without a library. The first arrangement looked right with a few nodes and could not be read with 352, so look at any change to it with some hundred nodes, most of them without links.
*From* `local/map-mission-control.md`

### A free surface for tasks, chats, specs and changes
**Open.** Every piece of work would be a box that can be placed anywhere, so that several can be read side by side. It was never started, because a free surface loses the overview that columns give, and the map of the plan and the Whiteboard now cover a part. Take it up only if people need the content of several tasks open at once, and as an additional view.
*From* `local/spatial-canvas.md`

### The whiteboard on several computers
**Open.** The drawing stays on the computer of its workspace. Several windows on one server are merged already; what is missing is the way between computers, and who may see the drawing.
*From* `local/excalidraw-whiteboard.md`

### The board as an office
**Removed.** Each active task was a figure at a desk, with a bubble when it waited or failed. It used only the stream of tasks. It worked better as a strip below the board than in place of it, and figures that walked about without a reason distracted. The pictures were bought and may not be passed on, so a new version needs pictures with a free license.
*From* `local/pixel-agents.md`

### A desktop app with a symbol in the menu bar
**Removed.** It gave Wallfacer its own window, and a symbol with the number of running and waiting tasks, the cost of the day and the switches of the automation. Nobody had the time to build, sign and support it for three systems. The window caused most of the trouble. With Wails 2 it had another origin than the server, so the check against forged requests refused every change; it did not pass on the WebSocket of the terminal; and there was no public interface for the symbol. Electron was rejected for its size. A symbol alone, which only asks the server, was not tried and avoids most of this.
*From* `local/desktop-app.md`

### What a page shows first follows from what exists
**Decision.** Without specs, Plan is a chat; without tasks, the Board is a field to write one. The page follows the repository and not a switch. It is called Plan and not Specs, because people without a technical background understand it, and a spec is only one result of planning.
*From* `…/spec-planning-ux/chat-first-mode.md`

## Runs elsewhere, and a server

### An unattended agent on a shared machine gets a model key and access to git, and nothing else
**Decision.** Pull requests, notifications, CI and deployments are done outside, with credentials that the agent never sees. The sandbox keeps nothing after the task, and its network and file access are checked against a policy and logged. Rejected were a virtual machine for each person with all their credentials, because one break-in reveals all of them; code that writes the credential files of each tool, because there is no end to the formats; and a wrapper around each outside service, because that is an integration platform. An agent on a person's own computer is deliberately allowed more.
*From* `cloud/multi-tenant.md`

### Credentials are added to a request by a proxy
**Decision.** A token in the environment of an agent can end in the middle of a turn, has to be made again for each turn, and can be read by any code that the agent runs. [Latere integration](cloud/latere-integration.md) has the current plan.
*From* `identity/agent-token-exchange.md`, `cloud/latere-integration/cella-runtime.md`

### Git carries the work of a remote task
**Decision.** Not a shared file system; [the hosted executor](cloud/latere-integration/topos-remote-executor.md) has the reasons. If a hosted board needs repositories on a server, treat each clone as something to throw away and fetch again, with partial clones (`--filter=blob:none`) to make that fast.
*From* `cloud/tenant-filesystem.md`

### A remote task on a private GitHub repository
**Open.** A hosted session can push only to the platform's own git host. Three ways were compared:

- The platform's host has a mirror, and Wallfacer fetches the finished branch, pushes it to GitHub and opens the pull request with the person's connection. This needs nothing new from the platform.
- The platform adds the GitHub credential to requests that leave the session. This is the cleanest, but the platform has no such feature.
- Only public repositories, with the patch sent back as a message. This is too narrow.

What **Changes**, the files and landing show for a task without a working copy is open.
*From* `intent/github-integration/cloud-remote-fix.md`

### Hosted agents of other vendors
**Open.** Remote runs go to the Latere platform only, by decision of the maintainer. If users ask for a second one: such a service is a session with an event log and states, and not a process with output and an exit code, so it belongs beside the code that follows a run and not behind `executor.Backend`. Claude Managed Agents needed an API key and reported no cost. Antigravity had no way to bring in a repository. Neither was checked again since.
*From* `cloud/claude-managed-agents.md`, `cloud/antigravity.md`

### Products share the client of an API, not an abstraction over sandboxes
**Decision.** One product runs the agent outside the sandbox and sends it many small commands; another starts the agent inside and follows it until it ends. One interface for both would fit neither. The owner of the API should publish its client.
*From* `cloud/latere-integration/shared-cella-client.md`

### A stable API for scripts and CI, with webhooks
**Open.** A small, versioned set of routes for tasks and specs only, never for settings, credentials or the terminal. Signed webhooks would say that a task was created, started, waits, is done, failed or was cancelled. Today a program can use the console's API with the server's key, but any release can change it. The plan was dropped because it gave Wallfacer its own store of API keys; take it up with the credentials that the server already accepts.
*From* `cloud/tenant-api.md`

### Tasks in a database, large outputs in object storage
**In part.** All data of tasks goes through one interface with tasks, events and named blobs. Only the version with files exists. Planned were Postgres for tasks and events, object storage for the output of turns, one part that sends each blob to the right place by its name, and a command that moves existing data once, with a trial run and a mark against moving it twice.
*From* `foundations/storage-backends.md`

### Operating the server
**Decision.** A migration that fails halfway marks the database as unfinished, and every later start is refused until somebody repairs it by hand; plan the repair before a risky one. Images are built and deployed by CI and not from a developer's computer, which was kept busy until the end and had to emulate another processor.
*From* `cloud/latere-integration/coordination-plane/postgres-store.md`, `cloud/local-build-deploy.md`

## Comments of a team

### Comments that are also kept in the repository
**Open.** The threads on a spec could be written to a file such as `.wallfacer/comments/<spec>.ndjson`, one record on each line, and read back from it. A team could then take its comments to another server, and write comments without a connection, which fails today. Records have fixed ids and places are stored as hashes, so reading the same file twice changes nothing. The first version should export only when a person asks. What happens when one comment was edited on both sides is open. [The coordination plane](cloud/latere-integration/coordination-plane.md) promises this step.
*From* `cloud/latere-integration/coordination-plane/spec-comments/git-export.md`

### A lost comment that can be put back
**Open.** When the lines of a comment are gone, the console lists it with the words it was about. A person could put it on a line that exists now, mark it as no longer relevant, or open the file as it was. The stored place has fields for the commit and the file version, but nothing fills them. With them, `git diff` could give the exact new place before the search by similarity begins.
*From* `cloud/latere-integration/coordination-plane/spec-comments.md`

## GitHub and commits

### No list of pull requests and issues for its own sake
**Removed.** A page with a repository picker was gone within two days. The repository follows from the git remote, and a general list repeats what GitHub shows better. What came back starts from the work: **Shipping**, and issues as a choice for a new task. Before a list from another service is added, ask what the person decides with it in Wallfacer.
*From* `intent/github-integration/read-surface.md`, `intent/github-integration/repo-selection.md`

### The repository's pull request template, and drafts
**Open.** A project that requires a form for its pull requests would get it filled in, and a person could show unfinished work without asking for a review. The server can open a draft, but the console does not offer it, and nothing reads a template.
*From* `intent/github-integration/pull-request.md`

### Every change is a commit that says where it came from
**In part.** A finished task, a round of a chat and a file saved in the console each make a commit, with trailers that name the source, so that an undo needs no other record. Missing are an undo for a saved file, and a way to collect several saves into one commit.
*From* `intent/intent-commits.md`

### Commits are stored before the working copy goes
**Decision.** If the commits and patches of a task cannot be stored, its working copy stays and the failure is shown.
*From* `local/task-commit-history.md`

## Sign-in

### Mistakes with sign-in that can happen again
**Decision.**

- A failed check of a token must not end the session. Together with a forced sign-in, that sent the browser around in an endless loop. The request goes on without an identity.
- A change of organization answers with an address and not with a redirect. `fetch` follows a redirect by itself, so the page does not change.
- Wallfacer checks the membership before the change, because latere.ai ignores an organization that the person is not in and reports no error.

*From* `identity/authentication/implementation-followups.md`, `identity/authentication/org-switching.md`

### Owners and names that are missing
**Open.** Tasks from before the first sign-in are shown to every person who signs in on that computer without an organization; they could be given once to the first account. The history of a task names the person who acted, but not which automation started, tested or accepted it.
*From* `identity/local-account-isolation.md`, `identity/authentication/task-event-actor-sub.md`

## How the code is kept

### Repetition that was left on purpose
**Decision.** Each of these was drafted and refused, because the shared code would have been longer or less safe: one registry for agents and fleets (think again when a third kind of file that users write appears), one function that updates any field of a task, one check for required and optional sign-in, the helper for server-sent events for logs that are plain text, and one type for all small caches. A plain change of a field goes through `PATCH`; routes that run git or an agent stay apart, because they fail in their own ways.
*From* `local/backend-redundancy-cleanup.md`

### Names in git history and stored data are not changed
**Decision.** When the chat was renamed, the trailers `Plan-Round:` and `Plan-Thread:` and the scope `(plan)` stayed. Undo finds earlier rounds by them, and commits of users cannot be rewritten. Fields such as `sandbox` in stored tasks keep their names for the same reason.
*From* `shared/agent-session-vocabulary.md`

### Screens are checked by rules, not by comparing pictures
**Decision.** Fonts and drawing differ between computers, so a comparison of pictures fails without a fault. `make ui-test` measures positions, names and contrast in a real browser.
*From* `local/visual-verification.md`

### The server writes its mode into the page
**Decision.** One build of the console serves the local and the hosted server. The wrong content never shows first, and both can be tested with one build.
*From* `local/vue-frontend-migration.md`

### The spec skills are a plugin, and the chat has its own commands
**Decision.** The skills are in `latere-ai/claude-plugins` and work on files alone. The commands of the chat are a second set on purpose, because the chat knows which spec is open. Naming the plugin in a project's `.claude/settings.json` did not load it into `claude -p`.
*From* `shared/spec-workflow-plugin.md`

### When the repository moves to another organization
**Open.** The import path is served by the site of latere.ai, which names the owner of this repository in `vanityOwners`. That entry goes when the repository moves to `latere-ai`.
*From* `local/rebrand-module-path.md`
