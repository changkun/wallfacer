import { expect, test } from 'vitest';
import type { Shipping, ShippingProposal } from '../api/types.gen';
import { aWorkspace, control, field, fill, openWorkspace, press, serve, settle, show, stores, textsIn, wordsOf } from '../../tests/page';
import { aPage, openShipping as open } from '../../tests/shipping';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';

const byPull: Shipping = { land: 'pull', release: 'tag', command: '' };
const proposal = (name: string, over: Partial<ShippingProposal> = {}): ShippingProposal => ({ folder: `/code/${name}`, name, shipping: byPull, reasons: ['pull_only', 'tags'], ...over });
const SAVED = aWorkspace('one', ['/srv/app']).workspace;
/** What is suggested on the page, and the steps that it has. */
const suggested = () => [...document.querySelectorAll('[aria-label="Suggestion"]')].map((e) => [e.querySelector('h1, p')!.textContent, ...[...e.querySelectorAll('.flow__value')].map(wordsOf)].join(' | '));
const heading = () => textsIn(document.querySelector('h1')!);
const FIRST = { proposals: [proposal('app')], undecided: true };

test('the first time, what was found stands in place of the number, and a press takes it', async () => {
  let taken = false;
  const server = await open(aPage(), {
    'GET /shipping/proposals': () => (taken ? { proposals: [] } : FIRST),
    'PUT /api/workspaces/one': (body: { shipping: Shipping }) => { taken = true; return { ...SAVED, ...body }; },
    'GET /': () => { const w = aWorkspace('one', ['/srv/app']); return { ...w, workspace: { ...w.workspace, shipping: byPull } }; },
  });
  expect(suggested()).toEqual(['This repository takes pull requests only and is released by version tags (v0.7.0). | Pull request | Version tag']);
  expect(() => control('Release…')).toThrow();
  await press('Use this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
  expect(suggested()).toEqual([]);
  expect(heading()).toBe('6 commits since v0.7.0');
});

test('the suggestion can be changed before it is saved', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': FIRST, 'PUT /api/workspaces/one': SAVED });
  await press('Change…');
  expect(document.querySelector('[role="tab"][aria-selected="true"]')!.textContent).toBe('Setup');
  await press(/^Merge/);
  await press(/^Push/);
  await press(/^Release Version tag/);
  await fill(field('Release command'), 'make release V={version}');
  // Something else of the workspace changes meanwhile.
  useOpenWorkspaceStore().tell(aWorkspace('one', ['/srv/app'], { parallel_limit: 9 }));
  await settle();
  expect(server.sent('PUT /api/workspaces/one')).toEqual([]);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { land: 'push', release: 'tag', command: 'make release V={version}' } }]);
});

test('a change that is not saved leaves the suggestion as it was', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': FIRST });
  await press('Change…');
  expect(suggested()).toEqual([]);
  await press('Cancel');
  expect(suggested()).toHaveLength(1); // once, although the tab Setup is open
  expect(server.sent('PUT /api/workspaces/one')).toEqual([]);
});

test('the suggestion can be put aside, and does not come back', async () => {
  const answers = { 'GET /shipping/proposals': FIRST };
  await open(aPage(), answers);
  await press('Not now');
  expect(suggested()).toEqual([]);
  document.body.innerHTML = '';
  await open(aPage(), answers);
  expect(suggested()).toEqual([]);
  expect(heading()).toBe('6 commits since v0.7.0');
});

test('where nothing was found and nothing is chosen, only the tab leads to the setup', async () => {
  await open(aPage(), { 'GET /shipping/proposals': { proposals: [], undecided: true } });
  expect(suggested()).toEqual([]);
  expect(() => control('Set up…')).toThrow();
  await press('Setup');
  expect(control(/^Merge On this computer/)).toBeTruthy();
});

test('another way than the chosen one is offered in the setup', async () => {
  const answers = { 'GET /shipping/proposals': { proposals: [proposal('tally', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] })] }, 'PUT /api/workspaces/one': SAVED };
  const server = await open(aPage(), answers);
  expect(suggested()).toEqual([]);
  await press('Setup');
  expect(suggested()).toEqual(['This repository has a merge queue. | Auto-merge | Version tag']);
  await press('Use this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: { ...byPull, land: 'pull_auto' } }]);
});

test('one repository of several gets a setup of its own', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [proposal('web')] }, 'PUT /api/workspaces/one': SAVED }, '/shipping?tab=setup');
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(suggested()[0]).toContain('web takes pull requests only');
  await press('Use this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping_of: { '/code/web': byPull } }]);
});

test('repositories that suggest the same are one suggestion', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [proposal('api'), proposal('web', { reasons: ['queue'] })] }, 'PUT /api/workspaces/one': SAVED }, '/shipping?tab=setup');
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(suggested()).toHaveLength(1);
  await press('Use this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull }]);
});

test('what the organization suggests comes first, and not once more for each repository', async () => {
  const organization: ShippingProposal = { ...proposal(''), folder: '', reasons: ['organization'] };
  const other = proposal('web', { shipping: { ...byPull, land: 'pull_auto' }, reasons: ['queue'] });
  await open(aPage(), { 'GET /shipping/proposals': { proposals: [organization, proposal('api'), other] } }, '/shipping?tab=setup');
  openWorkspace('one', ['/code/api', '/code/web']);
  await settle();
  expect(suggested()).toEqual(['Your organization suggests this setup. | Pull request | Version tag', 'web has a merge queue. | Auto-merge | Version tag']);
});

const checked = { ...proposal(''), folder: '', reasons: ['organization'], check: 'make check' } satisfies ShippingProposal;
const linted = { landing: [{ run: 'make lint' }] };

test('the check that the organization suggests is one more hook', async () => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [checked] }, 'PUT /api/workspaces/one': SAVED }, '/shipping?tab=setup');
  openWorkspace('one', ['/srv/app'], { workspace: { ...SAVED, hooks: linted } });
  await settle();
  expect(suggested()).toEqual(['Your organization suggests this setup. | make check | Pull request | Version tag']);
  await press('Use this');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shipping: byPull, hooks: { landing: [{ run: 'make lint' }, { run: 'make check' }] } }]);
});

test.each([
  ['changed', 'make test', { shipping: byPull, hooks: { landing: [{ run: 'make test' }] } }],
  ['left out', '', { shipping: byPull }],
])('a suggested check can be %s before it is saved', async (_, command, saved) => {
  const server = await open(aPage(), { 'GET /shipping/proposals': { proposals: [checked], undecided: true }, 'PUT /api/workspaces/one': SAVED });
  await press('Change…');
  await press(/^Check make check/);
  await fill(field('Command that must pass before a merge'), command);
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([saved]);
  // The way of the workspace has no check of its own.
  expect(() => control(/^Check/)).toThrow();
});

test('the settings of a workspace show the suggestion as well', async () => {
  const pinia = stores();
  serve({ 'GET /shipping/proposals': FIRST });
  useWorkspacesStore().workspaces = [SAVED];
  await show(WorkspaceDialog, { pinia });
  useUiStore().editWorkspaceId = 'one';
  await settle();
  expect(suggested()).toHaveLength(1);
});
