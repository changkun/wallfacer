// Who is at work: the agent of each task that runs, the one that answers in a
// chat, and the person who is signed in.
import type { RouteLocationRaw } from 'vue-router';
import type { ServerConfig, Task } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { modelName, modelOfTask } from '../models/models';
import { taskName } from '../task/dependencies';

export interface PresenceEntry {
  id: string;
  name: string;
  /** What is being done, and by which model. */
  doing?: string;
  /** Where the work can be seen. */
  to?: RouteLocationRaw;
  kind: 'task' | 'chat' | 'self';
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'is_test_run' | 'sandbox' | 'model_override' | 'environment'>;

function doing(task: Working, settings: ServerConfig | null): string {
  if (task.status === 'committing') return TASK_STATUS.committing.label;
  return [task.is_test_run ? 'Testing' : 'Implementing', modelName(settings, modelOfTask(settings, task))].filter(Boolean).join(' · ');
}

export function derivePresence({ tasks, chat, me, settings }: {
  tasks: Working[];
  /** The chat in which an agent answers. */
  chat?: { id: string; name: string } | null;
  me: { name?: string; email?: string } | null;
  /** They name the models. */
  settings: ServerConfig | null;
}): PresenceEntry[] {
  const out: PresenceEntry[] = tasks
    .filter((t) => t.status === 'in_progress' || t.status === 'committing')
    .map((t) => ({ id: t.id, name: taskName(t), doing: doing(t, settings), to: taskLink(t.id), kind: 'task' }));
  if (chat) out.push({ id: chat.id, name: 'Chat', doing: `Answering in “${chat.name}”`, to: '/chat', kind: 'chat' });
  if (me) out.push({ id: 'self', name: me.name || me.email || 'you', kind: 'self' });
  return out;
}
