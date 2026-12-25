# Routines

A routine makes the same task again and again, for example an audit of the dependencies once a day. Each run is a new task of its own, which starts at once and then behaves like every other task on the [board](board.md). The routine itself is never worked on.

![The Routines page](images/routines.png)

## Making a routine

Open the Routines page and choose **New routine**. The form is that of a task:

| Field | What it means |
|---|---|
| Name | What the routine and its tasks are called. Without one, they go by the first line of the prompt. |
| Prompt | What every task should do. A task knows nothing of the runs before it, so the prompt has to say everything. |
| Fleet | The agents that work on the tasks, see [Agents and fleets](agent-graph.md). |
| Tags | Given to every task of the routine. |
| Runs | How often, from once a minute upwards. **Other…** takes any number of minutes. |
| More options | What a test should check, the harness, the model, and limits of time, cost and tokens. |

**Use an example** fills in a prompt that asks for the three most useful improvements of the repository, with a task for each.

A routine can also be made with **New task** on the board, by choosing **Again and again** as its start.

A new routine is switched on. Its first run is one interval after it was made. A time of day cannot be set.

## Changing and pausing it

The list shows when each routine runs next, when it ran last, and which fleet its tasks go to.

- The interval and the switch in the row take effect at once.
- **Edit** opens the prompt, the name, the interval and the limits. Tasks that exist already keep what they were given. The fleet and the tags of a routine stay as they are; make a new routine to change them.
- **Run now** makes a task at once. The next run is then one interval later.
- **Delete** moves the routine to the trash of the board, from which it can be restored. Its tasks stay.

The card of a routine on the board has the same controls. Changes show in both places.

## When it runs

A routine runs whether you look at its workspace or not. The next run is one interval after the last one, also when the server was stopped in between. A routine whose time has passed while the server was off or while it was paused runs once as soon as it can.

Runs go past the backlog: their task starts at once, whatever is set under [Automation](automation.md). A run does not wait for the one before it, so an interval shorter than the work leads to several tasks at a time.

When you cancel the only task of a routine that is still open, the routine is switched off. Switch it on again to go on.

When the fleet of a routine has been deleted, its tasks go to the fleet Implement.

A routine is not part of any chain of tasks: nothing can wait for it, and it waits for nothing. Every task it makes has the tag `spawned-by:` with the ID of the routine, which finds all of its runs.
