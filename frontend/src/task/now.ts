// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, onScopeDispose, ref } from 'vue';
import type { Task } from '../api/types';
import { isReviewing } from '../hooks/review';
import { waitsForHost } from '../landing/line';
import { instant } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';
import { isLeftToParts, partsDone } from './parts';
import { conflict, notesOf, questionOf, resolvesConflict, type Note } from './notes';

type Working = Pick<Task, 'status' | 'hooks' | 'steps' | 'started_at' | 'updated_at' | 'inbox' | 'targets' | 'parts' | 'plan'>;

/** The agent that does the work itself, which has no name of its own in what a task does. */
const WORKS = 'impl';

/** What is done for a task that is at work, and since when: the hook that runs, or else the step of its agent. */
export function doingNow(task: Working): { text: string; since: string } {
  const { status, hooks, steps, started_at, updated_at } = task;
  const { label } = TASK_STATUS[status];
  if (status === 'committing') return { text: label, since: updated_at };
  if (isLeftToParts(task)) return { text: `${partsDone(task)} parts`, since: task.plan?.at(-1)?.at ?? updated_at };
  const hook = hooks?.findLast((r) => !r.outcome && !r.queued);
  const step = steps?.findLast((s) => !s.outcome);
  const work = resolvesConflict(task) ? conflict(task).text : label;
  const text = isReviewing({ hooks }) ? 'Reviewing' : hook?.name || (step?.agent !== WORKS && step?.name) || work;
  return { text, since: [(hook ?? step)?.started, started_at].find((at) => !Number.isNaN(instant(at))) ?? updated_at };
}

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself, and a routine is a schedule and no task. */
export function needsPerson(task: Task): boolean {
  if (task.kind === 'routine' || task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
/** Why it does, as its card says it: what is asked, or what speaks against the result. Without either there is one to look at. */
export function reasonOf(task: Task, now: number, turnsAlone: number): Note {
  const asked = questionOf(task);
  if (asked) return { text: asked, tone: 'neutral' };
  return notesOf(task, { now, dependencies: [], turnsAlone }).find((n) => n.tone === 'err' || n.tone === 'warn') ?? { text: 'Ready to review', tone: 'neutral' };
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
    atWork: computed(() => tasks.tasks.filter((t) => t.kind !== 'routine' && isWorking(t)).sort(oldestFirst)),
  };
}
