// What runs by itself in the life of a task, as a person sets it for a workspace.
import { beforeEach, expect, it } from 'vitest';
import type { FoundHook, Hooks, ShippingWhen } from '../api/types.gen';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); openWorkspace(); });

const PUT = 'PUT /api/workspaces/two';

/** Opens the settings of a workspace with these folders and hooks, and gives what is saved in them. */
async function settings(folders: string[], hooks: Hooks = {}, hooks_of: Record<string, Hooks> = {}, { answer, found = [], release = 'none' }: { answer?: Refusal; found?: FoundHook[]; release?: ShippingWhen } = {}) {
  const two = { ...aWorkspace('two', folders).workspace, shipping: { land: 'here' as const, release, command: '' }, hooks, hooks_of };
  useWorkspacesStore().workspaces = [two];
  if (found.length) openWorkspace('two', folders, { workspace: two });
  let now = two;
  const server = serve({
    'GET /api/organizations': joined([]), 'GET /hooks/proposals': { hooks: found }, 'GET /hooks': { files: [] }, 'GET ': () => ({ ...aWorkspace('two', folders), workspace: now }),
    [PUT]: (body: object) => answer ?? (now = { ...now, ...body }),
  });
  await show(WorkspaceDialog, { pinia });
  useUiStore().editWorkspaceId = 'two';
  await settle();
  return { saved: () => server.sent(PUT) };
}
const row = (name = 'Before merging') => document.querySelector<HTMLElement>(`[role="group"][aria-label="${name}"]`)!;
const hooks = (name?: string) => [...row(name).querySelectorAll('.hook')].map(wordsOf);
const add = (name?: string) => press('Add hook', row(name));
async function choose(repository: string) {
  await press('Repository');
  await press(new RegExp(`^${repository}`));
}

it('has the hooks in their order, each opened, changed and deleted by a press', async () => {
  const lint = { run: 'make lint', name: 'Lint', within: 'app', minutes: 10 };
  const { saved } = await settings(['/srv/api'], { landing: [lint, { run: 'make check' }] });
  expect(hooks()).toEqual(['Lint', 'make check']);
  expect(document.body.textContent).not.toContain('Repository'); // there is only one

  await press('make check');
  expect(document.querySelector('.hook-form')!.textContent).not.toContain('Name');
  await fill(field('Command'), ' make all ');
  await press('Save');
  expect(saved().at(-1)).toEqual({ hooks: { landing: [lint, { run: 'make all' }] } });
  expect(hooks()).toEqual(['Lint', 'make all']);
  expect(document.querySelector('.hook-form')).toBeNull();

  await press('Lint');
  expect((field('Working directory') as HTMLInputElement).value).toBe('app');
  expect(wordsOf(control('Time limit'))).toBe('10m');
  await press('Delete');
  expect(saved().at(-1)).toEqual({ hooks: { landing: [{ run: 'make all' }] } });
  expect(hooks()).toEqual(['make all']);
});

it('takes a new hook, with more than the command when that is wanted', async () => {
  const { saved } = await settings(['/srv/api'], { landing: [{ run: 'make lint' }] });
  await add();
  await fill(field('Command'), 'npm test');
  await press('More options');
  await fill(field('Name', row()), 'Tests');
  await fill(field('Working directory'), 'frontend');
  await fill(field('Windows command'), 'npm.cmd test');
  await press('Time limit');
  await press('1h');
  await press('Save');
  expect(saved()).toEqual([{ hooks: { landing: [{ run: 'make lint' }, { run: 'npm test', name: 'Tests', within: 'frontend', windows: 'npm.cmd test', minutes: 60 }] } }]);
  expect(hooks()).toEqual(['make lint', 'Tests']);
  expect(document.activeElement).toBe(control('Add hook', row()));
});

it('says why a hook was not saved, and keeps what was typed', async () => {
  await settings(['/srv/api'], {}, {}, { answer: new Refusal(422, 'The folder must be inside the repository.') });
  await add();
  await fill(field('Command'), 'make check');
  await press('Save');
  expect(alerts()).toEqual(['The hook was not saved. The folder must be inside the repository.']);
  expect((field('Command') as HTMLInputElement).value).toBe('make check');
  expect(hooks()).toEqual([]);
});

it('gives a repository a list of its own, which can be empty, and takes it away again', async () => {
  const all = { landing: [{ run: 'make check' }] };
  const { saved } = await settings(['/srv/api', '/srv/web'], all);
  await choose('web');
  expect(hooks()).toEqual(['make check']);
  expect(() => control('Reset')).toThrow();

  await press('make check');
  await press('Delete');
  expect(saved().at(-1)).toEqual({ hooks_of: { '/srv/web': { landing: [] } } });
  expect(hooks()).toEqual([]);
  expect(row().textContent).toContain('None');

  await add();
  await fill(field('Command'), 'npm test');
  await press('Save');
  expect(saved().at(-1)).toEqual({ hooks_of: { '/srv/web': { landing: [{ run: 'npm test' }] } } });
  await press('Repository');
  expect(wordsOf(control(/^web/))).toContain('Own hooks');
  await press('All repositories');
  expect(hooks()).toEqual(['make check']);

  await choose('web');
  await press('npm test');
  await press('Reset');
  expect(saved().at(-1)).toEqual({ hooks_of: { '/srv/web': {} } });
  expect(hooks()).toEqual(['make check']);
  expect(document.querySelector('.hook-form')).toBeNull();
});

