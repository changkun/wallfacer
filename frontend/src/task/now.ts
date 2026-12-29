// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { waitsForHost } from '../landing/line';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';
import { notesOf, type Note } from './notes';

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself, and a routine is a schedule and no task. */
export function needsPerson(task: Task): boolean {
  if (task.kind === 'routine' || task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
/** Why it does, as its card says it. Where nothing speaks against the result, there is one to look at. */
export const reasonOf = (task: Task, now: number): Note =>
  notesOf(task, { now, dependencies: [] }).find((n) => n.tone === 'err' || n.tone === 'warn') ?? { text: 'Ready to review', tone: 'neutral' };
const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

/** Whether a page lists them now, and the sidebar need not name those at work a second time. */
export const workIsListed = ref(false);

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter((t) => t.kind !== 'routine' && isWorking(t)).sort(oldestFirst)),
  };
}
