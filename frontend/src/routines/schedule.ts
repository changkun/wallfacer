// The schedule of a routine: how it reads, and what can be done with it. The
// card on the board and the list of routines share it.
import { api } from '../api/client';
import type { Daily, Task } from '../api/types';
import { ago, daily, every, instant, until } from '../lib/format';
import { useAction } from '../ui/action';
import { inWorkspace } from '../stores/openWorkspace';

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** An interval as a person says it: "Every hour". */
export const interval = (minutes: number) => capital(every(minutes * 60));

export const INTERVALS = [1, 5, 15, 30, 60, 180, 360, 720, 1440].map((value) => ({ value, label: interval(value) }));

export function intervalOf(routine: Pick<Task, 'routine_interval_seconds'>): number {
  return Math.max(1, Math.round((routine.routine_interval_seconds ?? 0) / 60));
}

/** What the server is told about when a routine runs. */
export type RoutineTimes = { daily: Daily } | { interval_minutes: number | null };

/** "Every hour" or "Weekdays at 09:00". */
export const timesText = (routine: Pick<Task, 'routine_interval_seconds' | 'routine_daily'>) =>
  (routine.routine_daily ? daily(routine.routine_daily) : interval(intervalOf(routine)));

/** idleBy names whose rule keeps routines from running by themselves, if any. */
export function nextRun(routine: Pick<Task, 'routine_enabled' | 'routine_next_run'>, now: number, idleBy: string): string {
  if (!routine.routine_enabled) return 'Paused';
  if (idleBy) return `Runs only by hand, by a rule of ${idleBy}`;
  const at = instant(routine.routine_next_run);
  if (Number.isNaN(at)) return 'Next run is being set';
  return at > now ? `Next run ${until(at, now)}` : 'Running now';
}

export function lastRun(routine: Pick<Task, 'routine_last_fired_at'>, now: number): string {
  const when = ago(routine.routine_last_fired_at, now);
  return when ? `Last run ${when}` : 'Has not run yet';
}

export function useRoutineActions(changed?: () => unknown) {
  const key = (routine: Pick<Task, 'id'>) => routine.id;
  const setting = useAction(async (routine: Pick<Task, 'id'>, change: RoutineTimes | { enabled: boolean }) => {
    await api('PATCH', inWorkspace(`/routines/${routine.id}/schedule`), change);
    await changed?.();
  }, { failed: 'The routine was not changed.', key });
  const running = useAction(async (routine: Pick<Task, 'id'>) => {
    await api('POST', inWorkspace(`/routines/${routine.id}/trigger`));
    await changed?.();
  }, { failed: 'The routine did not run.', done: 'The routine runs now. Its task appears on the board.', key });
  return {
    schedule: setting.run,
    runNow: running.run,
    busy: (routine: Pick<Task, 'id'>) => setting.busy(routine.id) || running.busy(routine.id),
  };
}
