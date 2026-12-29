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

const worksOf = (page: Page): Work[] => [...page.coming, ...page.others].flatMap((work) => {
  const repository = page.repositories.find((r) => r.name === work.repository);
  return repository ? [{ work, repository }] : [];
});

/** What needs nobody at present: what an agent repairs, and what is on its way to the branch of one repository. */
export function onItsWay(page: Page, production: State | undefined, folder: string) {
  const parts = {
    down: production ? downOf(production).filter((d) => d.note.repair && !waitsForMe(d.note)) : [],
    failing: page.repositories.flatMap((r) => (r.folder === folder && r.failure?.repair ? [r.failure] : [])),
    works: worksOf(page).filter((w) => w.repository.folder === folder && !needsPerson(w)),
  };
  return { ...parts, any: Object.values(parts).some((list) => list.length) };
}

/** Everything that waits for the person, in all repositories, and how much that is. */
export function needsOf(page: Page, production: State | undefined) {
  const down = production ? downOf(production) : [];
  const needs = {
    down: down.filter((d) => waitsForMe(d.note)),
    failing: page.repositories.flatMap((repository) => (repository.failure && !repository.failure.repair ? [{ repository, failure: repository.failure }] : [])),
    unreleased: page.repositories.flatMap((repository) => (repository.failed_release ? [{ repository, failed: repository.failed_release }] : [])),
    errors: (production?.errors ?? []).filter((note) => waitsForMe(note) && !down.some((d) => d.note === note)),
    works: worksOf(page).filter(needsPerson),
    deployments: page.repositories.flatMap(({ folder, deployed }) => deployed.filter((d) => d.waits).map((deployment) => ({ folder, deployment }))),
  };
  return { ...needs, count: Object.values(needs).reduce((n, list) => n + list.length, 0) };
}
