// What runs: each task at work, and each chat in which an agent answers.
import type { RouteLocationRaw } from 'vue-router';
import type { ServerConfig, Task } from '../api/types';
import { isReviewing } from '../hooks/review';
import { GLYPH } from '../lib/labels';
import { OPEN_CHAT, taskLink } from '../lib/links';
import { isWorking } from '../lib/taskStatus';
import { modelOfTask } from '../models/models';
import { taskName } from '../task/dependencies';
import { doingNow } from '../task/now';

export interface PresenceEntry {
  id: string;
  name: string;
  /** What is done, where it is more than that it runs: that is the name of the list. */
  doing?: string;
  /** Which model does it. */
  model?: string;
  /** Where the work can be seen. */
  to: RouteLocationRaw;
  kind: 'task' | 'chat';
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'steps' | 'hooks' | 'started_at' | 'updated_at' | 'sandbox' | 'model_override' | 'environment'>;

const moreThanRuns = (word: string) => (word === GLYPH.run ? undefined : word);

export function derivePresence({ tasks, chats, settings }: {
  tasks: Working[];
  /** Those in which an agent answers. */
  chats: { id: string; name: string }[];
  /** They have the default model. */
  settings: ServerConfig | null;
}): PresenceEntry[] {
  const working = tasks
    .filter(isWorking)
    .map((t): PresenceEntry => ({ id: t.id, name: taskName(t), doing: moreThanRuns(doingNow(t).text), model: t.status === 'committing' || isReviewing(t) ? undefined : modelOfTask(settings, t) || undefined, to: taskLink(t.id), kind: 'task' }));
  const answering = chats.map((c): PresenceEntry => ({ id: c.id, name: 'Chat', doing: `Answering in “${c.name}”`, to: OPEN_CHAT, kind: 'chat' }));
  return [...working, ...answering];
}
