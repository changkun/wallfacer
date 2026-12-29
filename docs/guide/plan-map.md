# The map of the plan

**Map**, in the menu **View** of [Plan](plan.md), draws every spec and every task of the workspace in one graph, each after what it depends on. Use it to see what holds up what, and what you can do next. **List** and **Columns** in the same menu go back. Plan opens with the one that you chose last.

![The specs and tasks of a workspace as a map](images/plan-map.png)

## Reading the graph

Work goes from left to right. A square is a spec, a circle is a task, and the color is that of its state in the list. The box **Show** beside the graph has the mark of each state, and names the lines that the graph has.

| Line | Meaning |
|---|---|
| Solid | The left one comes before the right one: a spec builds on another, or a task waits for another. |
| Dotted | The left spec contains the right one. |
| Blue | The task was made from the spec. |
| Dark, or white in the dark theme | The critical path: the longest chain of open work in which each has to wait for the one before. What is complete, done, cancelled or archived is not on it. |

What nothing depends on, and what depends on nothing, stands apart from the rest. A task that waits for something open is faint. A ring that spreads marks a task that an agent works on or that waits for you. A dark edge marks what you can move on.

The names keep their size when you zoom out. Where there is no room for all of them, the selected node, running tasks and the critical path have theirs first; zooming in brings the others.

## Moving around

| | Mouse | Touch | Keyboard |
|---|---|---|---|
| Move the graph | Drag the background, or scroll | One finger | |
| Zoom | Ctrl or ⌘ and scroll, or the buttons | Two fingers | `+` and `-` |
| Show everything | The button at the right | The same | `0` |
| Select | Click | Tap | Arrow keys, then Enter |
| Open | Double-click | **Open** in the details | **Open** in the details |

Drag a node to put it somewhere else. **Reset layout** puts all of them back.

## Choosing what is shown

- **Show** has a box for every state. Done and cancelled are hidden at first. The choice is kept in this browser, and a line in the graph says how many are hidden.
- **Find** keeps the specs and tasks with that text in their name.
- **Archived**, below the states in **Show**, adds archived specs and tasks. They are drawn as outlines without a filling.

## Acting

Select a spec or a task to see its state, what it waits for, what needs it, and what can be done with it.

For a spec:

- **Validate**, **Dispatch**, **Undispatch**, **Mark as complete**, **Reopen as draft** and **Unarchive** are offered when its state allows them. They are the same as on the page of the spec.
- Dispatching asks first and then makes a task in the backlog of the board, which waits there to be started. When the spec builds on others that are not done and have no task, the question names them, because the task will not wait for them.
- Undispatching asks too, and says whether a task is cancelled by it.
- **Open** shows its text, **Open in Plan** goes to its page, and the chat button in the bar opens the chat about it.

For a task, the same actions are offered as on its card on the [board](board.md), and its pull request is linked when there is one, in each repository that the task has changed. A [routine](routines.md) can be run and switched off and on.

**Next steps** lists everything that waits for you, tasks first.

The graph follows the tasks while they run, and the specs when their files change.
