// What comes to the Inbox of a workspace from outside, as a person sets it up.
import { beforeEach, expect, test } from 'vitest';
import type { InboxSource, InboxSources } from '../../api/types.gen';
import type { Workspace } from '../../api/types';
import { useWorkspacesStore } from '../../stores/workspaces';
import { joined } from '../../../tests/organizations';
import { alerts, aWorkspace, control, fill, openWorkspace, press, Refusal, serve, settle, stores, wordsOf, type Answers } from '../../../tests/page';
import { showSettings } from '../../../tests/settings';

const github: InboxSource = { id: 'github', takes: 'off', label: '', places: ['acme/app'], connected: true, problem: '' };
const linear: InboxSource = { ...github, id: 'linear', places: [] };
const errors: InboxSource = { ...github, id: 'errors', places: ['npm run errors'] };
const ROUTE = '/api/o/local/w/two/inbox-sources';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app']);
  useWorkspacesStore().workspaces = [aWorkspace('one', ['/srv/app']).workspace, { ...aWorkspace('two', ['/srv/shop']).workspace, name: 'shop' }] as Workspace[];
});

/** Opens the page for a workspace that is not on screen. */
async function sources<Call extends string>(all: InboxSource[], answers?: Answers<Call>, held_by = '') {
  const server = serve({ 'GET /api/organizations': joined([]), 'GET /hooks': { files: [] }, [`GET ${ROUTE}`]: { sources: all, held_by } satisfies InboxSources }, answers);
  const shown = await showSettings(pinia, 'inbox', 'two');
  return { ...shown, ...server };
}
const answer = (...all: InboxSource[]): InboxSources => ({ sources: all, held_by: '' });
const row = (name: string) => [...document.querySelectorAll('.inbox-source')].find((r) => r.querySelector('.row-title')!.textContent === name)!;
const chosen = (name: string) => wordsOf(row(name).querySelector('[aria-pressed="true"]')!);
const label = (name: string) => row(name).querySelector('input')!;

test('says of each source where it is from and what is done with it', async () => {
  await sources([github, { ...linear, takes: 'ask', label: 'agent' }, { ...errors, takes: 'create' }]);
  expect(['GitHub issues', 'Linear issues', 'Errors in production'].map((name) => [wordsOf(row(name).querySelector('.row-help')!), chosen(name)])).toEqual([
    ['acme/app', 'Off'], ['All teams', 'Ask me first'], ['npm run errors', 'Create task'],
  ]);
  expect(label('Linear issues').value).toBe('agent');
  expect(row('Errors in production').querySelector('input')).toBeNull();
});

test('changes a choice', async () => {
  const { sent } = await sources([errors], { [`PUT ${ROUTE}/errors`]: answer({ ...errors, takes: 'create' }) });
  await press('Create task');
  expect(sent(`PUT ${ROUTE}/errors`)).toEqual([{ takes: 'create' }]);
  expect(chosen('Errors in production')).toBe('Create task');
  await press('Create task');
  expect(sent(`PUT ${ROUTE}/errors`)).toHaveLength(1);
});

test('asks for the label first, and saves both together', async () => {
  const { sent } = await sources([github], { [`PUT ${ROUTE}/github`]: answer({ ...github, takes: 'create', label: 'agent' }) });
  await press('Create task');
  expect(document.activeElement).toBe(label('GitHub issues'));
  expect(chosen('GitHub issues')).toBe('Create task');
  expect(wordsOf(row('GitHub issues'))).toContain('Enter the label of the issues.');
  expect(sent(`PUT ${ROUTE}/github`)).toEqual([]);
  await fill(label('GitHub issues'), ' agent ');
  expect(sent(`PUT ${ROUTE}/github`)).toEqual([{ label: 'agent', takes: 'create' }]);
  expect(wordsOf(row('GitHub issues'))).not.toContain('Enter the label');
});

test('leaves the choice to the server when there is only a label', async () => {
  const { sent } = await sources([github], { [`PUT ${ROUTE}/github`]: answer({ ...github, takes: 'ask', label: 'agent' }) });
  await fill(label('GitHub issues'), 'agent');
  expect(sent(`PUT ${ROUTE}/github`)).toEqual([{ label: 'agent' }]);
  expect(chosen('GitHub issues')).toBe('Ask me first');
});

test('says beside the label why it was not saved, and keeps it', async () => {
  await sources([github], { [`PUT ${ROUTE}/github`]: new Refusal(422, 'No repository or team of this workspace has this label.') });
  await fill(label('GitHub issues'), 'agnet');
  expect(alerts()).toEqual(['Not saved. No repository or team of this workspace has this label.']);
  expect(label('GitHub issues').value).toBe('agnet');
  expect(chosen('GitHub issues')).toBe('Off');
});

test('leads to where a source is connected', async () => {
  const none = { places: [], connected: false };
  const { router } = await sources([{ ...linear, ...none }, { ...errors, ...none }], { 'POST /api/workspaces/two/open': aWorkspace('two', ['/srv/shop']), 'GET /tasks': [] });
  expect(document.querySelectorAll('.seg')).toHaveLength(0);
  expect(wordsOf(row('Linear issues'))).toContain('Not connected');
  expect(control('Connect Linear').getAttribute('href')).toBe('/settings?tab=linear');
  expect(control('Connect Linear').hasAttribute('aria-current')).toBe(false);
  await press('Connect a source of errors');
  await settle();
  expect([useWorkspacesStore().activeId, router.currentRoute.value.fullPath]).toEqual(['two', '/shipping?tab=errors']);
});

test('says why nothing comes, and whose rule has the person asked', async () => {
  await sources([{ ...github, takes: 'create', label: 'agent', problem: 'The usage limit of the account is reached.' }, { ...errors, takes: 'create' }, { ...linear, takes: 'ask', label: 'agent' }], {}, 'Acme');
  expect(wordsOf(row('GitHub issues'))).toContain('The usage limit of the account is reached.');
  expect(wordsOf(row('Errors in production'))).toContain('Asks first because of a rule of Acme');
  expect(wordsOf(row('Linear issues'))).not.toContain('Acme');
});
