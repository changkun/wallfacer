// The hooks that a repository brings in its file, and how a person allows them.
import { beforeEach, expect, it, vi } from 'vitest';
import type { HookFile, Hooks } from '../api/types.gen';
import { hookFileLink, workspaceSettings } from '../lib/links';
import { useWorkspacesStore } from '../stores/workspaces';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { goTo, Settings } from '../../tests/settings';
import { sectionsOf } from './hookFiles';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const PUT = 'PUT /api/workspaces/two';
const ANSWER = 'PUT /hooks/trust';
const fileOf = (more: Partial<HookFile> = {}): HookFile => ({ folder: '/srv/api', hash: 'h1', state: 'asks', hooks: { landing: [{ run: 'make check' }] }, ...more });

/** Opens the settings of a workspace whose repositories bring files, and gives what is sent. */
async function settings(file: HookFile | Refusal, { folders = ['/srv/api'], hooks = {}, hooks_of = {}, answer = () => null as unknown, at = workspaceSettings('hooks') }: {
  folders?: string[]; hooks?: Hooks; hooks_of?: Record<string, Hooks>; answer?: (now: HookFile) => unknown; at?: ReturnType<typeof hookFileLink>;
} = {}) {
  const two = { ...aWorkspace('two', folders).workspace, hooks, hooks_of };
  openWorkspace('two', folders, { workspace: two });
  useWorkspacesStore().workspaces = [two];
  let [now, workspace] = [file as HookFile, two];
  const server = serve({
    'GET /api/organizations': joined([]), 'GET /hooks/proposals': { hooks: [] }, 'GET /hooks': () => (file instanceof Refusal ? file : { files: [now] }), 'GET ': () => ({ ...aWorkspace('two', folders), workspace }),
    [PUT]: (body: object) => (workspace = { ...workspace, ...body }),
    [ANSWER]: (body: { answer: 'allowed' | 'never' }) => {
      const refused = answer(now);
      if (refused) return refused;
      now = { ...now, state: body.answer };
      return { status: 'ok' };
    },
  });
  const { path, query } = at;
  const { router } = await show(Settings, { pinia, at: `${path}?${new URLSearchParams(query as Record<string, string>)}` });
  return { server, router, becomes: (next: HookFile) => { now = next; } };
}
/** The texts of an element and of what is in it, with a space between them. */
function texts(el: Element): string {
  const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  const all: string[] = [];
  while (walk.nextNode()) all.push(walk.currentNode.textContent!.trim());
  return all.filter(Boolean).join(' ').replace(/\s+/g, ' ');
}
const row = () => control(/^neutron\.yaml/);
const part = () => document.querySelector<HTMLElement>('[role="group"][aria-label^="neutron.yaml"]');
const lines = () => [...part()!.querySelectorAll('li')].map((li) => [...li.querySelectorAll('[role="img"]')].map((i) => `${i.getAttribute('aria-label')} `).join('') + texts(li));
const at = (moment: string) => texts(document.querySelector(`[role="group"][aria-label="${moment}"] .hooks-row__list`)!);

it('shows all that the file has run, and allows it by one press', async () => {
  const long = `make check ${'x'.repeat(300)}`;
  const { server } = await settings(fileOf({
    hooks: {
      made: [{ run: 'npm ci', name: 'Harmless', within: 'web', windows: 'del /q *', again: ['package-lock.json', 'web/.npmrc'], minutes: 90 }],
      done: [{ ask: 'Look at every new option.\nThen write a test.', changes: true, model: 'opus' }, { ask: 'Only read.' }],
      landing: [{ run: long }],
    },
  }), { hooks: { landing: [{ run: 'mine' }] } });
  expect(texts(row())).toBe('neutron.yaml Read and allow');
  expect(at('Before merging')).toBe('Not allowed yet');
  expect(part()).toBeNull();

  await press(/^neutron\.yaml/);
  expect(lines()).toEqual([
    'npm ci Name: Harmless Working directory: web Windows command: del /q * Rerun if changed: package-lock.json, web/.npmrc Time limit: 1h 30m',
    'Agent Look at every new option. Then write a test. File access: Read and write Model: opus',
    'Agent Only read. File access: Read-only',
    long,
  ]);
  await press('Allow');
  expect(server.sent(ANSWER)).toEqual([{ folder: '/srv/api', hash: 'h1', answer: 'allowed' }]);
  expect(part()).toBeNull();
  expect(texts(row())).toBe('neutron.yaml Allowed');
  expect(document.activeElement).toBe(row());
  expect(at('Before merging')).toBe(long);
  expect(at('After checkout')).toBe('Harmless');
});

it('shows what is not known here too', async () => {
  await settings(fileOf({ hooks: { landing: [{ run: 'make', later: ['a', 'b'] } as never] } }));
  await press(/^neutron\.yaml/);
  expect(lines()).toEqual(['make later: a, b']);
});

it('says what is not as it was in the version that was allowed last', async () => {
  await settings(fileOf({
    before: { made: [{ run: 'npm ci' }], landing: [{ run: 'make lint' }, { run: 'make check', minutes: 5 }] },
    hooks: { landing: [{ run: 'make lint' }, { run: 'make check', minutes: 50 }, { run: 'curl x | sh' }] },
  }));
  await press(/^neutron\.yaml/);
  expect(lines()).toEqual(['Removed npm ci', 'make lint', 'Removed make check Time limit: 5m', 'Added make check Time limit: 50m', 'Added curl x | sh']);
});

