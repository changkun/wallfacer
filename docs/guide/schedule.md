# Schedule

The schedule shows what is coming: your own events and those of the [calendars that you connect](calendars.md), the tasks that start at a date, and the next run of each [routine](routines.md). You can be reminded of an event, and you can have an agent start work at a time.

![The Schedule page with the agenda and an open event](images/schedule.png)

It has three tabs:

- **Agenda** lists the next days. Days with nothing on them are left out.
- **Week** shows seven days with their hours. Click a free place to add something there.
- **Routines** lists the tasks that start again and again. See [Routines](routines.md).

Your events are the same in every workspace. The tasks and routines are those of the workspace that is open.

## Adding something

Press **New entry**, say what it is and when, and choose what should happen:

| Choice | What it does |
|---|---|
| **Remind me** | Adds an event. You are told before it begins. Choose **No reminder** for an event that you only want to see. |
| **Start a task** | Adds a task to the [board](board.md) that an agent starts at that time. With **Again and again** it becomes a routine, which makes a new task each time. |

A task starts at its time without the switch **Implement** of the [automation](automation.md), and so do the tasks of a routine. If Wallfacer was not running then, the task starts up to twelve hours late. After that it stays in the backlog, and its card says so.

An event can take whole days, and it can repeat on days of the week, with or without a last day. A place that is an address on the web can be opened from the event. When the place or the text has the address of a call, for example in Google Meet, Zoom or Teams, you can join it from the event and from its reminder.

## Reminders

Open an event to change when you are reminded of it. An event that repeats is reminded of each time; choose **Only this time** to change one of them alone.

You see a reminder in the open page. To see it while you look at something else, allow notifications when the browser asks; it asks when you set the first reminder. [Settings › Notifications](configuration.md#notifications-tab) has other things that you can be told, such as that a task waits for you. While no page is open, macOS and Linux show the reminder themselves. On Windows it waits for the next page that you open, for up to an hour.

Wallfacer has to be running. After a break, for example because the computer was asleep, you still get the reminder of an event that has not begun or began less than five minutes ago.

## Changing and deleting

Only events that were made here can be changed here. Those of a connected calendar are changed in that calendar; what should happen at them is set here. The pencil opens the event; for an event that repeats, a change holds for all of the series. The menu beside it deletes the event, or takes a single day out of a series.

A task and a routine are changed where they always were: choose one in the agenda to open it.

## See also

- [Calendars](calendars.md): your meetings on the schedule
- [Routines](routines.md): tasks that start again and again
- [Automation](automation.md): what else happens without you
