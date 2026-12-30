// What came of a chat: the tasks that were made in it, and what the person has to know of them.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { t, tn } from '../i18n';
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
  const [waiting, running] = [tasks.filter(needsPerson).length, tasks.filter(isWorking).length];
  const n = tasks.length;
  if (waiting) return tn(n, '{0} task, {1} waiting', '{0} tasks, {1} waiting', waiting);
  if (running) return tn(n, '{0} task, {1} running', '{0} tasks, {1} running', running);
  return tasks.every(({ status }) => status === 'done') ? tn(n, '{0} task done', '{0} tasks done') : tn(n, '{0} task', '{0} tasks');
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
    if (chats.isAnswering(id)) return { text: t('Answering'), is: 'runs' };
    if (chats.known(id)?.unread) return { text: t('Unread'), is: 'unread' };
    const outcome = outcomes.value.get(id);
    return outcome && { text: outcome.text, is: outcome.waits ? 'waits' : undefined };
  };
}
