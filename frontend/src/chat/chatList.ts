// The list of the chats: how they are named, grouped and found.
import type { ChatSession } from '../api/types';
import { t } from '../i18n';
import { instant } from '../lib/format';

/** The name the server gives until it has made one from the first message. */
export const isUnnamed = (chat: ChatSession) => /^Chat \d+$/.test(chat.name);

const TITLE = 48;

/** The first message as a name. */
export function titleFrom(text: string): string {
  const line = text.replace(/\s+/g, ' ').trim();
  return line.length > TITLE ? `${line.slice(0, TITLE - 1).trimEnd()}…` : line;
}

export function newestFirst(chats: ChatSession[]): ChatSession[] {
  return [...chats].sort((a, b) => (instant(b.updated) || 0) - (instant(a.updated) || 0));
}

const DAY = 86_400_000;

/** The chats of the list under "Today", "Previous 7 days" and so on, each newest first. */
export function byAge(chats: ChatSession[], now: number): { label: string; chats: ChatSession[] }[] {
  const midnight = new Date(now).setHours(0, 0, 0, 0);
  const groups = [
    { label: t('Today'), from: midnight, chats: [] as ChatSession[] },
    { label: t('Previous 7 days'), from: midnight - 7 * DAY, chats: [] },
    { label: t('Previous 30 days'), from: midnight - 30 * DAY, chats: [] },
    { label: t('Older'), from: -Infinity, chats: [] },
  ];
  for (const chat of newestFirst(chats)) {
    groups.find((g) => (instant(chat.updated) || 0) >= g.from)!.chats.push(chat);
  }
  return groups.filter((g) => g.chats.length).map(({ label, chats: list }) => ({ label, chats: list }));
}

/** The chat about the prompt of a task that was used last. */
export function chatOfTask(chats: ChatSession[], task: string): ChatSession | undefined {
  return newestFirst(chats).find((c) => !c.archived && c.mode === 'task' && c.task_id === task);
}
