# Automation

This page explains the background jobs of the server: those that move tasks across the board without a person, the clock of the routines, the summaries, and the breakers that stop a job that keeps failing. The user's view of the same switches is in the guide [Automation](../guide/automation.md).

Wallfacer has no job queue. Every run of a task and every background job is a goroutine of the server. Runs spend their time waiting for a model or for git, so there is no pool of workers. What limits the number of agents is described under [Parallel Tasks](#parallel-tasks).

## The Watchers

A **watcher** is a loop that looks at the board and acts on what it finds. Every [open workspace](workspaces-and-config.md#open-workspaces) has its own set. `Board.automate` in `internal/core/board.go` starts them when the workspace opens, after its [interrupted tasks are settled](task-lifecycle.md#crash-recovery), and they end when it closes.

| Watcher | Looks at | Does | Switch |
|---|---|---|---|
| messages | Tasks that stand still and have unread messages | Has them go on, see [Messages](#messages) | None, always on |
| auto-promote | Backlog | Starts the task | `autoimplement` |
| auto-retry | Failed tasks | Puts the task back into the backlog, see [Auto-Retry](task-lifecycle.md#auto-retry) | None, always on |
| routines | Routine cards | Starts a task when a routine is due | Per routine |
| auto-submit | Waiting tasks whose work is done | Accepts it | `autosubmit` |
| host | What GitHub says about the branches and pull requests of the tasks | Sends it to their agents, see [What the Host Says](#what-the-host-says) | `repair` |
| production | The sources of errors | Makes events of new errors, see [Issues and Errors](#issues-and-errors), and tells the person | The choice of the source `errors`, for the events |
| issue-labels | The open issues with the label of the source | Makes events of them, see [Issues and Errors](#issues-and-errors) | The choices of the sources `github` and `linear` |
| inbox-events | Events that no agent has read | Has an agent write the task, and creates it where the person wants that | The choice of the source |
| release | What waits for a release, and what the host says about it | Makes the release that is due, see [Releases Without a Person](#releases-without-a-person) | `release` |
| issues | Tasks whose work has landed and whose issue is still open | Closes the issue, see [A Task for an Issue](shipping.md#a-task-for-an-issue) | None, always on |
| needs | Tasks and landings that go no further without the person | Tells the person, see [Telling the Person](#telling-the-person) | `WALLFACER_NOTIFY_WAITING` |

Whether accepted work is pushed is not a switch but the way in which the work of a workspace lands, see [Commit Pipeline](git-worktrees.md#commit-pipeline).

All switches are off at first, are stored with the workspace, and are changed with `PUT …/automation`, where `…` is the [address of the workspace](api-and-transport.md#the-address-of-a-workspace). Switching something on runs its watcher at once.

`automation_rows` in the state of the workspace names the switches that can do something there (`internal/core/automation_rows.go`). The console shows these and no others, on the board and in the settings, by one component (`frontend/src/board/AutomationSwitches.vue`). A switch without a row keeps its choice and does nothing. Whatever changes what is possible publishes `boards.settings`, so an open page has the new list at once.

### What Always Holds

- **Every workspace is automated, whether somebody looks at it or not.** A watcher belongs to one board and acts on its tasks only, by the switches of that board. A switch that is on keeps the workspace open, and `App.StartAutomation` opens all workspaces once at the start, so this also holds after a restart. A workspace whose folder is not there, such as one on a disk that is not connected, goes on when somebody opens it.
- **A watcher looks twice.** The first look may be slow, because it can ask git, and holds no lock. The second is taken by `internal/work` in the same step as the change. A watcher that has asked git hands in the task as it was then (`Accept`), and one that has gone by the store a condition (`Start`, `GoOn`). When the task is another one by now, nothing happens, and the watcher looks again with its next pass. The requests of a person go through the same methods and are refused with `task_changed`. One slow repository would otherwise hold up the replies in every workspace.
- **A watcher never misses work for good.** Most wake up when the store changes and also at a fixed interval, because a change can be missed and because dates and commits on a remote do not change the store. The intervals are in `internal/constants`: 60 seconds for auto-promote, auto-retry and needs, 30 for auto-submit, 60 for issues and 2 minutes for issue-labels, inbox-events, release and host, which have nothing in the store to wake them: a branch is pushed, and a pull request merged, somewhere else.
- **A closed board has no pass under way.** A pass that a request has started (`startPasses`) ends with the board, which is no failure.
- **Work behind its branch is accepted.** Nothing brings waiting work up to date by itself, because that would change a diff that somebody has read. The [line of merges](git-worktrees.md#commit-pipeline) syncs it and runs the hooks on the result, so auto-submit only looks for conflicts that nobody has solved.
- **Work that a hook has not passed is left alone.** `isLeftToPerson` keeps auto-submit from a task whose agent was cut off, or whose [hooks](hooks.md#when-the-agent-is-done) or [review](hooks.md#how-a-review-runs) have not passed the work (`Task.NotPassed`).
- **No switch judges work.** What has to be good before it lands is a hook of the workspace, so it holds for a person who accepts as well.

### Starting Tasks

Auto-promote fills the free places in the backlog's order: first the task that the longest chain of others depends on, then the higher one, then the older one. It passes over routines, tasks whose date is in the future, tasks that depend on one whose work has not landed, and tasks that a [chat](plan-mode.md#chats-about-a-task) is changing. A timer is set for the next date, so that a scheduled task starts on time.

If an answer is cut off because the model reached its longest answer, the server switches `autoimplement` off for the workspace of that task, in memory. Continuing would mostly cost money.

### Messages

The watcher `messages` (`internal/core/automation_messages.go`) runs whatever the switches say, because whoever wrote a message wants it read. It looks at every change of the store and does four things:

1. It tells the tasks that have asked one that is over what became of it (`Store.SettleLetters`).
2. It has the tasks go on that a person has written to and that could not go on at once, for example because their work was landing or the server had stopped. This needs no free place.
3. It has the waiting tasks go on that another task has asked something, or answered, and those that have news of their [parts](task-lifecycle.md#parts). This needs a free place, like a task of the backlog, and comes before the backlog.
4. It starts the parts that nothing holds (`Store.ReadyParts`), after those of the third step and before the backlog, because work that has begun should end. No switch is needed: whoever has started the task wants all of it done.

The place that an agent leaves is for whom it calls with its end. So a part does not start while an answer or news waits that has come since the watcher looked, and a task of the backlog not while either of them does (`goOnFirst`).

A task that has had its [turns without a person](task-lifecycle.md#messages-between-tasks) stays.

A task whose agent waits for an answer is not finished. The watcher auto-submit passes over it.

### What the Host Says

The host watcher does by itself what a person does with "Fix" on the shipping page, for a branch and for a pull request, through the same functions (`repair` and `tellOf` in `internal/core/shipping_tell.go`). `repair` is the switch for all of it: checks that failed, conflicts, and reviews.

- **Each piece of news is sent once.** Its name, such as `checks:<commit>` or `review:<id>`, is stored in the `told` list of the task together with the message, so neither a restart nor a press sends it again.
- **A review by somebody who may not write to the repository is never sent.** Its text could tell the agent to do anything. The person can send it with a press.
- **A branch is repaired only when a task can be the reason**, and once for each failure. If the repair does not help, or the commits are all by people, "Fix" is left to the person.
- **A repair that does not help has an end.** Each push of the agent has checks of its own, which are news again. A turn that no person has asked for counts in `Task.Alone`, like one that another task has started, and after the [turns without a person](task-lifecycle.md#messages-between-tasks) the message stays in the mailbox. The task then needs its person.
- **A task that failed, or whose agent was ended in the middle of its work, does not go on.** The message waits in its mailbox.
- **Work in pull requests is followed also with the switch off**, because it was accepted; see [What the Watcher Does](shipping.md#what-the-watcher-does).
- **A message to a waiting task needs no free place**, as when a person sends it. A new task for a repair needs one, and waits in the backlog without it.

### Issues and Errors

An issue with a label and a new error in production are **events** (`automation.Event`). An agent reads one and writes the task that it asks for (`automation.Proposal`). The person creates that in the Inbox, or has chosen before that it is created without them. The design is in the spec [Issues and Errors Come to the Inbox](../../specs/shared/inbox-triage.md).

```
lookForIssues   (inbox_issues.go) ─┐
eventsFromErrors (inbox_errors.go) ─┴▶ Book.Put ▶ readEvents ▶ triage.Read ▶ Book.Read ─┬▶ GET /api/inbox ▶ POST …/inbox-events/task ─┐
                                                                                       └▶ createsFrom ─────────────────────────────┴▶ taskFromEvent
```

The files are in `internal/core/`. What waits, what was decided and how much was read today is in `automation.json` beside the tasks, the `Book` of `internal/automation`. The choices of a workspace are in `workspaces.json` (`automation.Inbox`), a source each for `github`, `linear` and `errors`: `off`, `ask` or `create`.

- **The agent has no tools** (`internal/triage`). What it reads can be by a stranger. It answers with the files and words that it wants to see, gets them from the last commit (`internal/codebase`, which asks the [place](architecture.md#the-border-to-the-code)), and answers with the task after six rounds at the latest. Reviews of pull requests work the same way.
- **What it has written is a quote** in the prompt of the task (`triage.Prompt`), as the issue or the error itself is.
- **One decision for each, ever.** The tasks of the workspace say what they are for (`About`), also archived and cancelled ones. The book has what outlasts a deleted task, and the issues that were ignored. An error is ignored where the page Shipping does that. A task is made first and noted then: when the server stops in between, the next look finds the task. All open workspaces are looked at (`everDecided`), because two can have the same repository, and also the names that an issue in Linear had in other teams.
- **Twenty issues and ten errors in 24 hours** are read in a workspace (`mostRead`). In an outage hundreds of errors have one reason. The others are in the Inbox as they are, an issue after ten minutes.
- **At most twenty issues** wait or are open tasks that were created without the person (`mostFromIssues`). The issue that has waited longest is first.
- **A failure of the account is none of the event.** The watcher has the breaker `events`, and what stops it is the `problem` of the source. Only an answer that is no task counts as a try. After three the event waits for the person with its own text.
- **A task with the same subject keeps the person in it.** With `create` such an event waits as with `ask`.
- **A rule of the organization against starting holds `create`** (`createsFrom`). `held_by` names the organization for the page.
- **An address that is down is no event.** It often ends by itself, and mostly the reason is not in the code.
- **No errors on the board of a team**, where each computer would have the same error read. Of issues, only those that are assigned to the person count there.
- **The label says who wants it.** Everybody can write in the issues of a public repository, and an issue template sets labels in the name of whoever fills it in. So a tracker says who has set the label last (`ReadLabelled`): on GitHub a person who may write to the repository, in Linear a person and no integration.
- **They vouch for what was there at that moment** (`issues.Asked.Vouched`). When an outsider has changed the title or the text later, the issue is left until the label is set again. Comments that outsiders have written or changed later are left out. Such an issue is read again only when it changes.
- **A label that is nowhere is refused** when it is set (`issue_label_unknown`). It would wait without a word.
- **A task without a person is made in the name of the workspace**: its `created_by` is that of the record. One from the Inbox is made in the name of whoever pressed the button.

### Releases Without a Person

`makeReleases` in `internal/core/automation_release.go` makes the release that is due. The version and the notes are those that the dialog begins with ([`Source.Draft`](shipping.md#what-is-not-released)), and it is made by the same function (`makeRelease`). The switch `release` is `off`, `merge`, `day` or `week`, and is stored with the time of the choice (`shipchoice.Alone`).

- **What is due follows from git** (`shipping.Source.DueRelease`): the last release is the newest version tag, and what waits are the commits after it. There is no clock of ours, so a computer that slept for a week makes one release, one that somebody else has made counts, and a restart changes nothing.
- **A choice releases nothing at once.** `merge` counts from commits that are newer than the choice, and `day` and `week` from the choice when the last release is older.
- **A branch that fails is not released**, also when an older commit has passed. While GitHub gives no answer nothing is due, because the branch could fail.
- **The first release is for the person**, because nothing shows how versions look there.
- **It is noted before it begins**, as an `Attempt` in `automation.json`. When the server finds one without an end, it looks whether the remote has the version. If not, that is a failure, because a command could have done half of its work.
- **A commit whose release has failed is not tried again.** The page Shipping has the reason as `failed_release`, the person is told, and the next commit is tried. A release that the person makes ends the failure.
- **Nothing was tried** while the hooks for after a release are not allowed or the person has changes in the folder that the command works in. It is looked at again later.
- **Tags are fetched before it is decided.** When the remote refuses a version that it has by then, another computer was faster, which is no failure.
- **A rule that leaves releases to the owners** holds the switch of everybody else.

### What Waits for the Person

`Board.waiting` (`internal/core/waiting.go`) decides what goes no further in a workspace without somebody: tasks, messages, hooks to allow, changes and branches at a host, deployments, releases, hooks after one, errors in production, a paused line, and the proposals of notes. It is the only place that does. `GET /api/inbox` (`App.Inbox`), the numbers of the console, the notices and the [daily summary](schedule.md#the-day) read its answer. What Shipping shows as waiting is decided once as well, where the page is built (`Coming.Waits`, `FailureNote.Waits`, `Deployed.Waits`, `ErrorNote.Waits` in `internal/shipping/`), and `shipping.WaitingIn` takes from there what the Inbox needs.

- **It asks nobody.** The console asks for the Inbox again and again, so an answer must not cost a question to GitHub or to a source of errors. It has what they said last (`States.Last`, `Desk.Last`). GitHub is asked by whoever shows Shipping, as before, and by automation; the sources by their watcher. So a review that is wanted in a workspace at which nobody has looked since the server started is not in the Inbox yet.
- **It keeps no workspace open.** A board that is open is asked without counting that as a use (`App.whileOpen`). A board that closes leaves behind what waits in it for those who have asked within the last hour (`atRest` in `internal/core/inbox_rest.go`), because nothing there changes before it opens again. What is left behind is good for an hour. Then the board is opened once more, which asks its sources of errors.
- **What usually ends by itself gets ten minutes** (`endsByItself`): work that auto-submit should accept, a pull request that the next look at the host merges, and a remote that does not answer. In the Inbox they count from the last change of the task or the pull request, or from the first work of the line, because no watcher has to run for the answer.
- **One step is one item.** A pull request whose task waits as well is not listed beside it.
- **A workspace that cannot be read** is named in `unread` and does not keep the others from the answer.

In the console `useInboxStore` (`frontend/src/inbox/inbox.ts`) has the answer, for the page and for the numbers of the navigation alike.

- **It asks again** when a task of the open workspace changes its status, or changes at all while no agent works on it, when the stream says `production` or `counts`, and when Shipping has a new answer: at most once a second. What comes up in a workspace that is not open has no stream, so it asks each minute as well while the window is seen.
- **The row of a task** says what its card says (`reasonOf`), from the task as the stream has it. `why` stands for the other kinds, and for a task that is here because of what came after its merge.
- **On a phone an entry is a card** (`InboxCard.vue`), with the look of those on the page of a project (`ui/ListCard.vue`). `useEntry` (`inbox/entry.ts`) has what a row and a card both say.
- **The step** of a row (`InboxStep.vue`) is the button of the page that the thing is on. That of a task is the first of `useSteps` (`task/steps.ts`), which a card has all of. What a button is called and asks before it acts depends on the settings and rules of its workspace, and the console has those of the open one only. So rows of another workspace have only steps that lead somewhere.

### Telling the Person

The watcher `needs` (`internal/core/needs.go`) says when work begins to need its person, and the host watcher says when a branch begins to fail. Both are settings of the person and not of a workspace, and both are off at first. The message goes to the [crier](schedule.md#bringing-a-message-to-the-person), which a server for several people does not have.

- **A task needs somebody when nothing else will move it.** `whyItNeedsPerson` passes over what another watcher will act on: a failure that auto-retry takes, an answer that is due, a landing. A watcher whose breaker is open acts on nothing, so its tasks do need the person.
- **Each unread message of a member of the organization is a need of its own**, also about a task that is archived; see [What others see of a workspace that is shown](auth-and-identity.md#what-others-see-of-a-workspace-that-is-shown).
- **A board of a team** has needs that no task here stands for (`newsOfTeam`): somebody asks the person to take a task, has written about one that the person wrote, or has finished it.
- **A notice says what happened and what to do** (`stop.said`). The Inbox has only the first of the two, because each of its items has a button.
- **What usually ends by itself** has to last its ten minutes since the server saw it.
- **A branch that fails and an error in production** have settings of their own, so this watcher passes over them.
- **A line that stands still is told once for its repository**, not for each task in it.
- **The first look is no news.** It only notes what there is, when the board opens and when the person switches it on. A host and the board of a team can answer long after that, so their first answer is no news either (`Board.heard`). What is noted is in memory, so what begins while the server is off is not told.
- **A workspace stays open for two hours after a landing** (`checksTake`) while the person follows failures, because the checks end when nobody looks any more.

### Parallel Tasks

Each workspace has a limit for tasks and one for the commands of [hooks](hooks.md), `max_parallel` and `max_checks` in its record. A limit of 0 means none. Without a value of its own, the workspace uses `WALLFACER_MAX_PARALLEL` and `WALLFACER_MAX_CHECKS`. Without those, three tasks and two commands run at a time.

The limit holds for starting a task, by the watcher or by hand, and for a turn that another task has caused. A task that a person starts while there is no room gets the time as `queued_at` and stays in the backlog (`held.queue` in `internal/work/start.go`). The watcher `auto-promote` starts these first and in their order, also while auto-implement is off, and looks neither at their date nor at what they depend on, because the person has decided. A task that the agent of a chat starts gets no such place: it has `starts_when_ready` and starts like those of auto-implement, when it is ready and there is room. `PATCH …/tasks/{id}` with `{"status":"backlog"}` takes either start back. Messages of a person, resume, sync, commit and routines are not limited by it.

Because several workspaces work at once, one more number counts for all of them together: `WALLFACER_MAX_AGENTS`, 8 when it is not set, and 0 for no limit. It works in two places:

- The executor lets that many agent processes run and makes further ones wait. This counts every agent, also those that write titles and summaries.
- The automation starts no task while as many run in all workspaces (`held.room` in `internal/work/work.go`). They stay in the backlog, where a person sees them, instead of waiting for a process. Starting a task by hand asks the limit of its workspace only.

### Submitting

Auto-submit accepts a waiting task when its agent ended normally, no hook and no review is against the work, and the working copies exist and are free of conflicts (`readyToSubmit`). How far they are behind their branch does not count, see [What Always Holds](#what-always-holds). The review of the workspace is no condition: it runs in the landing, as for work that a person has accepted.

Work that has something not checked, or not since the files have [changed](task-lifecycle.md#evidence), is never accepted by automation (`Evidence.LacksSomething`), whatever a review has found. Only a person can. The number is right for every task that waits: the store counts anew when a task begins to wait, when the text of one that waits is changed, and when a task of an earlier version is loaded (`countEvidence`). So a requirement counts as not checked also when no agent has handed in any [evidence](task-lifecycle.md#evidence). When there is no requirement either, neither given nor listed by the agent, the task has `Evidence.Nothing`, and waits too.

Only a task without a changed file has nothing to show and goes on (`Task.Unchanged`). The runner sets this at the end of a run, when no working copy differs from the commit that the work begins at, and takes it back when the next run begins. So it is not set after a run that has ended with the server, nor for a task that waits since a version without evidence.

A landing asks the same again of work that automation has accepted (`wantChecked`), before its first step. The agent can have changed the work since, because of a conflict or a hook that failed. The task then waits for its person with the problem `changed`, and nothing is published. So the store counts also when a run ends in the line. What a person has accepted lands as it is. A pull request of such work is not merged either as long as something in it is not checked, since the board of a team can change what is asked for (`mergePulls`); a merge that somebody has asked the host for is theirs.

## Routines

A routine is a task with the kind `routine`. It never runs itself. Whenever it is due, the server creates a new task with its text and settings, tags it `spawned-by:<routine id>`, and starts it at once, without passing through the backlog. A new idea every morning, for example, is a routine whose prompt asks for ideas.

The timers are in `schedule.Engine`. `reconcileRoutines` in `internal/core/routines_engine.go` compares them with the cards after every change of the store, and is the only place that sets them.

- A routine has an interval or a time of day (`RoutineDaily`), never both.
- **An interval** is counted from the last run, or from the creation. The shortest is one minute. A routine that became due while the server was off runs once at the next start.
- **A time of day** has the name of a time zone, so that nine o'clock stays nine o'clock when the clocks change. A time that the change leaves out is taken an hour later, and one that comes twice is taken once. `Daily` in `internal/schedule` computes it. A missed run is made up for once, while it is nearer than the next one; later it would do the same work twice in a short time. It counts from the last run or from `RoutineSetAt`, when the time was chosen or the routine switched on, so a new time does not make up for a run of today.
- The timers follow the clock on the wall (`schedule.Clock`). Those of package `time` stand still while the computer sleeps, and would start the work of the morning hours later.
- A routine with a next time keeps its workspace open, so it runs whether somebody looks at the workspace or not.
- A routine that is switched off, cancelled, done, failed or archived has no timer. When a timer fires for such a card, it removes itself.
- The time of the run is stored before the task is created. A run that cannot be created is therefore not repeated until the next interval.

Cancelling a routine cancels its unfinished tasks. Cancelling its last unfinished task switches the routine off, because it would otherwise come back at the next interval.

## Keeping the Computer Awake

`internal/awake` keeps the computer from going to sleep by itself while the server runs. A `Keeper` holds what the system gives: `caffeinate` on macOS, `gnome-session-inhibit` in GNOME, `systemd-inhibit` elsewhere on Linux, and a thread with `SetThreadExecutionState` on Windows. The programs run a `cat` whose input is a pipe of this process, so a hold ends with the server also when that is killed. A program that begins and is then refused is an error, because `run` waits until the `cat` has been reached.

`GET /api/env` says whether the computer is kept awake now, and not what the setting wants. So the switch is off where nothing can keep it awake.

## Looking for a Newer Release

`internal/newer` asks at the start and then once a day which release is the newest. A `Looker` works between `Look(true)` and `Look(false)`, which also ends a question that is on its way and forgets what was found. What it found is only in memory, so nothing of it is left after an update.

- **It asks as `install.sh` does**: for the address of the newest release, which leads to the page of its tag. The API of GitHub refuses after 60 requests an hour from one network.
- **It sends nothing but the name of the program.** Its HTTP client is one of its own, because the usual one puts the headers of a trace into each request.
- **A program without a version never asks.** So a development build does not, and neither does a server in a test.
- **An answer that fails is logged once** and asked for again a day later. A release that is already known stays known.
- **The command for the update names the folder of the program**, unless `install.sh` takes that one by itself. There is none on Windows, and none for a program that is not called `wallfacer`, because the script would put a second one beside it.

`GET /api/config` has the release as `newer`. The console reads its configuration when it opens, when the server is back, after a change of the settings, when somebody comes back to its window, and once an hour while they look at it.

## Oversight

Oversight is the summary of what an agent did, divided into phases. It lets a person check a result without reading the whole output. `GenerateOversight` in `internal/runner/oversight.go` writes the record of the turns (`turnrecord.go`) and has the agent Oversight read it.

The record has, for each turn, what the agent said, every tool with its input and its answer, and what failed. It is as complete as the events, in which a long answer of a tool lacks its middle. Each entry has a number, counted through all turns. The agent answers for each phase with the number at which it begins, a title and a sentence or two. The turn and the time of that entry come from the record (`phasesOf`), and by them the console puts the steps below their phase (`frontend/src/task/open/story.ts`). The agent does not list what was read or run, which would be most of what it writes and is there already. A template of the person's own can ask for the time instead of the number.

A short record stands in the prompt; a longer one is a file for each turn, see [Long Material](workspaces-and-config.md#long-material).

It is made when a run hands the task to its user, so when the task begins to wait. A task that fails or is cancelled gets none at that moment.

What is missing is written when the workspace is opened, for ten tasks each time and the newest first (`DescribeTasks` in `internal/runner/describe.go`): the summaries of tasks on which agents have worked and work no more, and the titles of tasks that have none, but not those of the runs of a routine. One agent works at a time, with the small model. The first one that fails ends the round, because the reason is often one that all tasks have, such as an account without a sign-in. Its task is marked (`Undescribed`) and not tried again. It keeps its try when no program is ready or the account is at its limit.

It is about the work: the turns of hooks, a review among them, are left out of the record. A summary keeps when the last turn began that it tells of (`UpTo`), and is not written again while that is still the last one, such as after a review.

Only one summary per task is made at a time. The task does not wait for it, and a summary that fails changes nothing but its own status (`generating`, `ready` or `failed`).

## Circuit Breakers

A breaker stops something that keeps failing, and lets it try again later. There are two kinds.

**The launch breaker** counts agent processes that could not be started. One that starts and crashes later does not count. After `WALLFACER_CONTAINER_CB_THRESHOLD` failures in a row (5) no agent of a task is started for `WALLFACER_CONTAINER_CB_OPEN_SECONDS` (30), and auto-promote and the retry after a crash wait as well. Then the breaker admits one attempt. A success closes it, a failure blocks again, and after one that a person stopped the next is tried at once. The names say "container", but the agents are ordinary processes.

**Each watcher has a breaker of its own**, except for the one of the routines. After an error the watcher rests for 30 seconds, and after each further one twice as long, up to five minutes. One success ends this. The others go on, and so does everything that a person does by hand. The breakers belong to the workspace, so an error in one does not stop the automation of another. A commit that failed after auto-submit counts against auto-submit. `GET …`, the workspace itself, lists the states in `watcher_health`, and its [stream](api-and-transport.md#the-stream-of-tasks) tells when a rest begins and when it is over. The console says so at the switch of the step (`useStopped` in `frontend/src/board/automation.ts`); the retries have no switch, so theirs is in the answer only.

## Adding a Watcher

Write it as a method of `Board` and start it in `Board.automate` through `Board.startWatcher`, which ends it with the board. Wake it with `b.Store`, and act on the tasks in `b.Store` only. Change them through `b.Work`: hand in the task as it was when you asked git about it, as `Board.submit` does, or a condition. A change that is refused (`work.IsRefusal`) is no failure, and every other error goes to the breaker. Add a breaker to the list in `newBoard`. If it has a switch, add the switch to `Board.busy`, or the workspace closes while the switch is on.
