// What waits for a press of this person, and what goes its way without one.
import { factOf, mergeable, type Coming, type Page, type Repository } from './facts';

export interface Work { work: Coming; repository: Repository }

function needsPerson({ work: { pull, task }, repository }: Work): boolean {
  if (!pull) return false;
  if (pull.waits_for_me) return true;
  // Its author sees to the work of others.
  if (!task) return false;
  return pull.tell || (mergeable(pull) && pull.merge === 'now') || (pull.update && !!factOf({ pull, place: 0 }, repository.branch).behind);
}

const worksOf = (page: Page, works: Coming[]): Work[] => works.flatMap((work) => {
  const repository = page.repositories.find((r) => r.name === work.repository);
  return repository ? [{ work, repository }] : [];
});

/** The work on its way to a branch, by whether it needs the person. */
export function sorted(page: Page) {
  const own = worksOf(page, page.coming);
  const others = worksOf(page, page.others);
  return {
    needing: [...own, ...others].filter(needsPerson),
    own: own.filter((w) => !needsPerson(w)),
    others: others.filter((w) => !needsPerson(w)),
  };
}

/** The deployments that somebody has to approve. */
export const approvals = (page: Page) => page.repositories.flatMap((r) => r.deployed.filter((d) => d.waits));
