// What stands at the end of the row or the card of a spec: only what tells the specs apart that
// are shown, and what their groups do not say.
import { computed } from 'vue';
import { isOver } from '../lib/taskStatus';
import type { Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import type { OrderBy, Property } from './view';

/** The task that works on a spec. What a finished one has done is in the status of the spec. */
export function useTaskOf() {
  const tasks = useTaskStore();
  return ({ spec }: Spec) => {
    const task = spec.dispatched_task_id && tasks.find(spec.dispatched_task_id);
    return task && !isOver(task) ? task : undefined;
  };
}

export function useMarks(shown: () => Spec[], groupedBy: () => string, order: () => OrderBy) {
  const taskOf = useTaskOf();
  return computed<Property[]>(() => [
    ...(groupedBy() !== 'status' && new Set(shown().map((s) => s.spec.status)).size > 1 ? ['status' as const] : []),
    'progress',
    ...(order() === 'changed' ? ['changed' as const] : []),
    ...(shown().some(taskOf) ? ['task' as const] : []),
  ]);
}
