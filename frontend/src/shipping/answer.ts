// How a repository stands on the page Shipping: how much of it can go out, or that everything
// has.
import { t, tn } from '../i18n';
import type { Repository } from './facts';
import { commitsOf, included } from './release';

/** Some repositories make no releases, and what is on the branch is all there is. */
export const releases = (r: Repository) => r.by_tag || r.releases.length > 0;

/** Why nothing of a repository can be released now, or ''. */
export function whyNot(r: Repository): string {
  if (!r.by_tag || r.releasing || !r.waiting.length) return '';
  if (r.by_owners === 'never') return t('Only owners of your organization can release.');
  if (r.releasable) return '';
  const last = r.releases[0]?.tag;
  return last ? t('No commit after {0} has passed its checks.', last) : t('No commit has passed its checks.');
}

/** How many tasks have made that. */
const tasksIn = (changes: Repository['waiting']): number => (
  // A record names a task by the beginning of its id.
  new Set(changes.flatMap((c) => [...c.entries.map((e) => e.task), ...(c.task ? [c.task.id.slice(0, 8)] : [])])).size);

/** How much work that is, in tasks: "9 tasks". What no task has made is only known in commits. */
export function amountOf(changes: Repository['waiting']): string {
  const tasks = tasksIn(changes);
  return tasks ? tn(tasks, '{0} task', '{0} tasks') : tn(commitsOf(changes), '{0} commit', '{0} commits');
}

/** What a release made now would bring, or all that waits where none can be made. */
export function readyOf(r: Repository): { changes: Repository['waiting']; canGo: boolean } {
  const ready = r.by_tag && !whyNot(r) ? included(r, r.releasable) : [];
  return ready.length ? { changes: ready, canGo: true } : { changes: r.waiting, canGo: false };
}

/** The same in words: "9 tasks to release", "3 commits not released" */
function readyText(r: Repository): string {
  const { changes, canGo } = readyOf(r);
  const [tasks, commits] = [tasksIn(changes), commitsOf(changes)];
  if (canGo) return tasks ? tn(tasks, '{0} task to release', '{0} tasks to release') : tn(commits, '{0} commit to release', '{0} commits to release');
  return tasks ? tn(tasks, '{0} task not released', '{0} tasks not released') : tn(commits, '{0} commit not released', '{0} commits not released');
}

export interface Answer {
  text: string;
  /** What is not said at once. */
  hint?: string;
}

export function answerOf(r: Repository): Answer {
  if (!releases(r)) return { text: t('Commits') };
  if (!r.waiting_total) return { text: t('Nothing to release') };
  const last = r.releases[0]?.tag;
  const hint = last ? tn(r.waiting_total, '{0} commit since {1}', '{0} commits since {1}', last) : tn(r.waiting_total, '{0} commit since the beginning', '{0} commits since the beginning');
  return { text: readyText(r), hint };
}
