---
title: "Schedule: What Is Coming, and What Happens Then"
status: complete
depends_on: []
affects:
  - internal/schedule/
  - internal/calendar/
  - internal/handler/
  - internal/edge/
  - internal/store/
  - frontend/src/schedule/
  - frontend/src/routines/
  - frontend/src/settings/
  - docs/guide/schedule.md
  - docs/guide/calendars.md
  - docs/internals/schedule.md
effort: xlarge
created: 2026-12-25
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Schedule: What Is Coming, and What Happens Then

One page for everything that has a time: the events of the person's calendars, what they
note down themselves, routines, and tasks that start later. For each of them a person can
say what wallfacer should do.

Part of [Before the Prompt](../before-the-prompt.md), which has the levels of autonomy and
the rules for what agents see.

## Problem

- **Routines know no time.** "Every day" means 24 hours after the last run, so a check for
  the morning drifts through the day, and there are no weekdays.
- **A timer stands still while the computer sleeps.** Go's timers do not count that time on
  macOS and Linux. A run that is due at 9:00 comes hours late on a laptop that was closed
  at night. For a reminder of a meeting that is useless.
- **Three lists.** Routines have a page, tasks with a start time are on the board, and
  meetings are in another program.

## The page

**Schedule** takes the place of Routines in the navigation. It has two tabs, **Calendar** and
**Routines**. The calendar has two views, which a choice of two at the right of the bar changes. They
are the same events seen in two ways, so they are no tabs. The page opens with the view that was
chosen last, and its address names it (`?view=week`):

- **List**, the usual one: a list of days, today first, with a line at the present time.
- **Week**: the days as columns with hours, all in sight without scrolling to the side. A phone
  has the seven days in one line and one of them below in its whole width.

| Entry | Comes from | Looks like in the week |
|---|---|---|
| Event | A calendar, or made here | A grey ground, with a dot in the color of its calendar |
| Run of a routine | The next one of each routine. One that runs more often than once a day has one line for the day | Its icon at the edge of its day |
| Task that starts later | A task in the backlog with a start time | Its icon at the edge of its day |

A run and a start have no length. As blocks of half an hour they took a column each, and an
event beside three of them had a quarter of its width and no name that could be read.

