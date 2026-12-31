// What was merged and released: the lists, a change with its patch and its checks, and the two
// steps that a person takes, the merge of a pull request and a release.
import type { Check, ShippingChange, TaskCommit, TaskDiff } from '../../src/api/types.gen';
import { answerTo } from '../answers';
import { REPOSITORY as HOST } from '../outside';
import { notFound, Refusal } from '../refusal';
import { checked, draftOf, merged, pullOf, release } from '../shippingState';
import { patchOf, pullToReview } from '../stories/changes';
import { FOLDER, type World, now } from '../world';
import type { Table } from './table';

/** How long the tag and its push take. */
const RELEASE_MS = 1500;

const RECORDED = ['v0.4.0', 'v0.3.2'];
/** What came with a release that was made in the demo. */
const released = new Map<string, { at: string; changes: ShippingChange[] }>();
/** How long GitHub works on a release. */
const RUN_MS = 8000;

const LACKS: Record<string, (change: ShippingChange) => boolean> = {
  automation: (c) => c.entries.some((e) => e.by === 'automation'), untested: (c) => c.entries.some((e) => !e.tested),
  except: (c) => c.entries.some((e) => e.except.length > 0), unsaid: (c) => !c.entries.length,
};

async function changesOf(world: World, tag: string): Promise<ShippingChange[]> {
  if (!tag) return world.shipping.repositories[0].waiting;
  if (released.has(tag)) return released.get(tag)!.changes;
  return RECORDED.includes(tag) ? (await answerTo('GET /shipping/changes', `/shipping/changes?folder=${FOLDER}&release=${tag}`)).changes : [];
}

/** A change that somebody opens, and the release that it came with. */
async function find(world: World, commit: string): Promise<[ShippingChange, string]> {
  for (const tag of ['', ...released.keys(), ...RECORDED]) {
    const change = (await changesOf(world, tag)).find((c) => c.commit === commit);
    if (change) return [change, tag];
  }
  throw notFound();
}

const check = (id: number, name: string, state: Check['state'], at: string): Check => ({ id, name, state, required: true, text: '', url: `${HOST}/actions/job/${id}`, started_at: at, ...(state !== 'running' && { ended_at: at }) });
/** The checks of a commit. When one has failed it is the tests. */
function checksOf(state: Check['state'], at: string): Check[] {
  const others = state === 'running' ? 'running' : 'passed';
  return [check(71, 'test', state, at), check(72, 'lint', 'passed', at), check(73, 'build', others, at)];
}

export const shipping: Table = {
  'GET /shipping': ({ world }) => world.shipping,
  'GET /shipping/changes': async ({ world }, { query }) => {
    const all = await changesOf(world, query.get('release') ?? '');
    const lacks = LACKS[query.get('only') ?? ''];
    return { changes: lacks ? all.filter(lacks) : all, next: '' };
  },
  'GET /shipping/releases': () => answerTo('GET /shipping/releases', `/shipping/releases?before=v0.2.0&folder=${FOLDER}`),
  'GET /shipping/commit': async ({ world }, { query }) => {
    const [{ task, checks: _, ...change }, tag] = await find(world, query.get('commit') ?? '');
    const commits = task ? await world.detail<TaskCommit[]>(task.id, 'commits') : [];
    return { ...change, release: tag, text: '', patch: commits.at(-1)?.patch ?? patchOf(change.title), cut: false, tasks: task ? [task] : [] };
  },
  'GET /shipping/checks': async ({ world }, { query }) => {
    const pull = pullOf(world.shipping, Number(query.get('pull')))?.pull;
    const at = now();
    if (pull) return { checks: checksOf(pull.checks.state ?? 'passed', at) };
    const [change] = await find(world, query.get('commit') ?? '');
    return { checks: checksOf(change.checks ?? 'passed', change.at) };
  },
  'GET /shipping/checks/{job}/log': () => answerTo('GET /shipping/checks/{job}/log', `/shipping/checks/71/log?folder=${FOLDER}`),
  'GET /shipping/reviews': (_, { query }) => (['39', '42'].includes(query.get('number') ?? '') ? answerTo('GET /shipping/reviews', `/shipping/reviews?folder=${FOLDER}&number=${query.get('number')}`) : { reviews: [], comments: [], told: [] }),
  'GET /shipping/review': async ({ world }, { query }) => {
    const number = Number(query.get('number'));
    if (number === 39) return answerTo('GET /shipping/review', `/shipping/review?folder=${FOLDER}&number=39`);
    const { pull, task } = pullOf(world.shipping, number) ?? {};
    if (!pull) throw notFound();
    return task ? { ...pullToReview(pull), diff: (await world.detail<TaskDiff>(task.id, 'diff')).diff } : pullToReview(pull);
  },
  'GET /shipping/review/reading': (_, { query }) => (query.get('number') === '39'
    ? answerTo('GET /shipping/review/reading', `/shipping/review/reading?folder=${FOLDER}&number=39`)
    : { reading: null }),

  'POST /shipping/merge': ({ world, board }, { body: { number } }) => {
    const { shipping: page } = world;
    const pull = pullOf(page, number)?.pull;
    if (!pull) throw notFound();
    if (!pull.ready) throw new Refusal(409, 'pull_not_ready', 'This pull request cannot be merged yet.');
    page.coming = page.coming.filter((c) => c.pull?.number !== number);
    // Its checks have passed on the same commit, so the next release can have it at once.
    checked(page, merged(page, { title: pull.title, kind: 'feat', pull: number }));
    board.automate();
    return { status: 'ok' };
  },
  'POST /shipping/tell': ({ world, board }, { body: { number } }) => {
    const { task } = pullOf(world.shipping, number) ?? {};
    if (!task) throw notFound();
    board.reply(task.id, 'Repair the failed checks of the pull request, and do what its review asks for.', []);
    return { task, works: true };
  },
  'GET /shipping/release': ({ world }, { query }) => draftOf(world.shipping, query.get('commit') ?? ''),
  'POST /shipping/release': async ({ world }, { body: { commit, version } }) => {
    const [repository] = world.shipping.repositories;
    if (!/^v\d+\.\d+\.\d+$/.test(version)) throw new Refusal(400, 'version_not_valid', 'A version has three numbers, such as v0.5.0.');
    if (repository.releases.some((r) => r.tag === version)) throw new Refusal(409, 'version_taken', `${version} has been released already.`);
    if (!repository.waiting.some((c) => c.commit === commit)) throw new Refusal(409, 'nothing_to_release', 'This commit has been released already.');
    await new Promise((done) => { setTimeout(done, RELEASE_MS); });
    released.set(version, { at: now(), changes: release(world.shipping, commit, version) });
    return { tag: version, output: '' };
  },
  'GET /shipping/runs': (_, { query }) => {
    const made = released.get(query.get('tag') ?? '');
    if (!made) return answerTo('GET /shipping/runs', `/shipping/runs?folder=${FOLDER}&tag=v0.4.0`);
    return { runs: [{ name: 'release', state: Date.now() - Date.parse(made.at) < RUN_MS ? 'running' : 'passed', url: `${HOST}/actions/runs/10`, at: made.at }] };
  },
};
