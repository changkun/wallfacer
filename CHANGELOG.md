# Changelog

Every tag has a section here, and the section is the body of the GitHub
release. A tag without one is refused at the pre-push and fails the release
workflow. Write under `Unreleased` as work lands; `lateregate release vX.Y.Z`
turns that into the tag's section, commits, tags and pushes.

A section says what changed for whoever uses the release, not what was
committed: the commit log already holds that.

## Unreleased

Wallfacer now works for a team. Several people share **one board**, each with agents on a
computer of their own, and an organization can say what it requires of the work. You choose
a **model** and no longer a program, and one account is enough, whichever it is. You can try
a change in a **preview** before you merge it, write **comments** that an agent answers,
review pull requests of others, begin a task with an issue on GitHub or in Linear, and see
what is wrong **in production**. A workspace can have **projects**, and every screen says less.

Before you update:

- **Stop Wallfacer.** This version converts what earlier ones have stored, once, when you start
  it for the first time. An earlier one that still runs would write its old form over it. The
  files that change are kept as they were; see "The first start after this update".
- **No limit stops a task any more.** If you relied on one to keep costs down, read "Budgets in
  place of limits" first: automation and routines go on without it.
- If you had chosen the program or the model for your agents, look at **Settings › Models**
  after the start; see "Models".
- If you pressed **Sign in** for Claude or OpenAI in the settings of an earlier
  version, sign in once more under **Settings › Models**. A sign-in from the terminal, an API key
  and a token of `claude setup-token` go on working; see "Signing in to Claude and OpenAI".
- **The first start converts the working copies of all tasks**, and v0.8.0 cannot go on with them
  afterwards. If you may want to go back, first finish the tasks that have begun, also those that
  failed, or cancel the ones whose changes you do not need.
- **The first start also deletes the files of tasks that have not changed for 7 days**, such as
  installed packages. Their changes stay. So do the files of a copy with a `.env` file, a key
  or a database that your folder does not have. If git ignores something else that you need,
  copy it out of `~/.wallfacer/worktrees` first; see "Working copies of tasks".
- If you made agents of your own before v0.7.0, or wrote their files yourself, look at **Files of
  the task** in each. One that only reads is now started so that it changes no files; see "Agents
  and workflows".
- If you open the console through a proxy or a tunnel, it now asks for a code. Get one under
  **Settings › Devices** at the computer where Wallfacer runs. If others could open it in
  this way, make a new key as well; see "Fixed".
- **In a team**, update the server first and then the computers of all members. Save the
  database with `pg_dump` and stop the old server before you start the new one: v0.8.0 does
  not start with a database that this version has changed. An updated server exchanges no
  comments with a computer that has v0.8.0 or older, and such a computer does not follow the
  rules of the organization.
- The computer stays awake while Wallfacer runs, and Wallfacer asks GitHub each day whether there
  is a newer version. You can switch off both; see "Settings".
- If you are signed in to the console with a latere.ai account, sign in once more after the
  update.
- Scripts that use the API: the entries that begin with "API" say what is new and what is
  gone.

### Signing in to Claude and OpenAI

- **A sign-in lasts, and the settings show it.** **Sign in** for Claude and
  OpenAI now start Claude Code and Codex, which keep the sign-in and renew it. Until now
  Wallfacer signed in itself, with a token that ended within hours. If you have signed in this
  way before, sign in once more. The old token of Claude counts before a sign-in from the
  terminal until you do, or until you press **Remove**. That of OpenAI is gone after the first
  start, also when your keys are in the keyring of the computer.

- **Each account is one row that says whether it works**: Connected, Not working, Not tested or
  Not connected, and what is used, such as who is signed in. A press opens the rest: the reason
  when it does not work, **Sign in**, **Test** and the fields for a key. A new sign-in and a
  new key are tested by themselves.

- **Remove** takes a saved token or key away. A saved API key counts before your sign-in, so
  remove it to use the sign-in.

- **A key that was exported in the terminal no longer counts before your sign-in.** Until now runs
  were paid with it, or failed with "Invalid API key" when it was not valid. To go on with this
  key, enter it in the settings.

- **The API key of OpenAI and an address of your own reach Codex.** They did not before.

- The list of the models of OpenAI is that of today.

- API: `POST /api/auth/openai/start` signs in to OpenAI, where the address had `codex`. It returns
  no `authorize_url` any more. `GET /api/auth/{account}/status` says with what an account is used.

### One Wallfacer for each folder

- **When Wallfacer runs already, `wallfacer run` opens it** in the browser and says where it is.
  Until now a second one began on another port, worked on the same tasks and wrote over the
  changes of the first. If the first is just being stopped, the new one waits for it, up to 15
  seconds.

- **Closing the terminal ends Wallfacer in good order**, together with the agents that work at
  that moment, as Ctrl-C does. To let it run without its terminal on Linux or macOS, start it
  with `nohup wallfacer run &`.

- **After a crash, the next start ends the agents that went on.** A second agent could be put to
  work beside the first in the same files. This works on Linux and macOS.

- **What an agent starts in the background ends with its turn**, such as a development server.
  A preview and what you start in the terminal go on.

### A second Wallfacer beside the first

- **`wallfacer run -home <folder>` starts one with a folder of its own**: its workspaces, tasks,
  chats and settings are separate from yours, so you can try something and delete the folder.
  The sign-ins to Claude, OpenAI and latere.ai are shared. The variable for it is
  `WALLFACER_HOME`. `status`, `doctor`, `auth`, `backup` and `restore` have the flag too; `status`
  needs the address with `-addr` as well. `-data` moves only the tasks and notes, as before.

### Fewer pages, each with one purpose

- **The navigation has two groups**: the way of the work, Chat, Plan, Board and Shipping, and
  what is at hand along it, Schedule, Notes, Files, Whiteboard and Agents.

- **Mission Control is a view of Plan.** **View** in Plan offers the **List**, **Columns** by
  status and the **Map**, and Plan opens with the one that you chose last. The map does all
  that Mission Control did, and its old address leads there. A phone has the list and the map.

- **View shows each arrangement as a small drawing of your own specs**, as it does on the board
  with your tasks. The list is grouped by folder, status or project, in the order that you
  choose. The menu beside the search lists only the open specs, or those with one status.

- **Plan shows what comes next** while no spec is open: tasks that wait for you, tasks that can
  start, and specs to go on with. Most have a button for the step; work that you have to look
  at first opens when you press its name. On a phone, **Next steps** above the list leads
  there.

- **A finished spec whose code has changed since is Outdated**, everywhere with this one word.
  **Code changed** on its page shows what is different, **Reopen** makes it a draft again, and
  **Dismiss** confirms that it still describes the code. One row above the list shows only such
  specs, and **Dismiss** there confirms all of them; it was called **Dismiss all**.

- **The page of a spec begins with one line**: its status, what speaks against going on, and
  the next step. The text follows. What else is known of it is under **More**, and what is done
  rarely is in the menu **⋯**.

- **An empty board shows its four columns**, and **New task** in the backlog. It no longer
  looks like the chat. A workspace without specs shows the plan too, and **New** begins a spec
  in the chat.

- **Notes begins with Record and a field.** Press **Record**, write a thought and save it, or
  add a **Transcript**. There is no empty note to make first, and what you have not saved stays
  in the field.

- **A recording becomes a note without another press.** After **Stop**, what was said is
  transcribed, and then an agent writes the summary. While no transcription is chosen, the
  recording is kept, and both follow once it is.

- **What there is to do stands in the note.** Each entry has **Task** or **Spec** at its end,
  and then the state of what was made of it. A press on the entry shows its prompt and the
  sentence it is from. The list beside the text is gone.

- **Every note has a name.** Without a title, it is its first sentence, and a recording is
  called by its day and time. A note that is still empty when you leave it is deleted.

- **Shipping begins with what waits for you, and then with what you can release**, such as "9
  tasks to release" with **Release…** beside it. The changes, the releases and the errors of
  the released app are in tabs below. A row stands for one task, pull request or commit, looks
  the same everywhere, and says only what is missing.

- **The version and the notes of a release are proposed.** A breaking change raises the first
  number, a feature the middle one, and everything else the last, if your commit messages say
  what they are. The notes have one line for each task, and one for each fix or feature that no
  task made. You can change both.

- **Files is a page.** It begins with what agents have made and with the files that tasks
  changed last, each below its task. Beside it are the folders of the workspace and a field
  that finds a file by its name. Files stood beside the board until now, behind a small button.
  A place such as `main.go:12` in an answer, a file in the changes of a commit, and a file that
  a spec is behind open there, and the address names the file. New are the comments on code. A
  picture is shown as one, and a Markdown file as it reads, with **Source** for its text.

