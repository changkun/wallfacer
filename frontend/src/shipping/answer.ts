// What the heading of the page Shipping says about a repository: how much of it is not
// released, or that everything is.
import { plural } from '../lib/format';
import type { Repository } from './facts';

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

export interface Answer {
  /** The number that is drawn large. Without one, the text says it all. */
  figure?: number;
  text: string;
  /** The version that the text ends with. */
  tag?: string;
  /** There is nothing to do. */
  done?: true;
}

/** The server draws the course of so many days where nothing was released. */
const DAYS = 30;

export function answerOf(r: Repository): Answer {
  const tag = r.releases[0]?.tag;
  const words = (n: number) => plural(n, 'commit').replace(/^\S+ /, '');
  if (!releases(r)) {
    const lately = r.course.kinds.reduce((n, k) => n + k.commits, 0);
    return lately ? { figure: lately, text: `${words(lately)} on ${r.branch} in ${DAYS} days` } : { text: `Nothing new on ${r.branch} in ${DAYS} days` };
  }
  if (!r.waiting_total) return { text: 'Everything is released', done: true };
  return tag ? { figure: r.waiting_total, text: `${words(r.waiting_total)} since`, tag } : { figure: r.waiting_total, text: `${words(r.waiting_total)}, nothing released yet` };
}
