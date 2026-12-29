# Agents and workflows

An **agent** has instructions, a model, and a rule for what it does with files. A **workflow** says which agents work on a task, in which order, and who checks whom. Every task runs a workflow. The page **Agents** has all of them, and a press opens one.

![The page Agents](images/agents.png)

The card of a workflow draws its steps: the agents from left to right, and you at the end. An arrow back means that an agent checks the work and can send it back. Below stand its last runs, each as [the state of its task](board.md#the-state-of-a-task).

Your agents are listed below, with their last runs. **Read-only** and **No files** stand at those that may not change files.

## Your first own workflow

1. Press **Reviewer**, one of the [templates](#making-an-agent) at the end of the page, and then **Save**. The agent is yours now.
2. Press **New** beside **Workflows**, and give it a name.
3. Press **Add agent** in the drawing, and choose **Implementation**. It does the work.
4. Press **+** after it and choose **Reviewer**. Select it in the drawing, and turn on **Send back**.
5. Press **Save**, then **Try**. Say what the agents should work on and press **Start**.

The drawing shows how each agent does. What you started is a task like any other: it is on the [board](board.md), and nothing is merged until you do it.

## The built-in workflows

**Implement** is one agent that does the work and shows how it has checked it. **Implement in parts** is one agent that can have others do parts of the work. Both stay as they are; **Duplicate** gives you one that you can change.

New tasks run **Implement**. To have other agents look at the work before it is merged, you need no other workflow: set a [review](workspaces.md#review) in the workspace. To give tasks another workflow, press **Use** on its card. This is for the workspace that is open, and for tasks that you make from then on. The card then says **Default**.

### Work in parts

A large task often has parts that do not depend on each other. With **Implement in parts**, the agent of the task can give them to other agents, which work at the same time. It decides itself whether to split the work and how; a small task it does alone.

- Each part has an agent and a copy of the files of its own. How many work at the same time is set under [**Parallel**](workspaces.md).
- A part that changes files is reviewed by another agent, whatever is set for the review of tasks. Then its changes are put together with those of the others. An agent whose changes do not fit resolves the conflict itself.
- The agent of the task goes on when the parts are done, or when one of them has a question. In the end it checks the whole.
- You write to the agent of the task, as for every other task. It can change the parts, add some or end them.
- **Stop** stops the agents of all parts.

You get one result to look at, and it is merged as one. What the parts have used counts as cost of the task.

A workflow of your own can do the same: give it a single agent, and choose [**Delegated**](#agents-that-share-out-the-work).

## The drawing

The drawing shows what happens, from the task at the left to you at the right. On a narrow screen it goes from top to bottom.

- **+** puts an agent in at that place. Each agent can be in a workflow once. For a second step of the same kind, duplicate the agent.
- A press on an agent shows its settings below. The arrows there move it earlier or later, and **Remove** takes it out from the workflow. The agent itself stays.
- Agents one above the other work at the same time.
- An arrow back means that an agent judges the work and can send it back.

You are asked before changes that are not saved are lost.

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

**Order** above the drawing has two other ways beside **Sequence**:

- **Delegated.** Only the first agent begins. It decides what the others do, gets their answers, and says what the work has come to. Without others, it can [split the work into parts](#work-in-parts).
- **Handoffs.** Every agent can ask another one, and gets its answer. **Limit** is how often one can ask the next before an answer has come.

They work one after the other, because they share one copy of the files. In one run, work is handed on at most 20 times. If you know the order beforehand, a fixed order is faster and costs less.

## Seeing a run

**Runs** below a workflow lists the tasks that it has worked on. A press puts one on the drawing: whether each agent works, is done, has passed the work or failed, with its time and cost. The arrow in the row opens the task.

When several agents work on a task, its **Activity** names the agent of each part of the work, and has the same drawing under *Timeline*.

## Making an agent

The quickest way is a template at the end of the page:

| Template | What it does | Files |
|---|---|---|
| Reviewer | Reviews code changes | reads |
| Security check | Finds security issues | reads |
| Bug hunter | Finds and reproduces bugs | reads |
| Test writer | Adds missing tests | changes |
| Docs writer | Updates the docs | changes |
| Simplifier | Simplifies code | changes |

A press opens a form with everything filled in. Change what you want, and press **Save**. The agent is yours then, and is not changed when the template is.

To begin with nothing, press **New** beside **Agents**. Write under **Purpose** what the agent should be good at, for example "finds input that a change does not check", and press **Generate**. An agent writes the name, the description and the instructions. Read them, change what you want, and press **Save**. **Blank** gives you the empty form.

- **Icon** is the mark of the agent in the list and in the drawings.
- **Instructions** come before the task. They can stay empty.
- **Files** says what it does with them:

| Choice | What it means |
|---|---|
| Write | It works in the task's copy of the folders. |
| Read-only | It gets the same folders and is started so that it does not change them. It can still run commands, such as tests, where its program allows that, so take this as an instruction and not as a lock. |
| None | It works in an empty folder and answers from the task and the answers before it. Some programs keep the tools that read files; the page names them then. |

- **Model** is the one that it always runs on, whatever the task says. Without a choice, it is the one of the task.

**Try** gives a task to this agent alone. **Workflows** names those that have it; an agent that is used cannot be deleted before you remove it from them.

**Implementation** is built in and is not among your agents. To read or copy its instructions, select it in the drawing of a workflow and press **Open**.

If a workflow of yours had the agent **Testing** of an earlier version, it goes on with an agent of that name, which is yours now.

Wallfacer also has small helpers that write the title of a task, the summary of what an agent did, and the message of the commit. They work for every task by themselves. Which model they use is a [setting](configuration.md#models).

## Choosing who works on a task

**Workflow** in the form of a [task](board.md), an [entry of the schedule](schedule.md) or a [routine](routines.md) offers your workflows and, below them, every agent on its own. A task in the backlog can be given another one with **Edit**.

When a workflow is deleted, the tasks and routines that name it run Implement.

## The files

Your agents are YAML files in `~/.wallfacer/agents/`, and your workflows in `~/.wallfacer/flows/`. `WALLFACER_AGENTS_DIR` and `WALLFACER_FLOWS_DIR` set other places. You can edit the files yourself; Wallfacer reads them again when they change.

This is the workflow of the steps above:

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