it('has the hooks of a new working copy, with the files that make them run again', async () => {
  const { saved } = await settings(['/srv/api'], { landing: [{ run: 'make check' }] });
  await add('After checkout');
  await fill(field('Command'), 'npm ci');
  await press('More options');
  await fill(field('Rerun if changed'), ' package-lock.json, .npmrc ,');
  await press('Save');
  const install = { run: 'npm ci', again: ['package-lock.json', '.npmrc'] };
  expect(saved()).toEqual([{ hooks: { landing: [{ run: 'make check' }], made: [install] } }]);
  expect(hooks('After checkout')).toEqual(['npm ci']);

  await press('npm ci');
  expect((field('Rerun if changed') as HTMLInputElement).value).toBe('package-lock.json, .npmrc');
  await fill(field('Rerun if changed'), '');
  await press('Save');
  expect(saved().at(-1)).toEqual({ hooks: { landing: [{ run: 'make check' }], made: [{ run: 'npm ci' }] } });

  await press('make check');
  await press('More options');
  expect(() => field('Rerun if changed')).toThrow(); // it runs each time
});

it('has the hooks for after a merge, whose commands can read secrets', async () => {
  const { saved } = await settings(['/srv/api'], { landing: [{ run: 'make check' }] });
  await add('After merging');
  await fill(field('Command'), './deploy.sh');
  await press('More options');
  await fill(field('Environment file'), '~/deploy.env');
  await press('Save');
  const deploy = { run: './deploy.sh', variables: '~/deploy.env' };
  expect(saved()).toEqual([{ hooks: { landing: [{ run: 'make check' }], landed: [deploy] } }]);

  await press('make check');
  await press('More options');
  expect(() => field('Environment file')).toThrow(); // an agent would see them
});

it('has a new task follow a merge, which has the limits of a task', async () => {
  const { saved } = await settings(['/srv/api']);
  await add('After merging');
  await press('New task');
  await fill(field('Instructions'), 'Update the docs');
  await press('More options');
  for (const name of ['Time limit', 'File access']) expect(() => control(name)).toThrow();
  await press('Save');
  expect(saved()).toEqual([{ hooks: { landed: [{ ask: 'Update the docs' }] } }]);
});

it('has the hooks for after a release where a version tag makes one', async () => {
  await settings(['/srv/api']);
  expect(row('After a release')).toBeNull();
  document.body.innerHTML = '';
  await settings(['/srv/api'], { released: [{ run: 'npm publish' }] }); // they are there, whatever makes a release
  expect(hooks('After a release')).toEqual(['npm publish']);
  document.body.innerHTML = '';
  const { saved } = await settings(['/srv/api'], {}, {}, { release: 'tag' });
  await add('After a release');
  await fill(field('Command'), 'npm publish');
  await press('Save');
  expect(saved()).toEqual([{ hooks: { released: [{ run: 'npm publish' }] } }]);
});

it('suggests what the files call for, taken with one press', async () => {
  const install: FoundHook = { moment: 'made', folder: '/srv/api', hook: { run: 'npm ci', within: 'web', again: ['web/package-lock.json'] }, file: 'web/package-lock.json' };
  const { saved } = await settings(['/srv/api'], { made: [{ run: 'make deps' }] }, {}, { found: [install] });
  expect(control('Add npm ci in web').title).toBe('Suggested by web/package-lock.json');
  await press('Add npm ci in web');
  expect(saved()).toEqual([{ hooks: { made: [{ run: 'make deps' }, install.hook] } }]);
  expect(hooks('After checkout')).toEqual(['make deps', 'npm ci in web']);
  expect(() => control('Add npm ci in web')).toThrow();
  expect(row().textContent).not.toContain('npm ci');
});

it('suggests for a repository of several only once it is chosen', async () => {
  const install: FoundHook = { moment: 'made', folder: '/srv/web', hook: { run: 'npm ci' }, file: 'package-lock.json' };
  const { saved } = await settings(['/srv/api', '/srv/web'], { made: [{ run: 'make deps' }] }, {}, { found: [install] });
  expect(() => control('Add npm ci')).toThrow();
  await choose('api');
  expect(() => control('Add npm ci')).toThrow();
  await choose('web');
  await press('Add npm ci');
  expect(saved()).toEqual([{ hooks_of: { '/srv/web': { made: [{ run: 'make deps' }, install.hook] } } }]);
});

it('takes an instruction for an agent once there is work to look at', async () => {
  const { saved } = await settings(['/srv/api']);
  await add('After checkout');
  expect(() => control('Agent', row('After checkout'))).toThrow();
  await press('Cancel');

  await add('When the agent is done');
  await fill(field('Command'), 'make test');
  await press('Agent');
  expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Instructions'), ' Simplify it.\nThe tests stay. ');
  await press('More options');
  expect(() => field('Working directory')).toThrow();
  await press('Read and write');
  await press('Save');
  const simplify = { ask: 'Simplify it.\nThe tests stay.', changes: true };
  expect(saved()).toEqual([{ hooks: { done: [simplify] } }]);
  expect(hooks('When the agent is done')).toEqual(['Simplify it.']);

  await press('Simplify it.');
  expect(control('Read and write').getAttribute('aria-pressed')).toBe('true');
  await press('Command');
  await fill(field('Command'), 'make test');
  await press('Save');
  expect(saved().at(-1)).toEqual({ hooks: { done: [{ run: 'make test' }] } });
});

it('lets an agent only read before a merge', async () => {
  const { saved } = await settings(['/srv/api'], { landing: [{ ask: 'Look for secrets.', name: 'Secrets' }] });
  await press('Secrets');
  expect(() => control('Read and write')).toThrow();
  await press('Delete');
  expect(saved()).toEqual([{ hooks: { landing: [] } }]);
});
