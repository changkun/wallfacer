// What runs before accepted work is merged, as a person sets it for a workspace.
import { beforeEach, expect, it } from 'vitest';
import type { Hooks } from '../api/types.gen';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); openWorkspace(); });

const PUT = 'PUT /api/workspaces/two';

/** Opens the settings of a workspace with these folders and hooks, and gives what is saved in them. */
async function settings(folders: string[], hooks: Hooks = {}, hooks_of: Record<string, Hooks> = {}, answer?: Refusal) {
  const two = { ...aWorkspace('two', folders).workspace, hooks, hooks_of };
  useWorkspacesStore().workspaces = [two];
  let now = two;
  const server = serve({ 'GET /api/organizations': joined([]), [PUT]: (body: object) => answer ?? (now = { ...now, ...body }) });
  await show(WorkspaceDialog, { pinia });
  useUiStore().editWorkspaceId = 'two';
  await settle();
  return { saved: () => server.sent(PUT) };
}
const row = () => document.querySelector('[role="group"][aria-label="Before merging"]')!;
const hooks = () => [...row().querySelectorAll('.hook')].map(wordsOf);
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
  await press('Add hook');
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
  expect(document.activeElement).toBe(control('Add hook'));
});

it('says why a hook was not saved, and keeps what was typed', async () => {
  await settings(['/srv/api'], {}, {}, new Refusal(422, 'The folder must be inside the repository.'));
  await press('Add hook');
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

  await press('Add hook');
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
