// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, onScopeDispose, ref } from 'vue';
import type { Task } from '../api/types';
import { waitsForHost } from '../landing/line';
import { instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';
import { notesOf, questionOf, type Note } from './notes';

type Working = Pick<Task, 'status' | 'hooks' | 'steps' | 'is_test_run' | 'started_at' | 'updated_at'>;

/** What is done for a task that is at work, and since when: the hook that runs, or else the step of its agent. */
export function doingNow({ status, hooks, steps, is_test_run, started_at, updated_at }: Working): { text: string; since: string } {
  const { label } = TASK_STATUS[status];
  if (status === 'committing') return { text: label, since: updated_at };
  const hook = hooks?.findLast((r) => !r.outcome && !r.queued);
  const step = steps?.findLast((s) => !s.outcome);
  const text = hook?.name || step?.name || (is_test_run ? 'Testing' : label);
  return { text, since: [(hook ?? step)?.started, started_at].find((at) => !Number.isNaN(instant(at))) ?? updated_at };
}

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself. */
export function needsPerson(task: Task): boolean {
  if (task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
/** Why it does, as its card says it: what is asked, or what speaks against the result. Without either there is one to look at. */
export function reasonOf(task: Task, now: number): Note {
  const asked = questionOf(task);
  if (asked) return { text: asked, tone: 'neutral' };
  return notesOf(task, { now, dependencies: [] }).find((n) => n.tone === 'err' || n.tone === 'warn') ?? { text: 'Ready to review', tone: 'neutral' };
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

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter(isWorking).sort(oldestFirst)),
  };
}
