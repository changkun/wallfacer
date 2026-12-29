// What a release dialog begins with, from what waits in the repository.
import { plural } from '../lib/format';
import type { Repository } from './facts';

/** What will be in a release of that commit of the branch: what came with it and before it, as far as the page has it. */
export function included(repository: Repository, commit: string) {
  const from = repository.waiting.findIndex((c) => c.came_with === commit);
  return from < 0 ? [] : repository.waiting.slice(from);
}

export const commitsOf = (changes: Repository['waiting']) => changes.reduce((n, c) => n + c.commits, 0);

/** How many commits a release of that commit has. The page has only the newest of a long list. */
export const commitsIn = (repository: Repository, commit: string) => commitsOf(included(repository, commit)) + repository.waiting_total - commitsOf(repository.waiting);

/** The newest change of each commit that can be released: the newest one that passed, and older ones that did. */
export function releasable(repository: Repository) {
  const from = repository.waiting.findIndex((c) => c.came_with === repository.releasable);
  return repository.waiting.slice(Math.max(from, 0)).filter((c, i, all) =>
    (c.came_with === repository.releasable || c.checks === 'passed') && all[i - 1]?.came_with !== c.came_with);
}

/** One line for each piece of work, the newest first. */
export function notesOf(repository: Repository, commit: string): string {
  const changes = included(repository, commit);
  const more = commitsIn(repository, commit) - commitsOf(changes);
  return [...changes.map((c) => c.title), ...(more ? [`${plural(more, 'earlier commit')}`] : [])].map((line) => `- ${line}`).join('\n');
}

/** Whether git takes it as the name of a tag; the server has the last word. */
export const isTag = (name: string) => /^[0-9A-Za-z][0-9A-Za-z._/+-]*$/.test(name);
