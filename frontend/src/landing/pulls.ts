// The pull requests of a task: those that its work is in now, and those through which work of it
// was merged before. A task whose work was merged without one has none.
import type { Task } from '../api/types';
import type { PullRef, PullState } from '../api/types.gen';

export interface TaskPullRef extends Pick<PullRef, 'id' | 'number' | 'url'> {
  folder: string;
  state: PullState;
  /** The last commit of the work that was merged with it. */
  landed?: string;
}

type Shipped = Pick<Task, 'status' | 'pulls' | 'merges'>;

/** What has become of one, as far as GitHub has said so. */
export const pullState = ({ merged, closed }: PullRef): PullState => (merged ? 'merged' : closed ? 'closed' : 'open');

/**
 * All of them, in the order of their folders, those of one folder from the first to the last. One
 * that was closed belongs to the task only until the work is merged in another way.
 */
export function pullsOf({ status, pulls, merges = [] }: Shipped): TaskPullRef[] {
  const named = (refs: Record<string, PullRef> | undefined, commits?: Record<string, string>) => Object.entries(refs ?? {})
    .map(([folder, ref]): TaskPullRef => ({ folder, id: ref.id, number: ref.number, url: ref.url, state: pullState(ref), landed: commits?.[folder] }));
  const now = named(pulls);
  // A merge keeps one as it was then, and what became of it later is with the task.
  const kept = merges.flatMap((m) => named(m.pulls, m.commits)).map((p) => ({ ...p, state: now.find(({ id }) => id === p.id)?.state ?? p.state }));
  const all = [...kept.filter((p) => p.state !== 'closed'), ...now.filter((p) => status !== 'done' || p.state !== 'closed')];
  return all.filter((p, i) => all.findIndex(({ id }) => id === p.id) === i).sort((a, b) => (a.folder < b.folder ? -1 : a.folder > b.folder ? 1 : 0));
}

/**
 * Those for a card or a line of a list, one for each folder at most: the open one, and once the
 * task is done the one through which its work got where it is.
 */
export function currentPulls(task: Shipped & Pick<Task, 'commit_hashes'>): TaskPullRef[] {
  const isLast = ({ folder, landed }: TaskPullRef) => !landed || landed === (task.commit_hashes?.[folder] ?? landed);
  const now = pullsOf(task).filter((p) => p.state === 'open' || (p.state === 'merged' && task.status === 'done' && isLast(p)));
  return now.filter((p, i) => now[i + 1]?.folder !== p.folder);
}

/** The numbers of those that its work is in now and that have not ended, as in "#8" and "#12". */
export const openPulls = ({ pulls }: Pick<Task, 'pulls'>): string[] => Object.values(pulls ?? {}).filter((p) => pullState(p) === 'open').map((p) => `#${p.number}`);
