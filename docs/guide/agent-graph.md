# Agents and workflows

An **agent** has instructions, a model, and a rule for what it does with files. A **workflow** says which agents work on a task, in which order, and who checks whom. Every task runs a workflow. **Settings › Agents** shows who does your work.

![The page Agents](images/agents.png)

- **Workflows** says beside each name what happens to a task. The one at the top, marked **Default**, takes your new tasks. The sentence is the description of the workflow. If you have not written one, it names the agents in the order in which they work.
- **All agents** lists the agents that you have made.
- **Current tasks** lists what is on its way: at the end of a row is the agent that works on the task now, or **Waits for you**. If a task does not run the default workflow, the name of its workflow is there too. Five are listed; a press on the last row leads to the others on the board. The list is not there while nothing runs or waits.

In the first two lists, the end of a row shows how the last run ended, with the same marks as [on the board](board.md#the-state-of-a-task), and when. A press on a row opens the workflow, the agent or the task. **‹ Agents** at the top leads back to the list.

## Your first own workflow

1. Press **New** beside **All agents**, choose the [template](#making-an-agent) **Reviewer** and press **Save**. The agent is yours now.
2. Press **‹ Agents** at the top, then **New** beside **Workflows**, and give the workflow a name.
3. Press **Add agent** and choose **Implementation**. It does the work.
4. Press **+** below it and choose **Reviewer**. Press its row, and turn on **Send back**.
5. Press **Save**, then **Try**. Write what the agents should work on and press **Start**.

The page shows how each agent does. What you started is a task like any other: it is on the [board](board.md), and nothing is merged until you do it.

## The built-in workflows

**Implement** is one agent that does the work and shows how it has checked it. **Implement in parts** is one agent that can have others do parts of the work. The step is called **Implementation** in both, and it has nothing of its own to set up:

- **Model** is the one of the task. If the task has none either, it is the [default model](configuration.md#models). A press on the row opens that setting.
- **Instructions** are those in your folders: `AGENTS.md` or `CLAUDE.md`, which a press opens. The programs that run agents read them by themselves.

Both workflows stay as they are; **Duplicate** gives you one that you can change. **Implementation** can be a step of every workflow, and shows the same there. For an agent with a model or instructions of its own, [make one](#making-an-agent) and put it in its place.

New tasks run **Implement**. To have other agents look at the work before it is merged, you need no other workflow: set a [review](workspaces.md#review) in the workspace. To give tasks another workflow, open it and choose **Default** in its menu. This is for the workspace that is open, and for tasks that you make from then on.

### Work in parts

A large task often has parts that do not depend on each other. With **Implement in parts**, the agent of the task can give them to other agents, which work at the same time. It decides itself whether to split the work and how; a small task it does alone.

- Each part has an agent and a copy of the files of its own. How many work at the same time is set under [**Parallel**](workspaces.md).
- A part that changes files is reviewed by another agent, whatever is set for the review of tasks. Then its changes are put together with those of the others. An agent whose changes do not fit resolves the conflict itself.
- The agent of the task goes on when the parts are done, or when one of them has a question. In the end it checks the whole.
- While parts are open, the card of the task says how many are done. The open task lists them under **Parts**, with the reason why the agent has split the work so. **Activity** has every such reason at its time.
- Each row says what is done in the part now, or why nobody works on it: it waits for other parts, or it is blocked, and the agent of the task takes care of that. Parts that the agent has given up are in one line at the end.
- A press on a part shows what its agent does and has changed. The name of the task above it leads back.
- You write to the agent of the task, as for every other task. It can change the parts, add some or end them. You can also write to the agent of a part on the page of the part.
- **Stop part** in the menu of a part ends it for good and discards its changes. The agent of the task then decides how to go on.
- **Stop** in the task stops the agents of all parts and keeps their changes. The task can be merged when no part is open.

You get one result to look at, and it is merged as one. Time and cost of the task include those of its parts.

A workflow of your own can do the same: give it a single agent, and choose [**Delegated**](#agents-that-share-out-the-work).

## The steps of a workflow

The page of a workflow lists its steps from top to bottom, from the task to you. On a computer a drawing above shows the same as a picture.

- A press on a step opens its settings in the row. The arrows there move it earlier or later, and **Remove** takes it out of the workflow. The agent itself stays.
- **+** between two steps puts an agent in there. Each agent can be in a workflow once. For a second step of the same kind, duplicate the agent.
- Agents in one row work at the same time. **Parallel** in the settings of a step puts it beside the one before.
- A line such as "Back to Implementation, at most 3 times" means that the agent checks the work and can send it back.

**Save** is there once something has changed. You are asked before changes that are not saved are lost.

### What an agent gets

Every agent gets its instructions, the task, and what the agents before it have answered. With **Input** you can limit that to the answer of one of them, or leave the answers out with **Task**, for an agent that should judge for itself. All of them work in the task's own copy of the folders, so an agent also finds the files as the ones before it have left them.

When you write to the agent of a task, your message goes to the first agent, and the work goes through the others again. Each agent remembers what was said to it before.

### Checking the work

**Send back** makes an agent a judge. It ends its answer with **PASS** or **FAIL**, which Wallfacer asks it to do; you do not have to write that into its instructions.

- With **PASS**, the work goes on to the next agent.
- With **FAIL**, the agent under **To** gets the work again, with the reason. All agents from there on work again.
- An answer without either counts as **FAIL**.
- When the work was sent back as often as **Rounds** allows and still does not pass, the task waits for you, with what is wrong.

### When an agent fails

A failure ends the run, and the task says why. With **Optional**, the next agent works without the answer of this one. An agent that sends work back does not have this choice, because work that nobody has judged would go on as if it had passed.

### Agents that share out the work

**Order**, beside the heading **Steps**, has two other ways beside **Sequence**:

- **Delegated.** Only the first agent begins. It decides what the others do, gets their answers, and says what the work has come to. Without others, it can [split the work into parts](#work-in-parts).
- **Handoffs.** Every agent can ask another one, and gets its answer. **Limit** is how often one can ask the next before an answer has come.

They work one after the other, because they share one copy of the files. In one run, work is handed on at most 20 times. If you know the order beforehand, a fixed order is faster and costs less.

## Seeing a run

**Runs** below a workflow lists the tasks that it has worked on. A press puts one on the drawing: whether each agent works, is done, has passed the work or failed, with its time and cost. The arrow in the row opens the task. On a phone, where there is no drawing, a press on a run opens the task.

When several agents work on a task, its **Activity** names the agent of each part of the work, and has the same drawing under *Timeline*.

## Making an agent

Press **New** beside **All agents**. The quickest way is one of the templates there:

| Template | What it does | Files |
|---|---|---|
| Reviewer | Reviews code changes | reads |
| Security check | Finds security issues | reads |
| Bug hunter | Finds and reproduces bugs | reads |
| Test writer | Adds missing tests | changes |
| Docs writer | Updates the docs | changes |
| Simplifier | Simplifies code | changes |

A press opens a form with everything filled in. Change what you want, and press **Save**. The agent is yours then, and is not changed when the template is.

To have an agent written for you, write under **Purpose** what the agent should be good at, for example "finds input that a change does not check", and press **Generate**. An agent writes the name, the description and the instructions. Read them, change what you want, and press **Save**. **Blank** gives you the empty form.

- **Icon** is the mark of the agent wherever it is shown.
- **Instructions** come before the task. They can stay empty.
- **Files** says what it does with them:

| Choice | What it means |
|---|---|
| Write | It works in the task's copy of the folders. |
| Read-only | It gets the same folders and is started so that it does not change them. It can still run commands, such as tests, where its program allows that, so take this as an instruction and not as a lock. |
| None | It works in an empty folder and answers from the task and the answers before it. Some programs keep the tools that read files; the page names them then. |

- **Model** is the one that it always runs on, whatever the task says. Without a choice, it is the one of the task.

**Try** gives a task to this agent alone. **Workflows** names those that have it; an agent that is used cannot be deleted before you remove it from them.

If a workflow of yours had the agent **Testing** of an earlier version, it goes on with an agent of that name, which is yours now.

Wallfacer also has small helpers that write the title of a task, the summary of what an agent did, and the message of the commit. They work for every task by themselves and are not in your list. Their [model](configuration.md#models) and their [instructions](configuration.md#instructions) are settings.

## Choosing who works on a task

**Workflow** in the form of a [task](board.md), an [entry of the schedule](schedule.md) or a [routine](routines.md) offers your workflows and, below them, each of your agents on its own. A task in the backlog can be given another one with **Edit**.

When a workflow is deleted, the tasks and routines that name it run Implement.

## The files

Your agents are YAML files in `~/.latere/agents/`, and your workflows in `~/.latere/flows/`. `WALLFACER_AGENTS_DIR` and `WALLFACER_FLOWS_DIR` set other places. You can edit the files yourself; Wallfacer reads them again when they change.

This is the workflow made above:

```yaml
slug: implement-and-review
name: Implement and review
steps:
  - agent_slug: impl
  - agent_slug: reviewer
    back_to: impl
    at_most: 3
```

`slug` is the short name of the workflow and stays the same when you rename it. A step can also have `input_from` (the one agent whose answer it gets), `task_only` (it gets no answers), `run_in_parallel_with` (a list of agents that work at the same time) and `optional: true` (the work goes on when it fails).

A file that cannot be used, for example because its YAML is broken or its short name is taken, is left out. The page **Agents** names it with the reason. Repair it and press **Reload**.
