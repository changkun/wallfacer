// What runs: each task at work, and whatever else an agent works at.
import type { RouteLocationRaw } from 'vue-router';
import type { ServerConfig, Task } from '../api/types';
import type { AgentAtWork } from '../api/types.gen';
import { isReviewing } from '../hooks/review';
import { DOING } from '../lib/labels';
import { AGENTS, BOARD, chatLink, INBOX, noteLink, reviewLink, SETTINGS_MODELS, taskLink } from '../lib/links';
import { isWorking } from '../lib/taskStatus';
import { accountName, modelOfTask } from '../models/models';
import { taskName } from '../task/dependencies';
import { actionsOf } from '../stores/agents';
import { doingNow } from '../task/now';
import { t, tn } from '../i18n';

export interface PresenceEntry {
  id: string;
  name: string;
  /** What is done, where it is more than that it runs: that is the name of the list. */
  doing?: string;
  /** The end of that which stays, see LiveWords. */
  end?: string;
  /** Which model does it. */
  model?: string;
  /** Where the work can be seen. */
  to: RouteLocationRaw;
}

type Working = Pick<Task, 'id' | 'title' | 'prompt' | 'status' | 'steps' | 'hooks' | 'started_at' | 'updated_at' | 'sandbox' | 'model_override' | 'environment' | 'inbox' | 'targets'>;

interface Present {
  tasks: Working[];
  /** Whether the page shows the tasks at work, so that they are not named twice. */
  listed?: boolean;
  agents: AgentAtWork[];
  /** What a chat is called, and the project that it belongs to. */
  chat: (id: string) => { name: string; project: string };
  /** They have the default model. */
  settings: ServerConfig | null;
}

export function derivePresence(present: Present): PresenceEntry[] {
  const { tasks, listed, agents, settings } = present;
  const actions = actionsOf(agents);
  const out: PresenceEntry[] = (listed ? [] : tasks.filter(isWorking)).map((t) => {
    // Also the word that the heading has: a row grows by a line otherwise when its agent takes up a tool.
    const { text, end } = doingNow(t, actions.get(t.id));
    return {
      id: t.id, name: taskName(t), doing: text, end, to: taskLink(t.id),
      model: t.status === 'committing' || isReviewing(t) ? undefined : modelOfTask(settings, t) || undefined,
    };
  });
  return [...out, ...besideTasks(present), ...elsewhere(present)];
}

/** The agents that work at a task whose own agent does not, such as the one that sums it up. Several tasks are one row, because many get theirs at once when a workspace is opened. */
function besideTasks({ tasks, listed, agents }: Present): PresenceEntry[] {
  const resting = agents.filter((a) => a.kind === 'task' && !tasks.some((t) => t.id === a.id && isWorking(t))
    && !(listed && a.activity === 'title')); // its card says so
  const ids = [...new Set(resting.map((a) => a.id))];
  if (!ids.length) return [];
  const doing = new Set(resting.map(doingOf));
  const task = tasks.find((t) => t.id === ids[0]);
  return [{
    id: 'tasks', doing: doing.size === 1 ? [...doing][0] : undefined,
    ...(ids.length > 1 ? { name: tn(ids.length, '{0} task', '{0} tasks'), to: BOARD } : { name: task ? taskName(task) : t('Task'), to: taskLink(ids[0]) }),
  }];
}

/** The agents that work at something that is no task, each thing once: a chat with its answer, if there is one. */
function elsewhere({ agents, chat, settings }: Present): PresenceEntry[] {
  const things = new Map<string, AgentAtWork>();
  for (const a of agents) {
    const id = [a.kind, a.folder, a.id].join(' ');
    if (a.kind !== 'task' && !answers(things.get(id))) things.set(id, a);
  }
  return [...things].map(([id, a]) => ({
    id, doing: answers(a) ? t('Answering in “{0}”', chat(a.id).name) : doingOf(a), ...PLACE[a.kind as Elsewhere](a, settings, chat),
  }));
}

const answers = (a?: AgentAtWork) => a?.activity === 'agent-session';

const doingOf = (a: AgentAtWork) => (a.kind === 'account' ? t('Testing') : a.activity && DOING[a.activity]);

type Elsewhere = Exclude<AgentAtWork['kind'], 'task'>;

/** What a thing is called and where it is. */
const PLACE: Record<Elsewhere, (a: AgentAtWork, settings: ServerConfig | null, chat: Present['chat']) => Pick<PresenceEntry, 'name' | 'to'>> = {
  chat: (a, _, chat) => ({ name: t('Chat'), to: chatLink(a.id, chat(a.id).project) }),
  note: (a) => ({ name: a.name || t('Note'), to: noteLink(a.id) }),
  event: (a) => ({ name: a.name || t('Inbox'), to: INBOX }),
  pull: (a) => ({ name: a.name || `#${a.id}`, to: reviewLink(a.folder ?? '', Number(a.id)) }),
  agent: () => ({ name: t('New agent'), to: AGENTS }),
  account: (a, settings) => ({ name: accountName(settings, a.id), to: SETTINGS_MODELS }),
};
