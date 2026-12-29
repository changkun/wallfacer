// What was drawn and has not reached the server, kept in the browser until it
// has, by the address of the drawing. Each window has a draft of its own, so that
// two of them do not take each other's place; the next one that opens the drawing
// adds them to it.
import { storedKeys } from '../lib/storage';
import type { Versions } from './merge';

export interface Draft {
  /** The drawing as it would have been saved. */
  drawing: string;
  /** What it was made from. */
  common: Versions;
}

const PREFIX = 'wallfacer-whiteboard-draft:';
const me = Math.random().toString(36).slice(2);
const mine = (address: string) => `${PREFIX}${address}:${me}`;

/** Returns whether the browser had room for it. */
export function keepDraft(address: string, draft: Draft): boolean {
  try {
    localStorage.setItem(mine(address), JSON.stringify(draft));
    return true;
  } catch {
    return false;
  }
}

/** All drafts of a drawing, with the names to drop them by once they are saved. */
export function draftsOf(address: string): { names: string[]; drafts: Draft[] } {
  const names: string[] = [];
  const drafts: Draft[] = [];
  try {
    for (const name of storedKeys(`${PREFIX}${address}:`)) {
      const draft = JSON.parse(localStorage.getItem(name)!) as Draft;
      names.push(name);
      drafts.push(draft);
    }
  } catch { /* A browser without storage has none. */ }
  return { names, drafts };
}

/** Drops the draft of this window and others by their names. */
export const dropDrafts = (address: string, names: string[] = []) => { dropNamed([mine(address), ...names]); };

export function dropNamed(names: string[]) {
  try {
    for (const name of names) localStorage.removeItem(name);
  } catch { /* As above. */ }
}
