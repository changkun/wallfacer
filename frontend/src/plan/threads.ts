// Where the comments on a spec stand in its text.
import { ownUnsent, type Thread } from '../comments/threads';

/** The spec that is on screen. */
export interface Shown {
  path: string;
  folder: string;
  /** How many lines of the file are above the text. */
  above: number;
}

/** A thread with its lines in the text. */
export interface Beside {
  id: string;
  from: number;
  to: number;
  resolved: boolean;
  thread: Thread;
}

/** Whether a thread is on a file. Where there is one repository, the thread names none. */
export const isOn = (t: Thread, { path, folder }: { path: string; folder: string }) => t.path === path && (!t.folder || t.folder === folder);

/** The comments on a file that the person wrote and no agent has got. */
export const toSend = (threads: Thread[], file: { path: string; folder: string }) => ownUnsent(threads.filter((t) => isOn(t, file)));

/** The threads to show beside the text of a spec, from the top down. */
export function besideText(threads: Thread[], shown: Shown): Beside[] {
  return threads
    .filter((t) => isOn(t, shown) && t.from > 0)
    .map((t) => ({ id: t.id, from: Math.max(1, t.from - shown.above), to: Math.max(1, t.to - shown.above), resolved: t.state === 'resolved', thread: t }))
    .sort((a, b) => a.from - b.from || a.id.localeCompare(b.id));
}

/** The room between two cards. */
const GAP = 8;

/**
 * Where each card goes: at the height of its lines, or under the card above it
 * when there is no room. Nothing starts above `from`.
 */
export function stacked(cards: { id: string; top: number; height: number }[], from = 0): Map<string, number> {
  const tops = new Map<string, number>();
  let free = from;
  for (const card of [...cards].sort((a, b) => a.top - b.top)) {
    const top = Math.max(card.top, free);
    tops.set(card.id, top);
    free = top + card.height + GAP;
  }
  return tops;
}
