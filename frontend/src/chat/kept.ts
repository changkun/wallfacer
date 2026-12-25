// What the browser keeps of a chat, because the server does not know it: the
// text that is not sent, the messages that wait, the changes that were taken
// back, and what the chat was about last. It survives a reload, and every tab
// of the console sees the same.
import { getStored, removeStored, setStored } from '../lib/storage';

const PREFIX = 'wallfacer-chat:';

export interface Waiting {
  id: string;
  text: string;
  /** When it was sent, in milliseconds. The oldest of all chats goes first. */
  at: number;
  harness: string;
  /** The spec it is about, as it was when the person sent it. */
  spec: string;
  /** Why the server did not take it. */
  refused?: string;
}

export interface Kept {
  text: string;
  waiting: Waiting[];
  /** The rounds of changes that were undone; the server's messages do not say it. */
  undone: number[];
  /** The spec of the last message. */
  spec: string;
  /** The beginning of the first message, until the server has a name for the chat. */
  title: string;
}

export const nothingKept = (): Kept => ({ text: '', waiting: [], undone: [], spec: '', title: '' });

export function readKept(chat: string): Kept {
  try {
    const kept = JSON.parse(getStored(PREFIX + chat) ?? '{}') as Partial<Kept>;
    return { ...nothingKept(), ...kept };
  } catch {
    return nothingKept();
  }
}

export function writeKept(chat: string, kept: Kept) {
  const empty = !kept.text && !kept.waiting.length && !kept.undone.length && !kept.spec && !kept.title;
  if (empty) removeStored(PREFIX + chat);
  else setStored(PREFIX + chat, JSON.stringify(kept));
}

/** Calls back with the chat that another tab has changed. */
export function onKeptElsewhere(changed: (chat: string) => void): () => void {
  if (typeof window === 'undefined') return () => {};
  const listen = (e: StorageEvent) => { if (e.key?.startsWith(PREFIX)) changed(e.key.slice(PREFIX.length)); };
  window.addEventListener('storage', listen);
  return () => window.removeEventListener('storage', listen);
}
