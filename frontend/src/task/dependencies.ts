// What a task waits for, and what has become of it.
import type { Task, TaskRecord } from '../api/types';

/** What to call a task whose title may still be missing. */
export function taskName(task: Pick<Task, 'title' | 'prompt'>): string {
  return task.title || task.prompt.trim().split('\n', 1)[0] || 'Untitled task';
}

export interface Dependency {
  id: string;
  name: string;
  /** Never: it was cancelled or deleted, so it will not be done. Unknown: it was not looked up yet. */
  state: 'done' | 'open' | 'never' | 'unknown';
}

type Find = (id: string) => TaskRecord | null | undefined;

export function dependencies(task: Pick<Task, 'depends_on'>, find: Find): Dependency[] {
  return (task.depends_on ?? []).map((id) => {
    const on = find(id);
    if (on === undefined) return { id, name: `Task ${id.slice(0, 8)}`, state: 'unknown' };
    if (on === null) return { id, name: 'A deleted task', state: 'never' };
    // Work that has landed stays, whatever the task does afterwards.
    const landed = on.status === 'done' || !!on.merges?.length;
    const over = on.status === 'cancelled' || !!on.deleted_at;
    return { id, name: taskName(on), state: landed && !on.deleted_at ? 'done' : over ? 'never' : 'open' };
  });
}
