import { expect, test } from 'vitest';
import type { Shipping, ShippingProposal } from '../api/types.gen';
import { aWorkspace, control, field, fill, openWorkspace, press, serve, settle, stores, textsIn, wordsOf, type Answers } from '../../tests/page';
import { choose } from '../../tests/projects';
import { showSettings } from '../../tests/settings';
import { aPage, aRepository, commit, openShipping as open } from '../../tests/shipping';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';

const byPull: Shipping = { land: 'pull', release: 'tag', command: '' };
const proposal = (name: string, over: Partial<ShippingProposal> = {}): ShippingProposal => ({ folder: `/code/${name}`, name, shipping: byPull, reasons: ['pull_only', 'tags'], ...over });
const SAVED = aWorkspace('one', ['/srv/app']).workspace;
/** What is suggested on the page, and why. */
const suggested = () => [...document.querySelectorAll('[aria-label="Suggestion"]')].map((e) => [...e.querySelectorAll('.row-title, .row-help')].map(wordsOf).join(' | '));
/** Opens the page of the settings about the open workspace, which has the repositories in folders. */
async function openSettings<Call extends string>(answers: Answers<Call>, folders = ['/srv/app'], of: Parameters<typeof openWorkspace>[2] = {}) {
  const pinia = stores();
  const server = serve({ 'GET /production': { sources: [], errors: [], older: [] }, 'PUT /api/workspaces/one': SAVED }, answers);
  openWorkspace('one', folders, of);
  useWorkspacesStore().workspaces = [useOpenWorkspaceStore().state!.workspace];
  await showSettings(pinia, 'shipping', 'one');
  return server;
}
const heading = () => textsIn(document.querySelector('h1')!);
const FIRST = { proposals: [proposal('app')], undecided: true };

test('the first time, what was found is one row below the heading, and a press takes it', async () => {
  let taken = false;
  const server = await open(aPage({ repositories: [aRepository({ by_tag: false })] }), {
    'GET /shipping/proposals': () => (taken ? { proposals: [] } : FIRST),
    'PUT /api/workspaces/one': (body: { shipping: Shipping }) => { taken = true; return { ...SAVED, ...body }; },
    'GET /': () => { const w = aWorkspace('one', ['/srv/app']); return { ...w, workspace: { ...w.workspace, shipping: byPull } }; },
  });
  expect(suggested()).toEqual(['Pull request → Tag | Found: pull requests only, version tags (v0.7.0)']);
  expect(heading()).toBe('2 tasks not released');
  expect(() => control('Set up…')).toThrow();
  expect(control('Use').classList).not.toContain('ghost');
  await press('Use');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
  expect(suggested()).toEqual([]);
});

test('the suggestion does not press forward while something waits for the person', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: '2026-10-02T10:00:00Z', tasks: [], others: true, repair: null };
  await open(aPage({ repositories: [aRepository({ by_tag: false, failure })] }), { 'GET /shipping/proposals': FIRST });
  expect(control('Use').classList).toContain('ghost');
});

test('the suggestion can be changed in its place before it is saved', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': FIRST, 'PUT /api/workspaces/one': SAVED });
  await press('Change');
  expect(suggested()).toEqual([]);
  await choose('Merge', /^Push/);
  await fill(field('Command'), './release.sh {version}');
  // Something else of the workspace changes meanwhile.
  useOpenWorkspaceStore().tell(aWorkspace('one', ['/srv/app'], { parallel_limit: 9 }));
  await settle();
  expect(server.sent('PUT /api/workspaces/one')).toEqual([]);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { land: 'push', release: 'tag', command: './release.sh {version}' } }]);
  expect(() => control('Save')).toThrow();
});

test('a change that is not saved leaves the suggestion as it was', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': FIRST });
  await press('Change');
  await press('Cancel');
  expect(suggested()).toHaveLength(1);
  expect(server.sent('PUT /api/workspaces/one')).toEqual([]);
});

test('the suggestion can be put aside, and does not come back', async () => {
  const answers = { 'GET /shipping/proposals': FIRST };
  await open(aPage(), answers);
  await press('Dismiss');
  expect(suggested()).toEqual([]);
  document.body.innerHTML = '';
  await open(aPage(), answers);
  expect(suggested()).toEqual([]);
});

const unset = (over: Parameters<typeof aRepository>[0] = {}) => aPage({ repositories: [aRepository({ by_tag: false, releases: [], next: [], ...over })] });

test('where nothing was found and nothing is chosen, a press begins the setup', async () => {
  const server = await open(unset(), { 'GET /shipping/proposals': { proposals: [], undecided: true }, 'PUT /api/workspaces/one': SAVED });
  expect([heading(), wordsOf(document.querySelector('.standing__about')!)]).toEqual(['No releases yet', '2 tasks on main']);
  await press('Set up…');
  expect(() => control('Set up…')).toThrow();
  await choose('Release', /^Tag/);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { land: 'here', release: 'tag', command: '' } }]);
});

