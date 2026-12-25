// Who is at work: the agent of each task that runs, the one that answers in a
// chat, and the person who is signed in.
import type { RouteLocationRaw } from 'vue-router';
import type { Task } from '../api/types';
import { HARNESS, TASK_STATUS, labelOf } from '../lib/labels';
import { taskLink } from '../lib/links';
import { taskName } from '../task/dependencies';

export interface PresenceEntry {
  id: string;
  name: string;
  /** What is being done, and by which agent. */
  doing?: string;
  /** Where the work can be seen. */
  to?: RouteLocationRaw;
  kind: 'task' | 'chat' | 'self';
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'is_test_run' | 'sandbox'>;

function doing(task: Working, harness: string): string {
  if (task.status === 'committing') return TASK_STATUS.committing.label;
  return `${task.is_test_run ? 'Testing' : 'Implementing'} · ${labelOf(HARNESS, task.sandbox || harness)}`;
}

export function derivePresence({ tasks, chat, me, harness }: {
  tasks: Working[];
  /** The chat in which an agent answers. */
  chat?: { id: string; name: string } | null;
  me: { name?: string; email?: string } | null;
  /** The one that works where a task names none. */
  harness: string;
}): PresenceEntry[] {
  const out: PresenceEntry[] = tasks
    .filter((t) => t.status === 'in_progress' || t.status === 'committing')
    .map((t) => ({ id: t.id, name: taskName(t), doing: doing(t, harness), to: taskLink(t.id), kind: 'task' }));
  if (chat) out.push({ id: chat.id, name: 'Chat', doing: `Answering in “${chat.name}”`, to: '/chat', kind: 'chat' });
  if (me) out.push({ id: 'self', name: me.name || me.email || 'you', kind: 'self' });
  return out;
}
