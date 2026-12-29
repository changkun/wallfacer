// How work is reviewed before it is merged, as a person sets it for a workspace.
import { beforeEach, expect, it } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { HookFile, Hooks } from '../api/types.gen';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useConfigStore } from '../stores/config';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { allReady } from '../../tests/models';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, wordsOf } from '../../tests/page';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const PUT = 'PUT /api/workspaces/two';
async function settings(hooks: Hooks = {}, { folders = ['/srv/api'], hooks_of = {}, files = [], server = {}, refuses }: {
  folders?: string[]; hooks_of?: Record<string, Hooks>; files?: HookFile[]; server?: Partial<ServerConfig>; refuses?: Refusal;
} = {}) {
  const two = { ...aWorkspace('two', folders).workspace, hooks, hooks_of };
  openWorkspace('two', folders, { workspace: two });
  useConfigStore().server = { ...allReady(), ...server };
  useWorkspacesStore().workspaces = [two];
  let now = two;
  const sent = serve({
    'GET /api/organizations': joined([]), 'GET /hooks/proposals': { hooks: [] }, 'GET /hooks': { files }, 'GET ': () => ({ ...aWorkspace('two', folders), workspace: now }),
    [PUT]: (body: object) => refuses ?? (now = { ...now, ...body }),
  });
  await show(WorkspaceDialog, { pinia });
  useUiStore().editWorkspaceId = 'two';
  await settle();
  return { saved: () => sent.sent(PUT), last: () => sent.sent(PUT).at(-1) };
}
const row = () => document.querySelector<HTMLElement>('[role="group"][aria-label="Review"]')!;
const method = () => wordsOf(control('Review', row()));
const choose = async (what: RegExp) => { await press('Review', row()); await press(what); };
const chips = () => [...document.querySelectorAll('[role="group"][aria-label="Before merging"] .hook')].map(wordsOf);
const reviewers = () => [...row().querySelectorAll('.model-field')].map(wordsOf);

it('is off, and is switched to a method after the other checks', async () => {
  const { last } = await settings({ landing: [{ run: 'make check' }] });
  expect(method()).toBe('Off');
  expect(() => control('Options')).toThrow();
  const rows = [...row().parentElement!.children].map((r) => r.getAttribute('aria-label'));
  expect(rows).toEqual(['After checkout', 'When the agent is done', 'Before merging', 'Review', 'After merging']);
  await press('Review', row());
  expect([...document.querySelectorAll('[role="option"]')].map(textsIn)).toEqual([
    'Off', 'One reviewer An agent that did not write the change', 'Consensus Several reviewers vote', 'Debate The agent answers the reviewers',
  ]);
  await press(/^Consensus/);
  expect(last()).toEqual({ hooks: { landing: [{ run: 'make check' }, { review: 'consensus' }] } });
  expect(method()).toBe('Consensus');
  expect(chips()).toEqual(['make check']); // it is no hook to edit there
  await choose(/^Off/);
  expect(last()).toEqual({ hooks: { landing: [{ run: 'make check' }] } });
});

it('stays as it is when a hook beside it changes', async () => {
  const { last } = await settings({ landing: [{ review: 'one' }, { run: 'make check' }] });
  await press('make check');
  await fill(field('Command'), 'make all');
  await press('Save');
  expect(last()).toEqual({ hooks: { landing: [{ run: 'make all' }, { review: 'one' }] } });
});

it('has only the model of one reviewer', async () => {
  const { last } = await settings({ landing: [{ review: 'one' }] });
  await press('Options');
  expect(reviewers()).toEqual(['Automatic']);
  expect(row().textContent).not.toMatch(/Add reviewer|All must agree|Rounds/);
  await press(/^Model: Automatic/);
  await press(/^GPT-5/);
  expect(last()).toEqual({ hooks: { landing: [{ review: 'one', reviewers: ['gpt-5'] }] } });
});

