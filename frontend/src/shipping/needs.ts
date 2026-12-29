// What waits for a press of this person, and what goes its way without one.
import { downOf, waitsForMe, type State } from '../production/production';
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

/** What is on its way to the branch of one repository and needs nobody at present. */
export function onItsWay(page: Page, folder: string) {
  const goes = (works: Coming[]) => worksOf(page, works).filter((w) => w.repository.folder === folder && !needsPerson(w));
  return { own: goes(page.coming), others: goes(page.others) };
}

/** Everything that waits for the person, in all repositories. */
export function needsOf(page: Page, production: State | undefined) {
  const down = production ? downOf(production) : [];
  const needs = {
    down,
    failing: page.repositories.flatMap((repository) => (repository.failure ? [{ repository, failure: repository.failure }] : [])),
    unreleased: page.repositories.flatMap((repository) => (repository.failed_release ? [{ repository, failed: repository.failed_release }] : [])),
    errors: (production?.errors ?? []).filter((note) => waitsForMe(note) && !down.some((d) => d.note === note)),
    works: [...worksOf(page, page.coming), ...worksOf(page, page.others)].filter(needsPerson),
    deployments: page.repositories.flatMap((r) => r.deployed.filter((d) => d.waits)),
  };
  return { ...needs, any: Object.values(needs).some((list) => list.length) };
}
