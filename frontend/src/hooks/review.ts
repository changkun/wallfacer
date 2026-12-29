// The ways in which other agents review the work of a task, and the one that a workspace has set.
import type { Hook, ReviewMethod, Task, Workspace } from '../api/types.gen';
import { REVIEW_METHOD } from '../lib/labels';
import { listOf, reviewIn } from './hooks';

const HINTS: Record<ReviewMethod, string> = {
  one: 'An agent that did not write the change',
  consensus: 'Several reviewers vote',
  debate: 'The agent answers the reviewers',
};

export const REVIEWS = (Object.keys(REVIEW_METHOD) as ReviewMethod[]).map((method) => ({ method, label: REVIEW_METHOD[method], hint: HINTS[method] }));

/** How the work in these repositories is reviewed when nobody chooses: as the first of them has it, else by one reviewer. */
export function usualReview(workspace: Workspace | undefined, folders: string[]): ReviewMethod {
  return (workspace && reviewIn([...folders].sort().flatMap((folder) => listOf(workspace, folder, 'landing'))))?.review ?? 'one';
}

/** How many reviewers there are when nobody has chosen any, and how many there can be. */
const USUAL: Record<ReviewMethod, number> = { one: 1, consensus: 3, debate: 1 };
export const LEAST: Record<ReviewMethod, number> = { one: 1, consensus: 2, debate: 1 };
export const MOST = 7;

/** The model of each reviewer, empty for one that the server chooses. */
export const reviewersOf = ({ review, reviewers }: Hook): string[] => (reviewers?.length ? reviewers : Array<string>(USUAL[review!]).fill(''));

/** The review with these reviewers, which it has without a word when they are the usual ones. */
export function withReviewers(hook: Hook, reviewers: string[]): Hook {
  const { reviewers: _, ...others } = hook;
  return reviewers.length === USUAL[hook.review!] && reviewers.every((model) => !model) ? others : { ...others, reviewers };
}

/** Whether other agents review the work of a task now. */
export const isReviewing = (task: Pick<Task, 'hooks'>): boolean => !!task.hooks?.some((run) => run.kind === 'review' && !run.outcome);
