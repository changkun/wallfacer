# Changelog

Every tag has a section here, and the section is the body of the GitHub
release. A tag without one is refused at the pre-push and fails the release
workflow. Write under `Unreleased` as work lands; `lateregate release vX.Y.Z`
turns that into the tag's section, commits, tags and pushes.

A section says what changed for whoever uses the release, not what was
committed: the commit log already holds that.

## Unreleased

Wallfacer now works for a team as well as for one person, and shows more of what an agent did
before you merge it.

- **Teams.** Several people share one board, each with agents on a computer of their own. An
  organization can set rules for the work.
- **Models.** You choose a model, and a harness only if you want to. One account is enough, whichever it is.
- **Checks.** An agent shows how it checked its work, other agents and your own commands check
  it before a merge, and a preview starts the app of a task.
- **Projects.** Each goal has a page with the conversation and the work that comes of it. What
  waits for you is in the **Inbox**.
- **Comments.** Write on lines of a spec, of code or of a change, and an agent answers each
  comment.
- **Shipping.** Begin a task with an issue from GitHub or Linear, review pull requests of
  others, and see the errors of the released app.
- **Languages.** The console and the guide are in English and Chinese. They follow your browser, or
  what you choose in Settings › General.
- **On a phone.** Open your board on a phone, and get notifications in Slack.

### Before you update

- **Stop Wallfacer.** The first start converts your tasks, chats and settings, and an earlier
  version that still runs would write over them. Wallfacer notices one only at its own address.
  See "The first start after this update".
- **Finish or cancel the tasks that have begun, if you may want to go back.** This includes
  tasks that failed. Their working copies are converted, and v0.8.0 cannot go on with them.
- **Save files that git ignores.** The first start deletes the files of tasks that have not
  changed for 7 days. Copy what you need out of `~/.wallfacer/worktrees`; "Working copies" says
  what stays.
- **Do not rely on limits.** Time, cost and tokens no longer stop a task. See "Budgets in place
  of limits".
- **Sign in once more** under **Settings › Models**, if you signed in to Claude or OpenAI in
  the settings of an earlier version. A sign-in from the terminal, an API key and a token of
  `claude setup-token` go on working.
- **If you use an account at latere.ai**, look at the bottom of the sidebar after the start. Your
  sign-in is taken over; if your name is not there, sign in once more. See "One account at
  latere.ai".
- **Look at Settings › Models** after the start, if you had chosen a harness or a model.
- **Look at Files in your own agents**, if you made them before v0.7.0 or wrote them by hand.
  One that only reads is now started so that it changes none; choose **Write** if it should.
- **Get a code for a proxy or a tunnel.** The console now asks for one; it is under **Settings
  › Devices** on the computer where Wallfacer runs. If others could open your console in this
  way, make a new key; see "Security".
- **In a team, update the server first**, then the computers of all members. Save the database
  with `pg_dump`, and stop the old server before you start the new one. v0.8.0 does not start
  with a database that this version has changed, and a computer with v0.8.0 gets no comments
  from an updated server.
- **Two things are on at first.** The computer stays awake while Wallfacer runs, and GitHub is
  asked each day for a newer version. "Settings" says how to switch them off.
- **Change scripts that use the API**; see "API".

### New names

| In v0.8.0 | Now |
|---|---|
| **Done** on a task, **Take out**, **Run again** | **Merge**, **Leave queue**, **Retry** |
| **Take back**, **Waits for** | **Revert**, **Blocked by** |
| **Pull**, **Push** beside a branch | **Sync** |
| **Implement**, **Submit** in the automation | **Start**, **Merge** |
| **Repair** and **Revise** in the automation | **Fix**, on if one of them was |
| **Send to the agent**, **Continue in a task**, **Fix it** in Shipping | **Fix** |
| **In progress** on a task | **Running**; the column keeps its name |
| Fleet, harness | Workflow, model |
| Settings › Appearance | Settings › **General** |
| **Prompt** on a task, **System prompts** | **Task**, **Instructions** |
| **Where keys are kept** | **Key storage**, in Models |
| Mission Control | **Map**, in the menu **View** of Plan |
| **Chat** in the sidebar | The page of a project |
| **Notes** and **Whiteboard** in the sidebar | The tabs of **Ideas** |
| **Artifacts** in the sidebar | A tab of **Library**, beside **Files** |
| **Agents** in the sidebar | Settings › **Agents** |
| **Write up** in Notes | **Summarize** |
| **Agenda** and **Week** in Schedule | **List** and **Week**, at the right of **Calendar** |
| **Show it to …** | **Share…** |

### Teams

