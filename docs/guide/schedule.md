# Schedule

The schedule shows what is coming: your own events and those of the [calendars that you connect](calendars.md), the tasks that start at a date, and the runs of your [routines](routines.md). You can be reminded of an event, and you can have an agent start work at a time.

![The Schedule page with the agenda and an open event](images/schedule.png)

Click an event to open it beside its place, on a phone at the foot of the window. The page has three tabs:

- **Agenda** lists the next two weeks. Days with nothing on them are left out. **More** goes on with the next day that has something. It is not there when nothing else is planned for the next 60 days.
- **Week** shows seven days with their hours, from 8:00 to 20:00 or longer when something is earlier or later. The dot of an event has the color of its calendar. A task or a routine that starts by itself is a small icon at the right edge of its day; the pointer on it shows its name. On a phone the seven days are in one line, and the one that you choose is below. Click a free place to add something there.
- **Routines** lists the tasks that start again and again. See [Routines](routines.md).

Your events are the same in every workspace. The tasks and routines are those of the workspace that is open. The agenda shows the next run of a routine, and the week all of them. One that runs several times a day is listed once a day, in the agenda as **All day** and in the week beside the name of the day. A routine that is paused is not there.

## What waits for you

Above the agenda is what you should look at besides your events. It covers all your workspaces, one line for each part. Press a line to see what is in it. Each entry opens in its own workspace:

- **Waiting**: a task that waits for you or has failed, work that cannot be merged, and a task that others have [written about](team.md#writing-about-a-task) or ask you to take. What usually goes on by itself appears after ten minutes.
- **Proposals**: [notes](notes.md) with a proposal that you have not decided on.
- **Merged**: the tasks that were merged today or yesterday.

A part with nothing in it is not there, and one with a single entry shows that entry.

To be told of this once a day, together with the number of your events, switch on **Daily summary** in [Settings › Notifications](configuration.md#notifications).

## Adding something

Press **New** and choose the type at the top:

| Choice | What it adds |
|---|---|
| **Event** | Something that takes place, with a title and a time. It can have [automations](#what-happens-at-an-event), such as a reminder, a brief before it or a task that starts when it begins. |
| **Task** | A task on the [board](board.md) that an agent starts at a time. The form is that of a [new task](board.md#writing-a-task), with **Schedule** set to the time of the event. With **Repeat** there it is a [routine](routines.md), which makes a new task each time, from now on. |

A task starts at its time without the switch **Start** of the [automation](automation.md), and so do the tasks of a routine. If Wallfacer was not running then, the task starts up to twelve hours late. After that it stays in the backlog, and its card says so.

Everything else of an event is a row under its title, or above it on a phone: **Repeat**, **Calendar**, **Reminder** and **Automation**. **+** beside the title adds a location or a description.

What you add is shown on its day: the agenda goes on as far as that, and for a day that it does not reach the week opens.

An event is kept by Wallfacer itself, on this computer. If you have [connected a calendar](calendars.md#changing-events-in-a-calendar) that can be changed, **Calendar** lets you put the event there instead, so that you also see it on your phone. Wallfacer remembers what you chose last. An event that is more than 60 days ahead is in that calendar at once, and on the schedule from 60 days before.

An event can take whole days, and it can repeat on days of the week, with or without a last day. A place that is an address on the web can be opened from the event. When the place or the text has the address of a call, for example in Google Meet, Zoom or Teams, you can join it from the event and from its reminder.

## What happens at an event

Choose what Wallfacer does at an event when you add it, under **Automation**, or open one that is there. This works for your own events and for those of a connected calendar. For an event that repeats, the choice holds for each time, or with **Event** for one of them.

| Choice | What it does |
|---|---|
| **Reminder** | Notifies you some time before it. |
| **Write brief** | An agent writes a page about where things stand, 20 minutes before the event, or at 9:00 for a whole day. |
| **Create note** | Makes a [note](notes.md) at the start, with the title and the people of the event, and tells you where it is. |
| **Write summary** | An agent [summarizes the note](notes.md#summarizing-a-note) five minutes after the end, or when its [recording](notes.md#recording) is transcribed. Nothing happens when the note is empty. |
| **Start task** | Makes a task at the start from the text you give, and starts it as soon as there is room for it. The event then shows the task, and the task names the event under **Created from**. |

Nothing of this happens unless you choose it. You are told when a brief, a note or a summary is ready. It takes place in the workspace that was open when you chose it, whether or not that one is open at the time.

The button **Note** opens the note of an event at any time, and makes it when there is none yet. If the event is moved, a note without text moves with it.

The agent gets only the text that you wrote for the task, and not that of the event, which may come from somebody else.

If Wallfacer was not running at the time, a note can still be summarized for 20 hours after the event, and a task can start until the event is over, or for an hour. A brief is not begun any more five minutes after the start, and no note is made once the event is over.

## Reminders

Open an event to change when you are reminded of it. An event that repeats is reminded of each time; choose **Event** to change one of them alone.

You see a reminder in the open page. To see it while you look at something else, allow notifications when the browser asks; it asks when you set the first reminder. [Settings › Notifications](configuration.md#notifications) has other things that you can be told, such as that a task waits for you. While no page is open, Linux shows the reminder by itself. On macOS and Windows it waits for the next page that you open, for up to an hour, so leave a page open or connect [Slack](configuration.md#slack-while-you-are-away).

Wallfacer has to be running. After a break, for example because the computer was asleep, you still get the reminder of an event that has not begun or began less than five minutes ago.

## Changing and deleting

Open an event and press the pencil to change it. The menu beside it deletes the event, or takes a single day out of a series. For an event that repeats, a change holds for all of the series.

Events of a connected calendar can be changed in the same way if [the calendar allows it](calendars.md#changing-events-in-a-calendar). The change is made in the calendar itself. Three things are different there:

- For an event that repeats, the pencil asks whether you want to edit the **Event** or the **Series**.
- A series can repeat in ways that Wallfacer does not offer, for example on every second Tuesday. You can change everything about it except its days.
- The text under **Description** is shown without its formatting. The formatting is lost when you change this text, and stays when you change anything else.

If the event was changed elsewhere since you opened it, Wallfacer does not write over that. It says so, and you can open the event again to see how it is now. If the calendar service does not answer in time, Wallfacer cannot know whether the change was made. Look at the schedule before you try again.

An event with a sentence in place of the pencil can only be changed in its calendar. Its automations are set here for every event.

A task and a routine are changed where they always were: choose one in the agenda to open it.

## See also

- [Calendars](calendars.md): your meetings on the schedule
- [Routines](routines.md): tasks that start again and again
- [Automation](automation.md): what else happens without you