- **Files and folders are made, renamed and deleted in the list**, in the menu of a row or with a
  right click. F2 renames and Delete deletes.

- **Artifacts is a part of Files, and is called Pages.** Pages that agents make for you, such
  as slides, a report or a chart, are the first thing there. **New** › **Page** begins a
  request for one in the chat, and old addresses lead there. Wallfacer keeps new pages for each
  workspace, so that they are no files of your repository. You can download and delete them.

- **Any web page of a repository opens as a page**, wherever its `.html` file is, also those in
  a folder `artifacts`. **Source** shows its text.

- **A workspace has several drawings.** The name above the drawing leads to the others and to
  **New**, and beside it you see when it was saved. A drawing can be downloaded as a
  file, and a file of Excalidraw opened. Your drawing from before is the first one.

- **Shapes**, in the menu **⋯**, has symbols for the whiteboard that are ready: servers,
  databases, people, documents, the steps of a process, the parts of a screen. Press one or
  drag it to its place. You can keep shapes of your own there, in this browser, and add
  libraries of Excalidraw.

- API: `…/whiteboards` has the drawings of a workspace, in place of `…/whiteboard`, which had
  one. `…/pages` has the pages, in place of `…/artifacts`. `GET …/files/touched` has the files
  that tasks changed last, and `GET …/explorer/page` the address of a web page in a repository.
  The list of notes has `name` in place of `title`.

- **An agent makes a spec or tasks of a drawing**: press **Spec** or **Tasks** above it. For a
  question of your own, press the chat button. The agent gets the picture and the words in it,
  or only what you have selected.

- **An agent can draw.** Ask for a change in the chat, or on a phone in the field below the
  drawing. What you draw meanwhile is not lost: when both have changed the drawing, yours is
  kept beside it as one of its own. The same holds for two windows that change the same shape.

- **Each page has one bar**, with its name, what is open and its tools. The chat button there takes
  the open drawing, file or note along.

- **How work ships is two choices, Merge and Release**, on the page **Shipping** of the
  settings of the workspace. The first time, the Shipping page suggests what fits your
  repository, and you can change it before you take it.

- **Analytics begins with what the money brought**: what was spent for how many tasks, and how
  many of these were merged, wait, failed or were cancelled. The tasks that cost the most
  without a result are named. Tokens, tables and times are under **Details**.

### Easier to see and to press

- **Buttons, menus and headings are one or two words**, and rows are lower. What a word leaves
  open is in its tooltip. On a phone a button is drawn smaller than the place where you can
  press it, and nothing stays grey after a press.

- **Commits to pull or to push are a colored button** with their number, under the name of the
  workspace, also in the narrow sidebar. It is only there while there is something to do. Before,
  it was grey text beside a small arrow. **Rebase** is offered only while the main branch has
  commits that yours lacks.

- **New commits of a remote are counted without a press.** While you look at Wallfacer, it asks
  the remote of each repository every three minutes, whatever host it is on. It never asks for
  a password. On a phone, a dot at **More** tells of them.

- **The frame around a control is there for the keyboard only.** It also came around a tab, a card
  or a whole conversation that you had pressed with the mouse, as soon as you pressed any key, and
  a part of it was often cut off.

- An icon beside words stands on their line. Some stood above it.

- **A press on a row of the Shipping page opens its page**: a commit with what it does to the
  files, who approved it, its task and its checks, a task, or a pull request. Only the arrow at
  the end unfolds the row.

- The search and the chat window have the text size of the rest of the console.

- **A diagram opens from the keyboard.** **Tab** goes to it and **Enter** enlarges it. You can
  now move the enlarged diagram with a finger and change its size with two, and its links are
  listed below it. The mouse wheel moves it, as it moves the map of Plan, where it changed the
  size before; with **Ctrl** or **⌘** it still does.

- **With the keyboard you stay where you are.** After an action, the focus was lost: at the button
  that you had pressed, at the card of a task that went to another column, and after a question
  that an entry of a menu had asked. It comes back now, and follows the card.

- **With several folders, New shell asks in which one it opens.** It was always the first.

- **The terminal changes its size with a finger**, and with the arrow keys once its edge has the
  focus. A finger can also move it to another side.

### Agents and workflows

- **A workflow is a list of its steps**, from the task to you. Until now it was called a fleet.
  **+** puts an agent in between two steps, and a press on a step shows what you can set, such
  as whether it also gets the answers of the agents before it. On a computer a drawing above
  shows the same. **Try** starts a task with the workflow and shows on the drawing how each
  agent does, with its time and cost. The page lists the tasks that it has worked on. Most
  tasks from before the update are not among them.

- **An agent can check the work and send it back** to an earlier one, up to 10 times. The new
  workflow **Implement and check** does that: a second agent tests the work and sends it back until
  it holds, at most 3 times. After that the task waits for you.

- **A new agent begins with a template**, such as **Reviewer**, **Bug hunter** or **Docs
  writer**, or with a sentence about what it should be good at. An agent then writes the name,
  the description and the instructions, and you change what you want before you save it.

- **One agent can work on a task alone.** The field **Workflow** of tasks, routines and entries of
  the schedule offers the workflows and, below them, each agent.

- **A workspace has a workflow for its new tasks.** Choose **Default** in the menu of a
  workflow. A task in the backlog can be given another one with **Edit**.

- **A task with several agents shows the drawing on its page**, and its timeline names the agent of
  each turn.

- **The page Agents begins with who has the work**: the workflow that takes new tasks, and
  beside each agent the task that it works on now. The other workflows and all agents are rows
  below, each with how its last run ended. An agent can have an icon.

- **What the drawing shows is what runs.** In a fixed order, every agent gets the task and the
  answers of all agents before it, unless you limit that. Until now it got only the task, or one
  answer in its place. When the work comes back to an agent, it remembers what was said; on Codex it
  is told again, and **Testing** always looks afresh. Each works on the model that you chose for it.
  **Implement** has one agent, because that is what it always ran.

- **Workflows in which agents share out the work run like all others**, with your sign-in and the
  model of each agent. They needed an API key for Claude, ran on one model, and had no web search.
  What they do waits for your review, where it was merged at once. It has steps and a summary, can
  be tested, and goes on when you write to it. The agents work one after the other, as before.

- **An agent that only reads the files is started so that it does not change them.** Until now it
  could. This is no lock: on Claude it can still change a file with a command. Agents that you
  made in the console of v0.7.0 or v0.8.0 change files as before. If an older one is meant to
  write, choose **Read and write** under **File access**.

- Title, Oversight and Commit message are no longer steps of a workflow. In a fixed order they did
  nothing. Where agents share out the work, they no longer take part. Your files stay as they
  are; such a step in them is not read.

- The drawing arranges itself, so agents can no longer be dragged. A phone has only the list.

- API: `flow` of a task also takes `agent/` with the name of an agent, for one alone, and
  `PATCH …/tasks/{id}` changes it while the task is in the backlog. `workflow` of a workspace is
  the one for new tasks. A step has `back_to` and `at_most`. A workflow with `agentic` is refused.
  A task has `steps` in place of `trace`, and `…/tasks/{id}/trace` is gone.

### The first minutes

- **The first time, Wallfacer opens on the chat**, and later on the page that you left. An
  empty chat has ways to begin that fit your project: **Explain this project** until the
  first chat, **Find a bug**, **What should I do next?**, **Review my changes** when some
  are not committed, or **Start a new project** in an empty folder. One press sends the
  question. They are also commands: `/explain`, `/find-bug`, `/next`, `/review`, `/begin`.

- **An answer proposes tasks.** **Start** below the answer makes the task and starts it. The
  line then shows how far it is and opens the task. The agent of the chat knows what became
  of its tasks.

- If you start Wallfacer in a git repository, the first page offers that folder.

- **`/` in the field of a task offers texts that are ready**: `/fix`, `/test`, `/simplify`,
  `/update`, `/docs` and `/speed` for a new task, and `/test`, `/explain`, `/smaller` and
  `/undo` for an answer. The text is put into the field, and you write over the part that is
  selected.

- **`/condense`**, in a chat or in the field of a new task, writes what is worth keeping of
  archived specs into `specs/ideas.md` and deletes their files. In a chat, **Undo the
  changes** brings them back.

- API: `GET …/agent/starts` has the ways to begin that fit the folders.

### Checking the work

