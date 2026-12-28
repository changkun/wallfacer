// What the heading of the Shipping page says: what users do not have yet, since when, and
// whether it can be released.
import { ago, date, plural } from '../lib/format';
import type { Page, Repository } from './facts';

export interface Answer { title: string; about: string }

const DAYS = 7;

/** Some repositories make no releases, and what is on the branch is all there is. */
export const releases = (r: Repository) => r.by_tag || r.releases.length > 0;

/** Why nothing of a repository can be released now, or ''. */
export function whyNot(r: Repository): string {
  if (!r.by_tag || r.releasing || !r.waiting.length) return '';
  if (r.by_owners === 'never') return 'Only owners of your organization make releases.';
  if (r.releasable) return '';
  const last = r.releases[0]?.tag;
  return last ? `No commit after ${last} has passed its checks.` : 'No commit has passed its checks.';
}

function checksOf(r: Repository): string {
  // That they fail is said by the notice of the branch.
  if (r.checks === 'running') return 'The checks run.';
  return r.checks === 'passed' ? 'The checks passed.' : '';
}

/** Commits that belong to no task. */
const others = (r: Repository) => r.waiting.length - r.waiting_tasks;
function notReleased(tasks: number, commits: number): string {
  const n = tasks || commits;
  return `${plural(n, tasks ? 'task' : 'commit')} ${n === 1 ? 'is' : 'are'} not released`;
}
const lately = (r: Repository, now: number) => r.waiting.filter((c) => now - Date.parse(c.at) < DAYS * 24 * 60 * 60 * 1000).length;
const cameIn = (n: number, branch: string) => `${n ? plural(n, 'change') : 'Nothing new'} on ${branch} in the last ${DAYS} days`;

/** What is to be said about one repository. */
export function answerOf(r: Repository, now: number): Answer {
  const words = (...sentences: string[]) => sentences.filter(Boolean).join(' ');
  if (!releases(r)) {
    const last = r.waiting[0];
    return { title: cameIn(lately(r, now), r.branch), about: words(last ? `The last one came ${ago(last.at, now)}.` : '', checksOf(r)) };
  }
  const newest = r.releases[0];
  if (!r.waiting.length) return { title: 'Everything is released', about: words(newest ? `${newest.tag}, ${date(newest.at, now)}, has all that is on ${r.branch}.` : '', checksOf(r)) };
  const more = r.waiting_tasks && others(r) ? `And ${plural(others(r), 'other commit')}, on` : 'On';
  const since = newest ? ` since ${newest.tag}, ${date(newest.at, now)}` : '. Nothing has been released yet';
  return { title: notReleased(r.waiting_tasks, others(r)), about: words(`${more} ${r.branch}${since}.`, whyNot(r) || checksOf(r)) };
}

/** What is to be said about all repositories together. */
export function answerOfAll({ repositories }: Page, now: number): Answer {
  if (repositories.length === 1) return answerOf(repositories[0]!, now);
  const releasing = repositories.filter(releases);
  if (!releasing.length) return { title: cameIn(repositories.reduce((n, r) => n + lately(r, now), 0), 'their branches'), about: '' };
  const waiting = releasing.filter((r) => r.waiting.length);
  if (!waiting.length) return { title: 'Everything is released', about: '' };
  const sum = (of: (r: Repository) => number) => waiting.reduce((n, r) => n + of(r), 0);
  const names = waiting.map((r) => r.name);
  return { title: notReleased(sum((r) => r.waiting_tasks), sum(others)), about: `In ${[names.slice(0, -1).join(', '), names.at(-1)].filter(Boolean).join(' and ')}.` };
}
