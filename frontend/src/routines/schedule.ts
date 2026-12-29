// The schedule of a routine: how it reads, and what can be done with it. The
// card on the board and the list of routines share it.
import type { Daily, Task } from '../api/types';
import { ago, daily, every, instant, until } from '../lib/format';
import { call } from '../stores/call';
import { useAction } from '../ui/action';

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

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
  if (!routine.routine_enabled) return 'Paused';
  if (idleBy) return `Manual only: ${idleBy} does not allow automatic runs`;
  const at = instant(routine.routine_next_run);
  if (Number.isNaN(at)) return 'Scheduling…';
  return at > now ? `Next run ${until(at, now)}` : 'Running now';
}

export function lastRun(routine: Pick<Task, 'routine_last_fired_at'>, now: number): string {
  const when = ago(routine.routine_last_fired_at, now);
  return when ? `Last run ${when}` : 'Has not run yet';
}

export function useRoutineActions(changed?: () => unknown) {
  const key = (routine: Pick<Task, 'id'>) => routine.id;
  const setting = useAction(async (routine: Pick<Task, 'id'>, change: RoutineTimes | { enabled: boolean }) => {
    await call('PATCH /routines/{id}/schedule', { id: routine.id, body: change });
    await changed?.();
  }, { failed: 'The routine was not changed.', key });
  const running = useAction(async (routine: Pick<Task, 'id'>) => {
    await call('POST /routines/{id}/trigger', { id: routine.id });
    await changed?.();
  }, { failed: 'The routine was not started.', done: 'Routine started. Its task is on the board.', key });
  return {
    schedule: setting.run,
    runNow: running.run,
    busy: (routine: Pick<Task, 'id'>) => setting.busy(routine.id) || running.busy(routine.id),
  };
}
