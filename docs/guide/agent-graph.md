# Agents and fleets

An **agent** is a prompt and the harness that runs it. A **fleet** is the agents that work on a task, and how they share the work. Every task runs with one fleet. The page **Agents** in the navigation has both: the lists are on the left, and the fleet you select is on the right with a drawing of it.

![Agents, and a fleet with its drawing](images/agents.png)

## The built-in agents

| Agent | What it does |
|---|---|
| Implementation | Works on the task in its folders. |
| Testing | Checks the result and says whether it holds. |
| Title | Writes the short title of a task. |
| Oversight | Sums up what an agent did. |
| Commit message | Writes the message when a task is committed. |

They stay as they are. Open one to read its prompt, and make a copy to change it.

## The built-in fleet

New tasks run with **Implement**. Its implementation agent works on the task, and the task then waits for your review. A test starts when you ask for it on the task, or by [automation](automation.md). The title, the summary and the commit message are written for every task at their own time, whatever its fleet is.

## Making an agent

Press **New agent**, or open an agent and press **Make a copy**.

- **Name** and **What it does** are what you see in the lists.
- **Short name** names the file of the agent. It has 2 to 40 lower-case letters, digits and hyphens, and cannot be changed later.
- **Runs with** is the harness. Without a choice, it is the one of the task. A harness chosen here is used whatever the task says.
- **Works in the folders of the task** decides whether the agent gets the files. With it, the agent can read and change them. Without it, the agent gets an empty folder and can only answer.
- **Prompt** comes before the text the agent gets. It can stay empty.

An agent that a fleet uses cannot be deleted. Its window names the fleets; remove it from them first.

## Making a fleet

Press **New fleet**, or select a fleet and press **Make a copy** or **Edit**. Add agents with **Add an agent**, or drag them from the list. Each agent can be in a fleet once. For a second step of the same kind, make a copy of the agent.

You are asked before changes that are not saved are lost.

### In a fixed order

The agents work one after the other, from the top of the list to the bottom.

- The arrows move an agent up or down. The menu of an agent puts it beside the one above, so that both work at the same time.
- **Gets** is what an agent starts from: the task, or the answer of an agent before it. Testing is always asked to check what the agents before it did.
- With **Go on when this agent fails** in its menu, a failure of the agent does not end the run.

All of them work in the task's own copy of the folders. The answer of the last one is the result, and the task then waits for your review. When you write to the agent or try again, the first agent begins again with the files as they are. The budget of the task is checked after every agent, and once it is spent, no other one starts.

Title, Oversight and Commit message start nothing in such a fleet, because every task gets their work anyway.

### When agents share out the work themselves

Two other ways are experimental:

- **The first agent hands out the work.** It gets the task and decides what the others do.
- **Every agent can hand on work.** Each can pass work to another one. The number of handoffs in a row is limited, and is 3 if you set nothing.

These agents run inside Wallfacer. They need an Anthropic API key, which you set in **Settings**; without one, the task fails before anything runs. **Their work is committed and merged as soon as they are done, without a test and without waiting for your review.**

The key is `ANTHROPIC_API_KEY`; a sign-in token of Claude does not work here. MCP servers are not available to these agents, and a run cannot be resumed. A task that runs with the harness Topos runs inside Wallfacer in the same way, with one agent.

The task shows what each agent did. In the drawing of such a fleet, the agents can be dragged to where they read best. After a run, **Show a run** marks which agents ran and how they ended.

## Choosing a fleet

Choose the fleet in the form of a [task](board.md) or a [routine](routines.md). When a fleet is deleted, the tasks and routines that name it run with Implement.

## The files

Your agents are YAML files in `~/.wallfacer/agents/`, and your fleets in `~/.wallfacer/flows/`. `WALLFACER_AGENTS_DIR` and `WALLFACER_FLOWS_DIR` set other places. You can edit the files yourself; Wallfacer reads them again when they change.

A file that cannot be used, for example because its YAML is broken or its short name is taken, is left out. The page **Agents** names it with the reason. Repair it and press **Look again**.
