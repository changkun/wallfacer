// What a person can do with a task in its present state. The card, the open
// task and the search all offer the same, from here.
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { useAction } from '../ui/action';
import type { IconName } from '../ui/icons';

export type TaskAction = 'plan' | 'start' | 'resume' | 'test' | 'done' | 'retry' | 'sync';

export const TASK_ACTIONS: Record<TaskAction, { label: string; icon: IconName; title: string }> = {
  plan: { label: 'Plan', icon: 'plan', title: 'Work on the prompt in a chat' },
  start: { label: 'Start', icon: 'play', title: 'Let an agent work on it' },
  resume: { label: 'Resume', icon: 'play', title: 'Go on in the same session' },
  test: { label: 'Test', icon: 'test', title: 'Let an agent test the result' },
  done: { label: 'Done', icon: 'check', title: 'Commit the result and close the task' },
  retry: { label: 'Retry', icon: 'back', title: 'Put it back in the backlog' },
  sync: { label: 'Sync', icon: 'refresh', title: 'Bring the working copy up to date with the base branch' },
};

type State = Pick<Task, 'status' | 'archived' | 'kind' | 'session_id'>;

/** In the order they are offered. A routine has controls of its own, and an archived task is only read. */
export function actionsFor(task: State): TaskAction[] {
  if (task.archived || task.kind === 'routine') return [];
  switch (task.status) {
    case 'backlog': return ['plan', 'start'];
    case 'waiting': return task.session_id ? ['resume', 'test', 'done'] : ['test', 'done'];
    case 'failed': return task.session_id ? ['resume', 'retry'] : ['retry'];
    case 'cancelled':
    case 'done': return ['retry'];
    default: return [];
  }
}

/** The one that moves the task forward. */
export function mainActionFor(task: State): TaskAction | null {
  const offered = actionsFor(task);
  const forward: Partial<Record<Task['status'], TaskAction>> = { backlog: 'start', waiting: 'done' };
  return offered.find((a) => a === forward[task.status]) ?? offered[0] ?? null;
}

export function useTaskActions() {
  const router = useRouter();

  const action = useAction(async (task: Pick<Task, 'id'>, what: TaskAction): Promise<unknown> => {
    const path = `/api/tasks/${task.id}`;
    switch (what) {
      case 'plan': return router.push({ path: '/plan', query: { task: task.id } });
      case 'start': return api('PATCH', path, { status: 'in_progress' });
      case 'retry': return api('PATCH', path, { status: 'backlog' });
      default: return api('POST', `${path}/${what}`);
    }
  }, { failed: 'The task is unchanged.', key: (task) => task.id });

  return { run: action.run, busy: (task: Pick<Task, 'id'>) => action.busy(task.id) };
}

/** Whether the working copy can be brought up to date. Its card says so only when it is behind. */
export function canSync(task: State): boolean {
  return !task.archived && (task.status === 'waiting' || task.status === 'failed');
}
