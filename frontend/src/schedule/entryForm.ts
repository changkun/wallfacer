// What a person puts on the schedule, as the form holds it, and what is sent for
// it. An event can have things happen at it; a task is a task with a start time, or a
// routine when it is to be done again and again.
import type { Daily, EditableEvent, EventPlan } from '../api/types';
import { addDays, dateField, dayNamedBy, timeField, withOffset, zoneHere } from '../lib/days';
import { instant } from '../lib/format';
import type { BodyOf } from '../stores/call';
import { OWN } from './entries';
import type { Steps } from './PlanSteps.vue';
import { NO_REMINDER, usualReminder } from './reminders';

export interface EntryForm {
  /** The one into which an event goes. */
  calendar: string;
  title: string;
  /** Something that takes place, or work for an agent. */
  kind: 'event' | 'task';
  /** "2026-12-25" */
  day: string;
  lastDay: string;
  allDay: boolean;
  /** "14:03" */
  from: string;
  /** One before "from" is on the day after. */
  to: string;
  /** How many whole days it goes on for besides. Only events of other calendars do. */
  moreDays: number;
  again: boolean;
  days: number[];
  /** The last day on which it takes place, or ''. */
  until: string;
  place: string;
  text: string;
  remind: number;
  /** What Wallfacer does at the event besides. */
  steps: Steps;
  prompt: string;
  /** The short name of the workflow, or '' for that of the workspace. */
  workflow: string;
}

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

/** Begins at the next full hour, or at the moment that was chosen. */
export function emptyEntry(now: number, at?: number, calendar = OWN): EntryForm {
  const start = at ?? new Date(now + HOUR).setMinutes(0, 0, 0);
  return {
    calendar, title: '', kind: 'event', day: dateField(start), lastDay: dateField(start), allDay: false, from: timeField(start), to: timeField(start + HOUR), moreDays: 0,
    again: false, days: [], until: '', place: '', text: '', remind: usualReminder(false), steps: {}, prompt: '', workflow: '',
  };
}

export function entryFormOf(event: EditableEvent, plan?: EventPlan): EntryForm {
  const [start, end] = event.all_day ? [dayNamedBy(event.start), addDays(dayNamedBy(event.end), -1)] : [instant(event.start), instant(event.end)];
  return {
    ...emptyEntry(start, start, event.calendar), title: event.title, allDay: !!event.all_day, day: dateField(start), lastDay: dateField(event.all_day ? end : start),
    ...(event.all_day ? {} : { from: timeField(start), to: timeField(end), moreDays: wholeDays(start, end) }),
    again: !!event.repeat, days: event.repeat?.days ?? [], until: event.until ? dateField(instant(event.until)) : '',
    place: event.place ?? '', text: event.text ?? '', ...happeningOf(plan),
  };
}

const happeningOf = ({ remind = NO_REMINDER, prepare, notes, write_up, task }: Partial<EventPlan> = {}) => ({ remind, steps: { prepare, notes, write_up, task } });

function wholeDays(start: number, end: number): number {
  let days = 0;
  while (addDays(start, days + 1) <= end) days++;
  return days;
}

const at = (day: string, time: string) => new Date(`${day}T${time}`).getTime();

export type Start = Pick<EntryForm, 'day' | 'from'>;

/** The form with another start. The end goes along, so that the event keeps its length; was has the last complete start, since a field is empty while it is typed into. */
export function startingAt(form: EntryForm, was: Start, now: Partial<Start>): EntryForm {
  const next = { ...form, ...now };
  if (now.day && form.lastDay) next.lastDay = dateField(addDays(at(now.day, '12:00'), Math.round((at(form.lastDay, '12:00') - at(was.day, '12:00')) / DAY)));
  if (now.from && form.to) next.to = timeField(clockAt(form.to) + clockAt(now.from) - clockAt(was.from));
  return next;
}
/** On a day on which no clock was changed. */
const clockAt = (time: string) => at('2000-01-01', time);

/** When an event ends. */
export function endOf(form: EntryForm): number {
  if (form.allDay) return addDays(at(form.again ? form.day : form.lastDay, '00:00'), 1);
  const end = at(form.day, form.to);
  return addDays(end, form.moreDays + Number(end < at(form.day, form.from)));
}