- **You see how each requirement was checked.** What has to be true at the end is called
  **Requirements**, for a task, a spec and a review. An agent that has changed files shows for each
  one a test, a command with its output, a picture or a place in the code. Where it has shown
  nothing, the task says **Not checked**. All of this comes from the agent: Wallfacer looks that
  something is there, not that it is right.

- **Automation leaves work to you when a requirement was not checked**, also when a test has
  passed. The card says how many are checked, such as "2 of 3". You can merge it all the same,
  or tell the agent what is missing.

- **Hooks run at three moments of every task**: **After checkout**, such as `npm ci`, before the
  agent starts; **Agent done**, such as `make test`; and **Before merging**, such as
  `make check`. When one fails, the agent reads why and goes on working.

- **Hooks also run after a merge and after a release**, for example to deploy or to publish. They
  run in a new copy of what was merged, one merge after the other. Passwords and keys come from a
  file that you name, and are hidden in the output. A failed hook leaves the task done: the card
  names the hook, and **Run again** repeats it. A release waits until the hooks that follow it are
  allowed. Instead of a command, a new task can begin there.

- **A hook is a command, or an agent with instructions of yours**, such as "Check that every new
  option is documented". A workspace can have several, and a repository can have others. They are
  in the settings of the workspace. The one command under **Shipping** and the one that prepared
  an app for its preview are kept as hooks.

- **A repository can bring its hooks in a file `neutron.yaml`**, so that everybody who works on it
  has the same ones. Nothing of it runs before you have read and allowed it on your computer, and
  a file that has changed asks again. A change of this file is never merged without you.

- **Everything that was checked is one list at the task**: the requirements, the hooks, the test and
  the review. A line opens to the output or to what was found.

- API: `GET …/tasks/{id}/evidence` has what was shown, and `…/hooks/{run}/output` what a hook
  printed. `GET …/specs/changes` has what has changed in the code of a spec, and `…/stats` the
  cost by what became of the work.

### Watching an agent

- **An open task and a chat say what the agent does at this moment**, from the first second: setting
  up the working copy, thinking, which command runs, and since when. Under the steps of a task that
  has ended is how it ended, and how long that took. Until now a task said "The agent is at work…"
  all the time.

- **What the agent says can be read.** Its words have the size of text, and three or more steps
  between them are one line, such as "9 steps, Bash ×8, Read, 1 failed, 5m 38s". Press it to see
  them.

- **You see that an agent thinks, how much, and what about**, where its program tells it.

- **A step opens as what it is**: a command with what it printed, a change line by line, a file in
  colors, a list of what is to do. Before, it was the data that the tool was called with, and what
  came of it was not there. An error is at the step that had it.

- **An open task has one field for messages**, at the bottom, at the same place on every tab. There
  was one on Overview, another one on Changes and a third in the preview.

- **An open task has three tabs**: **Overview** with the result, what was checked and what you
  asked for, **Activity** with all that has happened, and **Changes**. Preview comes with changes.
  The merge of a task is one row in Activity; there were five rows "Commit" for the parts of it.

- **A card shows what matters in its state**: in the backlog what blocks the task or when it
  starts, in progress what the agent does now, in waiting its question, the last sentence of
  its answer or what has failed, and when it is done the size of the change and the branch. The
  model, the project and a tag are there only where they differ between your tasks.

- **The result of a task is what the agent did for it.** After a conflict or a rebase, the report on
  that took its place.

- **When an agent breaks down, the task says so in one sentence**, with the output beside it.

- **An open task stays on the tab that you read** when its state changes.

- **Code in an answer has the colors of its language**, and the name of a page that the agent has made
  opens it. **@** offers your pages too.

- **Notifications come from your browser**, once for all tabs, and a press opens the task. On a Mac
  they came in the name of Script Editor. The first one asks whether this browser may show them,
  and **Settings › Notifications** says whether it does.

- **An answer in a chat is over when the agent has ended.** In a new chat it went on for some
  seconds more, until the chat had its title.

### Models

- You choose a model, and Wallfacer finds the program on your computer that runs it.
  Tasks, chats and agents have one field for it, in place of a harness and a model. The
  list has the models of your accounts, and any other can be entered by its name.

- **Settings** has the page **Models** in place of **Harness**: a model for work, one for tests
  and one for small things such as titles, and a row for each account. The row says what is
  missing before the account can be used, and opens to the command that installs it. Your
  earlier settings become the new ones; see "The first start after this update".

- One account is enough, whichever it is. Claude Code had to be installed even if you
  used another one. `wallfacer doctor` lists the accounts, and what is missing for each.

- **A model is chosen from a short list**, with the logo of its company. Older versions and other
  providers are one press further.

- **Titles, summaries and commit messages cost a fraction of what they did.** They run on the
  small model of your account, unless you choose another one. An agent reads long logs and changes
  from files, where it was sent all of them.

- **The summary of a long task leaves out no command.**

- A program that you install or sign in to while Wallfacer runs can be used at once. An
  API key of OpenAI counts without a test first.

- A review works with every account. Work that was not done by Claude could not be
  reviewed. The agent that did the work now reads what the critics say, which it was not
  told, and a fault that it admits stays open until it is repaired.

- The steps, the use of tokens, the errors and the summary of a task work with every
  account. For OpenAI, tokens from the cache were counted twice. When an agent has lost
  its session, the task goes on in a new one; with some accounts it failed.

- A task that waits goes on with the same model when you change the settings meanwhile,
  so that its agent still knows what it did. When you change the model of a chat, the new
  one is told what was said.

- In a chat about the text of a task, the agent gets no tools that edit files, whichever
  account it uses. Until now this was so only with Claude.

- A chat uses the model of the settings, as a task does. With Claude it used the one of Claude
  Code, whatever you had set. With other accounts, a chat showed no steps, forgot what was
  said and did not count its cost.

- `CLAUDE_DEFAULT_MODEL` and `CODEX_DEFAULT_MODEL` still say which model stands for an account
  when none is chosen, but only in `~/.wallfacer/.env`: they have no field in the settings.

- API: `GET /api/config` has `models`, the accounts with their models, and `model` in place
  of `sandboxes`, `sandbox_usable`, `sandbox_reasons`, `default_sandbox`, `default_model`
  and the other fields about harnesses. `/api/env` has `model`, `test_model` and
  `small_model` in place of `default_model`, `codex_default_model`, `default_sandbox` and
  their like, and `POST /api/env/test` takes an `account`. A message to `…/agent/messages`
  and an agent take `model`. `GET …/tasks/{id}/logs?format=events` has what an agent did in
  one form for every program, in place of `format=normalized`, and so has `events` of an
  answer in a chat, in place of `raw_output`. A review names its `author` and `critics`,
  which were `proposer_model` and `critic_models`.

### Budgets in place of limits

- **No task is stopped any more because of its time, cost or tokens.** A task had 60 minutes
  for a run unless you set another time, and a run that was cut left half a change. An agent
  now works until it is done or you stop it.

- **If you relied on a limit, nothing stops the spending now**, except that of a review, which
  ends after `WALLFACER_REVIEW_COST_CAP` tokens. What you had set as the limit of a
  task or a routine is kept as its budget, except for the 60 minutes. To keep costs down,
  look at the cost on the board and in **Settings › Analytics**, and set a limit at the provider of your
  model. How many agents work at the same time can still be limited in the settings.

- **A task can have a budget** of minutes and US dollars, under **More options**. The agent knows
  it, can look at any time how much is used, and brings its work to an end when little is
  left. The open task shows what is used, and the card says so once it is all.

- An agent that has printed nothing for two hours is stopped, because it hangs. Its task
  waits and says "The agent did not respond", and **Resume** lets it go on.

- A task that had stopped at a limit goes on with **Resume**. **Raise the limit** is gone.

- API: tasks and routines have `budget`, with `minutes`, `cost_usd` and `tokens`, in place of
  `timeout`, `max_cost_usd` and `max_input_tokens`. A request with one of the old names is
  refused. `worked_ms` of a task is how long agents have worked on it.
  `failure_category` can be `silent`.

### Projects

- **A workspace can have projects**, one for each goal. The board, the plan, the chat and the
  notes show one of them or all. **New project…** is in the menu of workspaces. If you make
  none, nothing changes.

- **The agents of a project know what belongs to it**: what should come out of it, its tasks,
  specs and notes. Of the other projects they read only which tasks are open. They can still
  write to these, and are told when both change the same file.

- What comes from a chat, a note, a spec or a routine is in the same project. A task, a chat, a
  note or a spec can be moved to another one, where it is open.

