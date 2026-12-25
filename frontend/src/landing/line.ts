// The line of a repository: the accepted tasks whose work is on its way onto its
// branch, one after the other. The server stores with each task where it stands.
import type { LandingIn, Task } from '../api/types.gen';
import { nth } from '../lib/format';
import { LANDING_STEP, type Tone } from '../lib/labels';

type Landing = Pick<Task, 'status' | 'landing' | 'targets'>;

const placesOf = (task: Landing): [string, LandingIn][] => (task.status === 'committing' ? Object.entries(task.landing?.in ?? {}) : []);
/** The folders in which nothing lands until somebody has decided something. */
export const heldFolders = (task: Landing): string[] => placesOf(task).filter(([, at]) => at.held).map(([folder]) => folder);

/** What is done with the work of a task now, or its place in the line of a folder. */
const goesOn = (task: Landing, place = 0) => (task.landing?.step ? LANDING_STEP[task.landing.step] : place ? nth(place) : 'Accepted');

/**
 * How far a task is that lands. Of several repositories the one with the longest
 * line counts, because the task waits for that. The branch is not known for a
 * folder that is no repository, and for a task of an earlier version.
 */
export function standing(task: Landing): { text: string; tone: Tone } {
  const [held] = heldFolders(task);
  const branch = (folder: string, word: string) => (task.targets?.[folder] ? ` ${word} ${task.targets[folder]}` : '');
  if (held) return { text: `Nothing lands${branch(held, 'on')} now`, tone: 'warn' };
  const [folder, { place }] = placesOf(task).sort(([, a], [, b]) => (b.place ?? 0) - (a.place ?? 0))[0] ?? ['', {}];
  const text = goesOn(task, place);
  if (task.landing?.step || !place) return { text, tone: 'run' };
  return { text: `${text}${branch(folder, 'for') || ' in line'}`, tone: 'neutral' };
}

/** Whether the work is in pull requests and has nothing to wait for but their merge. */
export const waitsForHost = (task: Landing): boolean => task.status === 'waiting' && !!task.landing?.on_host && !task.landing.stop;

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
