// What is known of a task or a spec that a text names, for its chip and for the list after "@".
import { computed, ref, watch, type ComputedRef } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import type { Task } from '../api/types';
import { dateTime, instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import type { Named } from '../lib/named';
import { useNow } from '../lib/useNow';
import { nameOf, statusOf } from '../plan/specStatus';
import { useSpecLink } from '../plan/useSpecLink';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import type { Mark } from '../ui/ThingMark.vue';

/** As a card of the board has it, where a routine has no state of its own. */
export const markOfTask = (task: Task): Mark => (task.kind === 'routine' ? { icon: 'routines', label: 'Routine' } : TASK_STATUS[task.status]);
export function markOfSpec(spec: Spec): Mark {
  const { glyph, share, label } = statusOf(spec);
  return { glyph, share, label };
}

/** When a planned task begins by itself, or a routine runs next, and '' for any other. */
export function beginsAt(task: Task, now: number): string {
  const at = task.kind === 'routine' ? task.routine_enabled && task.routine_next_run : task.status === 'backlog' && task.scheduled_at;
  return at && instant(at) > now ? dateTime(at, now) : '';
}

export interface Known { mark: Mark; name: string; time?: string; to: RouteLocationRaw }

/** What the text names, as it is now; null when nobody knows it, and undefined until that is certain. */
export function useNamed({ kind, of }: Named): ComputedRef<Known | null | undefined> {
  return kind === 'task' ? useTask(of) : useSpec(of);
}

function useTask(id: string): ComputedRef<Known | null | undefined> {
  const tasks = useTaskStore();
  const now = useNow();
  const failed = ref(false);
  // The board has all that are not archived. Any other one is asked for.
  watch(() => tasks.loaded && tasks.find(id) === undefined, (asks) => {
    failed.value = false;
    if (asks) tasks.load(id).catch(() => { failed.value = true; });
  }, { immediate: true });
  return computed(() => {
    const task = tasks.find(id);
    if (!task) return failed.value || tasks.error ? null : task;
    return task.deleted_at ? null : { mark: markOfTask(task), name: taskName(task), time: beginsAt(task, now.value), to: taskLink(task.id) };
  });
}

function useSpec(path: string): ComputedRef<Known | null | undefined> {
  const specs = useSpecStore();
  const link = useSpecLink();
  watch(() => !specs.loaded && !specs.loading && !specs.error, (asks) => { if (asks) void specs.fetchTree(); }, { immediate: true });
  return computed(() => {
    const spec = specs.find(path);
    if (!spec) return specs.loaded || specs.error ? null : undefined;
    return { mark: markOfSpec(spec), name: nameOf(spec), to: link(spec.path, spec.workspace) };
  });
}
