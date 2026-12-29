import { expect, test } from 'vitest';
import type { Shipping, ShippingProposal } from '../api/types.gen';
import { aWorkspace, control, field, fill, openWorkspace, press, serve, settle, show, stores } from '../../tests/page';
import { aPage, openShipping as open } from '../../tests/shipping';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';

const byPull: Shipping = { land: 'pull', check: '', release: 'tag', command: '' };
const proposal = (name: string, over: Partial<ShippingProposal> = {}): ShippingProposal => ({ folder: `/code/${name}`, name, shipping: byPull, reasons: ['pull_only', 'tags'], ...over });
const SAVED = aWorkspace('one', ['/srv/app']).workspace;
const offers = () => [...document.querySelectorAll('[aria-label="Proposal"] .offer__text')].map((e) => [...e.children].map((p) => p.textContent).join(' '));

test('a repository proposes how it ships, and nothing changes until a person takes it', async () => {
  let taken: Shipping | undefined;
  const server = await open(aPage(), {
    'GET /shipping/proposals': () => ({ proposals: taken ? [] : [proposal('tally')] }),
    'PUT /api/workspaces/one': (body: { shipping: Shipping }) => { taken = body.shipping; return { ...aWorkspace('one', ['/srv/app']).workspace, ...body }; },
    'GET /': () => { const w = aWorkspace('one', ['/srv/app']); return { ...w, workspace: { ...w.workspace, shipping: byPull } }; },
  });
  expect(offers()).toEqual(['The branch takes pull requests only, and a version tag starts a workflow. Work lands by a pull request. A tag is a release.']);
  await press('Ship like this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
  expect(offers()).toEqual([]);
});

test('one repository of several gets a choice of its own', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [proposal('web')] }, 'PUT /api/workspaces/one': SAVED });
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(offers()[0]).toContain('web: The branch takes pull requests only');
  await press('Ship like this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping_of: { '/code/web': byPull } }]);
});

test('all repositories that say the same are one question', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [proposal('api'), proposal('web', { reasons: ['queue'] })] }, 'PUT /api/workspaces/one': SAVED });
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(offers()).toHaveLength(1);
  await press('Ship like this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
});

test('a proposal that was put aside is not shown again, and another one is', async () => {
  const proposals = [proposal('tally')];
  const answers = { 'GET /shipping/proposals': () => ({ proposals }) };
  await open(aPage(), answers);
  await press('Not now');
  expect(offers()).toEqual([]);
  document.body.innerHTML = '';
  await open(aPage(), answers);
  expect(offers()).toEqual([]);
  document.body.innerHTML = '';
  proposals[0] = proposal('tally', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] });
  await open(aPage(), answers);
  expect(offers()[0]).toContain('The branch has a merge queue.');
  expect(control('Not now')).toBeTruthy();
});

test('how the organization ships comes first, and is not asked for each repository again', async () => {
  const organization: ShippingProposal = { ...proposal(''), folder: '', reasons: ['organization'] };
  const other = proposal('web', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] });
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [organization, proposal('api'), other] }, 'PUT /api/workspaces/one': SAVED });
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(offers()).toEqual([
    'Your organization ships like this. Work lands by a pull request. A tag is a release.',
    'web: The branch has a merge queue. Work lands by a pull request that merges itself. A tag is a release.',
  ]);
  await press('Ship like this', document.querySelector('[aria-label="Proposal"]')!);
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
});

test('while nobody has chosen, the page asks, and the sentence can be changed before it is taken', async () => {
  const answers = { 'GET /shipping/proposals': { proposals: [proposal('app')], undecided: true }, 'PUT /api/workspaces/one': SAVED };
  const server = await open(aPage(), answers);
  const card = () => document.querySelector('[aria-labelledby="first-choice"]')!;
  expect(card().textContent).toContain('The branch takes pull requests only, and a version tag starts a workflow.');
  expect(offers()).toEqual([]);
  await press('How work lands', card());
  await press('by a push');
  await press('Ship like this', card());
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { ...byPull, land: 'push' } }]);
});

test('what the person has chosen in the question stays when something else of the workspace changes', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [], undecided: true }, 'PUT /api/workspaces/one': SAVED });
  await press('How work lands');
  await press('by a push');
  await fill(field('Command that has to pass first'), 'make check');
  useOpenWorkspaceStore().tell(aWorkspace('one', ['/srv/app'], { parallel_limit: 9 }));
  await settle();
  await press('Ship like this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { land: 'push', check: 'make check', release: 'none', command: '' } }]);
});

test('the question can be put aside, and does not come back', async () => {
  const answers = { 'GET /shipping/proposals': { proposals: [], undecided: true } };
  await open(aPage(), answers);
  expect(document.querySelector('[aria-labelledby="first-choice"]')!.textContent).toContain('Work lands');
  await press('Not now');
  expect(document.querySelector('[aria-labelledby="first-choice"]')).toBeNull();
  document.body.innerHTML = '';
  await open(aPage(), answers);
  expect(document.querySelector('[aria-labelledby="first-choice"]')).toBeNull();
});

test('the settings show the proposal beside the sentence, without the question', async () => {
  const pinia = stores();
  serve({ 'GET /shipping/proposals': { proposals: [proposal('app')], undecided: true } });
  useWorkspacesStore().workspaces = [aWorkspace('one', ['/srv/app']).workspace];
  await show(WorkspaceDialog, { pinia });
  useUiStore().editWorkspaceId = 'one';
  await settle();
  expect(offers()).toHaveLength(1);
  expect(document.querySelector('[aria-labelledby="first-choice"]')).toBeNull();
});
