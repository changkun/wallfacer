// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { waitsForHost } from '../landing/line';
import { instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';

type Working = Pick<Task, 'status' | 'hooks' | 'steps' | 'is_test_run' | 'started_at' | 'updated_at'>;

/** What is done for a task that is at work, and since when: the hook that runs, or else the step of its agent. */
export function doingNow({ status, hooks, steps, is_test_run, started_at, updated_at }: Working): { text: string; since: string } {
  if (status === 'committing') return { text: TASK_STATUS.committing.label, since: updated_at };
  const hook = hooks?.findLast((r) => !r.outcome && !r.queued);
  const step = steps?.findLast((s) => !s.outcome);
  const text = hook?.name || (is_test_run ? 'Testing' : step?.name || 'Implementing');
  return { text, since: [(hook ?? step)?.started, started_at].find((at) => !Number.isNaN(instant(at))) ?? updated_at };
}

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself. */
export function needsPerson(task: Task): boolean {
  if (task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

/** Whether a page lists them now, and the sidebar need not name those at work a second time. */
export const workIsListed = ref(false);

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter(isWorking).sort(oldestFirst)),
  };
}
