// A routine in the task form: how the form is filled from it, and what a
// change of the form sends. The text and the limits go to one address, the
// interval to another, see schedule.ts.
import type { Task } from '../api/types';
import { changesOf, creationOf, emptyForm, formOf, type TaskForm } from '../task/taskForm';
import { intervalOf } from './schedule';

export interface RoutineForm {
  title: string;
  task: TaskForm;
}

export const emptyRoutine = (): RoutineForm => ({ title: '', task: { ...emptyForm(), begin: 'repeat' } });

export function routineFormOf(routine: Task): RoutineForm {
  return { title: routine.title ?? '', task: { ...formOf(routine), begin: 'repeat', every: intervalOf(routine) } };
}

/** The request that makes the routine. */
export function newRoutine({ title, task }: RoutineForm) {
  const { path, body } = creationOf(task);
  return { path, body: title.trim() ? { title: title.trim(), ...body } : body };
}

/** What was changed: the text and the limits, and the interval in minutes. Null for what stayed as it was. */
export function routineChanges(before: RoutineForm, now: RoutineForm) {
  const text = {
    ...(now.title.trim() !== before.title ? { title: now.title.trim() } : {}),
    ...changesOf(before.task, now.task),
  };
  return {
    text: Object.keys(text).length ? text : null,
    interval: now.task.every !== before.task.every ? now.task.every : null,
  };
}
