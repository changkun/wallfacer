// What came of a chat: the tasks that were made in it, and what the person has to know of them.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { plural } from '../lib/format';
import { GLYPH, TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { useTaskStore } from '../stores/tasks';
import { needsPerson } from '../task/now';
import { useChatStore } from './chats';

export interface Outcome {
  text: string;
  /** Whether one of the tasks waits for the person. */
  waits: boolean;
}

function inWords(tasks: Task[]): string {
  const made = plural(tasks.length, 'task');
  const [waiting, running] = [tasks.filter(needsPerson).length, tasks.filter(isWorking).length];
  if (waiting) return `${made}, ${waiting} ${TASK_STATUS.waiting.label.toLowerCase()}`;
  if (running) return `${made}, ${running} ${GLYPH.run.toLowerCase()}`;
  return tasks.every((t) => t.status === 'done') ? `${made} ${TASK_STATUS.done.label.toLowerCase()}` : made;
}

/** By the ID of a chat, for as long as its tasks are not archived. A chat without tasks has nothing. */
export function useOutcomes() {
  const store = useTaskStore();
  return computed<Map<string, Outcome>>(() => {
    const of = new Map<string, Task[]>();
    for (const task of store.tasks) if (task.from_chat) of.set(task.from_chat.chat, [...of.get(task.from_chat.chat) ?? [], task]);
    return new Map([...of].map(([chat, tasks]) => [chat, { text: inWords(tasks), waits: tasks.some(needsPerson) }]));
  });
}

export interface ChatState {
  text: string;
  /** What a mark at the row of the chat is about. */
  is?: 'runs' | 'unread' | 'waits';
}

/** What a list of chats says of one beside its name: what goes on in it, or else what came of it. */
export function useChatStates() {
  const chats = useChatStore();
  const outcomes = useOutcomes();
  return (id: string): ChatState | undefined => {
    if (chats.isAnswering(id)) return { text: 'Answering', is: 'runs' };
    if (chats.known(id)?.unread) return { text: 'Unread', is: 'unread' };
    const outcome = outcomes.value.get(id);
    return outcome && { text: outcome.text, is: outcome.waits ? 'waits' : undefined };
  };
}
