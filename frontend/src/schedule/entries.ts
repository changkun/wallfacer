// What is on the schedule: the events of the calendars, the next run of each
// routine and the tasks that start later, on the days on which they take place.
import type { Calendar, PlannedEvent, Schedule, Task } from '../api/types';
import { addDays, dayNamedBy, startOfDay } from '../lib/days';
import { date, dayName, instant, time } from '../lib/format';
import { hueOf } from '../lib/hue';
import { taskName } from '../task/dependencies';

export interface Entry {
  key: string;
  title: string;
  start: number;
  /** The same as the start for what has no length. */
  end: number;
  /** Of whole days. The end is the midnight after the last one. */
  allDay: boolean;
  /** The color of its calendar. */
  color?: string;
  event?: PlannedEvent;
  /** The routine that runs then, or the task that starts then. */
  task?: Task;
}

/** The calendar of what the person puts down here. */
export const OWN = 'own';

const HOUR = 3_600_000;

/** The color of a calendar: its own, or one by its name where the source gives none. */
export const colorOf = (calendar: Calendar) => calendar.color || (calendar.id === OWN ? 'var(--hue-1)' : hueOf(calendar.name));

/** What an event is called when its calendar does not say. */
export const eventTitle = (event: Pick<PlannedEvent, 'title'>) => event.title || 'Busy';

/** "Today, Dec 25, 14:00 to 15:00", "Today, Dec 25, all day" */
export function eventWhen({ start, end, all_day }: Pick<PlannedEvent, 'start' | 'end' | 'all_day'>, now: number): string {
  const day = (ms: number) => `${dayName(ms, now)}, ${date(ms, now)}`;
  if (all_day) {
    const [first, last] = [dayNamedBy(start), addDays(dayNamedBy(end), -1)];
    return last > first ? `${day(first)} to ${date(last, now)}` : `${day(first)}, all day`;
  }
  const from = `${day(instant(start))}, ${time(start)}`;
  if (instant(end) === instant(start)) return from;
  return date(start) === date(end) ? `${from} to ${time(end)}` : `${from} to ${date(end, now)}, ${time(end)}`;
}

/** One event of a series is told apart by its time. */
export const eventKey = (event: Pick<PlannedEvent, 'calendar' | 'uid' | 'start'>) => [event.calendar, event.uid, instant(event.start)].join('/');

export function eventEntries({ calendars, events }: Pick<Schedule, 'calendars' | 'events'>): Entry[] {
  const colors = new Map(calendars.map((c) => [c.id, colorOf(c)]));
  return events.map((event) => ({
    key: eventKey(event), title: eventTitle(event), color: colors.get(event.calendar), event, allDay: !!event.all_day,
    // The server may be in another time zone, and a day is the same day here.
    start: event.all_day ? dayNamedBy(event.start) : instant(event.start),
    end: event.all_day ? dayNamedBy(event.end) : instant(event.end),
  }));
}

export function taskEntries(tasks: Task[]): Entry[] {
  return tasks.flatMap((task) => {
    const at = instant(task.kind === 'routine' ? (task.routine_enabled ? task.routine_next_run : null) : task.status === 'backlog' ? task.scheduled_at : null);
    return Number.isNaN(at) ? [] : [{ key: task.id, title: taskName(task), start: at, end: at, allDay: false, task }];
  });
}

/** Those of a day, whole days first and then in the order in which they begin. */
export function onDay(entries: Entry[], day: number): Entry[] {
  const next = startOfDay(addDays(day, 1));
  return entries
    .filter((e) => e.start < next && (e.end > day || e.start >= day))
    .sort((a, b) => Number(coversDay(b, day)) - Number(coversDay(a, day)) || a.start - b.start || b.end - a.end || a.title.localeCompare(b.title));
}

/** Whether an entry takes the whole of a day, so that no time says anything. */
export const coversDay = (e: Entry, day: number) => e.allDay || (e.start <= day && e.end >= startOfDay(addDays(day, 1)));

export interface Placed {
  entry: Entry;
  /** Hours since midnight, by the clock. */
  from: number;
  to: number;
  /** Which of so many columns, for what takes place at the same time. */
  column: number;
  columns: number;
}

/** What has no length and what is short are drawn as long as this, in hours. */
const SHORTEST = 0.45;

const clock = (ms: number) => { const at = new Date(ms); return at.getHours() + at.getMinutes() / 60; };

/** Puts the entries of a day beside each other where they overlap. */
export function placed(entries: Entry[], day: number): Placed[] {
  const next = startOfDay(addDays(day, 1));
  const all: Placed[] = entries.map((entry) => {
    const from = entry.start <= day ? 0 : clock(entry.start);
    const to = entry.end >= next ? 24 : entry.end <= entry.start ? from : clock(entry.end);
    return { entry, from: Math.min(from, 24 - SHORTEST), to: Math.min(24, Math.max(to, from + SHORTEST)), column: 0, columns: 1 };
  }).sort((a, b) => a.from - b.from || b.to - a.to);

  let group: Placed[] = [];
  let until = 0;
  const close = () => {
    const columns = Math.max(0, ...group.map((p) => p.column)) + 1;
    for (const p of group) p.columns = columns;
    group = [];
  };
  for (const p of all) {
    if (p.from >= until) close();
    const taken = new Set(group.filter((other) => other.to > p.from).map((other) => other.column));
    while (taken.has(p.column)) p.column++;
    group.push(p);
    until = Math.max(until, p.to);
  }
  close();
  return all;
}

/** Whether its call is worth a button now: from ten minutes before it begins until it ends. */
export const callIsOn = (e: Entry, now: number) => !!e.event?.call && e.start - now < HOUR / 6 && e.end > now;
