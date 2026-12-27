// The schedule from one moment to another, which follows what happens to it.
import { computed } from 'vue';
import { api } from '../api/client';
import type { RoutineRuns, Schedule } from '../api/types';
import { withOffset } from '../lib/days';
import { useSse } from '../lib/useSse';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';

type Range = () => readonly [from: number, to: number];

function query(range: Range): string {
  const [from, to] = range();
  return String(new URLSearchParams({ from: withOffset(from), to: withOffset(to) }));
}

export function useSchedule(range: Range) {
  const schedule = useResource((signal) => api<Schedule>('GET', `/api/schedule?${query(range)}`, undefined, signal), { reloadOn: [() => query(range)] });
  // What changed before the server began to look is not told, so it is asked then too.
  useSse({ url: '/api/schedule/stream', listeners: { changed: schedule.reload }, onOpen: schedule.reload });
  return schedule;
}

/** When the routines of the open workspace run. */
export function useRuns(range: Range) {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();
  const times = computed(() => JSON.stringify(tasks.tasks.filter((t) => t.kind === 'routine')
    .map((t) => [t.id, t.status, t.routine_enabled, t.routine_daily, t.routine_interval_seconds, t.routine_next_run])));
  return useResource((signal) => api<RoutineRuns>('GET', inWorkspace(`/routines/runs?${query(range)}`), undefined, signal), {
    reloadOn: [() => query(range), times], forgetOn: [() => workspace.id],
  });
}
