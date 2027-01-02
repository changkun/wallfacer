// The tasks as something that a page loads, see ui/LoadState: the store has them for all pages.
import { computed, toRef } from 'vue';
import type { Task } from '../api/types.gen';
import { useTaskStore } from './tasks';

/** With the tasks that the page shows, or all of them. */
export function useTasksLoad(shown?: () => Task[]) {
  const tasks = useTaskStore();
  return {
    data: computed({ get: () => (tasks.loaded ? shown?.() ?? tasks.tasks : undefined), set: () => {} }),
    error: toRef(tasks, 'error'),
    loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
    reload: tasks.refresh,
  };
}
