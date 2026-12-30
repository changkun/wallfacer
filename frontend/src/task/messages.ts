// The messages between tasks: whose they are, and what a task waits for because
// of them.
import type { Message, Task } from '../api/types';
import { t, tn } from '../i18n';
import { isPart } from './parts';

/** The messages that the agent has not been given. */
export const unreadOf = (task: Pick<Task, 'inbox'>): Message[] => (task.inbox ?? []).filter((m) => !m.turn);

/** Whether the agent of the task goes on when a person writes. That of a part has ended with it. */
export const takesMessages = (task: Pick<Task, 'status' | 'kind'>) => task.status !== 'cancelled' && !(isPart(task) && task.status === 'done');

/** What another task is called, or was when the message was written. */
export const senderName = ({ task = '', name }: { task?: string; name?: string }) => name || t('Task {0}', task.slice(0, 8));

/** Whether the agent goes on by itself, because another task has asked something or answered. It does not once its person has stopped it. */
export const isAsked = (task: Pick<Task, 'inbox' | 'failure_category'>) => task.failure_category !== 'stopped' && unreadOf(task).some((m) => m.asks || m.answers);

/** Whether it was told of its pull request, such as a check that failed. */
const hasNews = (task: Pick<Task, 'inbox'>) => unreadOf(task).some((m) => m.news?.length);

/** Why the agent does not read what other tasks ask or what GitHub says, or nothing. `most` is the limit of the workspace; 0 is none. */
export function pause(task: Pick<Task, 'inbox' | 'status' | 'alone' | 'failure_category'>, most: number): string {
  if (!most || task.status !== 'waiting' || (task.alone ?? 0) < most || !(isAsked(task) || hasNews(task))) return '';
  return tn(task.alone!, 'Paused after {0} turn', 'Paused after {0} turns');
}
