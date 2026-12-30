// What a task waits for, and what has become of it.
import { watch } from 'vue';
import type { Task, TaskRecord } from '../api/types';
import { t } from '../i18n';
import { firstLine } from '../lib/plainText';
import { useTaskStore } from '../stores/tasks';
import { useTeamStore } from '../team/team';

/** What to call a task whose title may still be missing. */
export function taskName(task: Pick<Task, 'title' | 'prompt'>): string {
  return task.title || firstLine(task.prompt) || t('Untitled task');
}

export interface Dependency {
  id: string;
  name: string;
  /** Never: it was cancelled or deleted, so it will not be done. Unknown: it was not looked up yet. */
  state: 'done' | 'open' | 'never' | 'unknown';
  /** Somebody else on the team has it, and it is not on this computer. */
  team?: boolean;
}

type Find = (id: string) => TaskRecord | null | undefined;

export function dependencies(task: Pick<Task, 'depends_on'>, find: Find): Dependency[] {
  return (task.depends_on ?? []).map((id) => {
    const on = find(id);
    if (on === undefined) return { id, name: t('Task {0}', id.slice(0, 8)), state: 'unknown' };
    if (on === null) return { id, name: t('Deleted task'), state: 'never' };
    // Work that has landed stays, whatever the task does afterwards.
    const landed = on.status === 'done' || !!on.merges?.length;
    const over = on.status === 'cancelled' || !!on.deleted_at;
    return { id, name: taskName(on), state: landed && !on.deleted_at ? 'done' : over ? 'never' : 'open' };
  });
}

/** Looks up all that a task waits for: those of this workspace, and those of others on the board of the team. */
export function useDependencies() {
  const tasks = useTaskStore();
  const team = useTeamStore();
  return (task: Pick<Task, 'depends_on' | 'shared'>): Dependency[] => [
    ...dependencies(task, tasks.find),
    ...team.needsFor(task.shared?.needs).map(({ id, title }) => ({ id, name: title, state: 'open' as const, team: true })),
  ];
}

/** Has the store know the tasks that some wait for. One in the archive is not on the board, but a task may wait for it. */
export function useKnownDependencies(ids: () => string[]) {
  const tasks = useTaskStore();
  watch(ids, (of) => {
    for (const id of of) tasks.load(id).catch(() => { /* It stays unknown, and starting asks again. */ });
  }, { immediate: true });
}