- API: `GET` and `POST …/projects`, `PATCH …/projects/{project}` and
  `POST …/projects/{project}/work`. Tasks, routines, chats and notes have `project`, and
  `GET …/tasks/archived` takes it. The stream of tasks has the event `projects`.
  `POST …/notes/{note}/share` shares a note with the team, and `DELETE` takes it back.

- API: `POST …/projects/{project}/lead` leaves a project to somebody else on a shared board.

### Comments

- **A comment reaches an agent, and the agent answers it.** Write comments on lines of a spec, of
  code, or of the changes of a task, and send them with one press. The agent does what they ask
  and says below each one what it did. You resolve it when you agree, or answer. The new page
  [Comments](https://github.com/changkun/wallfacer/blob/main/docs/guide/comments.md) of the
  guide has the details.

- **On a spec**, comments go to the chat about it, or to a new one. This needs no server and no
  account any more: only sharing them with others does.

- **On code**, on the page **Files**: press **+** beside a line. The comment goes to the task that
  wrote the line, also when it is done, and otherwise to a new task. **Comments** below the
  files lists all that are open.

- **On the changes of a task**, comments stay after you have sent them, with the answers. They
  were deleted when they were sent, and were only in your browser before.

- A comment stays with its lines when they are changed. When they are gone, it is listed with
  the words that it was about.

- On a shared spec, the others see what your agent says as "Kim's agent". Your agent gets
  the comment of somebody else only when you send it. Once a comment is shared, it cannot be
  changed or removed; answer or resolve it.

- A repository can have any number of comments. More than 32 KB of them, also in one long thread,
  ended the connection to the server again and again, and no comment arrived.

- Comments on specs have the name and the picture of who wrote them. Others were
  "Person 1" and so on. The server has to be of this version, too.

- What you share with your team in a comment can have 20,000 characters, and so can the lines
  that it is on. Wallfacer says so before it sends more. When a thread has no more room, begin
  another one on the same lines. A longer answer of an agent is cut and says so at its end; its
  chat has all of it. Threads that are too long already are shortened when they are sent, and the
  server keeps the whole text.

- API: `…/comments` has the comments on specs and code, and `…/tasks/{id}/comments` those on
  the changes of a task, both with `POST`, `PATCH` and, for the first, `/send` and `/stream`.
  `…/spec-comments` is gone. In `POST …/tasks/{id}/feedback`, `comments` has the IDs of the
  comments that go with the message.

### Preview

- A task has the tab **Preview**. It starts your app from the working copy of the task and
  shows its page, so that you can try a change before you merge it. **Without it** shows
  the app as it is in your own folder.

- Wallfacer proposes how the app starts, from `package.json`, `Makefile`, `Procfile`,
  `manage.py`, `bin/rails` or `index.html`, or you write it down once for the workspace.
  An app can have several programs. Each preview has a port of its own, so several run
  at the same time.

- When the app ends or prints an error, **Tell the agent** puts the output into your next
  message.

- API: `…/previews/{of}` starts and stops a preview, `…/previews/{of}/output` has what it
  prints, `…/previews/proposals` how the repositories say that they start, and `programs`
  of `PUT /api/workspaces/{id}` is the choice of the workspace.

### Reviews of other people's pull requests

- **A pull request that no task made opens in Wallfacer.** On the Shipping page, open
  **Unreleased** (or **Commits**) and choose it under **Others**. You see its description and
  its changes, comment on lines, and post one review in your name: a comment, an approval, or a
  request for changes.

- An agent that reads a pull request goes by the rules of the repository, whichever program they
  were written for. It read only `AGENTS.md` and `CLAUDE.md`.

- **Review with agents** has one agent look for faults and another one check them. What holds
  up is put into your review, where you change or remove it. Nothing reaches GitHub before you
  post. The agents run none of its code.

- What GitHub gives as the reason for a refusal is shown, such as "No commits between main
  and work" in place of "Validation Failed".

- API: `GET …/shipping/review` has a pull request to review, and `POST` posts the review.
  `…/shipping/review/reading` has agents read it, and what they found.

### Production

- The Shipping page shows what is wrong with the released app. Connect the address of
  the app, a Sentry organization, or a command that prints the errors.

- An error names the release that it came with, and the task that probably caused it. **Fix**
  opens the form for a new task with what is known, and **Revert** undoes the task. Afterwards
  the row says whether the repair is released, and whether the error is gone.

- **Errors**, in the automation of the board, puts each new error into the
  backlog as a task, at most ten in 24 hours. It is off at first.

- You can be told of new errors and when an address is down. This is off until you switch it on
  in **Settings**, **Notifications**.

- API: `…/production` has the sources and the errors, and `about` of `POST …/tasks` names the
  error that a task is for.

### Issues

- A new task can begin with an issue on GitHub or in Linear. The issue button below the
  text lists the open ones of both, yours first, and finds any other by its number, its name such
  as `ENG-123`, or its address. You read the text of the issue and change it before an agent
  gets it.

- The issue is closed when the work is on the default branch, unless you switch that off.
  GitHub does it by itself. In Linear, Wallfacer does it under your name, and tries again
  when Linear cannot be reached. An open task links to its issue and says when one in Linear
  stays open, and why.

- **Issues**, in the automation of the board, puts each open issue with a label
  that you choose into the backlog as a task, once. On GitHub the label counts when somebody who
  belongs to the repository has set it. It is off at first.

- **Settings › Connections** connects your account in Linear with a personal key. The settings
  of a workspace choose the teams whose issues it offers.

- For issues on GitHub, the app that connects Wallfacer to GitHub needs one more permission.
  Add **Issues: Read-only** in the settings of your app there, and allow it when GitHub asks.
  Everything else works without it.

- API: `…/issues` lists the issues, with those that could not be read in `unread`. The automation
  has `issues` and `issue_label`.
  `…/issues/text` has the text for a task, by `url` or by `name`. `about` of
  `PATCH …/tasks/{id}` changes what a task in the backlog is for; its `tracker` is `github` or
  `linear`. `issue_outcome` of a task is what became of its issue in Linear. `/api/linear`
  has the connection, and `linear_teams` of a workspace its teams. The state of a workspace
  has the addresses of its repositories in `github`, in place of `on_github`.

### Files for an agent

- You can give an agent files: drop them on the text, paste a screenshot into it, or
  choose them. This works for a new task, one in the backlog, a routine, a message to the
  agent and a chat. The files are kept with the task and not in your project, so they do
  not get into a commit. Up to 20 go with one text, each of up to 25 MB.

- API: `POST …/attachments?name=` keeps a file until it is sent, for up to seven days. The
  requests that create or change a task or a routine, and those that send a message, take
  the IDs in `files`.

### The record

- Commits can say who approved the work, and what had tested and reviewed it. Switch on
  **Approval** in **Settings › Shipping**. This needs no server.

- **On the Shipping page, a change that nobody tested or approved says so.** Its page has who
  approved it, what had checked it, and the release that has it. A filter above the rows shows
  what the automation approved, what was not tested, what has an exception, or what is not
  recorded.

- **A person looks at the changes in files that you name**, such as `migrations/`, under
  **Review** in **Settings › Shipping**. The automation does not merge work that changes one of
  them, and you see these changes before you merge it.

- API: `…/shipping/changes`, `…/shipping/releases` and `…/shipping/commit` have the changes,
  the releases and one change with its record, `…/tasks/to-look-at` the tasks that wait for a
  look, and `…/rules/holders` who else holds the rules. `POST …/tasks/{id}/done` takes
  `looked_at` and `anyway`. A task has `exceptions`, and its `landing` has `looked_at`.

### One board for a team

- **A team can work on one board.** Everybody writes tasks on it, takes them, and sees who
  does what. The agents of each member run on their own computer, with their own accounts.
  Join your organization in **Settings › Organizations**, and press **Share…** under
  **Team** in the settings of a workspace that belongs to it. A board that you do not share
  stays yours alone, on your computer. The new page
  [Team](https://github.com/changkun/wallfacer/blob/main/docs/guide/team.md) of the guide
  has the details.

- A task has somebody who wrote it and somebody who does it. Leave it to whoever takes it,
  ask a member, who can decline, or keep it. **Assign…** gives a task to somebody else
  with the commits, the pull request and what the team has said about it.

- The text of the open tasks on a shared board, their files, what the team says about them,
  and the notes that you share are stored on the server of your team, because the others
  could not read them otherwise. Code, changes and what agents say stay on your computer.
  The question before you share says so.

- A board is there only for members who can read all of its repositories. To check this,
  Wallfacer puts a small reference into each of them, `refs/wallfacer/access/…`, so whoever
  shares a board has to be able to push there. The others are not told that the board
  exists.

- **The files and pictures of a task go with it**, and the agent of whoever takes the task gets
  them. A board can have 1 GB of files.

- **The projects of a shared board are the same for all.** A project in which somebody has open
  work cannot be closed by anybody.

- **A note can be shared**: choose **Share** in its menu. Everybody on the board can
  then read it and write in it, and their agents are told of it. Its recording and transcript
  stay with you. A note that you do not share is on your computer alone.

- You are told when somebody asks you to take a task, writes about one of yours, or has
  finished one that you wrote. When somebody changes the text of a task of yours, the
  automation waits until you have read it.

- Sharing takes the place of **Show it to …**. A workspace that you show stays shown until
  you share it or press **Stop showing it**.

- API: `/api/team/boards` lists the boards that you can open, and `POST …/team` shares the one
  of a workspace. `POST …/tasks/{id}/seen` says that you have read a text that somebody
  changed.

### Who sees what in a team

- On a server, others see a workspace that you show them only if they can read all of
  its repositories, for example at GitHub. Until now, every member of the organization saw
  the titles, the pull requests and the messages of its tasks. The owners of the
  organization are no exception.

- Comments on specs go to those who can read the repository. A folder with the address of
  the repository was enough until now. To check this, Wallfacer puts a small reference into
  the repository with the first comment, `refs/wallfacer/access/comments`, if the person who
  writes it can push there. Who cannot push writes comments as before.
  [Who gets a comment](https://github.com/changkun/wallfacer/blob/main/docs/guide/plan.md#who-gets-a-comment)
  has the details.

- To know this, Wallfacer asks the hosts of your repositories with your git credentials,
  when it connects to a server and once an hour. If a host refuses, the line under a spec
  says so.

- **Update the server and the computers of all members.** An updated server sends no
  comments to a computer with v0.8.0 or older, and takes none from it. The person at that
  computer sees only their own work there, and the others do not see it.

- If a folder of a workspace has no address at a host, nobody else sees the workspace,
  because nobody can be asked who may read it.

### Who can do what in a team

- **A project has a lead**: whoever makes it, until they leave it to somebody else in its form. Only
  the lead and the owner of the board change its name and its goal and close it.

- **The lead can also** take a task of the project from somebody, withdraw one, and end that a
  note in it is shared, as the owner of the board can.

- When the owner of a board has left, anybody can take it over. It can be renamed and taken
  down after that.

- The guide says who can do what in [one table](https://github.com/changkun/wallfacer/blob/main/docs/guide/team.md#who-can-do-what).

### Several organizations

- **A computer can join several organizations**, also at different servers, and you work for all of
  them at the same time. Until now, joining a second one ended the first.

- **Each workspace belongs to one organization, or only to you.** **Owner**, under **Team** in the
  settings of a workspace, says to which. What you have stays with the first one that you
  join. With two or more, Wallfacer asks when you open a new folder, and the menu of
  workspaces has a group for each.

- **A server is told only of the workspaces of its organization.** It does not learn the
  repositories of another one, or of a workspace that is only yours.

- **Settings › Organizations** joins an organization and leaves one, without a terminal. It says
  what is wrong when one is not connected.

- When a computer leaves an organization, its workspaces stay, and are only yours until it
  joins again. The section [Several
  organizations](https://github.com/changkun/wallfacer/blob/main/docs/guide/team.md#several-organizations)
  of the guide has the details.

- `wallfacer auth logout --server <address>` leaves the organizations at that server. Without
  the address, `logout` leaves all of them. Until now, `--server` took no address.

- API: `/api/organizations` has the organizations and the switch for their connections, in place
  of `/api/coordination/status` and `/api/coordination/opt-in`. A workspace has `organization`.
  `POST /api/workspaces` and `/api/workspaces/open` take it, and with several organizations a new
  workspace is refused without it.

### Rules for a team

- **An owner can say what the organization requires** of the work in its repositories: how
  it is merged, who looks at it before, what agents may do without a person, whose models may
  read the code, and who makes releases. The rules are on the page of the organization on
  your server, and hold on the computers of all members, also without a connection. The new
  page [Rules](https://github.com/changkun/wallfacer/blob/main/docs/guide/rules.md) of the
  guide has the details.

- The rules are about repositories. They hold on every board with one of them, shared or
  not, and on no other.

- When the rule on how work is merged, on the review by an agent or on releases is in the way, a
  person can **do it anyway** and say why. The reason goes into the commit, or into the tag of
  a release. An owner can switch this off for each of the three.

- In the settings of a workspace, the rules on pull requests, on approval by another person and
  on releases say whether GitHub holds them as well, or only Wallfacer.

- A computer with v0.8.0 or older does not follow the rules. **Computers**, on the page of the
  organization, shows which computers do.

- Owners see what each member spends in a month on work in these repositories, and members
  see their own. An owner can switch this off.

### A plainer console

- **The logo is new**: a letter n with a golden ball in its door, dark on light pages and light on
  dark ones, also in the tab of the browser and on the home screen of a phone.

- **A new chat begins with what waits for you**, each task with the reason and its next step,
  and then with those that agents work on. The field for new work is below. Chat opens with
  this after an hour without a message, and on a phone each time.

- **The list of chats says what came of each**, such as "2 tasks, 1 waiting".

- **Fewer colors to choose from, and better ones.** **Graphite**, the usual one, has clear greys.
  **Midnight** has a dark blue sidebar and **Wine** a dark red one. Paper, Amber, Rose and Copper
  are gone; whoever had chosen one of them sees Graphite. Choose in **Settings › Appearance**.

- **The sidebar, the page and the cards are told apart at a glance**, in light and in dark. The
  light theme was close to white all over, and in dark the sidebar had almost the grey of a card.

- **A state has a clear color**: blue is at work, amber waits for you, green is done, red has
  failed. They are the same with all colors that you can choose.

- The theme and the colors that you choose in one tab hold in the other tabs of the browser at
  once. Before, a tab that was open kept its theme until you loaded it again, also after you
  had gone back to **System**.

- **Every screen says less.** Sentences that repeated a title or explained the design are gone,
  and buttons say what they do in a few words. Facts that few need are folded away: in an open
  task under **More**, and what is done rarely is in the menu **⋯**.

- **A state is one small round mark**, the same on every page, in place of a filled badge.

- **One dialog is seen at a time.** One that opens another steps aside for it, and a question is
  asked inside the dialog that it belongs to. The cross and Escape close a dialog; a second
  button for that is gone.

- Everything that loads is drawn in the same way and takes the room of what comes, so nothing
  jumps.

- **A press anywhere on a row opens it.** A routine opens like this too, and **Run now** and
  **Delete** are in its menu.

- **Buttons, settings and error messages use the usual words**: Merge, Revert, Sync, Retry,
  Blocked by, Requirements, Assignee, Default model, Summarize. An error says what happened
  and what to do.

- **A setting is a name and its value**, without a line that explains it.

- **Buttons, switches and menus are one word where that is enough, and rows are lower**, also on a
  phone. What a word leaves open is in its tooltip.

- **The automation has fewer switches.** **Implement** is **Start** and **Submit** is **Merge**.
  **Fix** takes the place of **Repair** and **Revise**, and is there once GitHub is connected; an agent that cannot repair the checks waits
  for you after the turns that your workspace allows without you. **Catch up** is gone, because a
  merge brings the work up to date by itself; **Sync** at a task does it at any time.

- **A task is summarized when it stops**, and no longer every few minutes while it works. The setting
  for that and `WALLFACER_OVERSIGHT_INTERVAL` are gone; **Activity** shows the work as it happens.

- What a chat has cost stands in its heading, and no longer below each answer.

- The lower parts of letters such as g and y are no longer cut off in titles and on buttons.

### Specs

- **Specs no longer need a folder in your repository.** In a repository without `specs/`, they are
  in the app: planning leaves no files and no commits there. **Move…** in the
  settings of the workspace commits them to the folder that you choose. A repository that has
  `specs/` stays as it is, and one that keeps such texts elsewhere, in `docs/specs` for example,
  can use that folder.

- **What a chat changed in specs that are in the app can be undone**, and a backup has them. Comments
  on them stay on your computer. When you delete a workspace, those that no other workspace has are
  deleted too; Wallfacer asks first and says how many.

- **`/dispatch`, `/status` and `/validate` in a chat work at once**, cost nothing, and link to the new
  task. An agent was asked to do it, and it often could not.

- **`/wrapup` completes the spec.** An agent writes what came of it, Wallfacer sets the status and the
  row in `specs/README.md`, and **Undo the changes** takes back all of it.

- **`/create` puts a new spec where your open specs are**, in any folder of the workspace, and
  names it after the first sentence of what you write. The whole text became its title and the
  name of its file.

- **New spec asks what should be built.** You no longer see or type a command for it, the spec
  opens beside the chat, and it is **Drafted** once the agent has written its text.

- **`/` in a chat offers only the commands that fit the spec.** A complete spec can be opened
  again as a draft on its page.

- Over a spec, the chat window opens with the last chat about this spec. A message that you have
  begun stays about the spec that you began it for.

- **A spec that depends on a file that does not exist is not dispatched**, and you see which one.
  Its task started without waiting.

- **Wallfacer no longer creates `specs/README.md`.** If you have one, it is kept up to date.

- A task from a spec has the title of the spec, and no longer the tags `spec-dispatched` and the
  name of its folder.

- **The critical path of the map has only open work.** It counted what is complete, done, cancelled
  or archived too, so the longest chain could be one that nobody waits for.

- **Links to a spec still lead to it after you archive it** or bring it back, in every Markdown
  file of the repository, and the list of specs in `specs/README.md` says its new status. They
  led nowhere, and the list kept the old status.

- **A button that changes a spec commits only that change**, and pushes it where the workspace
  pushes its work. What you had edited yourself went into the same commit.

- Archived specs are found with the status **Archived**. The switch for them is gone. A
  validated spec can be archived too, without marking it as stale first.

### The board

- **A new task is a text, one line and one button.** The line shows how the task will run, such
  as its workflow and its model, and a press on a value changes it. **Schedule** says when it
  starts: **Later**, **Now**, at a **Date**, or again and again with **Repeat**. The button is
  **Start** for now and **Add** otherwise. The form had eight fields, one below the other.

- **Stop ends the turn of an agent and keeps its changes.** The task waits for you, and you can
  write to the agent or merge what there is. Until now an agent at work could only be cancelled,
  which threw its changes away.

- **Retry starts the task.** It went to the backlog, where you had to start it a second time.

- **The button on finished work says what happens**: **Merge**, **Create pull request** or **Update
  pull request**, by how your workspace ships.

- **The board has columns, a list or lanes**, as you like. **View** in the bar shows each as a
  small drawing of your own tasks. It groups them by status, project, person, tag or model,
  orders them, and makes the cards small or large.

- **What is over is in one place.** The menu of **Done** says which finished tasks are shown,
  and **Archived** and **Trash** are right below the last one.

- **The backlog has an order without dragging.** **To top** in the menu of a task puts
  it before all others, also those that the filter hides. With the focus on a card, **Alt** and
  the up or down arrow move it by one place. Neither is there while the backlog is sorted by
  impact.

- **A task that you start while there is no room starts next.** The start was refused until now.
  The card says **Starts next**, and the task starts as soon as another one is done, also when the
  automation is off. **Leave queue** in its menu takes the start back.

- **What keeps work from being merged can be committed at the task.** When your folder has
  changes in the same files, **Commit** commits exactly these files, and the merge
  goes on. Until now you had to do it in a terminal.

- **The board says when a part of the automation has stopped.** The dot on **Automation** is
  amber, and the switch inside says that it was stopped by an error and tries again soon. Point
  at that sentence to read the error.

- **Editing a task no longer replaces a text that you have not seen.** When the text was changed
  elsewhere while you edited it, the form shows the other text, and you choose which one stays.

- **Every open window shows the workspace as it is.** Its name, its folders, the switches of the
  automation and its other settings follow a change in another window, or one that Wallfacer
  has made, at once.

- A board with many tasks needs far less of the browser: a card is drawn again only when
  something on it has changed.

- API: `PATCH …/tasks/{id}` takes `was`, the `prompt` and the `criteria` that a new text was
  written for. If the task has another text by now, nothing is changed, and the answer is 409 with
  the code `task_text_changed` and the present text in `details`.

- API: the stream of tasks has the event `workspace` with the state of the workspace, at the
  start and after each change.

### Schedule

- **The week is in sight as a whole.** It scrolls neither sideways nor up and down inside its
  frame. It has the hours from 8:00 to 20:00, or more when something is earlier or later, and
  they share the height of the window. The names of whole days no longer push the columns
  apart. An event opens beside the place that you pressed, over the week, and no day moves or
  shrinks for it.

- **On a phone the schedule is an agenda first**, with the start and the full name of each
  event, and above it what waits for you. The week shows its seven days in one line and the
  chosen one below. An open event is a sheet at the foot, where **Join** and **Note** come
  first.

- **A new event is a title, a time and one line**, in which each option shows its value. **+**
  adds a location and a description.

- **The week shows every run of a routine**, as a small icon at the edge of its day. It showed
  only the next one, which the agenda still does.

- **Show more** in the agenda goes on with the next day that has something. The button
  **Show two more weeks** did nothing that could be seen when those weeks were empty. At the
  end the agenda says until when nothing else is planned.

- **A new event keeps its length when you move its start.** An end before the start became one on
  the next day, and nothing showed it. After you save, the page goes to the day of the new event
  and opens it there.

- **The list of routines says what the last run brought**, and a press on it opens the task. A
  routine shows its last runs in its window. A new routine is written in the window of a new
  task, with **Repeat** chosen, and the list offers examples while it is empty.

- **An event shows the task that it started**, and the task links to the event.

- An event of the agenda opens beside its row, and the list stays where it is.

- To close a new entry in which nothing was written no longer asks whether to discard it.

- The line of the present time no longer crosses out the title of an event.

- A reminder says how soon the event is, such as "In 10 minutes", without a time in another format
  than the page.

- API: `GET …/routines/runs?from=…&to=…` has the runs of the routines.

### Search

- **`Cmd+K` says why a task waits**, for each that waits for you, and how long the others have
  been running.

- What has your words comes first. Up to three letters are found only where a word begins, so
  "re" no longer finds "there".

- `Cmd+K` finds notes and events as well: notes by their title, people and text, events
  by their title, place and people. An event opens in its week.

- It finds agents and workflows, by their name and by what they are for.

- Enter runs the command whose name you typed. The documentation comes last, and what it finds
  there is plain text, without Markdown.

- A file that was just made is found at once, also with **@**.

- API: `GET /api/schedule/search?q=` finds events.

### Backup

- `wallfacer backup` saves your tasks, notes, chats and settings in one file, also while
  Wallfacer runs. `wallfacer restore` puts it back and moves aside what was there.

- **Settings › This computer** has the backups: choose a folder, press **Back up**, or have a
  backup made each day. The last seven daily ones stay, and you are told when one fails.

- Keys, repositories and the changes of tasks that are not merged are not in a backup.
  `wallfacer backup --with-secrets` adds the keys. The guide has a page about it.

- API: `/api/backup` has the folder, how the last backups went, and makes one.

### Running a server

- `wallfacer web` can run twice at one database. The process that was started last serves,
  and the other stands by and takes over when it is gone. An update or a crash interrupts
  nobody for longer than a moment. `/readyz` answers 200 only where the server serves, and
  503 on the other. Before, two processes each had half of the connected computers. For the
  update from v0.8.0, stop the old server first, because it does not stand by.
  `WALLFACER_DATABASE_URL` has to be the address of the database itself. The one of a
  connection pooler goes into `WALLFACER_DATABASE_POOL_URL`.

- `wallfacer web backup` saves the database of a server in one file while it runs, and
  `wallfacer web restore` writes it into an empty one. With `WALLFACER_BACKUP_DIR` the
  server makes one each day and keeps the last seven.

- `wallfacer web` followed by a word that is no command says so. It started a server.

- One person can own 50 organizations, and one organization can have 200 open invitations.

- A computer that is asleep or has a very slow connection no longer holds up the comments of
  the others. The server disconnects it after a moment, and it gets all comments when it is back.

- Two computers with a copy of the same settings both get the comments of the team. Only the one
  that had connected last did.

- The secret of an invitation and the code of a computer that asks to join no longer appear in
  the logs and traces of the server.

### Windows

- **Tasks begin, are merged and are shown faster**, because Wallfacer starts about half as many git
  processes. Each takes much longer on Windows than elsewhere.

- The terminal works on Windows, from Windows 10 1809. It opens PowerShell, or the
  shell that the environment variable `SHELL` names.

- Stopping a task on Windows also ends the programs that its agent started, such as a
  build or a server. They went on.

- Something is no longer lost now and then on Windows because it was read while it was saved. A
  task also no longer fails to merge because another program was reading its settings.

- A file has one tab on Windows. It got a second one when an agent named it by its full path.

### Working copies of tasks

- **Many tasks at once leave your repository alone.** Each task works in a copy that shares
  nothing with your repository but its history. Until now all copies had one list of branches,
  one stash and one configuration with it: `git branch` showed a branch for every task, an agent
  that ran `git stash pop` could take the changes of another one or yours, and one that ran
  `git config` changed your settings.

- **The branch of a task is only in its copy.** To look at it or push it yourself, run git in the
  copy, `~/.wallfacer/worktrees/<task>/<folder>`. The first start removes the branches `task/…`
  that Wallfacer had made in your repository. One that you have checked out stays, and so does
  one with commits that are nowhere else.

- **You can pull, rebase, switch and create branches while tasks are at work.** This was refused
  as long as a task was in progress or waited. Now it is refused only while work is merged in the
  same repository.

- **Open a pull request** in a task does all of it: it commits the work, pushes its branch and
  opens the pull request, also in a workspace that uses none. Later changes go into the same one,
  and the task is done when it is merged. Until now you had to push the branch yourself from the
  folder of the project, where it is no more.

- **Files that nobody needs are deleted.** When a task has not changed for 7 days, the files of
  its copy go. Its changes stay, also those that are not committed, and the files are written
  again when the task goes on. What git ignores does not come back, such as installed packages.
  This cannot be switched off. The files stay while an agent, a review or a preview works with
  them, in a folder without git, and when the copy has a `.env` file, a key or a database that
  your folder does not have. **Settings › This computer** shows what all copies take, and
  **Free space** deletes the files of all that are not in use at once, also those with such a
  file.

- Two folders of a workspace in one repository share one copy. Each had its own, and the
  commit of the second undid the work of the first. A task that began before the update still
  has two, so merge it before, and look at the result.

- When you have taken a commit out of your branch, a task that began on it no longer brings it
  back when it is merged.

- A repository that an agent makes inside the copy is no longer merged as an empty entry. Its files
  were lost. The agent is asked to put it right.

- An agent sees the branches of your repository as they were when the task started or last went
  on. What you pull meanwhile, it finds the next time.

- **Continue in a task** puts what it adds into the pull request of somebody else also when the
  workspace uses no pull requests. There the work was merged past it.

- API: `POST …/tasks/{id}/done` takes `pull_request`, in place of `POST …/tasks/{id}/pr`, which is
  gone. `GET …/tasks/{id}/pr` says with `offered` whether that is possible, and `branch_on_github`
  is gone.

- API: `GET /api/storage` says what the copies take, and `DELETE /api/storage` deletes their
  files. The code `git_tasks_depend` is gone; `git_work_lands` says that work is being merged
  in the repository.

### On a phone

- **Open your board on a phone.** **Settings › Devices** shows a code for the camera of the phone,
  in your own network or over Tailscale. You can shut each device out again. The guide says
  [how](https://github.com/changkun/wallfacer/blob/main/docs/guide/other-devices.md).

- **Chat, Board, Plan and Shipping are one press away**, in a bar at the bottom. **More** has the
  other pages.

- **The board is one page on a phone** that begins with what waits. Then come the running
  tasks, the backlog as lines, and the finished tasks, which open with a press.

- **A new task, an open event and other forms are sheets at the foot**, with the page in sight
  above them. Settings and Docs begin with the list of their pages, and changes with the list
  of the files.

- **A comment opens below its line** on a phone, and **Next comment** leads through all of
  them.

- **What you write in is at the bottom, above the keyboard**: the field of a chat, of a note, of a
  comment, of a new agent and of a task, and beside it the main button of what is open.

- What you open fills the screen, and the arrow at its top left leads back. Nothing has to be moved
  sideways, and everything that you press is large enough for a finger.

### Settings

- **The pages of Settings are a list at the side**, in three groups, in place of a row of
  tabs. In a narrow window they are in a list to choose from. Links to a page of the
  settings go on working, and what you typed on one is still there after a look at another.

- **GitHub, Linear and the calendars are one page, Connections**, with a row for each.
  **Storage, Backup and About are one page, This computer.** Old links lead there.

- **The settings of a workspace are pages of Settings**, in a group with its name, in place of a
  long window over the board. Each page has an address of its own, and a notice about a hook
  leads straight to it.

- **Analytics is a page of Settings.** The menu at the bottom of the navigation leads to it and
  shows what the workspace has spent, usually in the last 30 days. Old links to it go on working.

- **Notifications reach you in Slack while you are away.** Connect it under **Settings ›
  Notifications**. When nobody has used Wallfacer for two minutes, a notification goes to
  your own Slack, which brings it to the phone. Only its title and text are sent, with
  a link once a phone is connected, and nothing before you connect it.

- **The computer stays awake while Wallfacer runs**, so that agents work on while you are
  away. The screen can still turn off, and a laptop that you close still sleeps. Switch it
  off under **Prevent sleep** in **Settings › Execution**, or with
  `WALLFACER_KEEP_AWAKE=false` in `~/.wallfacer/.env`. On Linux it needs GNOME or systemd.

- **Wallfacer says when there is a newer version.** **Settings › This computer** names it, with
  a link to what is new and, on macOS and Linux, the command that installs it. The menu at the
  bottom of the navigation has a dot. For this, Wallfacer asks GitHub when it starts and then
  once a day which version is the newest. It sends nothing about you, your computer or your
  version. Switch it off with `WALLFACER_LOOK_FOR_UPDATES=false` in `~/.wallfacer/.env`.

- `WALLFACER_ARCHIVED_TASKS_PER_PAGE` is gone, and with it `archived_tasks_per_page` of
  `/api/env`. It had no effect. `WALLFACER_REFINE_SESSIONS_LIMIT` is gone as well.

### The first start after this update

- **What earlier versions have stored is converted once**, the first time you start this
  version: tasks, chats, drawings, workspaces and settings. Until now old files were read in their old
  form each time. The files that changed are kept in `~/.wallfacer/before-migration-…`, and
  the guide says [how to go back](https://github.com/changkun/wallfacer/blob/main/docs/guide/configuration.md#after-an-update).

- **Stop Wallfacer before you start this version for the first time.** An earlier one that
  goes on would write its old form over what was converted. This version does not start while
  it finds one at its address, by default `:8080`. One at another address is not noticed.

- **An earlier version cannot go on with tasks that have begun.** The first start converts the
  working copies of all your workspaces, with what is not committed in them. The files from
  before are not kept for these. So settle such tasks before the update if you may want to go
  back.

- **Settings that named a program name a model now.** `WALLFACER_DEFAULT_SANDBOX` and
  `WALLFACER_SANDBOX_IMPLEMENTATION` become `WALLFACER_MODEL`, `WALLFACER_SANDBOX_TESTING`
  becomes `WALLFACER_TEST_MODEL`, and the ones for titles, summaries and commit messages
  become one `WALLFACER_SMALL_MODEL`, with `CLAUDE_TITLE_MODEL` or `CODEX_TITLE_MODEL`. The
  program for the work counts before the default one, and one for titles before those for
  summaries and commit messages. `pi` and `opencode` become the account `others`, which takes
  OpenCode when it is installed. Look at **Settings › Models** if you had chosen one of these.

- `WALLFACER_PLANNING_WINDOW_DAYS` is `WALLFACER_AGENT_SESSION_WINDOW_DAYS`. Old names that are
  written into the env file later are converted at the next start.

- API: a new routine no longer takes `spawn_kind`. A task no longer has `model`, `lineage`,
  `schema_version`, `refine_sessions` and `current_refinement`; the model that was chosen for
  it is `model_override`.

- API: a list without entries is `[]` in every answer and every stream. Some were `null`.

- API: the archived tasks are at `GET …/tasks/archived`, in place of `GET …/tasks?archived=true`.
  `GET …/tasks/{id}/events` answers in one form: an object with `events`, also without a query,
  where it was a plain list.

- API: these addresses are gone, because nothing used them: `…/agent` (`GET`, `POST` and `DELETE`),
  `…/agent/tool/update_task_prompt`, `…/debug/board`, `…/tasks/{id}/board`,
  `…/tasks/{id}/outputs/{filename}`, `…/rebuild-index`, `/api/auth/orgs`, `/api/github/pulls` and
  `/api/github/comments`. `…/usage` is gone too, use `…/stats`. The output of a turn is at `…/logs`,
  and a person's organizations are in `/api/me`. Restart the server to build the search index
  anew. A task has no `truncated_turns` and `last_fetch_error` any more.

- API: on the server of a team, what an account shows is at `/api/me/profile`, in place of
  `/api/me`.

- API: `PATCH /api/auth/me` is gone, use `POST /api/me/switch-org`. `POST …/git/open-folder`
  takes `workspace` and not `path`. A message to an agent is the event `message`, also in
  older tasks, where it was `feedback`.

### Fixed

- **A diagram that an agent draws loads nothing from other websites** when it is in a chat, a
  message, a comment or a review. The address of a picture could have told another server what
  the agent had read. Diagrams in files still show such pictures.

- A chat that is open in one tab shows what was said in it in another tab or on another device,
  without a reload.

- An empty panel that an older version had left beside the board is gone.

- When the theme changes, a diagram changes its colors in place. Before, its source was seen for
  a moment.

- **A task that begins again no longer shows the steps of its earlier run.** After a retry the
  last turns of the run before stood among the new ones, and the summary told of both. How the
  earlier run ended is still in the task.

- **A review counts only for the work that it looked at.** When you wrote to the agent while a
  review ran, its result could count for the changed work, which could then be submitted
  without a review.

- A loss of power no longer takes a task that was just created, the history of a task that has
  just ended, or the list of workspaces.

- The board says when it cannot read the file of a task, and names its folder. Such a task was
  missing without a word.

- A very long entry no longer hides the history of its task or keeps the workspace from
  opening. Of a program that printed very much, the history has the beginning and the end.

- A repository with a slow disk or a large diff no longer holds up replies and starts in all
  other workspaces while a task is tested or synced. When the task has changed meanwhile, a
  request to test, sync or merge it is refused with a sentence; in the API this is the code
  `task_changed`.

- **Automation tests, merges and syncs a task only as it has seen it.** When the agent went on
  meanwhile, its new work could be tested by the old changes or merged unseen, and a merge or
  a rebase that it had just begun could be broken off.

- A task that you cancel, delete or start afresh begins again only when its working copy is gone.
  Before, the new run could lose the copy in which it had just begun. This takes a moment while
  an agent is still in it; the API then answers with `task_changed`.

- A task whose merge met a conflict waits for you. In a workspace whose pull requests merge
  themselves, it could go back into the line by itself, and the reason was gone.

- A repair that begins by itself keeps to `WALLFACER_MAX_AGENTS` and waits while agents cannot be
  started. The history of its task says that automation has started it.

- With **Start** on in the automation, a repair that you had asked for could be reported as
  not started, although an agent worked on it.

- Chats about a task go to the archive whenever it is cancelled, also by its spec, by an undo or
  by its routine, and come back when it begins again.

- API: tasks that start when their specs are dispatched, with `run`, keep to the limit of parallel
  tasks. Those without a place stay in the backlog, and `errors` lists them with the code
  `parallel_limit`.

- A remote is asked once for all waiting tasks and not once for each. One that does not answer
  no longer holds up the end of Wallfacer.

- A task whose agent crashed while no agents could be started is tried again by itself once
  they can.

- In a team, two comments or answers that were written in one moment could take the place of each
  other, and one that was written while a computer connected was missing there. Now all of them
  arrive.

- A computer on a slow line stays connected to the server of its team while it gets many comments.
  It lost the connection in the middle, connected again, and got all of them from the beginning.

- When a task has used up what its model can read at once, Wallfacer switches **Start**
  off in the automation of the workspace. A restart no longer switches it on again.

- A page that is open follows when somebody edits, adds or removes the file of an agent or a
  workflow, as it did when that was changed in Wallfacer.

- The error that has stopped a part of the automation opens with a press. It was only in a tooltip,
  which a phone and the keyboard do not reach.

- After a switch to another workspace, its comments no longer show the error of the one before.

- A spec whose file is not text, or whose text is JSON, was shown as "[object Object]". Now the
  page says that the file is no text, or shows the text.

- When something other than Wallfacer answers a request, such as the page of a network to sign
  in, the console says so.

- A chat says that its reply was stopped when Wallfacer or the computer ended while the agent
  answered.

- A chat stays at its end while the agent answers, until you scroll up.

- A file name such as `README.md` in an answer is no longer a link to a website.

- The steps of a task show what you wrote to the agent, where it was written.

- To summarize a note again replaces the earlier summary. It was added a second time.

- While Wallfacer is away, a page says so once, and no longer has an error for each of its parts.

- Commits have the name and address that git has for the repository, also when it has settings of
  its own.

- With several pages open and many tasks, Wallfacer uses less of the processor.

- **Long tasks and long chats stay quick.** The page asks only for what is new, where it loaded
  everything again after each turn and each message. The steps of an answer in a chat are drawn
  when you open them. In a task, a button shows 200 earlier ones at a time, and the page stays
  where you read; it added all at once.

- API: with `format=events`, `…/tasks/{id}/logs` has a line of the kind `turn` before each turn.
  `after` leaves out the turns up to that number, and `last` gives about so many bytes from the
  end; both also work without `format=events`. `from` in `…/agent/messages` is the time of a
  message and gives the messages from that one on, or all when none has this time.

- **Agents no longer get the secrets of Wallfacer itself**: the key of the server, the secret of
  the sign-in and the key of the session, when these are in the settings file or the
  environment. They still get your other variables, except a key for Claude or Codex that is not
  used, for example because you are signed in. Commands that the agent runs do not see it either.

- Agents went on after Ctrl-C when the log of Wallfacer went to another program, as in
  `wallfacer run | tee wallfacer.log`.

- A link on a website can no longer sign you out of the console and of this computer.

- To change the organization asks you to confirm a code at the sign-in service. It also works
  when Wallfacer listens on another port than usual.

- Connections that send nothing are closed after 10 seconds, and those without a new request
  after 2 minutes. Invented HTTP methods no longer fill the metrics; they are counted under
  `other`.

- API: `/logout` takes only `POST`, and answers with the address to go to next.

- A switch of the **automation** on the board can be pressed again. In v0.8.0 the switch did
  change, but the page said that it had not, and then showed an empty board until it was
  loaded again.

- **The key of the console is given only to a browser at this computer.** Whoever opened the
  console through a proxy or a tunnel on your computer got it with the page, and so could a
  website whose name was made to lead there. With the key, one can start agents. If you have
  opened your console to others in this way, stop Wallfacer, delete
  `~/.wallfacer/server-api-key` and start it again: it makes a new key. If you set
  `WALLFACER_SERVER_API_KEY` yourself, change that instead. The proxy has to pass on the name
  that was asked for in `Host`, or add `X-Forwarded-For`, as most do. Behind one that does
  neither, everybody still gets the key.

- With `diff.mnemonicPrefix` in your git settings, the changes of a task showed wrong paths,
  such as `w/main.go`, and comments on lines named them too.

- With a `textconv` filter in your git settings, comments were on the wrong lines of a file.

- Started from a hook of git, and sometimes from an alias, Wallfacer and its agents worked in the
  repository of that command, and not in the folders of the workspace.

- A message to an agent that you had not sent yet was lost when you wrote one in another tab
  of the browser.

- A notice that your computer cannot show, for example that a task waits for you, now
  also reaches a page that you open at that moment. Before, only the page after it got it.

- Notices appear at the top of the window. At the bottom right they covered the field of the
  chat window.

- **A task goes on when the branch that it works for was deleted.** Each turn ended as failed then,
  although the agent had done its work. The merge says which branch is missing.

- The first line of a commit message is its subject, also when the agent leaves out the empty
  line after it. The whole message was the subject then.

- The list of commits of a task has each change once. After its work was synced with the branch, it
  had two commits for one change.

- **An answer to a comment on a file leads to its task until the work is merged.** The answer
  named the new lines, and the file beside it still had the old ones.

- A transcription service without a URL is called that. The settings showed "Transcription is
  off." under the service that was on.

- The connection to GitHub names one way to connect, and no longer two that contradict each
  other.

- Long lines of Markdown and plain text wrap in the editor of a file.

- `wallfacer run` prints the address of the console, and no longer a line for each request.
  `-log-level debug` shows them.

### Installation

- The installation script finds the newest release also when many people share one
  address on the internet. GitHub answered it with the error 403 after 60 requests an hour.

### Website

- **The website has the colors of the console** and says in plain words what the app does. On a
  phone the parts of the console open one by one.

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

- After five turns in a row without a word of yours, such a task pauses and says so.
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
  you accept the task, adds later changes to it, and the task is done when it was merged.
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

- **Disconnect** ends the connection on your computer and leads to the page on which
  GitHub forgets the app.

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
  to decide, and what has landed since yesterday. **Your day** in Settings →
  Notifications tells you of it once a day, at a time that you choose.

- **Settings → Notifications** is new. You can be told, in the same way, when work needs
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
  questions and what there is to do. It has no tools, or on Codex, Cursor and OpenCode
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
