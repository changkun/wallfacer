// The tasks that an agent proposes in an answer. The server reads them when the answer is there and
// gives each with the place at which it stood; see internal/agentsession/chat.md.
import { computed, type ComputedRef } from 'vue';
import type { ChatChange, Task } from '../api/types';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { withCommentNames } from '../steps/events';
import { useResource, type Resource } from '../ui/resource';
import { isNew } from './talks';

export type Part = { kind: 'text'; text: string } | { kind: 'task'; task: ChatChange } | { kind: 'writing' };

/** Whether an answer proposes a task. */
export const proposes = (changes: ChatChange[]) => changes.some((c) => c.kind === 'task');

/** Divides an answer into its text and the tasks that it proposes. */
export function partsOf(content: string, changes: ChatChange[]): Part[] {
  const lines = content.split('\n');
  const parts: Part[] = [];
  let next = 0;
  const textTo = (end: number) => {
    const text = lines.slice(next, end).join('\n');
    if (text.trim()) parts.push({ kind: 'text', text: withCommentNames(text) });
  };
  for (const task of changes.filter((c) => c.kind === 'task')) {
    textTo(task.line);
    parts.push({ kind: 'task', task });
    next = task.line + task.lines;
  }
  textTo(lines.length);
  return parts;
}

const FENCE = /^[ \t]*(`{3,}|~{3,})[ \t]*(.*)$/;
const CHANGES = /^(task|board)\b/;

/** The same for an answer that is being written: until the server has read it, a line stands in the place of its changes. */
export function partsSoFar(answer: string): Part[] {
  const parts: Part[] = [];
  let text: string[] = [];
  let [fence, hidden] = ['', false];
  const flush = () => {
    if (text.join('').trim()) parts.push({ kind: 'text', text: text.join('\n') });
    text = [];
  };
  for (const line of answer.split('\n')) {
    const [, marks = '', info = ''] = FENCE.exec(line) ?? [];
    const begins = !fence && !!marks;
    const ends = !!fence && marks.startsWith(fence) && !info.trim();
    if (begins) [fence, hidden] = [marks, CHANGES.test(info)];
    if (!hidden) text.push(line);
    else if (begins) {
      flush();
      if (parts.at(-1)?.kind !== 'writing') parts.push({ kind: 'writing' });
    }
    if (ends) [fence, hidden] = ['', false];
  }
  flush();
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
  const loading = useResource(async (signal) => {
    if (isNew(chat()) || !wanted()) return [];
    return call('GET /tasks', { query: { chat: chat() }, signal });
  }, { forgetOn: [chat, wanted] });
  const made = computed(() => {
    const all = [...loading.data.value ?? [], ...tasks.tasks];
    return new Map(all.flatMap((t): [string, Task][] => {
      const now = tasks.find(t.id);
      return t.from_chat?.chat === chat() && now !== null ? [[t.from_chat.proposal, now ?? t]] : [];
    }));
  });
  return { made, loading };
}
