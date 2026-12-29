// What a release dialog begins with, from what waits in the repository.
import type { Repository } from './facts';
import { housekeeping, isFeature } from './kinds';
import { titleOf } from './record';

/** What will be in a release of that commit of the branch: what came with it and before it, as far as the page has it. */
export function included(repository: Repository, commit: string) {
  const from = repository.waiting.findIndex((c) => c.came_with === commit);
  return from < 0 ? [] : repository.waiting.slice(from);
}

export const commitsOf = (changes: Repository['waiting']) => changes.reduce((n, c) => n + c.commits, 0);

/** The newest change of each commit that can be released: the newest one that passed, and older ones that did. */
export function releasable(repository: Repository) {
  const from = repository.waiting.findIndex((c) => c.came_with === repository.releasable);
  return repository.waiting.slice(Math.max(from, 0)).filter((c, i, all) =>
    (c.came_with === repository.releasable || c.checks === 'passed') && all[i - 1]?.came_with !== c.came_with);
}

/**
 * The version that a release of that commit is by its changes: the middle number for a
 * feature, the first for what others have to follow, and the last for everything else. While
 * the first number is 0, the middle one stands for what others have to follow as well.
 */
export function versionOf(repository: Repository, commit: string): string {
  const [patch = '', minor = patch, major = minor] = repository.next;
  const changes = included(repository, commit);
  if (changes.some((c) => c.breaking)) return /(?:^|\D)0\.\d+\.\d+$/.test(minor) ? minor : major;
  return changes.some((c) => isFeature(c.kind)) ? minor : patch;
}

/**
 * One line for each piece of work, the newest first. What nobody made a task for and is by
 * its kind of no matter for the users stays out, unless there is nothing else.
 */
export function notesOf(repository: Repository, commit: string): string {
  const changes = included(repository, commit);
  const told = changes.filter((c) => c.task || c.entries.length || c.breaking || !housekeeping(c.kind));
  return [...new Set((told.length ? told : changes).map(titleOf))].map((line) => `- ${line}`).join('\n');
}

/** Whether git takes it as the name of a tag; the server has the last word. */
export const isTag = (name: string) => /^[0-9A-Za-z][0-9A-Za-z._/+-]*$/.test(name);