/** When what the form describes takes place at first: again and again, on the first of its days, and a routine from now on. */
export function firstTime(form: EntryForm, now: number): number {
  const work = form.kind === 'task';
  const start = at(work && form.again ? dateField(now) : form.day, form.allDay && !work ? '00:00' : form.from);
  if (!form.again) return start;
  const times = Array.from({ length: 8 }, (_, i) => addDays(start, i));
  return times.find((ms) => (!form.days.length || form.days.includes(new Date(ms).getDay())) && (!work || ms > now)) ?? start;
}

/** Whether an event of some hours ends on another day than that on which it begins. */
export const endsLater = ({ allDay, day, from, to, moreDays }: EntryForm) => !allDay && !!day && !!from && !!to && (moreDays > 0 || to < from);

/** Whether nothing can happen at the event any more. */
export const isOver = (form: EntryForm, now: number) => !form.again && endOf(form) <= now;

/** What should happen at the event, as it is planned. */
export function planOf({ remind, steps }: EntryForm): Partial<EventPlan> {
  return { ...steps, remind: remind === NO_REMINDER ? undefined : remind, task: steps.task?.trim() };
}

const daily = (form: EntryForm, time: string): Daily => ({ at: time, days: form.days, zone: zoneHere() });

/** Why the form cannot be sent yet, or ''. */
export function problemOfEntry(form: EntryForm, now: number): string {
  const task = form.kind === 'task';
  if (!form.title.trim()) return 'Enter a title.';
  if (!form.day || (!form.allDay && !form.from) || (!task && !form.allDay && !form.to)) return 'Choose a date and time.';
  if (task ? !form.prompt.trim() : !isOver(form, now) && form.steps.task?.trim() === '') return 'Describe the task.';
  if (task && !form.again && at(form.day, form.from) < now) return 'Choose a time in the future.';
  if (!task && form.allDay && !form.again && form.lastDay < form.day) return 'The end date is before the start date.';
  if (!task && form.again && form.until && form.until < form.day) return 'The end is before the start.';
  return '';
}

/** Which day, which time and how often, for whether any of them was changed. */
const times = ({ day, lastDay, allDay, from, to, again, days }: EntryForm) => JSON.stringify([day, lastDay, allDay, from, to, again, days]);

/** The event that the form describes. One whose times were not touched keeps them, also when they are those of another time zone. */
export function eventOf(form: EntryForm, before?: { form: EntryForm; event: EditableEvent }): Omit<EditableEvent, 'id'> {
  const same = before && times(before.form) === times(form);
  return {
    ...(form.calendar === OWN ? {} : { calendar: form.calendar }),
    ...(before?.event.other_repeat ? { other_repeat: true } : {}),
    title: form.title.trim(), place: form.place.trim(), text: form.text.trim(),
    ...(same ? timesOfEvent(before.event) : newTimes(form)),
    ...(form.again && form.until ? { until: withOffset(at(form.until, '23:59')) } : {}),
  };
}

const timesOfEvent = ({ start, end, all_day, repeat }: EditableEvent) => ({ start, end, all_day, repeat });

function newTimes(form: EntryForm): Pick<EditableEvent, 'start' | 'end' | 'all_day' | 'repeat'> {
  if (form.allDay) {
    return {
      start: withOffset(at(form.day, '00:00')), end: withOffset(endOf(form)), all_day: true,
      ...(form.again ? { repeat: daily(form, '00:00') } : {}),
    };
  }
  return {
    start: withOffset(at(form.day, form.from)), end: withOffset(endOf(form)),
    ...(form.again ? { repeat: daily(form, form.from) } : {}),
  };
}

/** Work that is done once. */
export function taskOf(form: EntryForm): BodyOf<'POST /tasks'> {
  return { title: form.title.trim(), prompt: form.prompt.trim(), ...form.workflow && { flow: form.workflow }, scheduled_at: withOffset(at(form.day, form.from)) };
}

/** Work that is done again and again. */
export function routineOf(form: EntryForm): BodyOf<'POST /routines'> {
  return { title: form.title.trim(), prompt: form.prompt.trim(), ...form.workflow && { spawn_flow: form.workflow }, daily: daily(form, form.from) };
}