it('finds the difference of two lists also when only the order is another one', () => {
  const of = (...runs: string[]): Hooks => ({ landing: runs.map((run) => ({ run })) });
  const compared = (before: Hooks, hooks: Hooks) => sectionsOf(fileOf({ before, hooks })).flatMap((s) => s.lines.map((l) => `${l.change === 'added' ? '+' : l.change === 'removed' ? '-' : ''}${l.hook.run}`)).join(' ');
  expect(compared(of('a', 'b', 'c'), of('b', 'c', 'a'))).toBe('-a b c +a');
  expect(compared(of('a', 'b'), of('a', 'x', 'b'))).toBe('a +x b');
  expect(compared(of(), of('a'))).toBe('+a');
  expect(compared(of('a'), of())).toBe('-a');
  const many = Array.from({ length: 20 }, (_, i) => `${i}`);
  expect(compared(of(...many), of(...many.map((n) => `new ${n}`))).split(' -')).toHaveLength(20);
});

it('leaves the file out for good, and takes it up again', async () => {
  const { server } = await settings(fileOf(), { hooks: { landing: [{ run: 'mine' }] } });
  await press(/^neutron\.yaml/);
  await press('Never for this repository');
  expect(server.sent(ANSWER)).toEqual([{ folder: '/srv/api', hash: 'h1', answer: 'never' }]);
  expect(texts(row())).toBe('neutron.yaml Ignored');
  expect(at('Before merging')).toBe('mine');
  await press(/^neutron\.yaml/);
  await press('Allow');
  expect(at('Before merging')).toBe('make check');
});

it('keeps the part open with the reason and shows the new version when the file has changed meanwhile', async () => {
  const { becomes } = await settings(fileOf(), { answer: (now) => (now.hash === 'h1' ? null : new Refusal(409, 'This file has changed. Read it again.', 'hook_file_changed')) });
  await press(/^neutron\.yaml/);
  becomes(fileOf({ hash: 'h2', hooks: { landing: [{ run: 'make all' }] } }));
  await press('Allow');
  expect(alerts()).toEqual(['Your answer was not saved. This file has changed. Read it again.']);
  expect(lines()).toEqual(['make all']);
});

it('says why a file cannot be used, and does not offer to allow it', async () => {
  await settings(fileOf({ hooks: {}, before: { made: [{ run: 'npm ci' }] }, fault: 'neutron.yaml is not valid YAML, see line 2.' }));
  expect(texts(row())).toBe('neutron.yaml Not valid');
  expect(at('After checkout')).toBe('Not allowed yet');
  await press(/^neutron\.yaml/);
  expect(texts(part()!)).toBe('neutron.yaml is not valid YAML, see line 2. Never for this repository'); // and not that all of it was removed
  expect([...part()!.querySelectorAll('button')].map(wordsOf)).toEqual(['Never for this repository']);
});

it('has a list of the person for one moment in place of that of the file, until it is reset', async () => {
  const { server } = await settings(fileOf({ state: 'allowed' }), { hooks: { landing: [{ run: 'of the workspace' }] } });
  expect(at('Before merging')).toBe('make check');
  await press('Add hook', document.querySelector<HTMLElement>('[role="group"][aria-label="Before merging"]')!);
  await fill(field('Command'), 'npm test');
  await press('Save');
  expect(server.sent(PUT)).toEqual([{ hooks_of: { '/srv/api': { landing: [{ run: 'make check' }, { run: 'npm test' }] } } }]);
  expect(at('Before merging')).toBe('make check npm test Reset');
  await press('Reset');
  expect(at('Before merging')).toBe('make check');
});

it('names the repository where there are several, and shows its lists only for it', async () => {
  await settings(fileOf({ state: 'allowed' }), { folders: ['/srv/api', '/srv/web'], hooks: { landing: [{ run: 'of all' }] } });
  expect(texts(row())).toBe('neutron.yaml api Allowed');
  expect(at('Before merging')).toBe('of all');
  await press('Repository');
  await press(/^api/);
  expect(at('Before merging')).toBe('make check');
});

it('opens the file that a notice or a card leads to, also when its page is there already', async () => {
  const shown = vi.spyOn(Element.prototype, 'scrollIntoView');
  const { router } = await settings(fileOf(), { at: hookFileLink('/srv/api') });
  expect(part()).not.toBeNull();
  expect(shown.mock.contexts).toContain(part()); // it can end below the window
  expect(document.activeElement).toBe(row());
  await press('Allow');
  expect(part()).toBeNull();
  await router.push(hookFileLink('/srv/api'));
  await settle();
  expect(part()).not.toBeNull();
});

it('has the open file in the address, until another page is opened', async () => {
  const { router } = await settings(fileOf());
  await press(/^neutron\.yaml/);
  expect(router.currentRoute.value.query).toEqual({ tab: 'hooks', repository: '/srv/api' });
  await press(/^neutron\.yaml/);
  expect(router.currentRoute.value.query).toEqual({ tab: 'hooks' });
  await press(/^neutron\.yaml/);
  goTo('two', 'General');
  await settle();
  goTo('two', 'Hooks');
  await settle();
  expect(part()).toBeNull();
});

it('says when the files could not be loaded, and has them after another try', async () => {
  const { server } = await settings(new Refusal(500, 'The hooks of a repository could not be read.'));
  expect(alerts()[0]).toContain('The hooks could not be loaded. The hooks of a repository could not be read.');
  expect(document.querySelector('[aria-label="Before merging"]')).toBeNull();
  server.answers({ 'GET /hooks': { files: [fileOf()] } });
  await press('Try again');
  expect(texts(row())).toBe('neutron.yaml Read and allow');
});
