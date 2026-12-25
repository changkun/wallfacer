# Schedule

What is coming for the person whose computer this is, what they planned for it, and how a reminder reaches them. What a person sees is in the [guide](../guide/schedule.md). Routines and tasks that start at a date are tasks of a workspace and are described in [Automation](automation.md#routines); the console puts them into the same lists.

| Package | What it does |
|---|---|
| `internal/schedule` | A time of day with its days and zone (`Daily`), and timers that follow the clock on the wall (`Clock`) |
| `internal/calendar` | The events, the plans for them, and the time at which something has to be done (`Book`) |
| `internal/notice` | Brings a message to the person, over the console or over the system (`Crier`) |
| `internal/edge/schedule.go` | The routes, and what connects the two |

Only the server for one person has a schedule. A calendar belongs to a person and not to a workspace, so its routes have [no workspace in their address](api-and-transport.md#the-address-of-a-workspace).

## Events and Plans

An `Event` takes place once. A series is read as one event for each occurrence, with the same `uid` and an `occurrence` that names it. The occurrence is the time at which the series has it, and stays the same when only this one is moved.

A `Plan` says what should happen at an event. It names the event by calendar and `uid` and is kept apart from it, so that events of other sources can have one, and so that a moved event keeps it. A plan with an `occurrence` is for that one alone and counts in place of the plan for the series. A new plan for the series removes those for single occurrences, because it says "every time". An event without a plan has nothing happen.

Two files in `~/.wallfacer/calendars/` keep them:

| File | What it has |
|---|---|
| `own.json` | The events that the person made here. A series has its days, its time zone, and the occurrences that were taken out |
| `plans.json` | The plans, and what was done already |

A file that cannot be read is an error each time and is never taken for an empty one, because the next change would write over it.

What is planned for a workspace goes when that workspace is deleted. The plan of an event that no longer exists goes after 30 days, so that a calendar that cannot be reached for a while loses none.

## Doing What Was Planned

`Book.Follow` is one loop for the whole server. It takes the next step of all plans, waits until its time or until something changes, and calls back.

- **A step is noted before it is done.** After a crash in between it is lost, and not done twice.
- **What was done names the start of the event.** An event that is moved is reminded of again.
- **A step has a time after which it is of no use.** A reminder has none any more five minutes after its event has begun, or when it is over in the case of whole days. Until then it is made up for after a break.
- **The callback must not wait**, because everything that comes next waits for it.

## Bringing a Message to the Person

`Crier.Say` gives a notice to every page that listens. A page says with `?shows=true` that the browser lets it show notifications. When none does, the system shows the notice: `osascript` on macOS and `notify-send` on Linux. Windows has no such command. A notice that nothing could show waits for the next page, for up to an hour.

The texts of an event were written by others. They are therefore arguments of the command and no part of a script, and Linux gets them with the markup escaped.

Besides the reminders, the boards give it what [needs the person](automation.md#telling-the-person). Such a notice names its workspace, and a page opens that one before it follows the path.

Each tab gets the notice, and one that shows the path of the notice already says nothing. They give the browser the same `tag`, so it shows one notification.