A press opens an entry beside its place, and on a phone at the foot of the window: first when and
where it is, then the buttons to join the call and to open the note, then people and text, and at the
end what is done before, at and after it, each as an act ("Write brief", "Create note", "Write
summary") with its time beside it, and the reminder. **Start task** is the last of them, because it
needs words: its field comes below it, as the last thing in the card, and what is above stays where
it is. The dialog for a new event has the same order. The calendar is named where there is more than
one. The routines have a tab of their own, because one that runs each hour is managed and not looked
up in a day.

The calendars are those of the person and the same in each workspace. Routines and tasks
are those of the open workspace. An event for which something was planned in another
workspace says so.

### New entry

One dialog: a title, a time, and one line of options as in the window of a new task, of which
**Automation**, what should happen, is the first. What is made depends on
the type and on how often, so that nothing exists twice:

| What should happen | Is |
|---|---|
| Remind me | An event of its own |
| Do a task, once | A task with a start time, as today |
| Do a task, again and again | A routine |

## When something repeats

A routine has an interval, as today, **or** a time of day:

```go
// A Daily is a time of day, on every day or on some days of the week.
type Daily struct {
	At   string         // "09:00"
	Days []time.Weekday // empty for every day
	Zone string         // of the person who chose the time, as in "Europe/Berlin"
}
```

- The zone is stored, so a run at 9:00 stays at 9:00 when the clock changes and when the
  computer travels. A time that does not exist on the day when the clock is put forward
  is taken as the moment at which it is. One that exists twice counts once, the first time.
- **What was missed is made up for once, while it is nearer than the next one.** A daily
  run of 9:00 is made up for until 21:00, and one of each Monday until Thursday evening.
  After that the next one comes soon enough. A routine with an interval keeps its rule.
- Rules like "the second Tuesday" exist in calendars, where they are read. They cannot be
  set here until somebody needs one.

**Timers follow the clock on the wall.** A timer waits for at most 30 seconds in one go
and then looks at the clock again. So nothing is later than that after the computer woke
up.

## Calendars

```go
// A Source is a calendar account or a file that events are read from.
type Source interface {
	Calendars(ctx context.Context) ([]Calendar, error)
	Events(ctx context.Context, calendar string, from, to time.Time) ([]Event, error)
}
```

| Source | Needs | Reads | For |
|---|---|---|---|
| **An address** (iCalendar) | Nothing but the address | Yes, and never writes | Every service that has one: Google's "secret address", iCloud, Outlook, Nextcloud |
| **The calendar of the Mac** | A permission that macOS asks for | Yes, and writes | Everything that is in Apple's Calendar, which can be iCloud, Google and Exchange at once |
| **Google** | An app of Google, and a sign-in | Yes, and writes when the person has allowed that | Computers that are no Mac |

On a Mac the second one is offered first: it needs no app and has all accounts already.

- **Asked every 5 minutes** while a page is open or something is planned for an event of the
  next 24 hours, at once when a person presses Read now, and once an hour otherwise. An
  address is asked with `If-None-Match`.
- **What was read last stays**, with the time of it, when a source cannot be reached. A
  calendar that fails is named with the reason and the others are shown.
- **Kept**: 1 day back and 60 days ahead. Wallfacer is no archive of calendars.
- **The same event in two sources is shown once.** Its UID and its start are the same.
- An event that the person declined is not shown, where the calendar says who of the people
  they are. One that was cancelled is not either, and what was planned for it does not
  happen.

### The address

The files are read by a parser of our own, and `rrule-go` computes the repetitions. The
rules that matter: `RRULE`, `RDATE`, `EXDATE`, a single changed occurrence
(`RECURRENCE-ID`), whole days, and time zones by name or as the file describes them.
Outlook names zones in a way of its own, for which there is a table. The description in the
file counts only when a name is unknown, because services often write no more than the part
of the rules that is valid now.

An address is a secret. It is stored like a token and is in no log; the console shows only
its host. It has to be `https`, except on this computer, and it must not lead to an
address of the local network, neither by itself nor by a redirect. That is checked where it
is dialled, so a proxy is not used, and a server in the network at home cannot be read.

### The calendar of the Mac

EventKit is Apple's interface to it. Wallfacer has no cgo, so it calls EventKit from a
script with `osascript`, which macOS brings. The permission is asked for the program in
which wallfacer runs, for example Terminal, and that is what macOS shows. When it was
refused, the page says where to change it (System Settings, Privacy & Security, Calendars)
and does not ask again by itself.

Since macOS 14 there is a permission to write only and one for everything, and none to
read only. The page says before the question that macOS has no smaller permission, and that
wallfacer changes only what the person changes.

### Google

An app for a computer, with the answer on a port of this computer
(`http://127.0.0.1:<port>`) and PKCE. Wallfacer asks for `calendar.calendarlist.readonly`
and `calendar.events.readonly`, and for `calendar.events.owned` besides only when a person
first wants to [write](#writing).

The app is the open point, as with GitHub: a public one for all users has to be registered
and checked by Google. Until then a person registers their own and enters its ID and
secret. While Google calls such an app "Testing", **it ends each connection after 7 days**.
The page says so and how to avoid it. Whoever does not want any of this uses the address.

## Writing

A calendar program keeps the events of a person and invites others. Wallfacer writes only
what belongs to the person alone, so that putting something on the schedule reaches the
calendar in which they look anyway.

- **New entry has a choice "Calendar"**, with wallfacer's own as the first and usual one.
  It lists only calendars that can be written to, remembers the last choice in the
  browser, and is not there while the own one is the only one.
- **An event can be changed and deleted, one of a series alone or all of it**: title, time,
  whole days, place, text, and how often as far as the form has it. A series with another
  rule, such as every second Tuesday, keeps its rule and its day; the rest of it can be
  changed.
- **Only events that the person organizes and that invite nobody.** Changing one with other
  people would send them mails, which is the business of a calendar program. Such an event
  says so in one sentence and has a link to its page where the source gives one. The kinds
  of event that only Google has, such as a birthday or a time out of office, are treated
  the same way. No request to Google sends mails (`sendUpdates=none`).
- **An event is loaded before it is changed or deleted**, so the person decides about what
  is there now and not about what was read some minutes ago. What was changed after that is
  not written over: Google compares the `etag` (`If-Match`), and the script for the Mac the
  date of the last change. The person is told, and the calendar is read again.
- **Only what was changed is written.** The text of an event is shown without its markup,
  which would be lost with each change of the time otherwise.
- **The event is on the schedule at once.** Its calendar is read again before the request is
  answered, and what is planned belongs to the UID that the service gave. When a change gives
  the event another UID, the plan follows it. One that is further ahead than the 60 days that
  are read is in the calendar only, and the form says so.

```go
// A Writer is a Source whose events can be changed.
type Writer interface {
	Source
	Load(ctx context.Context, calendar, id string, series bool) (Entry, error)
	Add(ctx context.Context, calendar string, e Entry) (Entry, error)
	Change(ctx context.Context, calendar string, e Entry) (before, after Entry, err error)
	Remove(ctx context.Context, calendar, id, version string) error
}
```

An address has none. An `Entry` is what a person writes down, for events made here and for
those of a calendar.

### When it is not known whether it worked

A request that was sent and not answered can have changed the calendar. It is not sent again
by itself, and the person is told that it is not known. Trying again is safe at Google: the
console chooses the ID of a new event, so a second try finds the first one, and a change is
compared with the `etag`. EventKit lets nobody choose an ID. There a second try can make a
second event, which is why the sentence says to look first.

### The right to write

It is asked for when somebody first wants it, and not when they connect a calendar.

| Source | What it takes |
|---|---|
| The calendar of the Mac | Nothing. Full access includes it |
| Google | A new connection, since an app for a computer cannot add a right to an old one |

A Google account without it says "Only read" and offers "Allow changes…". The connection
that it has goes on when the person says no.

`calendar.events.owned` is for the calendars that the person owns, and is all that it takes
to write into them, the primary one included. It comes **beside** the two for reading and
does not take their place, because the calendars of others that the person sees would be
gone. A calendar that somebody shares with the right to change it is only read:
`calendar.events` would cover it, and with it all calendars of everybody who shares one.

## What should happen

Set for one event or for the whole series, in the open workspace:

| When | Choice | Level |
|---|---|---|
| Before | **Remind me** 5, 10, 30 or 60 minutes before | Remind |
| Before | **Write a brief before it**, begun 20 minutes before so that it can be read in time | Prepare |
| Then | **Open a note when it begins**, with the title and the people. It can be recorded | |
| After | **Write the note up afterwards**, from what was typed and said, 5 minutes after the end | Propose |
| Then | **Start a task when it begins**, with this prompt and nothing from the event | Do |

All of it belongs to a `Plan`. It is kept with the calendars, names the calendar, the UID
and, for a single one, the occurrence, and names the workspace for which it was made. An
event that moves keeps its plan, because the UID stays. A plan whose event is gone is
removed after 30 days, and one of a workspace that is deleted with it. A plan for a series
of a connected calendar stays for 400 days, because the next of a yearly one is not among
the 60 days that are read.

What was done is kept too, so a restart neither repeats nor forgets it. A reminder that
comes too late is left out: it is of no use once the event has begun more than five minutes
ago.

**The brief** is a page of text at most: what it is about, what was decided last time, what
was promised and what became of it, what has landed since, and what is open. Wallfacer
collects that from the notes of the series and its people, from the tasks that came from
them, and from what has landed. The agent only writes it. It is a tab of the note, can be
asked for there at any time, and stays apart from what the person types.

A task that is planned starts without the switch "Implement", as every task with a date does:
a person has chosen the moment already. It starts late when there is no room, until the event
is over or for an hour.

## Being reminded

A browser shows a notification while a page of the console is open. When none is open, the
edge asks the system, with `notify-send` on Linux. macOS and Windows take messages only from
installed apps, and one of `osascript` came in the name of Script Editor. There the reminder
waits for the next page.

With it, other things can be told to a person who is not looking, which was missing in
[Shipping](../shipping.md): a task waits for them, work cannot land, `main` fails. Each is
a switch, and all but the reminders are off at first.

Built as two switches of the person, for all workspaces: work needs them (a task waits or
failed, or work cannot land), and a branch fails. A task counts only when nothing else will
move it, so somebody whose workspaces test and submit by themselves hears of the
exceptions alone. Several at once are one message.

## The day

Whoever sits down in the morning asks four things: what is on today, what waits for me, what
have we said that we would do, and what became of yesterday. The list answers the first.
The others are above it, over all workspaces, because the day of a person has only one list.
They have the glyphs and the reasons of the board. Each group is one row that opens, on every
device, so that the first event of the day is in sight; a group with a single entry is that entry.
A second column beside the list was given up: its rows had another height, and between the
two was a hole as wide as the window allowed.

| Group | What is in it |
|---|---|
| Waits for you | Tasks and landings that go no further without the person |
| To decide | Notes with a proposal that nobody has accepted or put aside; what was promised in a meeting is one |
| Landed since yesterday | Tasks whose work landed since the start of yesterday |

**No agent writes it.** Each line is a fact and leads to the page on which it is. A text
about them would cost money each morning, would have to be checked against the list, and
would say the same with more words.

**It can be told once a day**, at a time and on days of the week that the person chooses.
The notice counts, and the page has the lines. It is off at first, comes up to four hours
late after the computer was off, and stays away when there is nothing.

## Tests

- The rule: each weekday, both changes of the clock, a computer that moved to another zone,
  a missed run on the same day and on the next one.
- A clock that jumps by eight hours, as after sleep: what is due runs within half a minute.
- Files of Google, iCloud, Outlook and Nextcloud: whole days, a series with a moved, a
  removed and a cancelled occurrence, a zone that only the file describes.
- The script for the Mac runs on macOS in the checks, as far as that is possible without a
  permission.
- Google against a stand-in: a connection, a renewal, one that has ended, a page of
  results, a limit that was reached. For writing: the right that is missing, a new event
  that is sent twice, a change of something that was changed elsewhere, an answer that
  never comes.
- An address that leads to the local network is refused, also after a redirect.
- A plan survives a moved event and ends with a cancelled one.
- The day: several workspaces, one that cannot be read, tasks of somebody else, a restart
  between two mornings, a day without anything.

## Open questions

1. **A public app at Google.** Only the maintainer can register it. Until then a person
   enters their own or uses the address.
