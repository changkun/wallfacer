// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { waitsForHost } from '../landing/line';
import { useTaskStore } from '../stores/tasks';

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself. */
function needsPerson(task: Task): boolean {
  if (task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
const isAtWork = (task: Task) => task.status === 'in_progress' || task.status === 'committing';
const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

/** Whether a page lists them now, and the sidebar need not name those at work a second time. */
export const workIsListed = ref(false);

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter(isAtWork).sort(oldestFirst)),
  };
}
