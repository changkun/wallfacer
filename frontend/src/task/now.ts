// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, onScopeDispose, ref } from 'vue';
import type { Task } from '../api/types';
import { waitsForHost } from '../landing/line';
import { TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself. */
function needsPerson(task: Task): boolean {
  if (task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

// A page can come before the one it replaces has gone, so they are counted.
const lists = ref(0);
/** Whether a page lists them now, and the sidebar need not name those at work a second time. */
export const workIsListed = computed(() => lists.value > 0);
/** Called by a page that lists them, for as long as it is there. */
export function listsWork(): void {
  lists.value++;
  onScopeDispose(() => { lists.value--; });
}

/** What is done now for a task at work: the step or the hook that runs, by its name where it has one. */
export function doing({ status, steps, hooks, is_test_run }: Pick<Task, 'status' | 'steps' | 'hooks' | 'is_test_run'>): string {
  if (status === 'committing') return TASK_STATUS.committing.label;
  const step = hooks?.findLast((r) => !r.outcome) ?? steps?.findLast((s) => !s.outcome);
  return step?.name || (is_test_run ? 'Testing' : 'Implementing');
}

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter(isWorking).sort(oldestFirst)),
  };
}
