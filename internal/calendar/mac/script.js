// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Reads the calendars of a Mac from EventKit, for mac.go. osascript runs it with the
// name of a command and its arguments, and prints what run returns.
//
// Objective-C answers with objects of its own, where a missing value is an object too,
// and a name that a version of macOS does not have is an error. So each value is read
// on its own, and one that cannot be read is empty.

ObjC.import('Foundation')
ObjC.import('EventKit')
ObjC.import('AppKit')

const EVENTS = 0 // EKEntityTypeEvent
const MOST = 10000 // events of one answer

function run(argv) {
  const commands = { state: () => ({ state: state() }), ask: ask, calendars: calendars, events: events }
  return JSON.stringify(commands[argv[0]](...argv.slice(1)))
}

// state says what macOS allows the program that started this one. Reading it causes no
// question.
function state() {
  const names = ['not_asked', 'refused', 'refused', 'full', 'write_only']
  return names[Number($.EKEventStore.authorizationStatusForEntityType(EVENTS))] || 'refused'
}

// ask has macOS ask the person, and waits: the question can disappear with this program,
// which is not always told of the answer. Whoever started it ends it. The time is for
// when they are gone.
function ask() {
  const store = $.EKEventStore.alloc.init
  const done = () => {}
  if (store.respondsToSelector('requestFullAccessToEventsWithCompletion:')) {
    store.requestFullAccessToEventsWithCompletion(done)
  } else {
    store.requestAccessToEntityTypeCompletion(EVENTS, done) // before macOS 14
  }
  for (const end = Date.now() + 180000; Date.now() < end; ) {
    $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(1))
  }
  return { state: state() }
}

// Without the permission EventKit answers with nothing in place of an error, so the
// state is in every answer.
function calendars() {
  if (state() !== 'full') return { state: state() }
  const store = $.EKEventStore.alloc.init
  return {
    state: 'full',
    calendars: list(() => store.calendarsForEntityType(EVENTS)).map((c) => ({
      id: text(() => c.calendarIdentifier),
      account: text(() => c.source.title),
      name: text(() => c.title),
      color: color(() => c.color),
      writable: yes(() => c.allowsContentModifications),
    })),
  }
}

// events takes the two times in seconds since 1970.
function events(from, to) {
  if (state() !== 'full') return { state: state() }
  const store = $.EKEventStore.alloc.init
  const [start, end] = [from, to].map((at) => $.NSDate.dateWithTimeIntervalSince1970(Number(at)))
  const period = store.predicateForEventsWithStartDateEndDateCalendars(start, end, $())
  const found = list(() => store.eventsMatchingPredicate(period))
  return { state: 'full', events: found.filter((e) => number(() => e.status) !== 3).map(event) } // 3 is cancelled
}

function event(e) {
  const allDay = yes(() => e.allDay)
  const at = (get, less = 0) => {
    const seconds = number(() => get().timeIntervalSince1970) - less
    return allDay ? { day: day(seconds) } : { seconds: seconds }
  }
  const repeats = yes(() => e.hasRecurrenceRules) || yes(() => e.isDetached)
  return {
    calendar: text(() => e.calendar.calendarIdentifier),
    uid: text(() => e.calendarItemExternalIdentifier),
    occurrence: repeats ? at(() => e.occurrenceDate) : null,
    all_day: allDay,
    start: at(() => e.startDate),
    // A whole day ends a second before midnight, or at midnight.
    end: at(() => e.endDate, allDay ? 1 : 0),
    title: text(() => e.title),
    place: text(() => e.location),
    text: text(() => e.notes),
    link: text(() => e.URL.absoluteString),
    host: person(() => e.organizer),
    people: list(() => e.attendees).filter((p) => ![2, 3].includes(number(() => p.participantType))).map((p) => person(() => p)), // 2 and 3 are rooms and things
  }
}

function person(get) {
  return {
    name: text(() => get().name),
    address: text(() => get().URL.absoluteString),
    answer: { 2: 'accepted', 3: 'declined', 4: 'tentative' }[number(() => get().participantStatus)] || '',
    me: yes(() => get().isCurrentUser),
  }
}

function text(get) {
  try {
    const value = ObjC.unwrap(get())
    return typeof value === 'string' ? value : ''
  } catch (_) {
    return ''
  }
}

function number(get) {
  try {
    return Number(ObjC.unwrap(get())) || 0
  } catch (_) {
    return 0
  }
}

function yes(get) {
  return number(get) !== 0
}

function list(get) {
  const all = []
  try {
    const array = get()
    const count = Math.min(Number(array.count) || 0, MOST)
    for (let i = 0; i < count; i++) all.push(array.objectAtIndex(i))
  } catch (_) {
    // It is nil, which has no count.
  }
  return all
}

// day returns the date here, as in 2026-12-25.
function day(seconds) {
  const d = new Date(seconds * 1000)
  return [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n) => String(n).padStart(2, '0')).join('-')
}

function color(get) {
  try {
    const c = get().colorUsingColorSpace($.NSColorSpace.sRGBColorSpace)
    const parts = [c.redComponent, c.greenComponent, c.blueComponent]
    return '#' + parts.map((n) => Math.round(Number(n) * 255).toString(16).padStart(2, '0')).join('')
  } catch (_) {
    return ''
  }
}
