// What waits for a press of this person, and what goes its way without one. The server says of
// each which of the two it is.
import { downOf, type State } from '../production/production';
import type { Coming, Page, Repository } from './facts';

export interface Work { work: Coming; repository: Repository }

const worksOf = (page: Page): Work[] => [...page.coming, ...page.others].flatMap((work) => {
  const repository = page.repositories.find((r) => r.name === work.repository);
  return repository ? [{ work, repository }] : [];
});

/** What needs nobody at present: what an agent repairs, and what is on its way to the branch of one repository. */
export function onItsWay(page: Page, production: State | undefined, folder: string) {
  const parts = {
    down: production ? downOf(production).filter((d) => d.note.repair && !d.note.waits) : [],
    failing: page.repositories.flatMap((r) => (r.folder === folder && r.failure && !r.failure.waits ? [r.failure] : [])),
    works: worksOf(page).filter((w) => w.repository.folder === folder && !w.work.waits),
  };
  return { ...parts, any: Object.values(parts).some((list) => list.length) };
}

/** Everything that waits for the person, in all repositories, and how much that is. */
export function needsOf(page: Page, production: State | undefined) {
  const down = production ? downOf(production) : [];
  const needs = {
    down: down.filter((d) => d.note.waits),
    failing: page.repositories.flatMap((repository) => (repository.failure?.waits ? [{ repository, failure: repository.failure }] : [])),
    unreleased: page.repositories.flatMap((repository) => (repository.failed_release ? [{ repository, failed: repository.failed_release }] : [])),
    errors: (production?.errors ?? []).filter((note) => note.waits && !down.some((d) => d.note === note)),
    works: worksOf(page).filter((w) => w.work.waits),
    deployments: page.repositories.flatMap(({ folder, deployed }) => deployed.filter((d) => d.waits).map((deployment) => ({ folder, deployment }))),
  };
  return { ...needs, count: Object.values(needs).reduce((n, list) => n + list.length, 0) };
}
