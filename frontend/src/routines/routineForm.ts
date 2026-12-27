// A routine in the task form: how the form is filled from it, and what a
// change of the form sends. The text and the limits go to one address, the times
// at which it runs to another, see schedule.ts.
import type { Task } from '../api/types';
import { changesOf, creationOf, emptyForm, formOf, timesOf, type TaskForm } from '../task/taskForm';
import { intervalOf } from './schedule';

export interface RoutineForm {
  title: string;
  task: TaskForm;
}

export const emptyRoutine = (project: string): RoutineForm => ({ title: '', task: { ...emptyForm(project), begin: 'repeat' } });

export function routineFormOf(routine: Task): RoutineForm {
  return { title: routine.title ?? '', task: { ...formOf(routine), begin: 'repeat', every: intervalOf(routine), daily: routine.routine_daily ?? null } };
}

/** The request that makes the routine. */
export function newRoutine({ title, task }: RoutineForm) {
  const { path, body } = creationOf(task);
  return { path, body: title.trim() ? { title: title.trim(), ...body } : body };
}

/** What was changed: the text and the budget, the times, and the project. Null for what stayed as it was. */
export function routineChanges(before: RoutineForm, now: RoutineForm) {
  const text = {
    ...(now.title.trim() !== before.title ? { title: now.title.trim() } : {}),
    ...changesOf(before.task, now.task),
  };
  const [was, is] = [timesOf(before.task), timesOf(now.task)];
  return {
    text: Object.keys(text).length ? text : null,
    times: JSON.stringify(is) === JSON.stringify(was) ? null : is,
    project: now.task.project === before.task.project ? null : now.task.project,
  };
}
