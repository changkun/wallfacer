// What was drawn and has not reached the server, kept in the browser until it
// has. Each window has a draft of its own, so that two of them do not take each
// other's place; the next whiteboard that is opened adds them to the drawing.
import type { Versions } from './merge';

export interface Draft {
  /** The drawing as it would have been saved. */
  drawing: string;
  /** What it was made from. */
  common: Versions;
}

const PREFIX = 'wallfacer-whiteboard-draft:';
const me = Math.random().toString(36).slice(2);
const mine = (workspace: string) => `${PREFIX}${workspace}:${me}`;

/** Returns whether the browser had room for it. */
export function keepDraft(workspace: string, draft: Draft): boolean {
  try {
    localStorage.setItem(mine(workspace), JSON.stringify(draft));
    return true;
  } catch {
    return false;
  }
}

/** All drafts for a workspace, with the names to drop them by once they are saved. */
export function draftsOf(workspace: string): { names: string[]; drafts: Draft[] } {
  const names: string[] = [];
  const drafts: Draft[] = [];
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const name = localStorage.key(i)!;
      if (!name.startsWith(`${PREFIX}${workspace}:`)) continue;
      const draft = JSON.parse(localStorage.getItem(name)!) as Draft;
      names.push(name);
      drafts.push(draft);
    }
  } catch { /* A browser without storage has none. */ }
  return { names, drafts };
}

export function dropDrafts(workspace: string, names: string[] = []) {
  try {
    for (const name of [mine(workspace), ...names]) localStorage.removeItem(name);
  } catch { /* As above. */ }
}
