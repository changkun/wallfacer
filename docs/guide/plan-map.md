# The map of the plan

**Map**, in the menu **View** of [Plan](plan.md), has every spec and every task of the workspace in the order in which they depend on each other. Use it to see what holds up what, and what you can do next. **List** and **Columns** in the same menu go back. Plan opens with the one that you chose last.

![The specs and tasks of a workspace as a map](images/plan-map.png)

## The order of the work

The list begins with what runs, then has what waits for you, and then what can begin. Below each is what comes after it, joined to it by a line. Each row has:

- the mark of its state, the same as in the list of the plan and on the [board](board.md)
- its name
- what holds it up, such as **Blocked by Sign in**, why it waits for you, or its state
- the button for its next step, such as **Validate**, **Dispatch**, **Start** or **Resume**, when you can take one

While the task of a spec is open, the task stands for both.

On a phone this list is the map, and a press on a row opens the spec or the task. In a wider window it stands beside the graph, and a press selects the row.

## Reading the graph

Work goes from left to right, with the same marks as in the list. A ring in gold is around everything that waits for you.

| Line | Meaning |
|---|---|
| Solid | The right one comes after the left one: a spec builds on another, a task waits for another, or a task was made from a spec. |
| Dotted | The left spec contains the right one. |

What nothing depends on, and what depends on nothing, stands apart from the rest.

The names keep their size when you zoom out. Where there is no room for all of them, the selected one, those that wait for you and those that run have theirs first. Zoom in to see the others.

## Moving around

| | Mouse | Touch | Keyboard |
|---|---|---|---|
| Move the graph | Drag the background, or scroll | One finger | |
| Zoom | Ctrl or ⌘ and scroll, or the buttons | Two fingers | `+` and `-` |
| Show everything | The button at the right | The same | `0` |
| Select | Click | Tap | Arrow keys, then Enter |
| Open | Double-click | **Open** in the details | **Open** in the details |

Drag a node to put it somewhere else. **Reset** puts all of them back.

## Choosing what is shown

| Choice | What it shows |
|---|---|
| **Open** | What runs, what is blocked, and what is not ready yet |
| **Waiting** | What waits for you |
| **Done** | What is complete, done or cancelled. It is hidden at first. |

With **Done**, **Archived** adds archived specs and tasks. The choice is kept in this browser. The search in the top bar keeps the specs and tasks with that text in their name.

## Acting

Select a spec or a task in a wide window to see its state, what it waits for, what needs it, and what can be done with it. On a phone, open it.

For a spec:

- Its next step is a button, and the menu beside it has the rest, as on the page of the spec.
- A finished spec whose code has changed is **Outdated**. **Code changed** shows what is different.
- Dispatching asks first and then makes a task in the backlog of the board, which waits there to be started. When the spec builds on others that are not done and have no task, the question names them, because the task will not wait for them.
- Undispatching asks too, and says whether a task is cancelled by it.
- **Open** shows its text, **Open** there goes to its page, and the chat button in the bar opens the chat about it.

For a task, the same actions are offered as on its card on the [board](board.md), and its pull request is linked when there is one, in each repository that the task has changed. A [routine](routines.md) can be run and switched off and on.

The map follows the tasks while they run, and the specs when their files change.
