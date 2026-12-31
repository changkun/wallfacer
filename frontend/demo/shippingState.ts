// What is on its way to the users of agentlog: pull requests, what is merged and not released, and
// the releases.
import type { ShippingChange, ShippingComing, ShippingPage, Task } from '../src/api/types.gen';
import { PULLS } from './stories/changes';

const at = () => new Date().toISOString();
const commit = () => Array.from(crypto.getRandomValues(new Uint8Array(20)), (n) => n.toString(16).padStart(2, '0')).join('');

/** The pull requests stand for themselves, because the board has its tasks in another state. */
export const onItsWay = (page: ShippingPage): ShippingPage => ({
  ...page,
  coming: page.coming.filter((c) => c.pull).map((c) => ({ ...c, task: null, pull: c.pull && { ...c.pull, title: PULLS[c.pull.number]?.title ?? c.pull.title } })),
});

export const pullOf = (page: ShippingPage, number: number): ShippingComing | undefined => [...page.coming, ...page.others].find((c) => c.pull?.number === number);

/** What kind of change it is, as its commit says. The recording has it beside what the console reads. */
type Kinded = ShippingChange & { kind?: string };
const kindOf = (change: Kinded) => change.kind ?? '';

interface Merged { title: string; kind: string; pull?: number; task?: Task; tested?: string }

/** Puts what was merged at the top of what waits for a release. Its checks still run. */
export function merged(page: ShippingPage, { title, kind, pull = 0, task, tested = 'by an agent, `make check`' }: Merged): ShippingChange {
  const id = commit();
  const change: Kinded = {
    task: task ? { id: task.id, title } : null, title, commit: id, came_with: id, at: at(), checks: 'running', author: 'Changkun Ou', commits: 1, pull, kind, breaking: false,
    entries: [{ task: task?.id.slice(0, 8) ?? '', title, by: 'Changkun Ou', tested, reviewed: '', looked_at: '', except: [] }],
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
