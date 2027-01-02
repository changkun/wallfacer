// What is on its way to the users of agentlog: pull requests, what is merged and not released, and
// the releases.
import type { PullRef, ShippingChange, ShippingComing, ShippingPage, ShippingPull, ShippingStage, ShippingWay, Task } from '../src/api/types.gen';
import { REPOSITORY } from './outside';
import { PULLS } from './stories/changes';

const at = () => new Date().toISOString();
/** The ID of a commit that the demo has made up. */
export const commitId = () => Array.from(crypto.getRandomValues(new Uint8Array(20)), (n) => n.toString(16).padStart(2, '0')).join('');

/** One that is ready to merge, and that no task has made. */
const READY = 40;

/**
 * The pull requests as the board has their tasks. The recording has that of a task that an agent
 * still works on as ready, which one without a task is here.
 */
export function onItsWay(page: ShippingPage, tasks: Task[]): ShippingPage {
  const landed = (change: ShippingChange): ShippingChange => {
    const [commit = change.commit] = Object.values(tasks.find((t) => t.id === change.task?.id)?.commit_hashes ?? {});
    return { ...change, commit, came_with: change.came_with === change.commit ? commit : change.came_with };
  };
  const coming = page.coming.flatMap((c): ShippingComing[] => {
    if (!c.pull) return [];
    const its = { ...c, pull: { ...c.pull, title: c.task?.title ?? c.pull.title } };
    if (!c.pull.ready) return [its];
    const { review: _, merge: __, ...pull } = its.pull;
    return [
      { ...c, task: null, pull: { ...c.pull, number: READY, url: `${REPOSITORY}/pull/${READY}`, title: PULLS[READY].title! } },
      { ...its, waits: false, pull: { ...pull, ready: false, checks: { ...pull.checks, passed: pull.checks.passed - 2, running: 2, state: 'running' } } },
    ];
  });
  return { ...page, coming, repositories: page.repositories.map((r) => ({ ...r, waiting: r.waiting.map(landed) })) };
}

const refOf = ({ number, url }: Pick<ShippingPull, 'number' | 'url'>): PullRef => ({ id: `PR_${number}`, number, url });

/** The tasks with the pull requests that Shipping has for them. */
export function withPulls(tasks: Task[], page: ShippingPage): Task[] {
  const [{ folder, waiting }] = page.repositories;
  return tasks.map((task) => {
    if (task.pulls) return task;
    const open = page.coming.find((c) => c.task?.id === task.id)?.pull;
    if (open) return { ...task, pulls: { [folder]: refOf(open) } };
    const change = waiting.find((c) => c.task?.id === task.id && c.pull);
    const merged = task.commit_hashes?.[folder];
    return change && merged ? mergedBy(task, folder, { ...refOf({ number: change.pull, url: `${REPOSITORY}/pull/${change.pull}` }), merged }) : task;
  });
}

/** A task with the pull request through which the last of its work was merged. */
export function mergedBy<T extends Pick<Task, 'pulls' | 'merges'>>(task: T, folder: string, pull: PullRef): T {
  const pulls = { [folder]: pull };
  return { ...task, pulls, merges: task.merges?.map((m, i, all) => (i === all.length - 1 ? { ...m, pulls } : m)) };
}

const CHECKED = { passed: 'done', running: 'runs', failed: 'failed', no_result: 'waits' } as const;

/** How far the work of a task has come. */
export function wayOf(page: ShippingPage, id: string): ShippingWay[] {
  const [{ folder, name: repository, branch, waiting }] = page.repositories;
  const at = { folder, repository, branch, place: 0 };
  const open = page.coming.find((c) => c.task?.id === id)?.pull;
  if (open) {
    const review = { approved: 'done', changes_requested: 'failed', needed: 'waits' } as const;
    const stages: ShippingStage[] = [
      { name: 'pull', state: 'done' }, { name: 'pull_checks', state: CHECKED[open.checks.state ?? 'passed'] }, ...(open.review ? [{ name: 'review' as const, state: review[open.review] }] : []),
      { name: 'branch', state: 'ahead' }, { name: 'released', state: 'ahead' },
    ];
    return [{ ...at, commit: '', stages, pull: open }];
  }
  const change = waiting.find((c) => c.task?.id === id);
  if (!change) return [];
  const stages: ShippingStage[] = [
    ...(change.pull ? [{ name: 'pull' as const, state: 'done' as const }] : []), { name: 'branch', state: 'done' }, { name: 'checks', state: CHECKED[change.checks ?? 'passed'] }, { name: 'released', state: 'ahead' },
  ];
  return [{ ...at, commit: change.commit, stages, pull: null }];
}

