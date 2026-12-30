// What is on the schedule: the events of the calendars, the runs of the routines
// and the tasks that start later, on the days on which they take place.
import type { Calendar, PlannedEvent, RoutineRun, Schedule, Task } from '../api/types';
import { t } from '../i18n';
import { addDays, dayNamedBy, startOfDay } from '../lib/days';
import { date, dayName, instant, time, times } from '../lib/format';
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
export const eventTitle = (event: Pick<PlannedEvent, 'title'>) => event.title || t('Busy');

/** "Today, Dec 25, 14:00 to 15:00", "Today, Dec 25, all day" */
export function eventWhen({ start, end, all_day }: Pick<PlannedEvent, 'start' | 'end' | 'all_day'>, now: number): string {
  const day = (ms: number) => t('{0}, {1}', dayName(ms, now), date(ms, now));
  if (all_day) {
    const [first, last] = [dayNamedBy(start), addDays(dayNamedBy(end), -1)];
    return last > first ? t('{0} to {1}', day(first), date(last, now)) : t('{0}, all day', day(first));
  }
  const from = day(instant(start));
  if (date(start) === date(end)) return t('{0}, {1}', from, times(instant(start), instant(end)));
  return t('{0} to {1}', t('{0}, {1}', from, time(start)), t('{0}, {1}', date(end, now), time(end)));
}

/** One event of a series is told apart by its time. */
export const eventKey = (event: Pick<PlannedEvent, 'calendar' | 'uid' | 'start'>) => [event.calendar, event.uid, instant(event.start)].join('/');

/** The task that was started at an event. One that is moved starts another. */
export const startedAt = (event: PlannedEvent, tasks: Task[]) => tasks.find((task) => task.from_event && eventKey(task.from_event) === eventKey(event));

export function eventEntries({ calendars, events }: Pick<Schedule, 'calendars' | 'events'>): Entry[] {
  const colors = new Map(calendars.map((c) => [c.id, colorOf(c)]));
  return events.map((event) => ({
    key: eventKey(event), title: eventTitle(event), color: colors.get(event.calendar), event, allDay: !!event.all_day,
    // The server may be in another time zone, and a day is the same day here.
    start: event.all_day ? dayNamedBy(event.start) : instant(event.start),
    end: event.all_day ? dayNamedBy(event.end) : instant(event.end),
  }));
}

/** The tasks that wait for their time. */
export function taskEntries(tasks: Task[]): Entry[] {
  return tasks.flatMap((task) => {
    const at = instant(task.kind !== 'routine' && task.status === 'backlog' ? task.scheduled_at : null);
    return Number.isNaN(at) ? [] : [{ key: task.id, title: taskName(task), start: at, end: at, allDay: false, task }];
  });
}

const DAY_SECONDS = 86_400;

/** The runs of routines. One that runs several times a day is on the whole of it, since its times would fill the day. */
export function runEntries(runs: RoutineRun[], tasks: Task[]): Entry[] {
  const routines = new Map(tasks.filter((t) => t.kind === 'routine').map((t) => [t.id, t]));
  return runs.flatMap(({ routine, at }) => {
    const task = routines.get(routine);
    if (!task) return [];
    const key = `${routine}/${at}`;
    const often = !task.routine_daily && (task.routine_interval_seconds ?? 0) < DAY_SECONDS;
    const start = often ? startOfDay(instant(at)) : instant(at);
    return [{ key, title: taskName(task), start, end: often ? addDays(start, 1) : start, allDay: often, task }];
  });
}

/** The next run of each routine, from runs in the order in which they come. */
export const nextRuns = (runs: RoutineRun[]) => runs.filter((run, i) => runs.findIndex((r) => r.routine === run.routine) === i);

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

/** Hours since midnight, by the clock. */
export const clock = (ms: number) => { const at = new Date(ms); return at.getHours() + at.getMinutes() / 60; };

/** When an entry begins and ends on a day, in hours since its midnight. */
function hoursOn(entry: Entry, day: number): [from: number, to: number] {
  const from = entry.start <= day ? 0 : clock(entry.start);
  return [from, entry.end >= startOfDay(addDays(day, 1)) ? 24 : entry.end <= entry.start ? from : clock(entry.end)];
}

/** The hours that a week shows whatever is in it. */
const USUAL = [8, 20] as const;

/** The first and the last hour of what takes place on some days, which are shown for all of them. */
export function hoursOf(days: { day: number; timed: Entry[] }[], now?: number): [first: number, last: number] {
  const all = days.flatMap(({ day, timed }) => timed.map((e) => hoursOn(e, day)));
  if (now !== undefined) all.push([clock(now), clock(now)]);
  // What begins with the last hour needs one more to be seen.
  const ends = all.map(([from, to]) => (to === from ? Math.min(24, to + 0.5) : to));
  return [Math.floor(Math.min(USUAL[0], ...all.map(([from]) => from))), Math.ceil(Math.max(USUAL[1], ...ends))];
}

/**
 * Puts the entries of a day beside each other where they overlap. What is short is
 * drawn as if it took the shortest time that can be read, and ends with the last hour.
 */
export function placed(entries: Entry[], day: number, shortest = 0.45, last = 24): Placed[] {
  const all: Placed[] = entries.map((entry) => {
    const [from, to] = hoursOn(entry, day);
    return { entry, from: Math.min(from, last - shortest), to: Math.min(last, Math.max(to, from + shortest)), column: 0, columns: 1 };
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

export interface Mark {
  /** Hours since midnight, by the clock. */
  from: number;
  entries: Entry[];
}

/** What begins by itself on a day and has no length. Those between whose marks there is no room, which is so many hours, are one. */
export function marksOf(entries: Entry[], day: number, room = 0.45): Mark[] {
  const marks: Mark[] = [];
  for (const entry of entries) {
    const [from] = hoursOn(entry, day);
    const last = marks.at(-1);
    if (last && from < last.from + room) last.entries.push(entry);
    else marks.push({ from, entries: [entry] });
  }
  return marks;
}

/** Whether its call is worth a button now: from ten minutes before it begins until it ends. */
export const callIsOn = (e: Entry, now: number) => !!e.event?.call && e.start - now < HOUR / 6 && e.end > now;
