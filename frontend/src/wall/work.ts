// What stands on the wall: the tasks that have landed, which the server names, and those that
// an agent works on or that wait for the person, which the console knows from its stream.
import { computed, ref } from 'vue';
import { waitsForHost } from '../landing/line';
import type { Task } from '../api/types';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';

/** Whether a task goes no further before the person has done something. One that waits for another task or for GitHub goes on by itself. */
export function needsPerson(task: Pick<Task, 'status' | 'asked' | 'shared' | 'landing' | 'pulls'>): boolean {
  if (task.shared?.left) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}

const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

/** The tasks that need the person, the one that waits longest first. */
export function useNeedsYou() {
  const tasks = useTaskStore();
  return computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst));
}

/** Whether an agent is at it now. */
export const isAtWork = (task: Pick<Task, 'status'>) => task.status === 'in_progress' || task.status === 'committing';

/** The tasks at work that are on the wall now. The sidebar does not name them a second time. */
export const atWorkOnWall = ref<string[]>([]);

export function useWork() {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();
  const done = computed(() => tasks.tasks.filter((t) => t.status === 'done').map((t) => t.id).sort().join());
  const landed = useResource((signal) => call('GET /tasks/wall', { signal }), { reloadOn: [done, () => tasks.archiveChanges], forgetOn: [() => workspace.id] });
  return { landed, needs: useNeedsYou(), atWork: computed(() => tasks.tasks.filter(isAtWork).sort(oldestFirst)) };
}