/** The agent of a task has pushed, and the checks of its pull request pass now. Its review is done once more. */
export function pushed(page: ShippingPage, id: string) {
  page.coming = page.coming.map((c): ShippingComing => {
    if (!c.pull || c.task?.id !== id) return c;
    const { passed, failed, running } = c.pull.checks;
    return { ...c, waits: false, pull: { ...c.pull, checks: { ...c.pull.checks, passed: passed + failed + running, failed: 0, running: 0, state: 'passed' }, review: 'needed', reviews: 0, tell: false } };
  });
}

export const pullOf = (page: ShippingPage, number: number): ShippingComing | undefined => [...page.coming, ...page.others].find((c) => c.pull?.number === number);

/** What kind of change it is, as its commit says. The recording has it beside what the console reads. */
type Kinded = ShippingChange & { kind?: string };
const kindOf = (change: Kinded) => change.kind ?? '';

interface Merged { title: string; kind: string; pull?: number; task?: Task; commit?: string }

/** Puts what was merged at the top of what waits for a release. Its checks still run. */
export function merged(page: ShippingPage, { title, kind, pull = 0, task, commit: id = commitId() }: Merged): ShippingChange {
  const change: Kinded = {
    task: task ? { id: task.id, title } : null, title, commit: id, came_with: id, at: at(), checks: 'running', author: 'Changkun Ou', commits: 1, pull, kind, breaking: false,
    entries: [{ task: task?.id.slice(0, 8) ?? '', title, by: 'Changkun Ou', tested: 'by an agent, `make check`', reviewed: '', looked_at: '', except: [] }],
  };
  const [repository] = page.repositories;
  repository.waiting = [change, ...repository.waiting];
  repository.waiting_total += change.commits;
  repository.checks = 'running';
  return change;
}

/** The checks of the newest commit have passed, so that it can be released. */
export function checked(page: ShippingPage, { commit: id }: ShippingChange) {
  const [repository] = page.repositories;
  for (const change of repository.waiting) if (change.commit === id || change.checks === 'running') change.checks = 'passed';
  repository.checks = 'passed';
  repository.releasable = repository.waiting[0]?.commit ?? '';
}

const KINDS = ['feat', 'fix'];
/** What a release of a commit begins with: its lines, and the version that they ask for. */
export function draftOf(page: ShippingPage, id: string) {
  const [repository] = page.repositories;
  const all = repository.waiting.slice(repository.waiting.findIndex((c) => c.commit === id));
  return {
    version: repository.next[all.some((c) => kindOf(c) === 'feat') ? 1 : 0],
    notes: all.filter((c) => c.task || c.pull || KINDS.includes(kindOf(c))).map((c) => `- ${c.title}`).join('\n'),
  };
}

const following = (version: string): string[] => {
  const [major, minor, patch] = version.slice(1).split('.').map(Number);
  return [`v${major}.${minor}.${patch + 1}`, `v${major}.${minor + 1}.0`, `v${major + 1}.0.0`];
};

/** Makes a release of a commit and all that waits before it. Returns what it has. */
export function release(page: ShippingPage, id: string, tag: string): ShippingChange[] {
  const [repository] = page.repositories;
  const from = repository.waiting.findIndex((c) => c.commit === id);
  const out = repository.waiting.splice(from);
  const count = (list: ShippingChange[]) => list.reduce((n, c) => n + c.commits, 0);
  const kinds = [...new Set(out.map(kindOf))].map((name) => ({ name, commits: count(out.filter((c) => kindOf(c) === name)) }));
  repository.releases = [{ tag, at: at(), tasks: out.filter((c) => c.task).length, url: `${repository.url}/releases/${tag}`, commits: count(out), kinds }, ...repository.releases];
  repository.releases_total++;
  repository.waiting_total = count(repository.waiting);
  repository.next = following(tag);
  repository.releasable = repository.waiting.find((c) => c.checks === 'passed')?.commit ?? '';
  repository.deployed = repository.deployed.map((d) => (d.environment === 'production' ? { ...d, commit: id, at: at() } : d));
  return out;
}
