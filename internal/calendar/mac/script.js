// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Reads the calendars of a Mac from EventKit and changes their events, for mac.go. osascript runs it with the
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
const DAY = 86400

function run(argv) {
  const commands = {
    state: () => ({ state: state() }), ask: ask, calendars: calendars, events: events,
    load: load, add: add, change: change, remove: remove,
  }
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
  const found = between($.EKEventStore.alloc.init, Number(from), Number(to))
  return { state: 'full', events: found.filter((e) => number(() => e.status) !== 3).map(event) } // 3 is cancelled
}

function between(store, from, to) {
  const period = store.predicateForEventsWithStartDateEndDateCalendars(date(from), date(to), $())
  return list(() => store.eventsMatchingPredicate(period))
}

// The commands for one event answer with the event as it is then, or with a state that
// says why there is none: gone, fixed, changed or failed. id is JSON with the uid and, for
// one of a series alone, with its occurrence and its start.

function load(calendar, id) {
  return withEvent(calendar, id, (_, e) => ({ state: 'full', event: entry(e) }))
}

function add(calendar, fields) {
  if (state() !== 'full') return { state: state() }
  const store = $.EKEventStore.alloc.init
  const e = $.EKEvent.eventWithEventStore(store)
  e.calendar = store.calendarWithIdentifier($(calendar))
  fill(e, JSON.parse(fields))
  return save(store, e, true)
}

function change(calendar, id, version, fields) {
  return withEvent(calendar, id, (store, e, all) => {
    if (versionOf(e) !== version) return { state: 'changed' }
    fill(e, JSON.parse(fields))
    return save(store, e, all)
  })
}

function remove(calendar, id, version) {
  return withEvent(calendar, id, (store, e, all) => {
    if (versionOf(e) !== version) return { state: 'changed' }
    const error = $()
    return store.removeEventSpanCommitError(e, all ? 1 : 0, true, error) ? { state: 'full' } : failed(error)
  })
}

// withEvent calls use with an event that can be changed, and with whether it stands for
// all of its series.
function withEvent(calendar, id, use) {
  if (state() !== 'full') return { state: state() }
  const store = $.EKEventStore.alloc.init
  const name = JSON.parse(id)
  const e = find(store, calendar, name)
  if (!e) return { state: 'gone' }
  if (!alone(e)) return { state: 'fixed' }
  return use(store, e, !name.occurrence)
}

// find looks for the first event of a series by its uid, and for any other one around its
// start, because EventKit finds nothing but the first by a name.
function find(store, calendar, name) {
  const isIt = (e) => {
    const uid = text(() => e.calendarItemExternalIdentifier)
    return text(() => e.calendar.calendarIdentifier) === calendar && (uid === name.uid || uid.startsWith(name.uid + '/RID='))
  }
  if (!name.occurrence) {
    return list(() => store.calendarItemsWithExternalIdentifier($(name.uid))).find((e) => isIt(e) && !yes(() => e.isDetached))
  }
  const start = seconds(name.start)
  const at = (when) => (when ? when.day || String(when.seconds) : '')
  return between(store, start - DAY, start + DAY).find((e) => isIt(e) && at(event(e).occurrence) === at(name.occurrence))
}

// alone says whether nobody but the person has a part in an event. A room is a guest too.
function alone(e) {
  const host = person(() => e.organizer)
  return list(() => e.attendees).every((p) => yes(() => p.isCurrentUser)) && (host.me || !(host.name || host.address))
}

function versionOf(e) {
  return String(Math.round(number(() => e.lastModifiedDate.timeIntervalSince1970) * 1000))
}

// save writes an event, for all of its series from its first one on.
function save(store, e, all) {
  const error = $()
  if (!store.saveEventSpanCommitError(e, all ? 1 : 0, true, error)) return failed(error)
  yes(() => e.refresh)
  return { state: 'full', event: entry(e) }
}

function failed(error) {
  return { state: 'failed', error: text(() => error.localizedDescription) }
}

// fill gives an event the values that are in fields, and leaves the others.
function fill(e, fields) {
  const orNone = (value) => (value ? $(value) : $())
  if (fields.title !== undefined) e.title = $(fields.title)
  if (fields.place !== undefined) e.location = orNone(fields.place)
  if (fields.text !== undefined) e.notes = orNone(fields.text)
  if (fields.start) {
    // First whether it is of whole days, which moves the times that it has.
    e.allDay = !!fields.all_day
    if (!fields.all_day) e.timeZone = $.NSTimeZone.timeZoneWithName($(fields.zone || zoneOf(e)))
    e.startDate = date(seconds(fields.start))
    e.endDate = date(seconds(fields.end, true))
  }
  if (fields.once) e.recurrenceRules = $()
  if (fields.rule) e.recurrenceRules = $.NSArray.arrayWithObject(ruleOf(fields.rule))
}

// zoneOf returns the name of the zone of an event. One of whole days has none.
function zoneOf(e) {
  return text(() => e.timeZone.name) || text(() => $.NSTimeZone.localTimeZone.name)
}

// ruleOf makes a rule for some days of the week, 0 being Sunday, or for every day. In
// EventKit Sunday is 1.
function ruleOf(rule) {
  const days = $.NSMutableArray.alloc.init
  for (const day of rule.days || []) days.addObject($.EKRecurrenceDayOfWeek.dayOfWeek(day + 1))
  const end = rule.until ? $.EKRecurrenceEnd.recurrenceEndWithEndDate(date(rule.until)) : $()
  const make = 'initRecurrenceWithFrequencyIntervalDaysOfTheWeekDaysOfTheMonthMonthsOfTheYearWeeksOfTheYearDaysOfTheYearSetPositionsEnd'
  return $.EKRecurrenceRule.alloc[make](rule.weekly ? 1 : 0, 1, rule.weekly ? days : $(), $(), $(), $(), $(), $(), end)
}

// readRule returns how a series repeats, with other for a rule that says more than days
// of the week and an end.
function readRule(e) {
  const rules = list(() => e.recurrenceRules)
  if (!rules.length) return null
  const r = rules[0]
  const days = list(() => r.daysOfTheWeek)
  const more = ['daysOfTheMonth', 'monthsOfTheYear', 'weeksOfTheYear', 'daysOfTheYear', 'setPositions']
  const often = number(() => r.frequency)
  const plain = rules.length === 1 && often <= 1 && number(() => r.interval) === 1 && !number(() => r.recurrenceEnd.occurrenceCount) &&
    days.every((d) => number(() => d.weekNumber) === 0) && more.every((name) => !list(() => r[name]).length)
  return {
    other: !plain, weekly: often === 1, days: days.map((d) => number(() => d.dayOfTheWeek) - 1),
    until: number(() => r.recurrenceEnd.endDate.timeIntervalSince1970),
  }
}

function entry(e) {
  return Object.assign(event(e), { version: versionOf(e), zone: zoneOf(e), rule: readRule(e) })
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
    alone: alone(e),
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

const date = (seconds) => $.NSDate.dateWithTimeIntervalSince1970(seconds)

// seconds reads a day or a time, as event writes them. A day is its first second, or its
// last one.
function seconds(when, last) {
  if (!when.day) return when.seconds
  const [year, month, day] = when.day.split('-').map(Number)
  return new Date(year, month - 1, day, ...(last ? [23, 59, 59] : [0, 0, 0])).getTime() / 1000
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
