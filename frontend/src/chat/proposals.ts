// The tasks that an agent proposes in an answer. It writes each as a block of its own, which
// says what the agent of the task will be told; see internal/agentsession/chat.md.
import { computed, type ComputedRef } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource, type Resource } from '../ui/resource';
import { isNew } from './talks';

export interface ProposedTask {
  title: string;
  text: string;
  /** Stands for what it says, so that the same proposal is the same task wherever it is shown. */
  id: string;
}

export type Part = { kind: 'text'; text: string } | { kind: 'task'; task: ProposedTask } | { kind: 'writing' };

const FENCE = /^([ \t]*)(`{3,}|~{3,})[ \t]*(.*)$/;
const TASK = /^task\b[ \t]*/;

/** A short name for a text. Two texts have the same one only by a very rare accident. */
function nameOf(text: string): string {
  let [a, b] = [0xdeadbeef, 0x41c6ce57];
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    a = Math.imul(a ^ c, 2654435761);
    b = Math.imul(b ^ c, 1597334677);
  }
  return [a, b].map((n) => (n >>> 0).toString(16).padStart(8, '0')).join('');
}

function taskOf(title: string, lines: string[], indent: string): ProposedTask {
  const text = lines.map((l) => (l.startsWith(indent) ? l.slice(indent.length) : l.trimStart())).join('\n').trim();
  const name = title.replace(/^["“*`]+|["”*`]+$/g, '').trim() || text.split('\n')[0];
  return { title: name, text: text || name, id: nameOf(`${name}\n${text}`) };
}

/** Whether an answer proposes a task. */
export const proposes = (answer: string) => /^[ \t]*[`~]{3,}[ \t]*task\b/m.test(answer);

/** Divides an answer into its text and the tasks that it proposes. The last block of one that is being written may not have ended. */
export function partsOf(answer: string, live = false): Part[] {
  const parts: Part[] = [];
  let text: string[] = [];
  let open: { fence: string; indent: string; title: string | null; lines: string[] } | null = null;
  const flush = () => {
    if (text.join('').trim()) parts.push({ kind: 'text', text: text.join('\n') });
    text = [];
  };
  for (const line of answer.split('\n')) {
    const [, indent = '', fence = '', info = ''] = FENCE.exec(line) ?? [];
    if (open) {
      const ends = fence.startsWith(open.fence) && !info.trim();
      if (open.title === null) text.push(line);
      else if (!ends) open.lines.push(line);
      else parts.push({ kind: 'task', task: taskOf(open.title, open.lines, open.indent) });
      if (ends) open = null;
      continue;
    }
    const isTask = !!fence && TASK.test(info);
    if (fence) open = { fence, indent, title: isTask ? info.replace(TASK, '').trim() : null, lines: [] };
    if (isTask) flush();
    else text.push(line);
  }
  flush();
  if (open?.title != null) parts.push(live ? { kind: 'writing' } : { kind: 'task', task: taskOf(open.title, open.lines, open.indent) });
  return parts;
}

export interface Proposed {
  /** The tasks that were made in the chat, by the name of their proposal. */
  made: ComputedRef<Map<string, Task>>;
  /** Whether that is known. */
  loading: Resource<Task[]>;
}

/**
 * What became of the proposals of a chat. The stream has the tasks of the board, and the
 * server knows those that are archived. It is asked once there is a proposal.
 */
export function useProposed(chat: () => string, wanted: () => boolean): Proposed {
  const tasks = useTaskStore();
  const loading = useResource(
    async (signal) => (isNew(chat()) || !wanted() ? [] : await api<Task[] | null>('GET', inWorkspace(`/tasks?chat=${encodeURIComponent(chat())}`), undefined, signal) ?? []),
    { forgetOn: [chat, wanted] },
  );
  const made = computed(() => {
    const all = [...loading.data.value ?? [], ...tasks.tasks];
    return new Map(all.flatMap((t): [string, Task][] => {
      const now = tasks.find(t.id);
      return t.from_chat?.chat === chat() && now !== null ? [[t.from_chat.proposal, now ?? t]] : [];
    }));
  });
  return { made, loading };
}