test('once a person has chosen, a repository without releases has its commits only', async () => {
  await open(unset(), { 'GET /shipping/proposals': { proposals: [] } });
  expect(document.querySelector('.standing')).toBeNull();
  expect(() => control('Set up…')).toThrow();
  expect(control('New logo')).toBeTruthy();
});

test('with versions and no way to release them, the setup is where the release would be', async () => {
  await open(unset({ releases: aRepository().releases }), { 'GET /shipping/proposals': { proposals: [] } });
  expect(heading()).toBe('2 tasks not released');
  expect(() => control('Release…')).toThrow();
  expect(control('Set up…')).toBeTruthy();
});

test('version tags are offered to a workspace that has chosen something else already, and other ways are not', async () => {
  const offer = async (shipping: Shipping) => {
    document.body.innerHTML = '';
    await open(unset({ releases: aRepository().releases }), { 'GET /shipping/proposals': { proposals: [proposal('app', { name: 'tally', folder: '/code/tally', shipping })] } });
    return suggested();
  };
  expect(await offer({ land: 'here', release: 'tag', command: '' })).toHaveLength(1);
  expect(await offer({ land: 'pull', release: 'none', command: '' })).toEqual([]);
});

test('one repository of several is set up by itself', async () => {
  const web = aRepository({ folder: '/code/web', name: 'web', by_tag: false });
  const server = await open(aPage({ repositories: [aRepository(), web] }), { 'GET /shipping/proposals': { proposals: [] }, 'PUT /api/workspaces/one': SAVED }, '/shipping?repository=web');
  openWorkspace('one', ['/code/tally', '/code/web']);
  await settle();
  await press('Set up…');
  await choose('Release', /^Tag/);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping_of: { '/code/web': { land: 'here', release: 'tag', command: '' } } }]);
});

test('another way than the chosen one is offered in the settings', async () => {
  const server = await openSettings({ 'GET /shipping/proposals': { proposals: [proposal('tally', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] })] } });
  expect(suggested()).toEqual(['Auto-merge → Tag | Found: merge queue']);
  expect(() => control('Change')).toThrow(); // the rows for that are right below
  await press('Use');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { ...byPull, land: 'pull_auto' } }]);
});

test('one repository of several gets a setup of its own', async () => {
  const server = await openSettings({ 'GET /shipping/proposals': { proposals: [proposal('web')] } }, ['/code/api', '/code/web']);
  expect(suggested()[0]).toContain('Found in web: pull requests only');
  await press('Use');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping_of: { '/code/web': byPull } }]);
});

test('repositories that suggest the same are one suggestion', async () => {
  const server = await openSettings({ 'GET /shipping/proposals': { proposals: [proposal('api'), proposal('web', { reasons: ['queue'] })] } }, ['/code/api', '/code/web']);
  expect(suggested()).toHaveLength(1);
  await press('Use');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
});

test('what the organization suggests comes first, and not once more for each repository', async () => {
  const organization: ShippingProposal = { ...proposal(''), folder: '', reasons: ['organization'] };
  const other = proposal('web', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] });
  await openSettings({ 'GET /shipping/proposals': { proposals: [organization, proposal('api'), other] } }, ['/code/api', '/code/web']);
  expect(suggested()).toEqual(['Pull request → Tag | From your organization', 'Auto-merge → Tag | Found in web: merge queue']);
});

const checked = { ...proposal(''), folder: '', reasons: ['organization'], check: 'make check' } satisfies ShippingProposal;
const linted = { landing: [{ run: 'make lint' }] };

test('the check that the organization suggests is one more hook', async () => {
  const server = await openSettings({ 'GET /shipping/proposals': { proposals: [checked] } }, ['/srv/app'], { workspace: { ...SAVED, hooks: linted } });
  expect(suggested()).toEqual(['make check → Pull request → Tag | From your organization']);
  await press('Use');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull, hooks: { landing: [{ run: 'make lint' }, { run: 'make check' }] } }]);
});

test.each([
  ['changed', 'make test', { shipping: byPull, hooks: { landing: [{ run: 'make test' }] } }],
  ['left out', '', { shipping: byPull }],
])('a suggested check can be %s before it is saved', async (_, command, saved) => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [checked], undecided: true }, 'PUT /api/workspaces/one': SAVED });
  await press('Change');
  await fill(field('Check'), command);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([saved]);
});

test('the settings connect what knows the errors of the released app', async () => {
  await openSettings({ 'GET /shipping/proposals': { proposals: [] } });
  await press('Set up…');
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Sources');
});