it('has the reviewers of a consensus, two at least, and whether all of them must agree', async () => {
  const { last } = await settings({ landing: [{ review: 'consensus' }] });
  await press('Options');
  expect(reviewers()).toEqual(['Automatic', 'Automatic', 'Automatic']);
  await press(/^Reviewer 1: /);
  await press(/^Opus/);
  await press('Add reviewer');
  expect(last()).toEqual({ hooks: { landing: [{ review: 'consensus', reviewers: ['opus', '', '', ''] }] } });
  await press('Remove reviewer 1');
  expect(last(), 'the usual ones need no word').toEqual({ hooks: { landing: [{ review: 'consensus' }] } });
  await press('Remove reviewer 3');
  expect(last()).toEqual({ hooks: { landing: [{ review: 'consensus', reviewers: ['', ''] }] } });
  expect(() => control(/^Remove reviewer/)).toThrow();
  await press('All must agree');
  expect(last()).toEqual({ hooks: { landing: [{ review: 'consensus', reviewers: ['', ''], all: true }] } });
  for (let i = 0; i < 5; i++) await press('Add reviewer');
  expect(() => control('Add reviewer')).toThrow();
});

it('has how long a debate goes on', async () => {
  const { last } = await settings({ landing: [{ review: 'debate' }] });
  await press('Options');
  expect(reviewers()).toEqual(['Automatic']);
  await fill(field('Rounds'), '3');
  await fill(field('Token limit'), '90000');
  expect(last()).toEqual({ hooks: { landing: [{ review: 'debate', rounds: 3, tokens: 90000 }] } });
  await fill(field('Rounds'), '');
  expect(last()).toEqual({ hooks: { landing: [{ review: 'debate', tokens: 90000 }] } });
});

it('offers no debate where there can be none, and says why a change was not saved', async () => {
  await settings({}, { server: { debate_supported: false }, refuses: new Refusal(500, 'The disk is full.') });
  await press('Review', row());
  expect(textsIn(control(/^Debate/))).toBe('Debate Not available on Windows');
  expect(control(/^Debate/).getAttribute('aria-disabled')).toBe('true');
  await press(/^One reviewer/);
  expect(alerts()).toEqual(['The review was not saved. The disk is full.']);
  expect(method()).toBe('Off');
});

it('is one of its own for a repository that is chosen', async () => {
  const { last } = await settings({ landing: [{ run: 'make check' }, { review: 'one' }] }, { folders: ['/srv/api', '/srv/web'] });
  await press('Repository');
  await press(/^web/);
  expect(method()).toBe('One reviewer');
  await choose(/^Debate/);
  expect(last()).toEqual({ hooks_of: { '/srv/web': { landing: [{ run: 'make check' }, { review: 'debate' }] } } });
  await press('Repository');
  await press(/^All repositories/);
  expect(method()).toBe('One reviewer');
});

const file = (landing: Hooks['landing'], state: HookFile['state'] = 'allowed'): HookFile => ({ folder: '/srv/api', hash: 'h1', state, hooks: { landing } });

it('is only shown where the file of the repository has it, once that is allowed', async () => {
  await settings({ landing: [{ review: 'one' }] }, { files: [file([{ run: 'make check' }, { review: 'debate', rounds: 2, reviewers: ['', 'opus'] }])] });
  expect(textsIn(row())).toBe('Review Debate');
  expect(() => control('Review', row())).toThrow();
  await press(/^neutron\.yaml/);
  expect([...document.querySelectorAll('.repo-hooks__part li')].map(textsIn)).toEqual(['make check', 'Debate Rounds: 2 Reviewers: Automatic, opus']);
});

it('is not known before the file that has it is allowed', async () => {
  await settings({ landing: [{ review: 'one' }] }, { files: [file([{ review: 'debate' }], 'asks')] });
  expect(textsIn(row())).toBe('Review Not allowed yet');
});

it('is that of the workspace where the file has none, and leaves the hooks in the file', async () => {
  const { last } = await settings({ landing: [{ run: 'mine' }, { review: 'one' }] }, { files: [file([{ run: 'make check' }])] });
  expect(chips()).toEqual(['make check']);
  expect(method()).toBe('One reviewer');
  await choose(/^Consensus/);
  expect(last()).toEqual({ hooks: { landing: [{ run: 'mine' }, { review: 'consensus' }] } });
});
