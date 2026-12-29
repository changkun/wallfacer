// What the browser keeps of a chat, because the server does not know it: the
// text and the files that are not sent and what they are about, the changes that were taken
// back, and what the chat was about last. It survives a reload, and every tab of the console sees the same.
import type { AttachedFile } from '../api/types';
import { getStored, onStoredElsewhere, removeStored, setStored } from '../lib/storage';

const PREFIX = 'wallfacer-chat:';

export interface Kept {
  text: string;
  files: AttachedFile[];
  /** The rounds of changes that were undone; the server's messages do not say it. */
  undone: number[];
  /** The spec of the last message. */
  spec: string;
  /** The spec that the text and the files are about, or '' for none. null while there are none. */
  writtenFor: string | null;
  /** The beginning of the first message, until the server has a name for the chat. */
  title: string;
}

export const nothingKept = (): Kept => ({ text: '', files: [], undone: [], spec: '', writtenFor: null, title: '' });

export function readKept(chat: string): Kept {
  try {
    const kept = JSON.parse(getStored(PREFIX + chat) ?? '{}') as Partial<Kept>;
    return { ...nothingKept(), ...kept };
  } catch {
    return nothingKept();
  }
}

export function writeKept(chat: string, kept: Kept) {
  const empty = !kept.text && !kept.files.length && !kept.undone.length && !kept.spec && !kept.title;
  if (empty) removeStored(PREFIX + chat);
  else setStored(PREFIX + chat, JSON.stringify(kept));
}

/** Calls back with the chat that another tab has changed. */
export function onKeptElsewhere(changed: (chat: string) => void): () => void {
  return onStoredElsewhere((key) => { if (key.startsWith(PREFIX)) changed(key.slice(PREFIX.length)); });
}