- **Several people share one board.** The agents of each member run on their own computer with
  their own accounts. Join your organization in **Settings › Organizations**, and press
  **Share…** on the page **Team** of a workspace. See
  [Team](https://github.com/changkun/wallfacer/blob/main/docs/guide/team.md).

- **A task has an author and an assignee.** Leave it to whoever takes it, ask a member, or keep
  it. **Assign…** hands it over with its files, commits, pull request and messages.

- **The server stores what the others have to read**: open tasks with their files and messages,
  projects, notes that you share, and comments on specs with the answers of agents. Code,
  changes and everything else that agents write stay on your computer.

- **Only people who can read all repositories of a board see it**, and only those who can read
  a repository get the comments on its specs. In v0.8.0 every member of the organization saw
  the tasks of a shown workspace.

- **Wallfacer checks this once an hour with your git credentials**, and puts a reference
  `refs/wallfacer/access/…` into each repository for it. To share a board you have to be able
  to push there.

- **You get a notification** when somebody asks you to take a task, writes about one of yours
  or finishes one that you wrote. When somebody changes the text of a task of yours, the
  automation waits until you have read it.

- **A project has a lead, and a board an owner.** They can take a task from somebody and close
  a project.

- **A computer can join several organizations**, also at different servers. Until now, joining
  a second one ended the first.

- **A workspace that you already show stays shown** until you share it or press **Hide**. No
  other one can be shown.

- **`wallfacer auth logout --server <address>` leaves the organizations at that server**, and
  `logout` alone leaves all. `--server` took no address before.

### Rules for a team

- **An owner can set what the organization requires** of work in its repositories: how it is
  merged, who reviews it, what the automation may do, which models may read the code, and who
  makes releases. See
  [Rules](https://github.com/changkun/wallfacer/blob/main/docs/guide/rules.md).

- **A person can bypass a rule and give the reason**, which goes into the commit or the tag. An
  owner can switch this off.

- **Owners see what each member spends in a month** on work in these repositories, and members
  see their own.

- **A computer with v0.8.0 or older does not follow the rules.** **Computers**, on the page of
  the organization, shows which do.

### Models and accounts

- **You choose a model, and Wallfacer finds the program that runs it.** Tasks, chats and agents
  have one field for it. You can enter one that is not in the list by its name.

- **The model is in the text field, beside the button that sends.** **Auto** is the default model
  of the settings. The list names the programs, so you can still choose a certain one: OpenCode
  and Pi run any `provider/model` there.

- **One account is enough, whichever it is.** Claude Code had to be installed before. Reviews,
  steps and costs work with every account.

- **Latere is an account.** Create a key at
  [platform.latere.ai](https://platform.latere.ai/console/keys) and save it under **Settings ›
  Models**. The list then has the models of several makers that this key may use. They need no
  other program: Wallfacer has an agent of its own for them.

- **The agent at latere.ai works on tasks and in chats without a key.** Install the `latere`
  command, press **Sign in** in the row **Latere**, and switch on **Agent** to connect this
  computer. Then choose **Quick**, **Thorough** or **Sustained** as the model. What the agent
  reads is sent to latere.ai and saved there. The guide says how to set it up and what to know
  first, in Configuration under "The agent at latere.ai".

- **Grok Build takes the place of Cursor**, whose program for the terminal has become a part of
  it. Install [Grok Build](https://docs.grok.com/build/overview), or run `cursor-agent update
  --channel grok`, and sign in with `grok login`. What was set to Cursor uses Grok Build now. A key
  is saved under **Settings › Models** or as `XAI_API_KEY`; `CURSOR_API_KEY` is not read any more.

- **Settings › Models takes the place of Harness.** It has the default model, and a row for
  each account with **Sign in**, **Test** and the fields for a key. Other models for reviews
  and titles are set in `~/.latere/.env`, and shown here once they are.

- **Titles, summaries and commit messages cost much less**, because a small model of your
  account writes them.

- **A sign-in lasts.** **Sign in** starts Claude Code or Codex, which keep it and renew it.
  Until now it ended within hours.

- **A key from the environment of the terminal no longer counts before your sign-in.** Runs
  were paid with it until now. To go on with it, save it in the settings.

- **The API key and the API base URL of OpenAI now reach Codex.**

- **The harness Topos is written anew, and is no choice of its own any more.** It stopped after 16
  steps and called the work finished. Now it works to the end, goes on with the same
  conversation, follows `AGENTS.md`, and says why when it cannot go on. A task or an agent that
  has it keeps it. As the default in the settings it becomes Claude.

- **`CLAUDE_DEFAULT_MODEL` and `CODEX_DEFAULT_MODEL` are only in `~/.latere/.env`.** They
  still set the default model of an account.

### Budgets in place of limits

- **No task is stopped because of its time, cost or tokens.** Until now a run had 60 minutes,
  and one that was cut left half a change. **Raise the limit** is gone.

- **A task can have a budget** in minutes and US dollars. The agent knows it and brings its
  work to an end when little is left. A limit that you had set is kept as the budget, except
  for the 60 minutes.

- **To keep costs down**, set a limit at the provider of your model, or have fewer agents work
  at the same time. Reviews have no limit of tokens any more.

- **An agent that prints nothing for two hours is stopped**, and its task waits for **Resume**.

### Tasks and the board

- **A new task is one text, with the model and the start in it**: it waits in the **Backlog**, starts
  **Now**, at a **Date**, or again and again with **Repeat**. **+** adds files, a workflow, tags,
  requirements, a budget and what blocks the task.

- **A task can begin with an issue** on GitHub or in Linear. The issue is closed when the work
  is on the default branch, unless you switch that off. For GitHub, your app there needs one
  more permission, **Issues: Read-only**.

- **You can give an agent files.** Drop them on any text or paste a screenshot, up to 20 files
  of 25 MB each. They get into no commit.

- **View arranges the board** as columns, a list or lanes, and groups and orders the tasks.
  The order by the `impact:` tag is gone: nothing gives a task this tag any more.
  **Trash** is beside **Archived**, below the last finished task.

- **Stop ends the turn of an agent and keeps its changes.** Until now you could only cancel the
  task, which threw them away.

- **A task whose agent was at work when Wallfacer restarted says “Interrupted”**, and **Resume**
  has the agent go on in its conversation. Before, it waited like a task that was finished.

- **Retry starts the task at once.** Before, it went to the backlog, which **To backlog** does
  now.

- **A task that you start while there is no room starts next.** The start was refused before.

- **Three tasks run at the same time in a workspace**, unless you have set another number under
  **Settings › Execution**. It was one.

- **Uncommitted changes that are in the way of a merge can be committed in the task.**
  **Commit and merge** takes only the files that it names.

### Automation

- **Release is a new switch.** It makes a release with each merge, daily or weekly, once the
  checks have passed, with the version and notes that **Release…** suggests.

- **Fix takes the place of Repair and Revise.** It sends the agent failed checks, conflicts and
  reviews on GitHub, until it has had its turns without you.

- **Merge brings the work up to date first**, so **Catch up** is gone. **Sync** on a task
  stays. It leaves work to you that has something not checked, or that changes files which you
  have named, such as `migrations/`.

- **A switch is shown only when it can do something.** See
  [Automation](https://github.com/changkun/wallfacer/blob/main/docs/guide/automation.md).

### The open task

- **An open task is a panel at the right**, and no longer a window. The board stays in use beside
  it: another card shows that task. Drag the edge of the panel to change its width, or its head
  to move it over the page.
  **Full width** gives the task all of the page, and **Side panel** brings the board back.

- **It begins with the question of the agent, if there is one.** Then come the result, what is
  still open, and what is proven. **Fix** sends one line to the agent, and **Fix all** all of
  them.

- **Merge is at the top of every task that waits**, and is the main button when nothing is
  open. A stopped merge has **Retry merge**, and a paused task **Resume**. A task whose agent has
  changed nothing has **Done** in its place, on its card too.

- **`Enter` sends your message to the agent**, as in a chat, and `Shift+Enter` begins a new
  line. **Settings › General** has the choice for both.

- **Its tabs are Overview, Activity and Changes**, and **Preview** once there are changes.
  Activity has what was in History and Timeline, and begins with what you asked for. Overview
  has what was in Verification. The line under the name has the state, the model, the time and
  the cost.

- **You see what the agent does at this moment**, such as "Reading week.go" or
  "Running go test ./...". A light moves over the words while it works. They are on the card
  with the minutes and a bar for the budget, under **Running** in the sidebar, in the work of a
  project, and in the task with the tokens used so far. Each step shows its output or its change.

- **An agent that the agent of the task starts has one line among the steps**, which opens to
  its own steps. Before, they stood among the others.

- **A task is summarized when it stops**, and no longer every few minutes. The setting for that
  is gone.

### Checks and hooks

- **You see how each requirement was checked.** The agent that did the work shows a test, the
  output of a command or a screenshot for each, or the task has **Not checked**. Wallfacer
  checks that something is there, not that it is right.

- **Hooks run your commands, or an agent with your instructions, in every task**: after
  checkout, such as `npm ci`, when the agent is done, such as `make test`, and before merging.
  When one fails, the agent reads why and goes on working. The page **Hooks** suggests the
  test commands of your repository. A command that you had under **Shipping** is now a hook
  before merging.

- **A check that fails for a reason outside of the work does not take three attempts.** If the
  agent finds nothing to change, for example because a server does not answer, the task waits
  for you at once.

- **Hooks also run after a merge and after a release**, for example to deploy. A failed one
  leaves the task done, and **Rerun** repeats it.

- **A repository can bring its hooks in `wallfacer.yaml`.** Nothing in it runs before you have
  allowed it on your computer, and a changed file asks again. See
  [Hooks](https://github.com/changkun/wallfacer/blob/main/docs/guide/workspaces.md#hooks).

### Reviews

- **Other agents can review the work before it is merged.** Choose how on the page **Hooks** of
  the settings of a workspace: **One** is one reviewer, in **Consensus** several look at the
  work independently and vote, and in **Debate** reviewer and author answer each other. See
  [Review](https://github.com/changkun/wallfacer/blob/main/docs/guide/workspaces.md#review).

- **Work that does not pass goes back to its agent**, and is then reviewed again. After three
  attempts the task waits for you, and you can merge it all the same.

- **Test is gone; the agent that did the work tests it.** Where the automation had **Review**
  on, the workspace now has a debate. Where it had only **Test** on, there is one reviewer.

### Preview

- **Preview starts the app from the working copy of a task**, to try a change before you merge
  it. Wallfacer suggests the command, and you save it once for the workspace. See
  [Preview](https://github.com/changkun/wallfacer/blob/main/docs/guide/preview.md).

### Comments

- **An agent answers each comment where you wrote it.** Write on lines of a spec, of code or of
  a change. With **Send to agent** ticked, as it is at first, the agent begins at once; without
  it the comment stays, and you send several together. They go to the chat about the spec or to
  the task that wrote the code, also when it is done. See
  [Comments](https://github.com/changkun/wallfacer/blob/main/docs/guide/comments.md).

- **Comments on a change stay after you have sent them.** Before, they were deleted.

- **Comments on specs need no server and no account.** You need both only to share them.

### Shipping

- **The page Shipping has what waits for you, what the next release would have, and what is
  out.** A press on a release shows what came with it. A filter shows changes that were not
  tested or not approved.

- **Release… suggests the version and the notes.** If your commit messages begin with words
  such as `feat:`, a new feature raises the middle number and, from version 1 on, a breaking
  change the first. The notes have a line for each task and each fix, and leave out chores.

- **How work ships is two choices, Merge and Release**, on the page **Shipping** of the
  settings of a workspace. **Approval** there records in each commit who approved the work and
  what checked it.

- **Create pull request on a task commits the work, pushes the branch and opens the pull
  request**, also in a workspace that uses none.

- **A task leads to its pull request, also once that is merged.** The number is a link on the
  card, below the name of the open task, under **Shipping** in it, and on the plan.

- **You can review pull requests of others.** With **Agent review**, agents look for problems
  first, and you keep or drop each one. Nothing is posted until you press **Approve**, **Send
  back** or **Comment**.

- **What others write on GitHub is at the lines of a change.** A comment on a line of a pull
  request stands below that line, with all replies, in the changes of its task and on the page for
  your review. Comments below the pull request are shown too. Before, there was only the first
  comment of each thread, in the list of reviews.

- **The errors of the released app are on the page** once you connect its address, Sentry or a
  command that prints them. An error names the task that probably caused it; **Fix** begins a
  new task, and **Revert** undoes the earlier one.

- **A press on a commit shows its task and its files**, wherever the commit is named.

- **One button syncs your branch with the remote.** **Sync** beside the branch shows the commits
  to get and to send, gets them, puts yours on top and pushes. When both sides changed the same
  lines, an agent resolves the conflict in a task on the board, and you look at the result only
  when it was not a simple case. See
  [Branches](https://github.com/changkun/wallfacer/blob/main/docs/guide/workspaces.md#branches).

- **New commits of a remote are found every three minutes**, on any host.

### Working copies

- **Tasks leave your repository alone.** Each works in a copy that shares only the history.
  Until now an agent could change your stash and your git settings.

- **The branch of a task is only in its copy**, `~/.latere/worktrees/<task>/<folder>`; push
  it from there. The first start removes the branches `task/…` from your repository, except one
  that is checked out or has commits that are nowhere else.

- **You can pull, rebase and switch branches while tasks are at work.**

- **The files of a copy are deleted after 7 days without a change**, and written again when the
  task goes on. What git ignores does not come back, such as installed packages. A copy with a
  `.env` file, a key or a database that your folder does not have is kept, and so is one
  without git.

- **Settings › This computer shows what the copies take.** **Free space** there deletes the
  files of all that are not in use, also those with a `.env` file, a key or a database.

- **Two folders of a workspace in one repository share one copy.** Until now the commit of the
  second undid the work of the first. A task from before the update still has two, so look
  closely at what it merges.

### Plan and specs

- **Plan begins with your specs.** While none is open, **Next steps** lists those that you can
  go on with, each with the button for its step. Tasks that wait for you are one row that leads
  to the board.

- **View shows the specs as a list, in columns by status, or as the map** that was Mission
  Control. The map begins with the order of the work: what runs, what waits for you, and what
  comes after it. The critical path is no longer marked.

- **A finished spec whose code has changed is called Outdated**, and no longer stale, in the
  list, the columns and the map. **Code changed** shows what is different, **Reopen** makes it
  a draft, and **Dismiss** confirms that it is still right.

- **Specs no longer need a folder in your repository.** Without `specs/` the app keeps them,
  and **Move…** in the settings of the workspace commits them to a folder. Repositories with
  `specs/` stay as they are, and Wallfacer no longer creates `specs/README.md`.

- **`/dispatch`, `/status` and `/validate` work at once and cost nothing.**

- **`/condense` clears the archive.** It keeps the ideas of archived specs in `specs/ideas.md`
  and deletes their files; **Undo** brings them back.

- **A validated spec can be archived**, and links to an archived spec are changed in all
  Markdown files of the repository.

- **A spec that depends on a missing file is not dispatched.**

### Chat and search

- **New chat is at the top of the sidebar.** The chat belongs to no project and has a page for
  itself. **Chats** below lists those that belong to none. The arrows beside the name of the workspace lead back to the view before, and forward again.

- **The field for a message stays in its place while you scroll**, in a chat and in an open task.

- **Each field has its tools for itself.** **Aa** shows and hides them only in the field in which you
  press it. In v0.8.0 it did so in every field.

- **A new chat has ways to begin that fit your project.** They are also commands: `/explain`, `/find-bug`, `/next`, `/review` and `/begin`.

- **A new chat on the page of a project shows what was changed last there**: chats, finished tasks,
  specs and notes. In a new project it shows how to get started.

- **An answer can propose tasks.** **Start** below it makes one and starts it.

- **The agent of a chat can change the board.** It can also start a task, send it a message, have it wait
  for another one, move it to the top, stop it, or cancel it. With **Ask first** below the message, each
  change waits for your press. With **On its own** they are made at once, except for cancelling. The choice
  belongs to the project.

- **The agent of a chat says what became of its tasks.** When one of them waits for you or has failed, or
  when all of them have landed, it writes in the chat what you have to know or decide.

- **`Cmd+K` also finds notes, events, files, agents and workflows.** What contains your words
  comes first, and they are marked.

### Agents and workflows

- **The sidebar lists every agent that runs.** Under **Running** are now also those that name a
  task, sum up a task or a note, or review a pull request. A press opens the place of the work.

- **Settings › Agents lists your workflows and your own agents**, with one sentence on what each
  of them does, and the tasks that are on their way. **Default** in the menu of a workflow makes
  it the one for new tasks.

- **A workflow is a list of steps** from the task to you. **+** adds an agent between two of
  them, and **Try** starts a task and shows how each agent does. See
  [Agents and workflows](https://github.com/changkun/wallfacer/blob/main/docs/guide/agent-graph.md).

- **A new agent can begin with a template**, or **Generate** writes one from a sentence about
  its purpose.

- **An agent can send the work back** to an earlier one, up to 10 times.

- **Every agent gets the task and the answers of all agents before it**, unless you limit that.

- **With the workflow Implement in parts, an agent can give parts of a large task to others**,
  which work at the same time. The task shows how far each part is, what it waits for, and why
  the agent has split the work so. You can stop a single part, and you get one result to
  review. In v0.8.0 agents that shared out the work needed an API key for Claude, and the
  result was merged at once.

- **Title, Oversight and Commit message are no longer agents.** They still work for every task,
  and a step for them in your files is not read.

### Projects and Inbox

- **A workspace can have several projects**, one for each goal. **+** beside **Projects** in the
  sidebar makes one. All that you have is in the first, which is called **General**.

- **A project has a page.** At the left you talk with the agent, and at the right is what comes
  of it: tasks that wait for you, that are at work, that begin later and that are merged. Tabs
  beside it have the plan and the notes of the project. Drag the line between the two sides to
  give one of them more room.

- **The Inbox has all that waits for you**, in all workspaces: tasks, messages, pull requests,
  a branch that fails, releases, errors and more. Each row says why, and has the button for the
  next step. On a phone, each is a card. The Inbox takes the place of the list beside the days
  in **Schedule**.

- **Issues and errors come to the Inbox with a task.** An agent reads each open issue with a
  label that you choose, from GitHub or Linear, and each new error in production. It looks into
  the code and writes a task. **Create task** puts it into the backlog, and **Ignore** takes the
  row away. **Inbox sources** in the settings of a workspace has a choice for each source: off,
  ask first, or create the task without asking. All are off until you enter a label or connect
  a source of errors. The agent has no tools, and reads up to 20 issues and ten errors a day.

- **You find a notification again.** It shows at the top right, below the bar, and no longer over
  the middle of it. After it has gone, it is in the Inbox under **Notifications** for two weeks.
  What waits for you does not show there: it is in the number beside **Inbox**.

- **The numbers in the sidebar count only what waits for you**, at **Inbox** and at each
  project, and no longer what runs.

- **An address from before still works.** A chat opens in its project.

- **The agents of a project know its goal, tasks, specs and notes.** See
  [Projects](https://github.com/changkun/wallfacer/blob/main/docs/guide/projects.md).

### Files, artifacts and whiteboard

- **Files is a page of its own**, in **Library**, and no longer opens beside the board. It
  begins with the files that tasks changed last. Files and folders can be made,
  renamed and deleted there.

- **The editor shows who changed a line last.** The line with the cursor has the author, the time
  and the subject of the commit at its end.

- **Artifacts shows small pictures of what agents have made**, in **Library** beside Files. **New**
  asks an agent for one. Wallfacer keeps new ones for each workspace, so they are no files of your
  repository. Those in a folder `artifacts` still open, in Files, as does any other `.html` file.

- **An agent can change a drawing.** Ask for it in the chat with the drawing attached, and undo
  it with `Cmd+Z` or `Ctrl+Z`. **Spec** and **Tasks** make a spec or tasks of a drawing.

- **What you draw while an agent changes the same drawing is kept** as a second one. So is a
  shape that two windows changed; one of the changes was lost before.

- **A workspace can have several drawings.** Your drawing from before is the first one.

### Notes and schedule

- **A recording becomes a note by itself.** Press **Record** in the field for a new note; after
  **Stop**, it is transcribed and summarized. One made before transcription was set up follows
  once it is.

- **What there is to do is in the note.** **Task** or **Spec** at the end of an entry makes one
  of it.

- **A routine is written in the window of a new task**, with **Repeat**. The menu of its card
  has **Run**, **Pause** and **Edit**. The list of routines shows what each last run brought.

### On a phone

- **Open your board on a phone.** **Settings › Devices** shows a code for its camera, in your
  own network or over Tailscale, and shuts a device out again. See
  [Devices](https://github.com/changkun/wallfacer/blob/main/docs/guide/other-devices.md).

- **Inbox, Projects, Board and Schedule are icons in a bar at the bottom.** **More** has the other pages,
  what runs, your branches, your workspaces and the search. While a project is open, the bar has
  its parts: **Chat**, **Work**, **Plan** and **Notes**.

- **Board and the Work of a project are one list**: what waits for you as cards with their next step, then
  what is in progress, what is done or merged, and the backlog last. Each task has a line with its whole
  name, and below it what an agent does now or what the task waits for.

- **The page fills the window, and what you press floats over it** on translucent glass: round
  buttons at the top, the field and the bar at the bottom. Settings are in rounded groups.

- **You write at the foot of the window**, above the keyboard: a task, a message, a note.
  Describe a feature there on Plan, and an agent makes a spec of it; ask about a file or have a
  drawing changed in the same way.

### Look

- **The logo and the colors are new.** You can choose **Graphite**, **Midnight** or **Wine**.
  Paper, Amber, Rose and Copper are gone; whoever had one sees Graphite.

- **Lists, settings and menus are rows of one height**, without frames around them.

- **Text is larger.** Most of it is 14px, where it was 13px, and the smallest, the code of a diff
  among it, is 12px, where it was 10px or 11px. On a phone these are 16px and 13px. There are six
  sizes in all, and the same kind of text has the same one on every page.

- **In the map and in diagrams the wheel moves the view.** With **Ctrl** or **⌘** it zooms.

- **The sidebar can be wider or narrower.** Drag its right edge. A double click on this edge, and
  on that of a list or a panel, brings back the usual size.

- **The icons of the sidebar stay where they are when you fold it.**

- **Settings have a button of their own at the bottom of the sidebar.** Beside it is your picture and
  your name when you are signed in, with a menu for usage, docs and the theme.

- **What merges is green, and what is merged is purple**, as on GitHub. A task whose changes were
  merged now says **Merged** where it said **Done**.

- **On a computer, the bars at the top and the bottom have the color of the page.** They were
  frosted, and what scrolled beneath them showed through as a blur.

- **The console and the guide are in Chinese as well as in English.** Choose the language in
  **Settings › General**. The command line and the technical reference are in English only. The
  program is about 9 MB larger for the pictures of the Chinese guide.

### Settings

- **The settings of a workspace are pages of Settings**, and so are **Usage**, which was Analytics, and
  **Instructions**. **Connections** has GitHub, Linear and the calendars, and **This computer** the
  storage, the backup and the version.

- **What nearly nobody changes is shown only where it was changed.** What was called **Tests at
  the same time**, **Turns without you** and **Agents know the notes** is set in
  [`workspaces.json`](https://github.com/changkun/wallfacer/blob/main/docs/guide/workspaces.md#in-the-file),
  and **Keep the sound** in `recording.json`.

- **Missing titles and summaries are written when you open a workspace**, so **Older tasks** is
  gone from the settings.

- **Notifications come from your browser**, and a press opens the task. On macOS and Windows,
  one that comes while no page is open waits up to an hour for the next page. While you are away
  they can go to your own **Slack**; connect it under **Settings › Notifications**.

- **The computer stays awake while Wallfacer runs.** A laptop that you close still sleeps.
  Switch it off with **Prevent sleep** in **Settings › Execution**, or with
  `WALLFACER_KEEP_AWAKE=false` in `~/.latere/.env`.

- **Wallfacer shows when there is a newer version**, with the command that installs it. It asks
  GitHub once a day and sends nothing about you; `WALLFACER_LOOK_FOR_UPDATES=false` in
  `~/.latere/.env` ends that.

### Backup

- **`wallfacer backup` saves your tasks, notes, chats and settings in one file**, also while
  Wallfacer runs. `wallfacer restore` puts it back and moves aside what was there.

- **A backup can be made each day.** Choose a folder in **Settings › This computer**. The last
  seven stay.

- **Keys, repositories and changes that are not merged are not in it.** `--with-secrets` adds
  the keys. See [Backup](https://github.com/changkun/wallfacer/blob/main/docs/guide/backup.md).

### Starting and stopping

- **Without a workspace, the first page shows the project that you started Wallfacer in**, with
  its branch. One press opens it, and if your account is connected, an agent looks through it
  and proposes three tasks.

- **When Wallfacer runs already, `wallfacer run` opens it** in the browser. Before, a second
  one began on another port, and both wrote over the same tasks.

- **`wallfacer run -home <folder>` starts a separate one**, with workspaces, tasks and settings
  of its own. The variable for it is `WALLFACER_HOME`.

- **Closing the terminal ends Wallfacer and its agents**, as Ctrl-C does. To let it run without
  the terminal, use `nohup wallfacer run &`.

- **What an agent starts in the background ends with its turn**, such as a development server.

- **`wallfacer run` prints its address and no longer each request.** `-log-level debug` shows
  them.

### Servers

- **`wallfacer web` can run twice at one database.** The one that was started last serves, and
  the other takes over when it is gone. `/readyz` answers 200 only where the server serves, and
  503 on the other.

- **`WALLFACER_DATABASE_URL` has to be the address of the database itself.** That of a
  connection pooler goes into `WALLFACER_DATABASE_POOL_URL`.

- **`wallfacer web backup` saves the database of a server**, and `wallfacer web restore` writes
  it into an empty one. With `WALLFACER_BACKUP_DIR` the server makes a backup each day and
  keeps seven.

- **`wallfacer web` with an unknown word is an error.** It started a server before.

- **A sign-in service has to send an ID token.** That of latere.ai does. One of your own in `AUTH_URL`
  that sends only an access token no longer works.

### One account at latere.ai

- **A computer has one sign-in at latere.ai.** The console, `wallfacer auth login` and the
  `latere` command have the same one: whoever signs in or out with one of them does so for all.

- **You can sign in without a setting.** `AUTH_URL` in `.env` is not needed any more. The
  console shows a code, which you confirm on the page of latere.ai, so it works on any port.
  `wallfacer auth login`, which latere.ai did not accept before, does the same.

- **A sign-in hides nothing.** You see all your workspaces and tasks. With one for an organization
  you saw only those of the organization before.

- **A workspace says whom it belongs to.** **Owner**, under **Team** in its settings, can be one of
  your organizations at latere.ai. It takes the place of the list of organizations in the menu of
  your account. A workspace that you made while you were signed in for an organization belongs to it.

- **With `WALLFACER_COORDINATION_URL`, an organization at latere.ai gets the comments of its own
  workspaces only.** Set **Owner** for the others whose comments it should have, and sign in for it
  with `wallfacer auth login -org <id>`.

See [Signing in](https://github.com/changkun/wallfacer/blob/main/docs/guide/getting-started.md#signing-in).

### Windows

- **Reviews work on Windows**, a debate too. They could not be switched on there.

- **The terminal works on Windows**, from Windows 10 1809. It opens PowerShell, or the shell
  that `SHELL` names.

- **Stopping a task also ends the programs that its agent started.**

### Security

- **Only a browser on this computer gets the key of the console.** Before, anyone who opened
  the console through a proxy or a tunnel got it, and could start agents with it. If others
  could do that, stop Wallfacer, delete `~/.latere/server-api-key` and start it again, or
  change `WALLFACER_SERVER_API_KEY` if you have set it.

- **A proxy has to pass on the requested name** in `Host`, or add `X-Forwarded-For`, as most
  do. Behind one that does neither, everybody still gets the key.

- **Agents no longer get the secrets of Wallfacer itself**, such as the key of the console.
  They still get your other variables, except a key for Claude or Codex that is not in use.
  The command that makes a release does not get the secrets either.

- **A diagram in a chat, a message, a comment or a review loads no pictures from other
  websites.** Their addresses could tell another server what an agent had read. Diagrams in
  files still show them.

- **The logs of a server no longer have the secret of an invitation** or the code of a computer
  that joins.

- **A link on a website can no longer sign you out.**

- **Being signed in does not replace the key of the console** any more. Your browser on this
  computer gets the key by itself.

### Fixed

- **The switches of the automation on the board can be pressed again.** In v0.8.0 the page
  showed an error and then an empty board.

- **A review and a merge count only for the work that they looked at.** When the agent went on
  meanwhile, its new work could be merged unseen.

- **A task goes on when the branch that it works for was deleted.** Each turn ended as failed
  before.

- **A task whose merge met a conflict waits for you.** It could go back into the queue before.

- **A conflict is merged only when it is resolved.** Before, files in which an agent had left the
  markers of git, such as `<<<<<<<`, were merged. Now the agent goes on until they are gone.

- **The list of branches has only branches.** With a commit checked out instead of a branch, it
  had the words "HEAD detached at" as four more entries.

- **Switching to a branch that is gone changes no file.** When a file or a folder had the name of
  that branch, its changes without a commit were lost.

- **A spec comes back from the archive as it was, whatever its name.** One with a plus sign or a
  parenthesis in its name came back as a draft, and the specs below it stayed archived.

- **A change of a chat can be undone whatever you have set for git.** With
  `grep.patternType = fixed`, there was nothing to undo, and archived specs came back as drafts.

- **A chat works on when the file that `ENV_FILE` names is gone.** It uses `~/.latere/.env` in its
  place, as tasks do. Before, its agent did not start.

- **Titles and commit messages of chats count in the costs.** They were in no total before.

- **Enter begins a new line in an empty message.** It did nothing before.

- **The cost of a task is right after you have written to it again.** With Claude, each turn
  and each message of a chat added the cost of all before it. Costs from before the update stay
  as they are.

- **A task no longer goes on by itself because another task changes the same file.** Its agent
  reads of that with its next turn.

- **What was merged on GitHub is shown and released at once.** When the page Shipping was closed
  while the commits were fetched, or GitHub could not be reached, they were missing until the
  next merge.

- **Files that Python compiles do not get into your commits.** Agents, hooks and previews no
  longer write `__pycache__`, unless you have set `PYTHONDONTWRITEBYTECODE`.

- **A loss of power no longer takes a new task** or the list of workspaces.

- **Long tasks and chats stay quick**, and a slow repository no longer holds up the other
  workspaces.

- **`__init__` keeps its underscores** in tasks, answers and messages. It was shown in bold as
  "init" before.

- **`@` offers the files of a folder that you have added by a link.** It offered only the name of
  the folder.

- **You stay signed in when the sign-in service does not answer for a while.** You were signed out
  before.

- **The console says so when a sign-in fails on the page of the service.** It said nothing before.

- **All comments of a team arrive.** Some were lost before.

- **The pages of a team server scroll.** Their lower part could not be reached.

- **Ctrl-C also ends the agents in `wallfacer run | tee wallfacer.log`.** If only `tee` ends,
  Wallfacer and its agents go on without a log. Before, the agents went on without Wallfacer.

- **Your git settings no longer confuse Wallfacer**, such as `diff.mnemonicPrefix`, a
  `textconv` filter or a name that is set for one repository.

- **Wallfacer works in your folders when a git hook or an alias starts it.**

- **A commit that you took out of your branch does not come back** with the merge of a task
  that began on it.

- **Messages between tasks come only from the folder of the task.** When an agent had replaced its
  folder for messages with a link to another folder, the files there were sent and then deleted.

- **What a task tells its agent is written only into the folder of the task.** When an agent had
  replaced that folder, or the one for messages to it, with a link, `board.json` and the messages
  were written into the other folder, and could replace files there.

- **A message to another task is sent once, also when its file cannot be deleted.** Before, it was
  sent again every second, and after 20 times the agent could send nothing more in that turn.

### The first start after this update

- **What Wallfacer keeps is in `~/.latere` now**, and no longer in `~/.wallfacer`. The first start
  moves the folder and leaves a link in its old place, so scripts and unfinished tasks go on. A
  folder that you have chosen with `-home` or `WALLFACER_HOME` stays where it is. See
  [Files and locations](https://github.com/changkun/wallfacer/blob/main/docs/guide/configuration.md#files-and-locations).
- **What earlier versions have stored is converted once**: tasks, chats, drawings, workspaces
  and settings. The files that change are kept in `~/.latere/before-migration-…`, except the
  working copies of tasks. See
  [After an update](https://github.com/changkun/wallfacer/blob/main/docs/guide/configuration.md#after-an-update).

- **Settings that named a harness name a model now.** `pi` and `opencode` become the account
  `others`, which takes OpenCode when it is installed. An old name that you write into `.env`
  later is converted at the next start.

| Before | Now |
|---|---|
| `WALLFACER_DEFAULT_SANDBOX`, `WALLFACER_SANDBOX_IMPLEMENTATION` | `WALLFACER_MODEL` |
| `WALLFACER_SANDBOX_TESTING` | `WALLFACER_REVIEW_MODEL` |
| `WALLFACER_MAX_TEST_PARALLEL` | `WALLFACER_MAX_CHECKS`, for the commands of hooks |
| `WALLFACER_REVIEW_FORKS`, `WALLFACER_REVIEW_ROUNDS` | Options of a debate, in each workspace |
| `WALLFACER_SANDBOX_TITLE`, `WALLFACER_SANDBOX_OVERSIGHT`, `WALLFACER_SANDBOX_COMMIT_MESSAGE`, `CLAUDE_TITLE_MODEL`, `CODEX_TITLE_MODEL` | `WALLFACER_SMALL_MODEL` |
| `WALLFACER_PLANNING_WINDOW_DAYS` | `WALLFACER_AGENT_SESSION_WINDOW_DAYS` |
| `CURSOR_API_KEY`, `WALLFACER_HOST_CURSOR_BINARY` | `XAI_API_KEY` with a key of xAI, `WALLFACER_HOST_GROK_BINARY`; the old ones are not converted |
| `WALLFACER_REVIEW_COST_CAP`, `WALLFACER_OVERSIGHT_INTERVAL`, `WALLFACER_ARCHIVED_TASKS_PER_PAGE`, `WALLFACER_REFINE_SESSIONS_LIMIT` | Nothing; these settings are gone |

### API

All addresses are in
[`api-contract.json`](https://github.com/changkun/wallfacer/blob/main/docs/internals/api-contract.json).
Below, `…` stands for `/api/o/{org}/w/{workspace}`, where `{org}` is always `local` now.

| Gone | Use |
|---|---|
| `…/spec-comments` | `…/comments` |
| `…/whiteboard` | `…/whiteboards` |
| `…/artifacts` | `…/pages` |
| `…/usage` | `…/stats` |
| `GET …/routines` | `GET …/tasks`, which has them with the `kind` `routine` |
| `…/tasks?archived=true` | `…/tasks/archived` |
| `POST …/tasks/{id}/pr` | `POST …/tasks/{id}/done` with `pull_request` |
| `POST …/tasks/{id}/test`, `POST …/tasks/{id}/review` | `POST …/tasks/{id}/hooks` with `review`: `one`, `consensus` or `debate`; `…/hooks/{run}/again` repeats it |
| `…/tasks/{id}/review/transcript` | `…/tasks/{id}/hooks/{run}/verdict` |
| `…/tasks/{id}/trace` | `steps` of the task |
| `…/tasks/{id}/outputs/{filename}` | `…/tasks/{id}/logs` |
| `/api/coordination/status`, `/api/coordination/opt-in` | `/api/organizations` |
| `/api/auth/codex/…` | `/api/auth/openai/…`; `start` returns no `authorize_url` for any account |
| `/api/auth/orgs` | `latere` in `/api/organizations` |
| `/api/day` | `/api/inbox`; what is merged is in `…/shipping` |
| `PATCH /api/auth/me`, `POST /api/me/switch-org` | `organization` of a workspace |
| `/logout/notify`, `org_id` in `/login`, `org_id` and `personal` in `POST /api/auth/device/start` | Nothing |
| `GET /logout` | `POST /logout`, which returns the next address in `redirect` |
| `/api/me` on the server of a team, for what an account shows | `/api/me/profile` |
| `…/rebuild-index` | A restart |
| `POST …/tasks/generate-titles`, `POST …/tasks/generate-oversight` | Nothing; opening a workspace does it |
| `…/agent` itself, `…/agent/tool/update_task_prompt`, `…/debug/board`, `…/tasks/{id}/board`, `/api/github/pulls`, `/api/github/comments` | Nothing |

These fields have changed:

| Where | Gone | Now |
|---|---|---|
| Tasks and routines | `timeout`, `max_cost_usd`, `max_input_tokens` | `budget` with `minutes`, `cost_usd` and `tokens`; a request with an old name is refused |
| Tasks | `model` | `model_override` |
| Tasks | `is_test_run`, `tested`, `last_test_result`, `test_fail_count`, `test_run_start_turn` and the fields `review_…` | `hooks` |
| Tasks | `lineage`, `schema_version`, `refine_sessions`, `current_refinement`, `truncated_turns`, `last_fetch_error`, `last_fetch_error_at`, `pending_test_feedback` | Nothing |
| Events of a task | `feedback` | `message`, also in older tasks |
| Pull request of a task | `branch_on_github` | `offered` |
| Tasks and routines | `custom_pass_patterns`, `custom_fail_patterns`, `spawn_kind` | Nothing |
| Workflows | `agentic` | Nothing; a workflow with it is refused |
| Agents | `test`, which was built in | Nothing |
| Automation | `autotest`, `review` | `hooks` of the workspace |
| Automation | `autosync` | Nothing |
| Automation | `revise` | `repair` |
| Messages to a chat | `harness` | `model` |
| Answers in a chat | `raw_output` | `events` |
| Workspaces | `max_test_parallel` | `max_checks` |
| Workspaces | `dormant`, `opened_at` | Nothing |
| `/api/me` | `principal_id` | `sub` |
| `/api/me` | `org_id`, `org_name`, `orgs`, `roles`, `is_superadmin` | Nothing |
| `…/graph` | `critical_path`, and `available_actions` and `depth` of a node | Nothing |
| Shipping of a workspace | `check` | `hooks` of the workspace |
| List of notes | `title` | `name` |
| State of a workspace | `on_github` | `github` |
| State of a workspace | `payload_limits` | Nothing |
| `/api/config` | `default_model`, `default_sandbox`, `sandboxes` and the other fields about harnesses | `model`, `models` |
| `/api/config` | `review_supported` | Nothing |
| `/api/env` | `default_model`, `title_model`, `codex_default_model`, `codex_title_model`, `default_sandbox`, `sandbox_by_activity` | `model`, `review_model`, `small_model` |
| `/api/env` | `max_test_parallel_tasks` | `max_checks`; absent while it is the default, and 0 resets it |
| `/api/env` | `review_forks`, `review_rounds`, `review_cost_cap`, `oversight_interval`, `archived_tasks_per_page` | Nothing |
| `POST /api/env/test` | `sandbox` | `account` |
| `…/git/open-folder` | `path` | `workspace` |
| `…/tasks/{id}/logs` | `format=normalized` | `format=events` |

- **A list without entries is `[]`** in every answer and stream; some were `null`.
  `GET …/tasks/{id}/events` always answers with an object that has `events`.

- **A new workspace needs `organization`** when the computer has joined several.

- **There are new codes.** `task_changed` is for a task that has changed meanwhile, and
  `task_text_changed` for a `was` in `PATCH …/tasks/{id}` that is no longer its text.
  `git_work_lands` takes the place of `git_tasks_depend`, and `failure_category` can be
  `silent`.

- **Specs that are dispatched with `run` keep to the limit of parallel tasks.** Those without a
  place stay in the backlog, and `errors` lists them with `parallel_limit`.

- **`…/tasks/{id}/logs` takes `after` and `last`, and `…/agent/messages` takes `from`**, to
  load only a part. The stream of tasks also has the events `projects` and `workspace`.

## v0.8.0 - 2026-12-27

Wallfacer follows work from the first idea to the release. **Notes** keeps what was
said in a meeting and makes tasks of it, **Schedule** has your calendars and the work
that starts at a time, and **Shipping** brings accepted work through pull requests to
a release. Every tab of the browser shows a workspace of its own, and the automation
works in all of them. People can sign in to a server of your own. Wallfacer has a new
website: <https://changkun.de/tools/wallfacer/>.

Before you update:

- Workspaces whose switches are on start their tasks now, also those that you have
  not opened for long. Switch **Implement** off where you do not want that.
- If you run `wallfacer run` with `WALLFACER_CLOUD`, stop it: people could work in
  workspaces that they may not see, and got a terminal on the server. This mode no
  longer exists; see "Servers". Read that also if you run `wallfacer web`.
- If you sign in to latere.ai in the console, add `AUTH_URL=https://auth.latere.ai`
  to `~/.wallfacer/.env`; see "Servers".
- If you open pull requests from Wallfacer, connect GitHub once more; see "GitHub".
- Scripts that use the API need the workspace in the address; see "Workspaces".

### Workspaces

- Every tab of the browser shows a workspace of its own. Opening one in a tab no
  longer changes what the others show.

- Automation and routines work in every workspace, whether you look at it or not, and
  again after a restart of the server. They worked only in the one that was open.
  The answer of a chat goes on as well when you open another workspace; it was
  stopped.

- All workspaces together have at most eight agents at work, and the automation starts
  no task while eight tasks and tests run. `WALLFACER_MAX_AGENTS` changes the number;
  0 is no limit, as it was before without the variable.

- A task whose answer was cut off at the longest length switches **Implement** off in
  its own workspace, and no longer in the one that is open.

- `wallfacer status -workspace <name>` prints the board of a workspace. Without it,
  the command takes the one that was opened last.

- API: everything about a workspace has an address that names it. `/api/tasks` is
  `/api/o/{org}/w/{workspace}/tasks`, written `…/tasks` below, and `agent`, `artifacts`,
  `debug/board`, `debug/spans`, `explorer`, `files`, `git`, `graph`, `routines`,
  `spec-comments`, `specs`, `stats`, `terminal`, `usage` and `whiteboard` moved in the
  same way. `/api/admin/rebuild-index` is `…/rebuild-index`. The old addresses are
  gone. `GET /api/workspaces` gives `org`, which is `local` without a sign-in, and `id`.
  A workspace that the caller may not see is answered like one that does not exist,
  with 404 `workspace_not_found`.

- API: `POST /api/workspaces/{id}/open` takes the place of `activate`. `GET
  /api/o/{org}/w/{workspace}` has the folders, the limit and the switches of a
  workspace and the state of its automation, which were in `GET /api/config`, and `PUT
  …/automation` sets the switches. `PUT /api/config` is gone, and with it
  `workspace_groups`, which replaced the workspaces of everybody. The stream of tasks
  sends `counts` in place of `active_groups` and ends with its workspace; it has no
  event `workspace` any more.

- **Open a folder…** in the menu at the top of the navigation opens the folder
  window of your system, and the folder you choose is opened at once. If it has a
  workspace, you get that one.

- The menu lists the workspaces with the one opened last first. Its field finds
  one by name or folder, and opens the folder of a path you type, such as
  `~/projects/my-app`. The arrow keys, Enter and Escape work in it.

- The form for a new workspace and the list that walked through the folders of
  the computer are gone. More folders are added in the settings of a workspace.

- When a folder cannot be opened, the message says whether the path leads to
  nothing, to a file, or to a folder that Wallfacer may not read.

- API: `POST /api/workspaces/open` opens the workspace of a folder and makes one
  if there is none. `GET /api/workspaces` gives `opened_at` for each workspace and
  `folder_window`. The routes `browse`, `mkdir` and `rename` under
  `/api/workspaces` and `workspace_browser_path` in `GET /api/config` are removed.

### Tasks

- You can write to the agent of a task at any time, not only while the task waits.
  While the agent works, your message is read after the present turn, and **Stop and
  read now** ends that turn. In the backlog it is read with the text of the task, and a
  failed task goes on with it. Until it is read you can change or cancel it, and the
  card says how many messages are unread.

- A message is kept when the page is closed or Wallfacer is restarted, and the agent
  gets it once.

- What a failed test found, and the files in conflict after a sync, are messages to the
  agent as well. Without the automation they are read together with what you write next.

- Three failed tests in a row end the automatic attempts. The count began again after
  each attempt, so they did not end.

- Agents of the same workspace can write to each other, for example to ask whether a
  function will be renamed. This works between different harnesses. The task that asked
  waits for the answer, and its card says whose. The messages are under **History** on
  both tasks.

- Each agent sees which other tasks there are and which files they have changed. When
  two tasks at work change the same file, both agents are told.

- A task that goes on because another one wrote to it pauses after five turns in a row
  without a word of yours, and says so.
  **Turns without you**, in the settings of a workspace, sets another number.

- You can write to the agent of a task that is done. It goes on in the same
  conversation, with a new copy of the project, and the work lands a second time. Tasks
  that waited for the first landing do not wait again.

- Tasks with Codex start again. The newest versions of Codex refused an option that
  Wallfacer gave them.

- API: `POST …/tasks/{id}/feedback` takes a message in every state but cancelled, and
  answers `waits` when it is read later. New are `DELETE
  …/tasks/{id}/messages/{message}` and `POST …/tasks/{id}/stop`. A task has its
  unread messages in `inbox`, its open questions in `asked` and its landings in `merges`.
  A workspace has `max_turns_alone`, and `turns_alone` is the number that counts. The
  event `letter` is a message that a task has written to another one.

- An agent finds the other tasks and its messages in the folder `WALLFACER_TASK_DIR`.
  `WALLFACER_BOARD_JSON` names the same `board.json` as before, which is now kept up to
  date while the agent works.

### Shipping

- The page **Shipping** shows what is on its way: the tasks in line and in pull requests
  with the one thing that holds each of them up, what is not released yet, and what is
  released and deployed. It works without GitHub for commits, tags and releases.

- Work can land by a pull request, or by one that merges itself. Wallfacer opens it when
  you accept the task, adds later changes to it, and the task is done once it is merged.
  It uses the merge queue and the automatic merge of the repository, if there are any.

- A release is each landing, or a tag, or nothing, as you choose for the workspace. For a
  tag there is **Release**: it offers the next versions, writes the notes from the tasks,
  and makes the tag or runs the command of your project. Commits whose checks failed are
  not offered.

- When the checks of a branch fail, the page and a dot in the navigation say so, with the
  tasks that can be the reason. **Fix it** has an agent repair it.

- **Take back**, in the menu of a finished task, undoes what the task has changed. Without
  a conflict no agent is needed. It lands like other work. If the task has landed more than
  once, all of its work is undone.

- Failed checks, with the end of their logs, conflicts and reviews can be sent to the agent
  of the task with one press. The new switches **Repair** and **Revise** do it by
  themselves. Reviews of people who may not write to the repository always wait for you.

- **Continue in a task** has an agent go on with a pull request that somebody else has
  opened, when its checks fail, it has a conflict, or a review asks for a change.

- When a repository takes pull requests only, or has a merge queue, or releases from tags,
  Wallfacer proposes the choices that fit. Repositories of one workspace can differ.

- The open task shows how far its work is, from the pull request to the release.

- API: `GET …/shipping` has the state of the work, and the routes below it act on it:
  `tell`, `continue`, `repair`, `merge`, `release`, `reviews` and `checks`. `GET
  …/tasks/{id}/shipping` has the same for a task, and `POST …/tasks/{id}/take-back` takes
  it back. A workspace has `shipping` and `shipping_of`.

### Landing

- Work that you accept waits in a line and lands in the order in which you accepted it.
  The card says its place, such as "2nd for main", and then what is done with it.
  **Take out** in its menu lets the task wait for you again.

- Accepted work does not fail any more. After a conflict the agent of the task goes on
  in its own session, others land meanwhile, and the task lands in its old place. If
  you have to decide something, the task waits and says what. Tasks that failed when
  their work was committed wait for you now, and can be accepted again.

- Your own uncommitted changes are left alone. Wallfacer put them into the stash of git
  to merge, and took them out again. When they are in the way of a task, the task says
  in which files.

- Work goes onto the branch that was checked out when the task started. It went onto
  the one that was checked out at the moment of the merge.

- **Shipping**, in the settings of a workspace, says how work lands: on this computer, by
  a push, or by a pull request. With a push, Wallfacer first gets the newest commits of the remote, and
  tries again when somebody else was faster. If your branch and the remote have both
  gone on, nothing lands there until you press **Rebase my commits** below the branch.

- A workspace can have a command that has to pass before work lands, such as
  `make check`. It runs on the work together with all that landed before it.

- When the remote refuses a push, the task says so and what else you can choose, such as
  pull requests for a protected branch.

- The result of a test says how many changes of others came in after it.

- In a folder without git, a file that you changed while the task ran is not
  overwritten. The agent brings both versions together, and you accept the result.

- `WALLFACER_AUTO_PUSH` is gone, and with it the switch **Push** and the number of commits
  before a push. If it was on, all your workspaces land by a push after the update, and
  the line is removed from your settings file. If that cannot be done, Wallfacer does
  not start and says why, so that no work stays here unnoticed.

- Commits of a chat to your specs are pushed only in a workspace that lands by a push.

- API: `POST …/tasks/{id}/take-out` takes a task out of the line, and
  `POST …/tasks/{id}/done` takes a `message` for the commit. `GET` and `POST
  …/git/line-questions` tell why nothing lands in a repository, and settle it. A task
  has `landing`, `targets` and `tested`.

### Search

- `Cmd+K` opens a larger panel. Before anything is typed it shows the tasks and chats
  that wait for you, those at work, the recent ones, and how to begin something new.

- Tasks, chats, specs, artifacts, routines and docs can each be searched alone. The
  arrow keys to the left and right change the type. Artifacts are new in the search.

- A task has a menu with its next steps, its changes and its timeline, which
  `Alt+Enter` opens for the selected row.

- What is found in the docs is shown in whole words and without the marks of
  Markdown.

### GitHub

- Wallfacer connects to GitHub by itself. **Settings › GitHub** shows a code, and you
  enter it on GitHub. You need no account at latere.ai for it. The connection that was
  borrowed from there is no longer used, and its tokens are deleted from your computer.

- The connection goes through a GitHub App, so it reaches only the repositories that
  you choose. Wallfacer has no public app yet: until it does, register one of your
  own. The page has a link that fills in the form on GitHub.

- GitHub Enterprise Server works too. Its address is set on the same page.

- **Disconnect** ends the connection on your computer and then shows a link to the page
  on which GitHub forgets the app.

- API: `GET /api/github` has the state of the connection, `POST /api/github/connect`
  gives a code, `DELETE /api/github` ends the connection and `PUT /api/github/app` sets
  the app. They replace the routes under `/api/github/auth`, and `github` in
  `GET /api/config` is gone. A pull request of a task has no `body` any more, and a
  comment is answered with its address alone. `GET …/shipping` has the pull requests of
  all tasks, with their checks and reviews, in place of `GET /api/tasks/pulls`.

### Schedule

- **Schedule** has taken the place of Routines in the navigation. It shows what is
  coming as a list of the next days or as a week: your own events, tasks that start
  at a date, and the next run of each routine. The list of the routines is a tab of it.

- **New entry** adds an event with what should happen at it, or a task that starts at
  that time, once or again and again. Events can take whole days and repeat on days of
  the week.

- **Calendars** in the settings connects the calendars that you have: everything in
  Apple's Calendar on a Mac, a calendar at an address in the iCalendar format, or a
  Google account through an app of your own. An event that you make can go into those of
  the Mac and of Google, and you can change and delete what has nobody else in it there.
  For Google you allow that separately.

- Choose what happens at an event, once or each time: an agent writes a brief before it, a
  note is opened when it begins, the note is written up afterwards, or a task starts. You
  are told when something is ready. **Open its note** is on every event.

- A task that starts at a date does so without the switch **Implement**, up to twelve hours
  late. It stayed in the backlog before when the switch was off.

- A task that is tried again after a failure that passes by itself starts again also while
  **Implement** is off. It stayed in the backlog, without a sign that it had failed.

- A reminder is shown in the page, as a notification of the browser when you allow it,
  and by macOS or Linux while no page is open.

- Beside the agenda is what waits for you in all your workspaces, notes with something
  to decide, and what has landed since yesterday. **Your day** in Settings ›
  Notifications tells you of it once a day, at a time that you choose.

- **Settings › Notifications** is new. You can be told, in the same way, when work needs
  you, because a task waits or failed or accepted work cannot land, and when a branch
  begins to fail on GitHub. All are off at first and cover all workspaces.

- A routine can run at a time of day, on every day or on the days that you choose. The
  time stays the same when the clocks change. A run that was missed is made up for once,
  while it is nearer than the next one. New routines run every day at 9 instead of every
  hour. Those that you have keep their interval.

- What is due at a time starts within half a minute after the computer wakes up. The
  time it was asleep did not count before, so it came hours late.

- API: `GET /api/schedule?from=…&to=…` has the events, `/api/schedule/events` makes,
  changes and deletes your own and, with `calendar`, those of a connected calendar, and
  `PUT /api/schedule/plan` sets what happens at one.
  `/api/calendars` has the connected calendars and the ways to connect more.
  `GET /api/day` has what waits, what is to decide and what has landed.
  `POST …/routines` and `PATCH …/routines/{id}` take `daily` with `at`, `days` and
  `zone` in place of `interval_minutes`. `POST …/tasks` takes a `title`.

### Notes

- **Notes** is new in the navigation. A note keeps what was said in a meeting or what you
  thought of. You type it, or paste the transcript that Zoom, Google Meet, Teams or
  another program wrote, also as a `.vtt` or `.srt` file.

- **Record** on a note records the microphone, and in Chrome and Edge also the sound of a
  call. It goes on while you are on other pages, and what was said gets into the
  transcript. The sound is deleted then, unless you want to keep it.

- **Recording** in the settings says who writes it down: `whisper-cli` on this computer, or
  a service with an address and a key. Nobody does until you choose.

- You can speak in place of typing: the fields for Markdown have a microphone once that is
  chosen.

- An agent writes a note up when you ask for it: a summary, the decisions, the open
  questions and what there is to do. It has no tools, or on Codex, Grok Build and OpenCode
  only those that read. What you typed stays below.

- The note of an event has a **Brief**: what was decided and promised the last times, what
  became of it, and what has landed since. An agent writes it when you ask, or before each
  event.

- What it proposes becomes a task, a chat or a spec when you say so. The note shows how far
  each of them is, and the task says which note it comes from.

- The agents of a workspace are told where its notes are. **Agents know the notes** in the
  settings of the workspace switches that off.

- API: `…/notes` has the notes of a workspace, `…/notes/{id}/transcript` who said what,
  `POST …/notes/{id}/write-up` has one written up, `POST
  …/notes/{id}/brief` has its brief written, `POST …/notes/event` opens the note of an
  event, and `POST …/notes/{id}/proposals/{proposal}/task` makes a task of a proposal. `GET /api/config` has
  `toolless`, the harnesses whose agents can work without tools.

- API: `…/notes/{id}/sound` begins, plays and deletes a recording, `PUT
  …/notes/{id}/sound/{side}` adds samples to it, `POST …/notes/{id}/sound/stop` ends it, and
  `POST …/notes/{id}/sound/transcribe` has it written down again. `/api/speech` has who
  writes down what is said, and `POST /api/speech` answers sound with its text. `GET
  /api/config` has `speech`, whether anybody is chosen.

### Changed

- The navigation has the search, Artifacts and Schedule at the top, and the other
  pages in a group below. Settings, Docs, the theme and the account are in the menu
  at its foot.

- The console looks calmer. Names stand out by a darker grey and no longer by bold
  type, what is open lies on a grey fill in every list and tab row, and thin lines
  have taken the place of most shadows. Checkboxes are dark in the dark theme,
  too.

- There are far fewer boxes. Small buttons are words that get a ground under the
  pointer, and each screen has one dark button for what it is for. The navigation
  begins with the workspace; the name and the mark of Wallfacer are under Settings ›
  About.

- What you write is formatted while you type. `**bold**` is bold, `- ` begins a
  bullet, `- [ ]` a box to tick, and tables and Mermaid diagrams are drawn. A row of
  tools above the text does the same for those who do not know Markdown, with keys
  such as `Cmd+B`; **Aa** hides it. The agent still gets the Markdown as you typed it.
  This holds for tasks, replies, chats, comments, the prompts of agents and the system
  prompts. The **Preview** button is gone, since the text itself shows what it showed.

- These fields are one larger box. Below the text are buttons for a file and a
  command, what a message is about, the harness and Send. The key that sends is now
  chosen in Settings › Appearance.

- Chat messages that wait until the agent is free are kept by the server and no
  longer by the browser. They are answered in their turn when the page is closed,
  and after a restart. The pencil puts one back into the field to change it. API:
  `POST …/agent/messages` answers `waits` where it refused with `chat_busy`, and
  `GET …/agent/sessions` lists what waits in each chat.

- New colors. The console is grey, light or dark, and its buttons and switches are
  too. Color is left for states and names: each workspace and each tag has a color of
  its own. Links are underlined. The orange is gone. Under Settings › Appearance, **Graphite**
  is the default and takes the place of Clay and Indigo.

- Movements show what happened: a card glides to its new column, the mark under a
  tab or a page slides to the next one, menus unfold from their button, and what
  is closed fades. Where the system asks for less motion, nothing moves.

- Wallfacer has a new logo: a wall that is being built, and someone at it, a blue
  circle. It is white in the light theme and dark in the dark one. Press it under
  Settings › About, and the wall is built again.

- A page scrolls beneath the bar at its top, which lets it show through as frosted
  glass. So do the columns of the board, the chat and the list of chats.

- Buttons have the same corners as the fields beside them, and cards and menus have
  smaller ones. Headings, states, tags, paths and counts are set in the font of the
  rest of the console; the monospace font is left to code, commands and output.

- Archived specs and tasks can be told from the others. In Plan they stand below the
  other specs of their track, with a box in place of the dot; in Mission Control
  they are drawn as outlines.

- The field that you write in has a darker border and no thick frame around it.

- The menu of other products at the top of the navigation is gone.

- In the changes of a task, a press on the number of a line opens a comment, and the
  mark of a comment has its own place. On a phone the marks covered the numbers.

- The install script takes the newest full release. It also took a pre-release if
  that was newer. `WALLFACER_VERSION` still names any other one.

- The program is about 8 MB smaller, without the old website, its pictures and its
  Chinese font.

### Fixed

- A letter typed into a file while the editor scrolled could end up behind the cursor.

- On a Mac, a scroll beyond the end of a list or a page moved the whole console.
  Only the area under the pointer gives way now.

- The changes of a task are up to date when an agent finishes a short turn, the
  cards say how far they are behind after a merge, and the changes and the commits
  no longer fail or go missing for a moment while a task is merged.

- Settings, Analytics and other pages that are longer than the window scroll. What did
  not fit in the window was cut off and could not be reached.

- On a phone, each tab of a task begins at its top.

- `wallfacer doctor` counts no problems on a fresh setup. The folder and the file
  that the first start makes, and a sign-in that Claude Code already has, were
  reported as faults.

- A page of the docs that the search finds by its title opens. It led to an address
  that does not exist.

- After you open another workspace, the chats are always those of that workspace.
  When its chats could not be read, those of the workspace before it stayed on
  screen and could be written in. The console now says that they could not be opened.

- The console works in any number of browser tabs. With a few of them open the
  browser had no connection to the server left: every page stopped to answer, and
  one more tab did not open.

- A tab that stayed open while the server was stopped no longer slows down or
  crashes the browser. It opened more and more connections and never closed them.

- When the server is stopped and started again, the console is back within seconds,
  and everything it could not load meanwhile is loaded without a press. It could
  take 45 seconds, and most pages kept an error until you pressed Try again.
  While the server is away, one bar at the top says so, in every tab of the
  browser; each panel no longer says it again in red.

- When a change of the organization fails, the menu says why and you stay signed in.
  It sent you to the sign-in page without a word.

- The timeline of a task tells how its review ended, also when you opened another
  workspace while the review ran.

- A task that automation starts gets the prompt you saved last, also when you
  saved it at that very moment.

- A task whose test could not be started can be tested again.

- When you retry a task that waited for you, the time it waited ends on its
  timeline.

- API: `PATCH …/tasks/{id}` with a new prompt and `"status": "in_progress"`
  starts the agent with the new prompt. It got the old one. Of the statuses only
  `in_progress`, `backlog` and `cancelled` can be set; others left a task without
  an agent, or an agent at work on a task that seemed to wait. A request whose
  status is refused changes nothing else either.

- The agent that resolves a conflict is told correctly which side of it is the
  task's. It was told the opposite.

- On Windows, switching or changing a workspace no longer fails now and then
  with "Access is denied".

- A drawing that is saved right after a switch of the workspace goes to the
  workspace that is open. It could replace the drawing of the one before.

- You can switch the organization at the first try after a longer break. It said
  that the sign-in service did not answer.

### Servers

- People can sign in to `wallfacer web` with an account that they already have: at
  Google, GitHub, or any service that speaks OpenID Connect, such as Keycloak, Entra
  ID, Okta or latere.ai. `WALLFACER_URL` and `WALLFACER_SIGNIN` turn this on, and the
  configuration guide says how to register the server at each. The server does not start
  with settings that do not fit together, and says which.

- On the server, everybody has an organization of their own, and can create others and
  invite people with a link that works once. Owners manage the members. Going to another
  organization needs no new sign-in, and somebody who is removed is out at once.

- `wallfacer auth login --server <address>` connects your computer to such a server: a
  page opens, and you confirm the code that the terminal shows. Comments on specs then
  reach the people of your organization there, whatever service they sign in with, and
  you need no account at latere.ai. A Wallfacer that is already running connects within
  seconds. `wallfacer auth whoami` and `logout` say which server it is and disconnect it.

- The page of an organization shows what its members work on: the tasks of everybody who
  shows theirs, in the columns of a board, as they change. **Show it to …** in the
  settings of a workspace turns this on, and it is off at first. Others see the title,
  the column and the pull requests of a task, and that it waits for you, but no prompt, no
  result and no file. The server keeps none of it.

- On that page you can write to a person about a task of theirs. They see it on the task,
  are told of it as of work that waits for them, and answer there or on the page. Their
  agent does not get it until they pass it on. The messages are kept with the task on the
  computer of its owner.

- An owner can say how the organization ships, under **Shipping** on its page. The members
  are offered that in the workspaces that they show, and nothing changes until they take it.

- `wallfacer run` offers no sign-in any more until a setting asks for one. An account at
  latere.ai works as before with `AUTH_URL=https://auth.latere.ai`, or any other `AUTH_`
  variable or `WALLFACER_COORDINATION_URL`, in the environment or `~/.wallfacer/.env`.
  Without a sign-in you see all workspaces, also those of an organization.

- `wallfacer web` keeps people and organizations in the database of
  `WALLFACER_DATABASE_URL`, and without one in memory. Where people sign in, it does not
  start while the database cannot be used.

- `wallfacer run` is for the one person who uses the computer. `WALLFACER_CLOUD`, which
  made it a server for several people, is gone, and `wallfacer run` does not start while
  the variable is on: every visitor who comes through a proxy would otherwise get the
  key of the server. Each person runs a Wallfacer of their own, and `wallfacer web`
  passes their comments on. From another computer, `wallfacer run` always asks for
  the server key.

- Somebody who may not see a workspace is refused there. They could create tasks and
  routines in it, change its automation, draw on its whiteboard, and got a terminal on
  the server.

- No address of a comment server is built in any more. Comments on specs still
  went to the public server that was switched off in October 2026, so Plan only
  said that the connection was down. Without `WALLFACER_COORDINATION_URL`
  Wallfacer connects only to a server that you connect it to, and the line under a
  spec says how.

- `WALLFACER_COORDINATION` and `WALLFACER_COORDINATION_URL` work in
  `~/.wallfacer/.env` as well. They were read from the environment only.

- The website and the sign-in with `AUTH_CLIENT_SECRET`, `AUTH_REDIRECT_URL` and
  `AUTH_COOKIE_KEY` are gone from `wallfacer web`, and these variables mean nothing to
  it. Computers that are signed in at latere.ai connect to it as before. Without
  `WALLFACER_SIGNIN` its page shows the line that people add to their settings for that,
  and what to set so that people can sign in.

- `wallfacer web` accepts only sign-ins that were made for Wallfacer. With neither
  `AUTH_AUDIENCE` nor `AUTH_CLIENT_ID` set, it took a sign-in that was made for any
  other service of latere.ai.

## v0.7.0 - 2026-12-25

If you use v0.6.1 or earlier, update: a file or a web page that an agent read
could run scripts in the console and start programs on your computer. This release
closes that, and every screen of the console was gone through.

Before you update:

- A fleet that was switched back to a fixed order has to be edited and saved once
  more. Until then its work is merged without your review.
- Deleting a workspace now deletes the branches of its tasks as well, with work
  that is not merged.
- Saved links to artifacts no longer work. Open the page from **Artifacts** again.
- Routines made before this release belong to nobody, so somebody signed in with
  an organization does not see them. Make them again there.
- Scripts that read errors of the API find the text in `error.message`; it was in
  `error`. Several states that answered 400 answer 409 now.

### Security

- The console no longer runs scripts that come in with a text. It put the HTML
  in an agent's answer, a prompt, a chat message, a comment, a spec or a doc
  into the page as it was, so that a prepared file or web page an agent read
  could act in the console with the key of the server, which starts programs on
  the computer. What people and agents write is now shown as written, HTML
  included; files keep the harmless part of theirs; diagrams run no scripts. A
  picture in an agent's text is a link and is not loaded.

- A page under **Artifacts** can no longer act in the console. It ran with the
  rights of the console, and its address held the key of the server, so a
  script in it could start tasks and use the terminal. It now has neither, in
  the frame and in a tab of its own. Such a page can no longer use
  `localStorage` or cookies. The address of the tab is good for at least six
  hours; one that was saved before no longer works.

- The browser runs only the scripts that belong to the console, whatever else
  gets into a page, and no other page can show the console in a frame.

- On a server with several accounts, a request about one task answers only for
  someone who may see the task. The board hid the tasks of others, but whoever
  knew an id could still read the logs, the diff and the outputs, and start,
  change or delete the task. The same holds for routines and for chats about a
  task.

- Summaries, costs, timings, counts and the debug pages cover only the tasks
  that the person who asks may see, and the live board no longer reports the
  deletion of a hidden task. An agent sees the tasks that the owner of its own
  task may see. Without a signed-in person, the health check of a server in
  cloud mode counts the tasks and names none.

- Taking a spec off the board no longer cancels a task of somebody else, and
  stopping the agent no longer stops its reply in a chat about one.

- When a sign-in to an agent's account ends without a token, the log names only
  the fields of the provider's answer. It had the whole answer, which can hold
  other tokens.

- Built with Go 1.27.5, golang.org/x/net v0.64.0 and OpenTelemetry 1.47.0,
  past every known vulnerability in the standard library and the Go modules
  that this code can reach. Among them are a flaw in certificate verification
  (GO-2026-6809), a crash of the HTTP server when a request body's size limit
  races with its headers (GO-2026-6859), a way past the length limit on
  telemetry attribute values (GO-2026-6974), and excessive CPU use on
  international domain names (GO-2026-7051).

- The console is built with updated frontend packages, DOMPurify, Mermaid and
  markdown-it among them, which fix published vulnerabilities in what the
  console renders and in the tools that build and test it.

- `wallfacer run` in cloud mode answers an API request only with an account or
  the server key. Without a configured key, anyone who reached the server could
  read and change all tasks, workspaces and settings. The sign-in now works from
  other computers when a server key is set as well; it was refused there.

- In cloud mode an action on GitHub uses the sign-in of the person who asked for
  it. The server kept the sign-in of the last visitor and used it for everyone.
  Comments on specs went out under that sign-in too, over one connection for the
  whole server, so they are not available in cloud mode.

- In cloud mode the page that a sign-in returns to is asked for without the server
  key. A key in the address was passed on with it.

### Changed

- Comments on specs need a server of your own that passes them on, named in
  `WALLFACER_COORDINATION_URL`. The public one at wf.latere.ai was switched off
  in October 2026, together with the website there.

- Deleting a workspace also deletes the working copies and the branches of its
  tasks, unmerged work included, and stops the agents that work on them. The
  question before it says so. They stayed on the disk and in the repositories,
  where nothing would remove them any more.

- A routine, the tasks it makes and the tasks made from specs belong to the
  person who made them. They had no owner, so that members of an organization
  did not find them on their board.

- `GET /api/debug/runtime` lists the work that the server itself has in the
  background next to that of the agents.

- The history of a task has one line for each thing that happened, in plain
  words and with the names of folders instead of full paths. A commit, a merge
  or a sync used to leave up to six lines each. When a test has failed so often
  that automation no longer goes on by itself, the history says so.

- gRPC-Go v1.83.2, past GO-2026-6443 (GHSA-2v4p-qf9q-27wj), in which a gRPC
  xDS server crashes on a request that carries neither an `:authority` nor a
  Host header; Wallfacer runs no gRPC server and the affected code is not
  reachable from it, so earlier releases were not exposed.

- OpenTelemetry Go v1.46.0, with the log modules at v0.22.0, the slog bridge at
  v0.20.1 and otelhttp at v0.71.0, past GO-2026-6615 and GO-2026-6505, and
  `latere.ai/x/pkg` v0.90.2. pkg v0.90.2 names the service resource with
  semantic conventions v1.43.0, the schema of this SDK; with an older schema
  the two conflict when merged and the server disables telemetry export at start.
  `latere.ai/x/topos` is at v0.7.0, the last release with the adversarial
  review and graph packages Wallfacer uses; the earlier pin does not build
  against pkg v0.90.2.

- The shared footer and product switcher follow latere-ui v1.30.1. The
  product switcher sends Lux to the platform console's Models section and no
  longer offers Drive. The footer puts the lockup, the social profiles and
  icon menus for theme and language beside four link columns (Applications
  with Research, Platform, Company, Legal) under semibold headings in the
  full text tone, and links the platform console in place of the separate
  Topos, Cella, Lux and Drive entries. Wallfacer's own footer rules, which
  overrode the shared layout, are removed.

- The connection that shares spec comments no longer sends the name of the
  computer or an identifier of the workspace. The service never used them.

- The pictures of the guide and the README show three weeks of work on a small
  project, with a running task, a review and costs.

### The console

Every screen of the console was gone through and most were written anew. What
you could do before you can still do.

- **Everywhere.** Each page has one address that names what is open, so Back,
  a reload and a link you send lead to the same place; the board is at `/board`.
  Search finds commands, pages, tasks, specs and docs in one list and offers for
  a task what its card offers. Every shortcut is in one list behind `?`, and none
  fires while you type. All pages fit a phone, can be used with the keyboard, and
  keep text readable in every palette, light and dark. A page that could not load
  something says so and offers to try again, where an empty list used to stand.

- **Board.** A card shows the state of its task once, with the reason when
  something went wrong, and its buttons are what the server allows right now. A
  new task is written in a dialog; its text is kept when you close it. The
  archive is a section under Done, and the trash has a button in the top bar.
  Dragging a task to another place saves that place, also with a filter on. The
  files of all folders of the workspace stand beside the board.

- **An open task** has six tabs: what the agent said and your reply, its steps
  as they happen, the changed files with comments on lines, test and review, the
  history in plain sentences, and the steps in time. Beside them are its facts:
  model, cost against its limit, branch, folders and dependencies. A task that
  reached its limit offers to raise it. One whose branch is not on GitHub says
  how to push it.

- **Automation** has a switch for Review beside Implement, Test, Submit, Catch up
  and Push, on the board and in Settings.

- **Plan** has a page for each spec that says what comes next and offers that
  step first, with its task, its pull request and the specs it depends on. The
  contents and the comments stand beside the text and no longer cover it. The
  list can be used with the arrow keys, and Space selects specs to dispatch.
  Before a dispatch, the question names the specs that should come first. Whether
  a spec can be dispatched is what the server says. In a workspace with several
  folders each folder has its own roadmap.

- **Chat** looks the same on its page, in the window and on the start page of
  Plan. Over the message field it says what the chat is about, the workspace, a
  spec or the prompt of a task, and a spec can be chosen there. One line says what
  the agent is doing and for how long. Text that was not sent and messages that
  wait are kept when the page is left. An agent that cannot start names the cause
  and leads to its settings. Archiving a chat has an Undo; deleting all messages
  asks first. Enter does not send while a Chinese or Japanese word is composed.

- **Files.** The editor shows and saves the exact text of a file. It used to lay
  out JSON anew and to lose the line ends of Windows. It saves with ⌘S (Ctrl+S)
  and says whether a file is saved. When an agent or another program has changed
  the file since, it shows the differences and lets you take either text, where a
  save used to overwrite the other one.

- **Whiteboard.** Two windows no longer erase each other's drawing, a drawing
  cannot end up in another workspace, and what was drawn just before the page was
  closed is kept. The page says whether the drawing is saved.

- **Artifacts** says which folder it shows. New files appear by themselves, and a
  page that changes while you look at it offers its new version.

- **Agents** says what a fleet does when a task runs with it, and marks the fleets
  whose work is merged without a test and without your review. A fleet is edited
  as a list, so it works on a phone and with the keyboard. What each agent starts
  from and whether the run goes on after a failure can be set, and is kept; a save
  used to lose it. A fleet that was switched back to a fixed order before this
  release has to be edited and saved once more; its page says when. Leaving with
  unsaved work asks first.

- **Routines** have a name, and everything but the fleet and the tags can be
  changed with the form of a task. Deleting one moves it to the trash.

- **Mission Control** fits its graph at any width. It is moved and zoomed with
  mouse, touch or keys, and remembers which states are hidden. It says what a
  spec or a task waits for and offers what can be done with it.

- **Analytics** has two tabs, Cost and Time, and one period for both, which the
  address keeps. The rows of every table add up to its total. Tokens read from the
  cache and written to it are counted apart.

- **Settings** send only what was changed, so a change made elsewhere at the same
  time stays. A number outside its range is refused beside its field. A key can be
  tested before it is saved. The limits of a review and of tests at the same time
  have fields, and the system prompts have an entry.

- **Docs** in the console show their pictures, lead to the named section of a
  page, and have a list of pages on a phone. An address without a page says so.

### API

- Without an open workspace, creating a task or a routine and starting, resuming,
  syncing, testing or reviewing a task answer 503 with the code `no_workspace`.
  They made a task that had no folder to work in.

- `POST /api/admin/rebuild-index` and `/api/coordination/ws` refuse a request in
  the form of every other error, `{"error":{"code","message"}}`, with the codes
  `sign_in_required` and `administrator_required`. They answered with the text
  in `error` itself.

- `GET /api/tasks/{id}/events` takes `prompt_round` and `prompt_round_revert` in
  `types`. Both kinds were in the history already and refused as a filter.

- `GET /api/explorer/file` and `GET /api/whiteboard` answer the version of what
  they return in `ETag`. A save that sends it back in `If-Match` is refused with
  409 when somebody has changed the file or the whiteboard since. A save without
  the header replaces it as before.

- Each spec of `GET /api/specs/tree` says in `dispatchable` whether it can be
  sent to the board, and in `blocked_by` which specs it waits for.

- `GET /api/tasks?archived=true` answers a page of the archived tasks as
  `{"tasks", "next", "total"}`, the last changed first, with `limit`, `before`
  and a search in `q`. It replaces `archived_page_size`, `archived_before` and
  `archived_after`, which mixed the pages into the live list.

- `GET /api/tasks/{id}` reads one task, also an archived or deleted one.
  `GET /api/tasks/deleted` says for each task when it was deleted and until
  when it can be restored.

- `GET /api/tasks/behind` says for all waiting and failed tasks at once how many
  commits their base branches are ahead.

- What cannot be done to a task in its present state is refused with a code and a
  sentence that says what to do: feedback, done, resume, test, review, sync, a
  move, archive and restore. A wrong state is 409 now where it was 400. Starting
  a task while no more may run is 409 `parallel_limit` with the limit.

- A task that has spent its limit on cost or tokens is not resumed until the limit
  is raised, 409 `task_budget_spent`. It started, and stopped again after one turn.

- On Windows a review and its switch are refused with 501 `review_unsupported`, and
  tasks are tested instead. Every review ended there with an error. `GET /api/config`
  says in `review_supported` whether reviews run on the computer.

- `GET /api/tasks/{id}/review/transcript` answers a task that had no review with an
  empty transcript instead of 404.

- `GET /api/tasks/{id}/pr` answers a task that can have no pull request with an
  empty `repository` and no longer with an error, and says whether GitHub has the
  branch. Opening a pull request for a branch that was not pushed is refused with
  that reason, 409 `task_branch_not_pushed`. All refusals of the GitHub
  routes have a code and a sentence that says what to do.

- `GET /api/tasks/pulls` answers the open pull requests of all tasks, with one
  request to GitHub for each repository.

- `GET /api/config` names the `version` of the server.

- `GET /api/config` has `max_parallel`, the number of tasks that may run at the
  same time in the open workspace.

- `POST /api/tasks/{id}/move` puts a backlog task after another one or first.

- `POST /api/tasks/archive-done` can be limited to some tasks with `ids` and
  answers the ids it archived, no longer their number. `POST
  /api/tasks/unarchive` takes several tasks out of the archive.

- The task stream follows the workspace. After a switch it sends `workspace`
  and the tasks of the workspace that is open now, on the same connection.

- `POST /api/tasks` and `POST /api/tasks/batch` take the harness and the
  dependencies of a task as well, and create it complete or not at all.

- `wallfacer_tasks_total` leaves out the records that tests of a harness left as
  tasks in earlier versions, as every other count does.

- `PATCH /api/routines/{id}` changes the prompt of a routine and what its tasks are
  given. It was in the documentation and answered 405.

- `POST /api/routines` keeps a title, criteria, model, harness and limits, and
  gives them to the tasks the routine creates.

- `GET /api/me` of `wallfacer web` answers a signed-out caller with the error
  format of every other route and the code `sign_in_required`. The status is
  still 401.

### Fixed

- What is typed into the terminal right after a shell has ended reaches the shell
  that takes its place. It could get lost.

- A command that is cut off in the steps of an agent, and the subject of a
  commit that is cut off under Changes, can be read in full as a tooltip.

- An artifact can be made of several files. The styles, scripts, pictures and
  further pages next to an HTML file were refused, because the browser asked
  for them without the key of the server.

- The whiteboard takes its fonts from the program and not from the internet, so
  that a drawing looks the same without a connection. The program is about
  12 MB larger for it, most of it for Chinese handwriting. An embedded post
  from X or a gist stays empty now, since it needs scripts of that website;
  videos and other embedded pages are shown.

- A task that goes on after its limit was raised is no longer marked as having
  used up its budget.

- The **Review** switch is kept with its workspace, like the other switches of
  the automation. It was off again after a restart, and stayed on when another
  workspace was opened.

- Changing a switch of the automation no longer undoes a change to the list of
  workspaces that is made at the same moment.

- The sandbox proxy works on a server that has a server key. The key was asked
  for first, so the token of a sandbox was refused before the proxy saw it.

- A task on several repositories is merged into all of them or into none.
  When one repository refused the commit, could not be staged or had lost its
  worktree, the task was marked done, and that repository's worktree was
  deleted with its uncommitted work. The task now fails, the error names the
  repository and git's answer, nothing is merged, and every worktree and
  branch is kept, so the task can be committed again. If the last step, moving
  the main branch, fails in one repository after another has already received
  the work, the error says which ones have it.

- A task keeps to its own workspace when another one is opened while it runs.
  From the next turn on its agent was started in the first folder of the
  workspace on screen, in the folder itself and not in a worktree. A task that
  started after the switch got worktrees of the other workspace, and titles
  and summaries written after a task had finished were lost.

- The agent that resolves a conflict works in the worktree that has the
  conflict. For any repository of a task but the first it was started in the
  first repository's own folder, where it could rebase what was checked out
  there, and it was told a path that does not exist.

- A test run never replaces the answer of the work that it tests. When its
  agent crashes, reports an error or is cut off by the budget, the task waits
  for review as before, with the reason on its timeline and the badge "no
  verdict". It is neither submitted, sent back nor tested again by itself. A
  crash or a spent budget left the task marked as under test, and neither
  testing nor submitting went on. A verdict counts when the test spent the rest
  of the budget.

- Work is not finished without the review that is asked for. When Review was
  switched on together with Submit, or while Submit was looking at a task, the
  task could be finished before its review had started.

- A spec is not marked as possibly out of date for a change of the same day. The
  day ended by the clock in Greenwich, so west of it the work of an afternoon
  that finished a spec marked it at once.

- The verdict of a test is the last line of the answer that says PASS or FAIL.
  A quoted `**PASS**` counted although the answer ended in `**FAIL**`, "BYPASS"
  was a pass, and an answer without a verdict could pass on phrases such as "5
  passed" or "no changes needed". Such an answer now counts as failed. The pass
  and fail patterns of a task are applied before the verdict is read, as
  documented; they were ignored when the answer had one.

- Stopping the server leaves a running task for the next start, which hands it
  to the user as after a crash. It was marked failed, or sent back to the
  backlog to begin again. A test that was running can be started again; the
  task was taken to be under test for good.

- A run that breaks down in a fixed-sequence or agentic fleet fails its task,
  which stayed in progress for ever, and every failed task says why.

- A task whose commits cannot be recorded keeps its answer and its session. Both
  were replaced by the error.

- The output of each attempt to resolve a conflict is kept as a turn of its own.
  Each attempt, and then the next turn, replaced the one before.

- A sync says for each repository whether it was rebased, was up to date or
  could not be synced, and why. It ended with "Worktrees are up to date" also
  when it had skipped one or could not reach the remote. A task that is
  cancelled while a conflict is resolved stays cancelled; the task's own agent
  was started on the conflict instead.

- When Claude reaches its limit and Codex takes over, Codex gets its own
  configured model and the whole task. It was started with the task's Claude
  model, and with an empty prompt when Claude had been cut off before.

- An agent that crashes after its first line of output is a crash, and the task
  is tried again. It was taken for a finished turn and waited for review.

- A chat title, a commit message, a drift check or a review round never uses the
  text of an error as its answer.

- When Claude no longer knows the conversation of a task, the new conversation
  gets the task and the feedback it was started with. The feedback was dropped,
  and an agent that answered nothing at all was not started again.

- A fleet with a fixed sequence works on the task's own branch and worktrees, and
  the task then waits for review. Its agents worked in the workspace folders
  themselves, and the task ended as done without a commit, a result or a turn.
  Each step is now a turn with its output and cost, the last answer is the
  result, and the budget and a cancellation hold between steps. Feedback and a
  retry begin at the first agent again.

- A copy of the built-in fleet runs. It failed at the title, summary and commit
  message steps, which got the task's prompt in place of what they work on.

- Agents that a user wrote run in fixed-sequence fleets. Every such task failed
  with "no binding registered". An agent gets a workspace folder when it asks for
  `workspace.read` or `workspace.write`.

- A task that is cancelled while it waits for a free agent does not start any
  more.

- What an agent printed before it failed is kept with the turn, and the tokens of
  failed runs and of conflict resolution are counted.

- A commit takes the work of an agent that left the task's branch for a branch
  of its own or a detached HEAD. The task was shown as merged and the work was
  deleted with the worktree.

- A failed turn of Codex, OpenCode or Pi is a failure. A Codex turn that failed
  with half an answer, an OpenCode error after some text, and an aborted Pi run
  counted as finished. The task shows the agent's own error message.

- An agent cannot hang any more because it writes a lot to its error output,
  prints a line of more than 1 MiB, or leaves a background process behind. The
  task then stayed in progress until its timeout.

- After a restart in the middle of a commit, a task is done only when every one
  of its repositories has the work. It was marked done when one branch had a
  recent commit, merged or not, and its worktrees were then deleted.

- The clean-up of finished tasks keeps a worktree with work that is nowhere
  else, and the worktrees of failed tasks that are archived. It also removes
  the branches it left behind so far, and it covers every open workspace, as
  does the repair of damaged worktrees.

- A worktree that loses its link to the repository keeps its files. Every two
  minutes the health check looked for such worktrees and, like the next run of
  the task, deleted the folder and checked the branch out again, without the
  changes nobody had committed. The folder is now linked again in place. A
  worktree that is gone together with its branch is reported as lost; it is no
  longer replaced by an empty one that then commits as "nothing to merge".

- A task that cannot be set up in one repository keeps its worktrees in the
  others. They were deleted with the failed one.

- Two workspace folders with the same last name, such as `api/app` and
  `web/app`, get a worktree each. The second one was given the first one's.

- A `CLAUDE.md` or `AGENTS.md` that a task creates is committed. Until now it
  was deleted before the commit.

- With sign-in, a page received the changes of tasks that belong to other
  people and organizations, which its list of tasks leaves out.

- The task search and the list of archived tasks read a text like the filter
  over the board: `#tag`, `#"two words"`, and every other word has to match.
  They looked for the whole text in one piece.

- With sign-in, the task search showed tasks of other people and organizations.
  A search could also stop the request when a long text held letters that take
  more room in lower case.

- The parallel limit of a workspace holds as soon as it is set. It was only used
  after a restart of the server.

- A change to the prompt, the settings or the limits of a task that has left the
  backlog is refused with a sentence. It was answered as done and dropped. The
  limits of a task that waits or has failed can be raised, now also its time.

- Deleting a running task stops its agent. The agent went on in a working copy
  that was gone, and the task came back from the trash as running. A task whose
  changes are being committed can be deleted when that is done, and one that
  cannot be moved to the trash keeps its work.

- A spec whose task is being committed can be taken back from the board when that
  is done. The commit was cancelled halfway.

- The changes of a task whose agent names no session are committed when the task
  is done. They were left behind in its working copy, and the task was shown as
  done.

- The token budget of a review counts new tokens only, for the author of the work
  as for its critics. The author reads its long session from the cache in every
  round, which used the budget up and left many reviews unfinished.

- A task that is cancelled between two turns of its agent does not start the
  next one.

- A routine runs an interval after its last run, also when the server was
  restarted in between; one that is overdue runs at once. Every restart began
  the interval again.

- After a switch to another workspace, a page that was open elsewhere kept
  showing the tasks of the old one while an agent was still working there, and
  a second tab never learned of the switch.

- A page that reconnected after the server had restarted could miss changes.

- Commits that Wallfacer makes in a workspace contain only the files it wrote.
  A chat round, a change of a spec's state and a spec saved in the explorer
  also took in what was staged or changed beside them; those files now stay as
  they are. Undoing a chat round or restoring a spec keeps edits that are not
  committed yet.

- Sending specs to the board either creates every task or changes nothing. A
  failure halfway left specs linked to tasks that did not exist.

- Sending a spec to the board, taking it back and finishing its task are
  committed like every other change of a spec. Without that, undoing a chat
  round could take the task out of the spec again.

- In a workspace with several folders, undo takes back the newest round of the
  chat. It took the newest one of the first folder that had any.

- The list of prompts beside the files leaves out the tasks of other
  organizations, as the board does.

- The output of a task that cannot be read is reported. The console showed an
  empty log.

- Taking a spec back from the board stops the agent that works on its task.
  Only the card changed, and the agent went on.

- In a workspace with several folders, a spec opens, changes and is sent to
  the board in the folder it was chosen in, also when another folder has a spec
  at the same path. `GET /api/specs/tree` names the folder of each spec in
  `workspace`, and `POST /api/specs/transition` takes it.

- A task made from a spec carries the track of its spec as a tag.

- A chat answers one message at a time. Two messages sent together could both
  start, and an answer that had to be asked for again ran without the limits
  of the first try. The answer is stored in the workspace the message was sent
  in, also after a switch to another one.

- A chat reply that the user stops is kept as stopped. It said that the agent
  had stopped by itself and to check the credentials.

- A chat command that is refused leaves no message in the chat.

- Taking a spec out of the archive answers the status that the spec has.

- A comment on a spec that was deleted can be resolved.

- Sending specs to the board that fails halfway leaves no tasks in the trash.

- In a chat about a task, a reply changes the prompt of the task only when it
  gives a new one. Every reply replaced the prompt, so a question the agent
  asked back became the task.

- `/create` in a chat about a task is refused. It created the spec and made the
  chat one about a spec as well, after which it took no further message.

- An agent can be set to every program that the console offers for it. All but
  Claude Code and Codex were refused.

- A chat, a spec or a file that cannot be read or saved says in a sentence what
  happened and what to do, in place of the text of an internal error. Every
  refused request answers `{"error": {"code", "message", "details"}}`; a script
  that read `error` as a string reads `error.message` now.

- A sign-in that did not work says why in a sentence. A token from a provider
  that Wallfacer has no setting for is refused; it replaced the Claude token.

- A workspace or a folder that cannot be opened, created or changed says why
  in a sentence. A change that could not be stored answers 500 and no longer 400,
  and a folder that may not be read 403 and no longer 500.

- Every refused request answers with a code and a sentence, the last of them in
  the settings, the terminal, the history and outputs of a task and the proxy
  for models. A test of an unknown harness answers 422 like the settings, and
  no longer 400. A task that a chat is changing is refused with
  `task_chat_busy` and the chat in `details.thread_id`.

- A chat about a task whose prompt can no longer be changed says so. The reply
  looked as if it had been applied.

- `/create` reports a spec as created when only its row in `specs/README.md`
  could not be written.

- An agent that a fleet uses cannot be deleted. The answer names the fleets.
  A step of a fleet with an agent the user wrote shows the name of that agent.

- One broken agent or fleet file no longer stops the others from loading or
  from being saved. `GET /api/definitions/problems` lists the files that could
  not be used and why.

- A prompt that cannot be saved is reported as a failure of the server, a
  comment on a spec that does not exist as not found, and a file opened as a
  folder in the explorer as a wrong request.

- A log line that arrives in two parts is shown. A signal that keeps the
  connection open could land in the middle and break it.

- A task without saved output says so in the console, where its log was empty.

- After a lost connection the task counts of other workspaces are right at
  once, and a file open in the explorer shows a change made while the view was
  connecting.

- The transcript of a task is shown again in a local run, and artifacts open
  in the console and by their direct link. The server refused both, because it
  did not take the server key in the way the console sends it. The key is now
  accepted in the `Authorization` header on every address, and as `?token=` on
  those a browser opens by itself.

- `wallfacer run -addr '[::1]:8080'` opens the browser on the board. The
  address it was sent to, and the sign-in's return address for an IPv6 host,
  lacked the brackets that such an address needs.

- A signed-out user of a local run can answer a task that waits for feedback.
  It needed an account although creating and starting the task did not.

- Comments on a spec arrive in a workspace that was opened after Wallfacer
  connected, and on a console opened from another machine. They were stored,
  and showed up only after a restart or not at all.

- An address the console does not know shows its "Page not found" in a local
  run instead of a bare JSON error. An unknown address under `/api/` is an
  error with status 404 and never the page; `wallfacer web` without a sign-in
  answered `/api/me` with the page, which the console took for a signed-in
  user.

- Signing in on a hosted console returns to the page that was asked for. It
  always ended on the start page.

- Searching the docs no longer fails on a page with certain letters before the
  match, and the excerpt shows the match.

- A task shows the pull request of its own branch or none. It could show, and
  comment on, another open pull request of the repository.

- `wallfacer spec validate` fails on a file it cannot parse when that file is
  named, on a specs directory that is missing or cannot be read, and on a path
  that names no spec. It reported all of these as clean. With `-specs-dir`,
  dependencies are looked up in that tree. In the `-json` report the keys of a
  result are now `path`, `severity`, `rule` and `message`, in lower case like
  the rest.

- `wallfacer auth whoami` prints the `principal_id` and `org_id` of the sign-in
  and says when it has expired. `wallfacer auth login` refuses `--personal`
  together with `--org`, where the organization used to win silently.

- `wallfacer status` reports a refused request as such and not as a server
  that cannot be reached, and with `-json` it exits with code 1 when the
  request failed.

- Enter in a question such as "Delete this workspace?" presses the button that
  has the focus. It confirmed the question even while "Cancel" had it, and so
  deleted what the reader meant to keep.

- A spec is marked complete when its task is done in every workspace. It
  happened only in the workspace Wallfacer started on, and only while that
  workspace was the one shown; started without a workspace, no spec was ever
  completed.

- A task that was running when Wallfacer stopped unexpectedly moves to Waiting
  as soon as its workspace is opened. In any workspace other than the first it
  stayed In progress for good, with no agent behind it. Deleted tasks past
  their retention are likewise removed in every workspace.

- A second Wallfacer instance on one machine, which starts on a free port when
  its own is taken, no longer sends the browser to a sign-in that returns to
  the first instance: sign-in by browser redirect and organization switching
  are off there, the account menu says why, and device-code sign-in works as
  before.

- A signed-out browser on the machine Wallfacer runs on reaches sign-in by
  browser redirect, where `/login` and `/callback` answered
  `401 {"error":"unauthorized"}` because a page navigation cannot present the
  server key; a browser on another host still needs the key there, and
  signs in with a device code.

- The **Sign in via latere.ai** button on the GitHub tab in Settings signs in
  the way the account menu does, by device code in a modal, instead of sending
  the browser to `/login`, and shows the GitHub connection as soon as the
  sign-in completes.

- Switching organization on a local instance ends the session of the previous
  organization before the browser leaves for sign-in, as it does on a hosted
  one, so a switch abandoned at the sign-in page no longer leaves the account
  menu in the old organization.

- A review transcript that cannot be read to its end is marked incomplete in
  the task's verification panel, and the server logs the reason, where the
  rounds before the unreadable part were shown as the whole debate.

- A task on the `topos` harness, or on a delegating fleet, is refused before it
  starts when no model credential is configured: the task fails with the
  `model_credential_missing` category and one sentence that names
  `ANTHROPIC_API_KEY` and where to set it, no worktree is created, nothing runs
  or is committed, and the harness is reported unusable until a key is set.

- A task pinned to the `topos` harness gets a generated title and an oversight
  summary, which run in-process like its commit message, and its test run uses
  the configured default subprocess harness; each of these failed before with
  "unsupported agent".

- A chat round is recorded in the usage log under the harness that ran it, not
  always under Claude; rounds on a harness other than Claude are recorded with
  zero tokens and zero cost, because their usage is not read yet.

- A client on another host needs the server key to reach the API of a local
  instance whatever account it is signed in with; a sign-in stands in for the
  key only on the machine Wallfacer runs on, and on a cloud-mode deployment.

- `wallfacer status` and `wallfacer spec` write colors only to a terminal, and
  none when `NO_COLOR` is set. Escape codes no longer end up in a file or in the
  next command of a pipe, and `wallfacer status -watch` clears the screen only
  in a terminal.

- Cursor, OpenCode and Pi are no longer started with the default model of
  Claude. `CLAUDE_DEFAULT_MODEL` and `CLAUDE_TITLE_MODEL` were passed to every
  harness but Codex; these three now choose their model themselves unless the
  task names one.

- The model recorded for a task is that of the harness that runs it, also when
  the env file and not the task chooses the harness. It was the default model of
  Claude then.

- A server that stops while summaries of older tasks are being made, started
  with `POST /api/tasks/generate-oversight`, records how each attempt ended. A
  task could keep a summary that said it was still being made.

- The help texts of the metrics `wallfacer_running_containers` and
  `wallfacer_circuit_breaker_open` speak of agent processes and their launches,
  which is what the values count. The names stay.

- The board that an agent reads names the real folder of another task's
  worktree in `worktree_mount`. It named a path below `/workspace`, which does
  not exist on the host.

- Signing in to Claude or Codex from Settings says when another program holds the
  port the sign-in needs, and works again when the port is free. It answered with
  an internal error.

- A cost reads the same on every screen, "$15.08". Only one below a cent has
  more digits, "$0.0042". Tables wrote "$15.0800" beside a total of "$18.79".

- Cancelling a task whose agents run inside the server, on the `topos` harness
  or a delegating fleet, stops them. They went on asking the model, at a cost,
  until they were done.

- After agents could not be started several times in a row, tasks start again
  once the cause is gone. The automation took the single trial for itself, and
  nothing started until the server was restarted. While that trial is open, only
  one task is started for it.

- The verdict of a review is dropped when a task is retried, and when an agent
  resolves a conflict while the task is synced. Changed work could be submitted
  automatically on the strength of the review of an earlier version.

- Syncing two tasks of one repository at the same time, or syncing one while
  another is committed, no longer mixes up their uncommitted changes. One waits
  for the other now, because all working copies of a repository share one git
  stash.

- Changes that a task makes to `AGENTS.md` or `CLAUDE.md` are in its diff, and
  in what the test and the review are shown. They were left out, and were
  committed unseen.

- The harness that the console names for a task without one of its own is the
  one that runs it. With only a default model for Codex in the settings it named
  Codex while Claude ran, and it did not regard the harness set for
  implementation.

- Changed prompts apply everywhere. The test of a task, started by hand or by
  the automation, and the chat about specs or a task used the built-in prompts,
  whatever was changed in Settings or in `~/.wallfacer/prompts/`.

- A task whose work could not be committed or merged says so on its card. It has
  the new category `commit_error`, where it had none or `unknown` before. It is
  not tried again by itself.

- Settings show the number of tasks that run at the same time as it is. Without
  a value of its own it said 5, while one task ran at a time.

- Two folders of a workspace can have a spec at the same path. Mission Control
  gave both the same place in its graph, with the lines of both, and a task made
  from the second opened the spec of the first. Each now stands for itself, and
  a task keeps the folder of its spec. `GET /api/graph` names the folder of a
  spec in `workspace`, and a task has it in `spec_source_folder`.

- The live status of git and the live comments on specs stay connected behind
  a proxy that closes a quiet connection. Both now send a heartbeat, as the
  stream of the tasks does.

## v0.6.1 - 2026-09-26

### Fixed

- An agent-graph run through Lux reaches a gateway served under a base path.
  The model leg reduced `ANTHROPIC_BASE_URL` to its origin, so
  `https://api.latere.ai/v1/models/anthropic`, the Lux core's Anthropic door,
  sent the lux-native call to `https://api.latere.ai/lux/v1/generate`, where
  nothing answers. It now drops only the trailing `/anthropic` segment and
  keeps the base path. A gateway at the root of its host is unaffected.

- A spec comment's anchor is written as text, which is correct on any database
  connection. A json value handed to Postgres as bytes is sent as a binary
  string and arrives as a hex literal, which a json column refuses whenever
  parameters travel in the text format. Connections that ask the server to
  describe a statement first, which is how the coordination plane connects
  today, accept it, so nothing was failing in production. The build refuses a
  json value bound as bytes, so this cannot return unnoticed.

## v0.6.0 - 2026-09-19

### Changed

- The coordination plane serves through the family's database pooler.
  Serving traffic opens `WALLFACER_DATABASE_POOL_URL` when the deployment
  carries it and falls back to `WALLFACER_DATABASE_URL`, so a deployment
  whose secret predates the pool starts unchanged. Migrations keep the direct
  endpoint, because they hold a lock across statements that a transaction
  pooler cannot keep on one connection. The pool's own size, and no longer
  the replica count, is the plane's claim on the shared database.

## v0.5.0 - 2026-09-18

### Fixed

- A workspace that is a git repository keeps its history when wallfacer writes
  a task's work back to it on a machine without `rsync`, such as Windows.
  Without rsync the write-back deleted the workspace's `.git` directory right
  after copying the files in, so the repository lost its commits, branches and
  remotes. The write-back now leaves everything named `.git` in the workspace
  untouched and copies none out of the snapshot, at any depth, matching what
  the rsync path always did.

### Changed

- A release is cut only from a green build. The release command reads CI
  before it runs the quality bar and refuses while the repository is red,
  so a version whose build failed, or whose tag published no notes, does
  not reach you as a release. The same bump puts this deployment's
  audience back under check: the gate reads `AUTH_AUDIENCE` off the
  deployment again, which it had stopped doing when the command moved to
  the module root, so the audience wallfacer verifies is proved to be the
  one it runs with.

- The identity gate now also reads the frontend for the retired admin flag.
  It read the Go, the documents and the deploy manifests, so a page that
  still branched on the flag passed while the Go beside it was clean; the
  flag is now looked for in the repository's `.ts`, `.tsx`, `.jsx`, `.vue`,
  `.svelte`, `.js`, `.mjs` and `.cjs` too. Nothing changes for a user of
  wallfacer.

## v0.4.0 - 2026-09-14

### Changed

- Access is by role, not the retired flag (identity id-09, rule R9).
  RequireSuperadmin admits the `platform_admin` role in the verified
  principal where it read the installation flag before, and the
  sandbox-proxy reads its required scope from the token's `scp` claim into a
  local slice rather than off the family Identity, which no longer carries a
  scope. `GET /api/me` marshals the family principal, which now carries the
  `roles` claim instead of `is_superadmin`; the console derives the account
  role (`platform_admin`) from it. Pins pkg v0.64.0. Requires an issuer
  that mints `platform_admin` (identity auth release); a token minted
  before it refreshes within 15 minutes.

## v0.3.0 - 2026-09-13

### Removed

- The sandbox proxy's `GET /internal/sandbox-proxy/github-token` route, the
  service token it presented to auth, and `SANDBOX_PROXY_AUTH_INSTALLATION_URL`,
  `SANDBOX_PROXY_AUTH_URL`, `SANDBOX_PROXY_CLIENT_ID` and
  `SANDBOX_PROXY_CLIENT_SECRET`. auth v0.25.0 removed the installation-token
  brokering the route called, so it had nothing left to call. The proxy is
  enabled by a provider key alone and serves the two LLM routes.

## v0.2.0 - 2026-09-13

### Changed

- The sandbox proxy presents wallfacer's own service token at the issuer's
  installation-token endpoint, minted with the client_credentials grant
  from `SANDBOX_PROXY_CLIENT_ID` and `SANDBOX_PROXY_CLIENT_SECRET` against
  `SANDBOX_PROXY_AUTH_URL` and re-minted before expiry.
  `SANDBOX_PROXY_AUTH_SERVICE_TOKEN`, a long-lived static JWT, is gone.
- The runner reads a token's expiry through the shared `jwt.DecodePayload`
  instead of splitting and decoding it by hand, and the verifier runs the
  family's `authkit/conformance` suite in the tests of internal/auth.

## v0.1.0 - 2026-09-13

- Signing in requests no audience any more: the session token belongs to
  the identity provider, and the coordination connector presents a
  five-minute actor token minted for wallfacer instead of the login token.
  `AUTH_AUDIENCE` now names only what the API verifies. Anyone signed in
  before this release signs in once more.
