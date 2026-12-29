// How a repository stands on the page Shipping: how much of it can go out, or that everything
// has.
import { count, plural } from '../lib/format';
import type { Repository } from './facts';
import { commitsOf, included } from './release';

/** Some repositories make no releases, and what is on the branch is all there is. */
export const releases = (r: Repository) => r.by_tag || r.releases.length > 0;

/** Why nothing of a repository can be released now, or ''. */
export function whyNot(r: Repository): string {
  if (!r.by_tag || r.releasing || !r.waiting.length) return '';
  if (r.by_owners === 'never') return 'Only owners of your organization can release.';
  if (r.releasable) return '';
  const last = r.releases[0]?.tag;
  return last ? `No commit after ${last} has passed its checks.` : 'No commit has passed its checks.';
}

/** How much work that is, in tasks: "9 tasks". What no task has made is only known in commits. */
export function amountOf(changes: Repository['waiting']): string {
  // A record names a task by the beginning of its id.
  const tasks = new Set(changes.flatMap((c) => [...c.entries.map((e) => e.task), ...(c.task ? [c.task.id.slice(0, 8)] : [])])).size;
  return tasks ? plural(tasks, 'task') : plural(commitsOf(changes), 'commit');
}

/** How much a release made now would bring, or all that waits where none can be made. */
export function readyOf(r: Repository): { amount: string; canGo: boolean } {
  const ready = r.by_tag && !whyNot(r) ? included(r, r.releasable) : [];
  return ready.length ? { amount: amountOf(ready), canGo: true } : { amount: amountOf(r.waiting), canGo: false };
}

export interface Answer {
  text: string;
  /** What is not said at once. */
  hint?: string;
}

export function answerOf(r: Repository): Answer {
  if (!releases(r)) return { text: 'Commits' };
  if (!r.waiting_total) return { text: 'Nothing to release' };
  const { amount, canGo } = readyOf(r);
  const hint = `${count(r.waiting_total)} ${r.waiting_total === 1 ? 'commit' : 'commits'} since ${r.releases[0]?.tag ?? 'the beginning'}`;
  return { text: `${amount} ${canGo ? 'to release' : 'not released'}`, hint };
}
