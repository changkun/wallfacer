// Work that is put on the schedule, in the form of a new task: it begins at a moment, or again and
// again as a routine. A person can turn an event that they write into work and back, and what both
// of them have goes along.
import { t } from '../i18n';
import { zoneHere } from '../lib/days';
import { instant } from '../lib/format';
import { create, emptyForm, problemOf, type TaskForm } from '../task/taskForm';
import { startingAt, type EntryForm } from './entryForm';

/** An event without a day or a time leaves the work the one that it has. */
export function workOf(event: EntryForm, work: TaskForm): TaskForm {
  const prompt = work.prompt.trim() ? work.prompt : event.title.trim();
  // An event has no interval, so one that was chosen for the work is not known to the event.
  if (!event.day || !event.from || (work.begin === 'repeat' && !work.daily)) return { ...work, prompt };
  return {
    ...work, prompt, begin: event.again && !work.about ? 'repeat' : 'at', at: `${event.day}T${event.from}`, daily: { at: event.from, days: event.days, zone: zoneHere() },
  };
}

export const newWork = (event: EntryForm, project: string) => workOf(event, emptyForm(project));

export function eventOfWork(work: TaskForm, event: EntryForm): EntryForm {
  const again = work.begin === 'repeat';
  if (again && !work.daily) return event;
  const [day, from] = again ? [event.day, work.daily!.at] : work.at.split('T');
  const was = { day: event.day, from: event.from };
  return { ...startingAt(event, was, { ...(day && { day }), ...(from && { from }) }), again, days: again ? work.daily!.days ?? [] : event.days };
}

/** Why the work cannot be put on the schedule yet, or ''. */
export const problemOfWork = (work: TaskForm, now: number) => problemOf(work) || (work.begin === 'at' && Date.parse(work.at) < now ? t('Choose a time in the future.') : '');

/** Answers when it begins for the first time. */
export async function addWork(work: TaskForm): Promise<number> {
  const routine = await create(work);
  const next = routine ? instant(routine.routine_next_run) : Date.parse(work.at);
  return Number.isNaN(next) ? Date.now() : next;
}

/** Whether something was written that would be lost. */
export const isWritten = ({ prompt, files, criteria, about }: TaskForm) => !!(prompt.trim() || files.length || criteria.trim() || about);
