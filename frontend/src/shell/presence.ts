// Who is at work: the agent of each task that runs, the one that answers in a
// chat, and the person who is signed in.
import type { RouteLocationRaw } from 'vue-router';
import type { ServerConfig, Task } from '../api/types';
import { isReviewing } from '../hooks/review';
import { TASK_STATUS } from '../lib/labels';
import { OPEN_CHAT, taskLink } from '../lib/links';
import { modelOfTask } from '../models/models';
import { taskName } from '../task/dependencies';

export interface PresenceEntry {
  id: string;
  name: string;
  doing?: string;
  /** Which model does it. */
  model?: string;
  /** Where the work can be seen. */
  to?: RouteLocationRaw;
  kind: 'task' | 'chat' | 'self';
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'hooks' | 'sandbox' | 'model_override' | 'environment'>;

const doing = (task: Working) => (isReviewing(task) ? 'Reviewing' : task.status === 'committing' ? TASK_STATUS.committing.label : 'Implementing');

export function derivePresence({ tasks, chat, me, settings }: {
  tasks: Working[];
  /** The chat in which an agent answers. */
  chat?: { id: string; name: string } | null;
  me: { name?: string; email?: string } | null;
  /** They have the default model. */
  settings: ServerConfig | null;
}): PresenceEntry[] {
  const out: PresenceEntry[] = tasks
    .filter((t) => t.status === 'in_progress' || t.status === 'committing')
    .map((t) => ({ id: t.id, name: taskName(t), doing: doing(t), model: t.status === 'committing' || isReviewing(t) ? undefined : modelOfTask(settings, t) || undefined, to: taskLink(t.id), kind: 'task' }));
  if (chat) out.push({ id: chat.id, name: 'Chat', doing: `Answering in “${chat.name}”`, to: OPEN_CHAT, kind: 'chat' });
  if (me) out.push({ id: 'self', name: me.name || me.email || 'you', kind: 'self' });
  return out;
}
