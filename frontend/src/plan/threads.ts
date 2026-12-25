// The comments on specs, as the server sends them: a thread hangs on lines of
// a spec, and the server says where those lines are now.
import type { SpecComment, SpecCommentThread } from '../api/types';

export const isResolved = (t: SpecCommentThread) => t.resolved || t.status === 'resolved';
const isLost = (t: SpecCommentThread) => t.orphaned || t.status === 'orphaned' || t.line <= 0;
/** Filed away by a person: answered, or no longer of interest. */
const isDone = (t: SpecCommentThread) => isResolved(t) || t.status === 'outdated';

/** The threads to show beside the text of a spec, from the top down. */
export function besideText(threads: SpecCommentThread[], path: string, resolved: boolean): SpecCommentThread[] {
  return threads
    .filter((t) => t.spec_path === path && !isLost(t) && t.status !== 'outdated' && (resolved || !isResolved(t)))
    .sort((a, b) => a.line - b.line || a.created_at.localeCompare(b.created_at));
}

/** Threads of any spec whose lines are gone, and that nobody has filed away. */
export const withoutPlace = (threads: SpecCommentThread[]) => threads.filter((t) => isLost(t) && !isDone(t));

/** How many open threads were written about another version of the text. */
export const outOfStep = (threads: SpecCommentThread[]) => threads.filter((t) => (isLost(t) || t.outdated) && !isDone(t)).length;

/** The first comment and the answers to it, in the order they were written. */
export function conversation(t: SpecCommentThread): SpecComment[] {
  return [...t.comments ?? []].sort((a, b) => Number(!!a.parent_id) - Number(!!b.parent_id) || a.created_at.localeCompare(b.created_at));
}

/** Two letters for a person without a picture. */
export function initials(name: string): string {
  const parts = name.split(/[\s@._-]+/).filter(Boolean);
  return (parts.length > 1 ? parts[0][0] + parts[1][0] : (parts[0] ?? '?').slice(0, 2)).toUpperCase();
}

/**
 * Where each card goes: at the height of its lines, or under the card above it
 * when there is no room. Nothing starts above `from`.
 */
export function stacked(cards: { id: string; top: number; height: number }[], from = 0, gap = 8): Map<string, number> {
  const tops = new Map<string, number>();
  let free = from;
  for (const card of [...cards].sort((a, b) => a.top - b.top)) {
    const top = Math.max(card.top, free);
    tops.set(card.id, top);
    free = top + card.height + gap;
  }
  return tops;
}
