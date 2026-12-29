# Calendars

The meetings of your calendars can stand on the [schedule](schedule.md), beside your own events and the work of the agents, and you can be reminded of them. Wallfacer changes nothing in your calendars by itself. In some of them you can [add and change events](#changing-events-in-a-calendar) from the schedule.

Open **Settings** › **Connections** and press **Calendars**. There are three ways to connect one:

| Way | What you get | What it needs | Changing events |
|---|---|---|---|
| [Apple Calendar](#the-calendar-of-a-mac) | Everything in Apple's Calendar, which can be iCloud, Google and Exchange at once | A Mac, and your permission | Yes |
| [iCal URL](#the-address-of-a-calendar) | One calendar | The address, from the calendar service | No |
| [Google account](#a-google-account) | All calendars of the account | An app of your own at Google | In your own calendars, once you allow it |

On a Mac the first one is the easiest. Elsewhere the address is less work than the Google account.

## The calendar of a Mac

Press **Connect** beside **Apple Calendar**. macOS asks in a window of its own whether the calendars may be read. Allow full access: macOS has no permission that is only for reading. Wallfacer changes an event only when you do so on the schedule.

macOS names the program in which Wallfacer was started, for example Terminal, and gives the permission to that program. If you start Wallfacer in another one later, macOS can ask again.

| What the page says | What to do |
|---|---|
| macOS denied access, or only allows adding events | Open System Settings, Privacy & Security, Calendars, allow full access for the program, and connect again. macOS does not ask a second time by itself. |
| The request timed out | The question was open for two minutes, or macOS did not show it. Connect again and look for the window behind the others. If there is none, start Wallfacer in Terminal, or use the address of the calendar. |

## The address of a calendar

Most calendar services can give out a calendar as an address in the iCalendar format. Copy it, paste it into **iCal URL** and press **Connect**.

| Service | Where the address is |
|---|---|
| Google Calendar | On the web: Settings, the name of the calendar on the left, **Integrate calendar**, **Secret address in iCal format** |
| iCloud | On icloud.com: the info button of the calendar, switch on **Public Calendar**, and copy the link |
| Outlook | On the web: Settings, Calendar, **Shared calendars**. Publish the calendar with all details and copy the **ICS** link |
| Nextcloud | Add a **Share link** in the share menu of the calendar, open that page and copy its subscription link |

If the address is missing in an account of a company or a school, its administrator may not allow it.

**Whoever knows the address can read the calendar.** Wallfacer keeps it where your [API keys](configuration.md#key-storage) are and shows only the name of the service. If it became known to others, have the service make a new one, and connect that.

The address has to begin with `https://` or `webcal://`. A calendar on a server in your own network cannot be read, except one on this computer.

## A Google account

Wallfacer has no app of its own at Google yet, so this way needs one of yours. It takes some minutes:

1. Open the [Google Cloud console](https://console.cloud.google.com/) and create a project.
2. Switch on the **Google Calendar API** for it.
3. Open **Google Auth platform**, enter a name for the app, and choose **External** as its audience if Google asks. Under **Audience**, add your own address to the **Test users**.
4. Under **Data Access**, press **Add or remove scopes** and add the rights that the app may ask for: `calendar.calendarlist.readonly` and `calendar.events.readonly` for reading, and `calendar.events.owned` if you also want to change events.
5. Under **Clients**, create a client of the type **Desktop app**.
6. Enter its client ID and its client secret in Wallfacer under **Own app**, and press **Save**.
7. Press **Connect** beside **Google**, which is there from then on, then **Open**, and check both rights that Google asks for. Use a browser on the computer on which Wallfacer runs.

**While the app is in testing, Google ends each connection after 7 days**, and you have to connect again. Publish the app under **Audience** to keep the connections. Google then warns that it has not checked the app. It is your own, so you can go on.

## Changing events in a calendar

You can put new events into your calendars from the schedule, and change or delete those that are there. See [Schedule](schedule.md#changing-and-deleting) for how it is done.

- **On a Mac** this works in every calendar that Apple's Calendar lets you change.
- **With a Google account** Wallfacer can only read at first. Choose **Allow changes…** in the menu of the account, open Google and check all rights there. Google asks for the ones for reading again, because the new connection takes the place of the old one. If you say no, the calendars are read as before. An app that you made before this was possible needs the right `calendar.events.owned` under **Data Access** first.
- **An address** only gives out a calendar. Nothing can be changed through it.

Some events cannot be changed here, and say why:

- Events with other people in them, whether you invited them or they invited you. A change would have to be sent to them, which is what your calendar program is for.
- Birthdays, times out of office and other special kinds of events at Google.
- At Google, events in calendars that belong to somebody else, even if you may change them there.

## Choosing what you see

An account with several calendars has a switch for each. A calendar that is off is not read and not shown. The menu beside the account syncs, renames or removes it. Removing it deletes what was read from this computer; in the calendar itself nothing changes. When a Google account is removed, Wallfacer also gives back its rights at Google.

Not shown are events that were cancelled and events that you declined. An event that is in two calendars is shown once.

## How current it is

Calendars are read every five minutes while the schedule is open or something is planned for one of their events within a day, and once an hour otherwise. **Sync** in the menu of an account reads them at once. A calendar that you change on the schedule is read again right away. Wallfacer knows the events from yesterday until 60 days ahead.

When a calendar cannot be read, the schedule and the settings say why, and the events that were read last stay. Apple Calendar then has a button **Reconnect**; an account at Google is connected once more.

## See also

- [Schedule](schedule.md): what you can do with an event
- [Configuration](configuration.md): the other settings
