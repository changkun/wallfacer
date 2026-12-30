// The line of a repository: the accepted tasks whose work is on its way onto its
// branch, one after the other. The server stores with each task where it stands.
import type { LandingIn, LandingStop, Task } from '../api/types.gen';
import { isReviewing } from '../hooks/review';
import { t } from '../i18n';
import { nth } from '../lib/format';
import { LANDING_STEP, type Tone } from '../lib/labels';

type Landing = Pick<Task, 'status' | 'landing' | 'targets' | 'hooks'>;

const placesOf = (task: Landing): [string, LandingIn][] => (task.status === 'committing' ? Object.entries(task.landing?.in ?? {}) : []);
/** The folders in which nothing lands until somebody has decided something. */
export const heldFolders = (task: Landing): string[] => placesOf(task).filter(([, at]) => at.held).map(([folder]) => folder);

/** What is done with the work of a task now, or its place in the line of a folder. */
function goesOn(task: Landing, place = 0): string {
  if (isReviewing(task)) return t('Reviewing');
  return task.landing?.step ? LANDING_STEP[task.landing.step] : place ? nth(place) : t('Queued');
}

/**
 * How far a task is that lands. Of several repositories the one with the longest
 * line counts, because the task waits for that. The branch is not known for a
 * folder that is no repository.
 */
export function standing(task: Landing): { text: string; tone: Tone } {
  const [held] = heldFolders(task);
  if (held) return { text: task.targets?.[held] ? t('Merging into {0} paused', task.targets[held]) : t('Merging paused'), tone: 'warn' };
  const [folder, { place }] = placesOf(task).sort(([, a], [, b]) => (b.place ?? 0) - (a.place ?? 0))[0] ?? ['', {}];
  const text = goesOn(task, place);
  if (task.landing?.step || !place) return { text, tone: 'run' };
  return { text: task.targets?.[folder] ? t('{0} for {1}', text, task.targets[folder]) : t('{0} in queue', text), tone: 'neutral' };
}

/** Whether the work is in pull requests and has nothing to wait for but their merge. */
export const waitsForHost = (task: Landing): boolean => task.status === 'waiting' && !!task.landing?.on_host && !task.landing.stop;

/** Whether the merge was stopped for a person to look at the changes, and nothing has failed. */
export const asksToLook = (stop: LandingStop): boolean => stop.problem === 'look' || stop.problem === 'resolved';

/** The numbers of the pull requests of a task that have not ended, as in "#8 and #12". */
export function openPulls(task: Pick<Task, 'pulls'>): string[] {
  return Object.values(task.pulls ?? {}).filter((p) => !p.merged && !p.closed).map((p) => `#${p.number}`);
}

/** Whether it is still time to take the task out: nobody else has its work yet. */
export function canLeave(task: Landing): boolean {
  const { step } = task.landing ?? {};
  return task.status === 'committing' && step !== 'publish' && step !== 'here' && !placesOf(task).some(([, at]) => at.done);
}

/** The tasks that land in a folder, the first one first, and how far each is. */
export const lineIn = <T extends Landing>(folder: string, tasks: readonly T[]): { task: T; text: string }[] => tasks
  .flatMap((task) => placesOf(task).filter(([at]) => at === folder).map(([, { place = 0 }]) => ({ task, place, text: goesOn(task, place) })))
  .sort((a, b) => a.place - b.place);
