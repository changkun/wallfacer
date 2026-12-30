# Routines

A routine makes the same task again and again, for example an audit of the dependencies each Monday at 9. Each run is a new task of its own, which starts at once and then behaves like every other task on the [board](board.md). The routine itself is never worked on.

![The routines on the Schedule page](images/routines.png)

## Making a routine

Open the [Schedule](schedule.md), choose the tab **Routines** and press **New**. The window is that of a [new task](board.md#writing-a-task), with **Repeat** already chosen. You can also press **New task** anywhere and choose **Repeat** there, or add a [task on the schedule](schedule.md#adding-something) that repeats: the form is the same.

In the field **Task**, describe what every task should do. A task knows nothing of the runs before it, so the text has to say everything. Every task also gets the [files](board.md#files-and-pictures) that you add. The routine and its tasks are called after the first line of the text, until you give the routine a name.

While you have no routines, the tab shows a few examples. A press opens the window with the text of one, which you can change.

The model is in the field **Task**, beside the button. When the routine runs stands under the field, or on a phone above it. Press one to change it:

| Value | What it means |
|---|---|
| Model | The model that the agents use. **Auto** is the [default model](configuration.md#models); another one is shown by its logo. |
| Schedule | **Daily**, at a time, on every day or on the days that you choose. Or **Interval**, from once a minute upwards; **Other…** takes any number of minutes. |

**+** adds tags, [requirements](board.md#writing-a-task), a [budget](board.md#writing-a-task) and a workflow, which every task of the routine gets. The workflow is the [agents](agent-graph.md) that work on the tasks. Without a choice, it is the default of the workspace at the time of each run.

A new routine is switched on. It runs every day at 9 unless you change that. With an interval, its first run is one interval after it was made.

The time is that of the place where you were when you chose it, and stays so while you travel. When the clocks change, it still runs at 9.

## Changing and pausing it

The list shows for each routine when it runs and what its last run brought. The pointer on the time shows when that is the next time, as the [agenda](schedule.md) does. "1 task, waiting" is a task that waits for you, and "No changes" one that ended without changing a file; a press on it opens the task. The workflow is named only when it is not the default of the workspace.

- A press on a routine opens its text, its name, when it runs, its budget and its last runs. A press on a run opens its task. Tasks that exist already keep what they were given. The workflow and the tags of a routine stay as they are; make a new routine to change them.
- The switch pauses it, and switches it on again.
- **Run**, in the menu at the end of the row, makes a task at once, which **Open task** in the notice opens. With an interval, the next run is then one interval later. A time of day stays as it is.
- **Delete**, in the same menu, moves the routine to the trash of the board, from which it can be restored. Its tasks stay.

The card of a routine on the board says when it runs next. Its menu ⋯ has **Run**, **Pause** or **Resume**, **Edit** and **Delete**; on a phone, open the routine to find them. Changes show in both places.

## When it runs

A routine runs whether you look at its workspace or not, as long as Wallfacer runs. What happens to a run that was missed, because Wallfacer was not running or the computer was asleep, depends on how it is set:

- **Daily**: it is made up for once, unless the next run is nearer. A run that was due at 9 in the morning is made up for until 9 in the evening when it runs every day.
- **Interval**: it runs once as soon as it can, also after the routine was paused. The next run is one interval later.

Runs go past the backlog: their task starts at once, whatever is set under [Automation](automation.md). A run does not wait for the one before it, so an interval shorter than the work leads to several tasks at a time.

When you cancel the only task of a routine that is still open, the routine is switched off. Switch it on again to go on.

When the workflow of a routine has been deleted, its tasks run Implement.

A routine is not part of any chain of tasks: nothing can wait for it, and it waits for nothing. Every task it makes has the tag `spawned-by:` with the ID of the routine, which finds all of its runs.
