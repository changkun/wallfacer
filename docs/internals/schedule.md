# Schedule

What is coming for the person whose computer this is, what they planned for it, and how a reminder reaches them. What a person sees is in the [guide](../guide/schedule.md). Routines and tasks that start at a date are tasks of a workspace and are described in [Automation](automation.md#routines); the console puts them into the same lists. `GET …/routines/runs` has the runs between two times, computed by the same code that starts them (`routineTimes`), with one run a day of a routine that runs more often.

| Package | What it does |
|---|---|
| `internal/schedule` | A time of day with its days and zone (`Daily`), and timers that follow the clock on the wall (`Clock`) |
| `internal/calendar` | The events, the plans for them, and the time at which something has to be done (`Book`) |
| `internal/calendar/ical` | Reads a calendar file and the address that has it, and computes the repetitions |
| `internal/calendar/mac` | Reads and changes the calendars of a Mac through a script for `osascript` |
| `internal/calendar/google` | Signs in to a Google account, reads its calendars and changes their events; `googletest` is a Google for tests |
| `internal/notice` | Brings a message to the person, over the console or over the system (`Crier`) |
| `internal/edge/schedule.go` | The routes of the schedule, and what connects `Book` and `Crier` |
| `internal/edge/day.go` | Tells the person of their day |
| `internal/edge/events.go` | The routes for one event, wherever it is kept |
| `internal/edge/calendars.go` | The routes with which a person connects calendars |

Only the server for one person has a schedule. A calendar belongs to a person and not to a workspace, so its routes have [no workspace in their address](api-and-transport.md#the-address-of-a-workspace).

## Events and Plans

An `Event` takes place once. A series is read as one event for each occurrence, with the same `uid` and an `occurrence` that names it. The occurrence is the time at which the series has it, and stays the same when only this one is moved. A series that was made here takes place at most once a day, so there the day is name enough (`sameOccurrence`): what was planned for one day, its note, and that it was taken out hold also when the series moves to another hour.

A `Plan` says what should happen at an event. It names the event by calendar and `uid` and is kept apart from it, so that events of other sources can have one, and so that a moved event keeps it. A plan with an `occurrence` is for that one alone and counts in place of the plan for the series. A new plan for the series removes those for single occurrences, because it says "every time". An event without a plan has nothing happen.

Two files in `~/.wallfacer/calendars/` keep them:

| File | What it has |
|---|---|
| `own.json` | The events that the person made here. A series has its days, its time zone, and the occurrences that were taken out |
| `plans.json` | The plans, what was done already, and when the person was told of their day last |

A file that cannot be read is an error each time and is never taken for an empty one, because the next change would write over it.

What is planned for a workspace goes when that workspace is deleted. The plan of an event that no longer exists goes after 30 days. One for the series of a connected calendar stays for 400 days, because the next of a yearly series is further ahead than what is read. While a calendar is hidden or cannot be read, its plans stay.

## Connected Calendars

`Accounts` has the calendars that the person connected. `Book.Read` merges their events with those made here and names the accounts that could not be read, so the rest of the program knows one kind of event. Both tell of a change over the same hub.

A connected account is a `Source`, which lists its calendars and reads the events of one. `Access` says for each kind how to open a source from its secret and, where a person has to allow it, how to ask them. An account is stored after it was read once, so a wrong address is refused while the person looks at it. Connecting an account that has ended keeps its ID, its name and the hidden calendars, and with them the plans.

- **`Read` never waits for a network.** It answers from what was read last. `Run` reads again every 5 minutes while a page waits for changes or something is planned for a connected event within a day, and every hour otherwise. After a failure the time doubles, up to an hour.
- **Read are 1 day back and 60 days ahead**, of the calendars that are not hidden.
- **An event in two calendars is there once**, known by UID and start. The one that can be written wins, then the one that says more. Cancelled events are left out, and declined ones where the calendar says which of the people it belongs to.
- **A whole day is a date.** It begins at midnight where the person is, but the occurrence that names it is midnight UTC, so a plan is found again in another zone.

| File in `~/.wallfacer/calendars/` | What it has |
|---|---|
| `accounts.json` | The accounts with their names and hidden calendars, and no secret |
| `read-<id>.json` | What was read from one last. A damaged one is read again from its source |

The secret of an account is `calendar-<id>` in `envconfig.Secret`, and the app at Google `calendar-google-app`.

### Writing into a Calendar

A `Writer` is a `Source` that can also load, add, change and remove an event. The Mac and Google have one, and an address has none. An `Entry` is what the person writes down, for events of their own and for those of a calendar.

Whether an event can be changed is a question about the event, so the event answers it: `id` is what its `Writer` finds it by, and is absent when it cannot be changed here. `fixed` says why, when its calendar could be written to. An event with other people in it is fixed, because a change of it has to be sent to them. No request to Google has it send mails (`sendUpdates=none`).

- **Load, then change.** The console loads an event before it shows the form or asks whether to delete it, and sends back the `version` that it got: the `etag` of Google, or the date of the last change in EventKit. An event in another state is answered with `event_changed` (409). The source looks once more itself, and Google compares the `etag` with `If-Match` when it writes.
- **Only a difference is written** (`Entry.Since`). The console has the text without its markup, and a series with a rule that `Daily` cannot say has only `other_repeat`. Both would be lost if everything was sent.
- **Nothing is sent twice.** A request that can have arrived without an answer ends with `ErrUnknown` and `event_unknown` (502). The console chooses the ID of a new event, so a second try by the person finds the first one at Google. EventKit chooses its IDs itself.
- **A change does not end with the request.** Whoever asked can be gone after half of it.
- **The calendar is read again before the answer**, so that `Read` has the event. After an error the whole account is read as soon as possible, and also when it was being read during the change, because that reading can bring back what was there before.
- **A plan follows its event.** A plan names its event by calendar, UID and occurrence, and a calendar can give an event another UID with a change. `Writer.Change` returns the event as it was and as it is, and `Book.Change` moves the plan with what was done for it.

One of a series alone has an ID of its own at Google. EventKit has a name only for the series, so the ID of a Mac is JSON with the `uid`, the occurrence and the start around which the script looks for it.

The right to write is asked for when somebody wants it. A Mac gives it with the right to read. At Google the calendars that the person owns are `only_read` until `POST /api/calendars/accounts/{id}/changes` has them asked again, because an app for a computer cannot add a right to a connection. `calendar.events.owned` stands beside the two scopes for reading: it covers no calendars of others. When the person takes the check mark away, the old connection stays.

### What Others Wrote

What a calendar says was written by somebody else, and it is treated so:

- **The address of a file is a secret.** It is in no log, no trace, no error and no answer; the console gets the host.
- **It must not lead into the local network.** The dialer checks the address that is really dialled, after the name was looked up and for each redirect. So no proxy is used, which would do both in its place. Only `https` is allowed, except on this computer.
- **A file and a series have limits**: 20 MiB, 30 seconds, and a number of computed times. A rule that cannot be computed within them shows its first occurrence.
- **A description becomes plain text** (`PlainText`), and only an address that `FindCall` knows by its host becomes the button **Join**: that of a call service, or of a server of one's own whose name begins with `meet.` or `jitsi.`.

### The Mac

There is no cgo, so `script.js` calls EventKit from `osascript`. The process that asks for the permission can wait for a window that nobody sees. A second one therefore looks at the state each second, and the question ends after two minutes. Reading never asks: it looks at the state first. macOS gives the permission to the program that is responsible for the process, such as Terminal.

### Google

The sign-in is that of an app for a computer: a port of `127.0.0.1` for the answer, PKCE and a state. The tokens are kept with the app that they belong to, so another app in the settings ends no connection. A connection that Google has ended says so (`invalid_grant`), and is not asked again as if it could not be reached. Removing an account revokes the grant, which ends all connections of that person with the app; connecting it again does not.

## Searching

`GET /api/schedule/search` (`Book.Search` in `internal/calendar/search.go`) finds events for the search of the console. The browser has only the days that it shows, so it cannot search by itself.

- **It reads what `Book.Read` reads**, from a year back to a year ahead. A connected calendar has only what its last reading brought, and a search does not ask the service. Hidden calendars are left out, as on the page.
- **Every word has to be** in the title, the place, or the name or address of somebody who takes part. The person whose calendar it is does not count, because they are in every event. A word with up to three letters has to begin one.
- **A series is found once**, with its next event or, when none is left, its last. What is not over comes first, in its order, then the past, latest first. There are at most 50.

## Doing What Was Planned

`Book.Follow` is one loop for the whole server. It takes the next step of all plans, waits until its time or until something changes, and calls back.

- **A step is noted before it is done.** After a crash in between it is lost, and not done twice.
- **What was done names the start of the event.** An event that is moved is reminded of again.
- **A step has a time after which it is of no use.** A reminder has none any more five minutes after its event has begun, or when it is over in the case of whole days. Until then it is made up for after a break.
- **The callback must not wait**, because everything that comes next waits for it.

`steps` in `internal/calendar/steps.go` turns a plan and an event into steps, each with its time and the time after which it is of no use:

| Action | At | Until |
|---|---|---|
| `remind` | As long before the start as was chosen | 5 minutes after the start |
| `prepare` | 20 minutes before the start | 5 minutes after the start |
| `notes` | The start | 5 minutes after the end |
| `task` | The start | 5 minutes after the end, or an hour after the start when that is later |
| `write_up` | 5 minutes after the end | 20 hours later |

At an event of whole days, "the start" is nine in the morning. `Since` of a plan is when its task was chosen: an event that had begun by then starts none.

The edge does `remind` itself. Everything else is work in the workspace of the plan, so it opens that one and hands the step to [`Board.AtEvent`](notes.md#work-that-no-request-asked-for). When a step cannot be done, the person is told so with a sentence, because nobody waits for an answer.

The task of an event gets the text of the plan and nothing of the event. Others can write into an event, and the agent of a task has tools.

## The Day

`GET /api/day` (`Handler.Day` in `internal/handler/day.go`) has what the person should look at besides their events. It asks no agent: each line is a fact with the page on which it is. It opens every workspace of the person in turn, so while somebody looks at the agenda, which asks again each minute, none of them closes. One that cannot be read is named in `unread` and does not keep the others from the answer.

What waits is found by the same function as for the [notices](automation.md#telling-the-person), among the tasks that the person may see. There a need has to last for ten minutes since the server saw it. Here it has to last as long since the task was changed, or since the first work of the line was accepted, because no watcher has to run for the answer.

The daily summary (`internal/edge/day.go`) is no plan of an event, so it is not a step of `Follow`. A loop looks every half minute at the time that the settings name, by the clock of the computer. `Book.TellDay` stores that time before the notice goes out, so it comes once also after a restart. It counts the events of today that are not over, and it says nothing on a day without anything.

## Bringing a Message to the Person

`Crier.Say` gives a notice to every page that listens. A page says with `?shows=true` that the browser lets it show notifications. When none does, `notice.System` shows the notice with `notify-send`, where the computer has that program. macOS and Windows take messages only from installed apps: one that a script shows there has the name and the icon of the program that runs the script, and a press on it opens that program. A notice that nothing could show waits for the next page, for up to an hour. `shows_notices` of `GET /api/env` says whether the computer shows them, so the settings do not promise it elsewhere.

The texts of an event were written by others. They are therefore arguments of the command and no part of a script, and the markup in them is escaped, which a desktop would read.

Besides the reminders, the boards give it what [needs the person](automation.md#telling-the-person). Such a notice names its workspace, and a page opens that one before it follows the path.

Each tab gets the notice, and the person sees it once:

- **The tab at which they look tells it alone**, or says nothing when it shows the task already. While they look at a tab, it holds a lock of the browser (`navigator.locks`), by which the others know it (`otherTabs.ts` in `frontend/src/shell/`). The browser releases the lock when the tab is gone, so none can keep the others silent.
- **While they look at none**, each tab keeps the message and shows a notification. These have the ID of the notice as their `tag`, so the browser shows one.
- **What they have seen goes everywhere.** When they come to a tab, by a press on the notification or by themselves, it closes its notifications and tells the others to take the same messages away.

A page asks whether it may show notifications when the person sets a reminder or switches something on in the settings, and with the first notice after it was opened. An answer in one tab, or in the settings of the browser, holds in all of them at once.

### Away From the Computer

`Crier.Say` also gives each notice to `notice.Away`. It sends the notice when nobody has used Wallfacer for two minutes and drops it when somebody has used it since, so a notice that was seen is not sent. Those that are due together are one message.

- **What counts as use** is a press, a movement of the pointer, a scroll or an input in the page. `useBeingHere` in the console says so with `POST /api/notices/used`, at most once a minute, and with the first use after a notice. The server cannot conclude it from other requests, because an open page asks by itself.
- **`Messenger` is all that a service has to do**: `Send` takes the notices. With `ErrNowhere` and `ErrRefused` it says that they are not to be tried again, and with `Later` when they are. After any other error they are tried again after a minute, until they are an hour old.
- **What waits is in memory.** A restart within the two minutes loses it, and the board shows the same afterwards.

[`slack.Connection`](auth-and-identity.md#slack) is the messenger.
