// Who is at work: the agent of each task that runs, the one that answers in a
// chat, and the person who is signed in.
import type { RouteLocationRaw } from 'vue-router';
import type { ServerConfig, Task } from '../api/types';
import { GLYPH, TASK_STATUS } from '../lib/labels';
import { OPEN_CHAT, taskLink } from '../lib/links';
import { isWorking } from '../lib/taskStatus';
import { modelOfTask } from '../models/models';
import { taskName } from '../task/dependencies';

export interface PresenceEntry {
  id: string;
  name: string;
  /** What is done, where it is more than that it runs: that is the name of the list. */
  doing?: string;
  /** Which model does it. */
  model?: string;
  /** Where the work can be seen. */
  to?: RouteLocationRaw;
  kind: 'task' | 'chat' | 'self';
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'is_test_run' | 'sandbox' | 'model_override' | 'environment'>;

const doing = (task: Working) => (task.is_test_run ? 'Testing' : TASK_STATUS[task.status].label);

const moreThanRuns = (word: string) => (word === GLYPH.run ? undefined : word);

export function derivePresence({ tasks, chat, me, settings }: {
  tasks: Working[];
  /** The chat in which an agent answers. */
  chat?: { id: string; name: string } | null;
  me: { name?: string; email?: string } | null;
  /** They have the default model. */
  settings: ServerConfig | null;
}): PresenceEntry[] {
  const out: PresenceEntry[] = tasks
    .filter(isWorking)
    .map((t) => ({ id: t.id, name: taskName(t), doing: moreThanRuns(doing(t)), model: t.status === 'committing' ? undefined : modelOfTask(settings, t) || undefined, to: taskLink(t.id), kind: 'task' }));
  if (chat) out.push({ id: chat.id, name: 'Chat', doing: `Answering in “${chat.name}”`, to: OPEN_CHAT, kind: 'chat' });
  if (me) out.push({ id: 'self', name: me.name || me.email || 'you', kind: 'self' });
  return out;
}
