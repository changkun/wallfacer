// What the board shows: the tasks of the workspace in four columns, through the
// filter of the person.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Task, TaskStatus } from '../api/types';
import { instant } from '../lib/format';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import { loadBacklogSortMode, saveBacklogSortMode, sortBacklog, type BacklogSortMode } from './backlogSort';
import { isSystemRoutineCard } from './boardVisibility';
import { parseFilter, passes, tagFilter } from './taskFilter';

export type ColumnId = 'backlog' | 'progress' | 'waiting' | 'done';

export const COLUMN_OF: Record<TaskStatus, ColumnId> = {
  backlog: 'backlog',
  in_progress: 'progress',
  committing: 'progress',
  waiting: 'waiting',
  failed: 'waiting',
  done: 'done',
  cancelled: 'done',
};

export interface Column {
  /** Every task of the column, in its order. */
  all: Task[];
  /** Those that pass the filter. */
  shown: Task[];
}

const byPlace = (a: Task, b: Task) => a.position - b.position || instant(a.created_at) - instant(b.created_at);
const lastFirst = (a: Task, b: Task) => instant(b.updated_at) - instant(a.updated_at);

export const useBoardStore = defineStore('board', () => {
  const tasks = useTaskStore();

  const filter = ref('');
  const asked = computed(() => parseFilter(filter.value));
  /** Whether some tasks may be out of sight. */
  const filtered = computed(() => asked.value.words.length + asked.value.tags.length > 0);
  const sort = ref<BacklogSortMode>(loadBacklogSortMode());
  function setSort(mode: BacklogSortMode) {
    sort.value = mode;
    saveBacklogSortMode(mode);
  }

  const columns = computed<Record<ColumnId, Column>>(() => {
    const of: Record<ColumnId, Task[]> = { backlog: [], progress: [], waiting: [], done: [] };
    for (const t of tasks.tasks) if (!isSystemRoutineCard(t)) of[COLUMN_OF[t.status]].push(t);
    const column = (all: Task[]): Column => ({ all, shown: all.filter((t) => passes(t, asked.value)) });
    return {
      backlog: column(sortBacklog(of.backlog.sort(byPlace), sort.value)),
      progress: column(of.progress.sort(byPlace)),
      waiting: column(of.waiting.sort(byPlace)),
      done: column(of.done.sort(lastFirst)),
    };
  });

  // The new order shows at once; the server is asked for the one step that makes it.
  const moving = useAction(async (task: Task, after: string | null) => {
    try {
      await tasks.send(task.id, api<Task>('POST', inWorkspace(`/tasks/${task.id}/move`), { after }));
    } catch (e) {
      await tasks.refresh();
      throw e;
    }
  }, { failed: 'The task was not moved.', key: (task) => task.id });

  /**
   * Puts a task of the backlog where the person has dropped it, given what is
   * shown in the new order. It lands right behind the one that is shown before
   * it, and tasks that the filter hides keep their places.
   */
  function drop(task: Task, shown: readonly Task[]): Promise<boolean> {
    const rest = columns.value.backlog.all.filter((t) => t.id !== task.id);
    const place = shown.findIndex((t) => t.id === task.id);
    const before = shown[place - 1];
    // Dropped first, it goes right before the one that was first.
    const next = shown[place + 1];
    const at = before ? rest.findIndex((t) => t.id === before.id) + 1 : Math.max(0, rest.findIndex((t) => t.id === next?.id));
    const after = rest[at - 1]?.id ?? null;
    rest.splice(at, 0, task);
    rest.forEach((t, position) => tasks.patch(t.id, { position }));
    return moving.run(task, after);
  }

  /** Filters by one tag, as the filter field takes it. */
  function filterByTag(tag: string) {
    filter.value = tagFilter(tag);
  }

  return { filter, asked, filtered, sort, setSort, columns, drop, filterByTag };
});
