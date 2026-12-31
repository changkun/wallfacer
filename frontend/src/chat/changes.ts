// What the agent of a chat wants done on the board. The server reads it out of an answer once that is
// there, and says at which line each change stands; see internal/agentsession/changes.go.
import { computed, type ComputedRef } from 'vue';
import type { ChatChange, Task } from '../api/types';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { withCommentNames } from '../steps/events';
import { useResource } from '../ui/resource';
import { isNew } from './talks';

export type Part = { kind: 'text'; text: string } | { kind: 'change'; change: ChatChange } | { kind: 'writing' };

/** Divides an answer into its text and the changes. Those of one block stand together. */
export function partsOf(content: string, changes: ChatChange[]): Part[] {
  const lines = content.split('\n');
  const parts: Part[] = [];
  let next = 0;
  const textTo = (end: number) => {
    const text = lines.slice(next, end).join('\n');
    if (text.trim()) parts.push({ kind: 'text', text: withCommentNames(text) });
  };
  for (const change of changes) {
    textTo(change.line);
    parts.push({ kind: 'change', change });
    next = change.line + change.lines;
  }
  textTo(lines.length);
  return parts;
}

const FENCE = /^[ \t]*(`{3,}|~{3,})[ \t]*(.*)$/;
const CHANGES = /^(task|board)\b/;

/** The same for an answer that is being written: until the server has read it, one line stands in the place of its changes. */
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

/**
 * The tasks that were made in a chat, by the ID of the change that each was made of. The stream has the
 * tasks of the board, and the server knows those that are archived. It is asked once an answer has a new task.
 */
export function useMade(chat: () => string, wanted: () => boolean): ComputedRef<Map<string, Task>> {
  const tasks = useTaskStore();
  const { data: archived } = useResource(async (signal) => {
    if (isNew(chat()) || !wanted()) return [];
    return call('GET /tasks', { query: { chat: chat() }, signal });
  }, { forgetOn: [chat, wanted] });
  return computed(() => {
    const all = [...archived.value ?? [], ...tasks.tasks];
    return new Map(all.flatMap((t): [string, Task][] => {
      const now = tasks.find(t.id);
      return t.from_chat?.chat === chat() && now !== null ? [[t.from_chat.proposal, now ?? t]] : [];
    }));
  });
}
