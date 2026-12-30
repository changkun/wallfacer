// The schedule of a routine: how it reads, and what can be done with it. The
// card on the board and the list of routines share it.
import { useRouter } from 'vue-router';
import type { Daily, Task } from '../api/types';
import { t } from '../i18n';
import { ago, capital, daily, every, instant, until } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { BOARD, taskLink } from '../lib/links';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';

/** An interval as a person says it: "Every hour". */
export const interval = (minutes: number) => capital(every(minutes * 60));

export const INTERVALS = [1, 5, 15, 30, 60, 180, 360, 720, 1440].map((value) => ({ value, label: interval(value) }));

export function intervalOf(routine: Pick<Task, 'routine_interval_seconds'>): number {
  return Math.max(1, Math.round((routine.routine_interval_seconds ?? 0) / 60));
}

/** What the server is told about when a routine runs. */
export type RoutineTimes = { daily: Daily } | { interval_minutes: number | null };

/** "Every hour" or "Weekdays at 09:00", and '' while there is no time. */
export const timesInWords = (times: { daily: Daily | null; every: number | null }) => {
  if (times.daily) return times.daily.at && daily(times.daily);
  return times.every ? interval(times.every) : '';
};
export const timesText = (routine: Pick<Task, 'routine_interval_seconds' | 'routine_daily'>) =>
  timesInWords({ daily: routine.routine_daily ?? null, every: intervalOf(routine) });

/** idleBy names whose rule keeps routines from running by themselves, if any. */
export function nextRun(routine: Pick<Task, 'routine_enabled' | 'routine_next_run'>, now: number, idleBy: string): string {
  if (!routine.routine_enabled) return t('Paused');
  if (idleBy) return t('Manual only: {0} does not allow automatic runs', idleBy);
  const at = instant(routine.routine_next_run);
  if (Number.isNaN(at)) return t('Scheduling…');
  return at > now ? t('Next run {0}', until(at, now)) : t('Running now');
}

/** When it runs, and when that is the next time, in one line. */
export const whenText = (routine: Parameters<typeof timesText>[0] & Parameters<typeof nextRun>[0], now: number, idleBy: string) => `${timesText(routine)} · ${nextRun(routine, now, idleBy)}`;

export function lastRun(routine: Pick<Task, 'routine_last_fired_at'>, now: number): string {
  const when = ago(routine.routine_last_fired_at, now);
  return when ? t('Last run {0}', when) : t('Has not run yet');
}

/** The tasks that a routine has made. */
export const runsOf = (tasks: readonly Task[], routine: Pick<Task, 'id'>) => tasks.filter((task) => task.tags?.includes(`spawned-by:${routine.id}`));

/** What came of its last run: the task, and how it is with it in words. */
export function broughtBy(tasks: readonly Task[], routine: Pick<Task, 'id'>): { task: Task; words: string } | undefined {
  const task = runsOf(tasks, routine).toSorted((a, b) => instant(b.created_at) - instant(a.created_at))[0];
  if (!task) return undefined;
  const nothing = task.unchanged && (task.status === 'waiting' || task.status === 'done');
  return { task, words: nothing ? t('No changes') : t('1 task, {0}', TASK_STATUS[task.status].label.toLowerCase()) };
}

export function useRoutineActions() {
  const key = (routine: Pick<Task, 'id'>) => routine.id;
  const setting = useAction(async (routine: Pick<Task, 'id'>, change: RoutineTimes | { enabled: boolean }) => {
    await call('PATCH /routines/{id}/schedule', { id: routine.id, body: change });
  }, { failed: t('The routine was not changed.'), key });
  const router = useRouter();
  const tasks = useTaskStore();
  const running = useAction(async (routine: Pick<Task, 'id'>) => {
    const before = new Set(runsOf(tasks.tasks, routine).map((task) => task.id));
    await call('POST /routines/{id}/trigger', { id: routine.id });
    return before;
  }, {
    failed: t('The routine was not started.'), done: t('Routine started.'), key,
    // The task is made after the answer, and comes with the stream of the tasks.
    next: (before, routine) => ({ label: t('Open task'), run: () => {
      const task = runsOf(tasks.tasks, routine).find(({ id }) => !before.has(id));
      void router.push(task ? taskLink(task.id) : BOARD);
    } }),
  });
  return {
    schedule: setting.run,
    runNow: running.run,
    busy: (routine: Pick<Task, 'id'>) => setting.busy(routine.id) || running.busy(routine.id),
  };
}
