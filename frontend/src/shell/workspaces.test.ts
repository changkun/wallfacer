// The controls around workspaces: changing, setting up, and their branches.
import { beforeEach, describe, expect, it } from 'vitest';
import type { ServerConfig, Workspace } from '../api/types';
import { useConnection } from '../lib/connection';
import { useConfigStore } from '../stores/config';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useToastStore } from '../ui/toast';
import { FakeEventSource, Refusal, alerts, connection, control, fill, gone, press, serve, settle, show, stores } from '../../tests/page';
import BranchMenu from './BranchMenu.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceDialog from './WorkspaceDialog.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';

const one = { id: 'one', name: 'app', folders: ['/Users/me/app'] } as Workspace;
const two = { id: 'two', name: 'site', folders: ['/Users/me/site'] } as Workspace;
const empty = { id: 'three', name: 'old', folders: [] as string[] } as Workspace;

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = { workspace_id: 'one', workspaces: one.folders } as ServerConfig;
  useWorkspacesStore().workspaces = [{ ...one }, { ...two }, { ...empty }];
  serve({ 'GET /api/workspaces': { workspaces: [one, two, empty], active_id: 'one' } });
});
const toasts = () => useToastStore().toasts.map((t) => t.message);

describe('the list of workspaces', () => {
  const menu = async () => {
    useConnection().now('reconnecting');
    const page = await show(WorkspaceMenu, { pinia, props: { collapsed: false } });
    await press(/^Workspace: app/);
    return page;
  };

  it('says which workspace is open and whether the server answers', async () => {
    await menu();
    expect(control('Workspace: app. Connecting….')).toBeTruthy();
    expect(document.querySelector('[aria-current]')!.textContent).toContain('app');
  });

  it('shows what goes on in the others', async () => {
    useConfigStore().server = {
      workspace_id: 'one', workspaces: one.folders,
      workspace_groups: [{ id: 'one', key: 'k1' }, { id: 'two', key: 'k2' }],
      active_groups: [{ key: 'k2', in_progress: 2, waiting: 1 }],
    } as ServerConfig;
    await menu();
    expect(control(/^site/).textContent).toContain('2 running, 1 waiting');
  });

  it('opens another one', async () => {
    const server = serve({ 'POST /api/workspaces/two/activate': { workspace_id: 'two', workspaces: two.folders }, 'GET /api/tasks': [] });
    await menu();
    await press(/^site/);
    expect(server.calls.map((c) => c.call)).toContain('POST /api/workspaces/two/activate');
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(document.querySelector('.workspace-panel')).toBeNull();
  });

  it('is asked for anew when it is opened, since another window may have changed it', async () => {
    serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, name: 'shop' }], active_id: 'one', folder_window: true } });
    await menu();
    expect(control(/^shop/)).toBeTruthy();
    expect(() => control(/^old/)).toThrow();
  });

  it('says when it could not be loaded', async () => {
    serve({ 'GET /api/workspaces': new Refusal(500, 'The disk is full.') });
    await menu();
    expect(alerts().join()).toContain('The workspaces could not be loaded. The disk is full.');
  });

  it('is loaded without a press when the server is back', async () => {
    let up = false;
    serve({ 'GET /api/workspaces': () => (up ? { workspaces: [one, { ...two, name: 'shop' }], active_id: 'one' } : gone()) });
    await connection('away');
    await menu();
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(control(/^shop/)).toBeTruthy();
  });

  it('is asked for when a workspace is open that is not in it', async () => {
    const server = serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, id: 'four', name: 'new here' }], active_id: 'four' } });
    await show(WorkspaceMenu, { pinia, props: { collapsed: false } });
    expect(server.calls).toEqual([]);
    useConfigStore().server = { workspace_id: 'four', workspaces: two.folders } as ServerConfig;
    await settle();
    expect(control('Workspace: new here. Not connected.')).toBeTruthy();
  });

  it('says when it was not opened, and stays', async () => {
    serve({ 'POST /api/workspaces/two/activate': new Refusal(409, 'The folder is gone.') });
    await menu();
    await press(/^site/);
    expect(toasts()).toEqual([expect.stringContaining('The folder is gone.')]);
    expect(useWorkspacesStore().activeId).toBe('one');
    expect(useUiStore().switchingWorkspace).toBe(false);
  });

  it('says where those are that have the same name', async () => {
    serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, name: 'app', folders: ['/Users/me/old/app'] }], active_id: 'one' } });
    await menu();
    expect(document.querySelector('[aria-current]')!.textContent).toContain('app~');
    expect(control(/^app~\/old/)).toBeTruthy();
    expect(control('Settings of app (~/old)')).toBeTruthy();
  });

  it('is asked for again when another one was opened, which then comes first', async () => {
    const server = serve({ 'GET /api/workspaces': { workspaces: [two, one, empty] } });
    await show(WorkspaceMenu, { pinia, props: { collapsed: false } });
    useConfigStore().server = { workspace_id: 'two', workspaces: two.folders } as ServerConfig;
    await settle();
    expect(server.calls.map((c) => c.call)).toEqual(['GET /api/workspaces']);
    expect(useWorkspacesStore().workspaces[0].id).toBe('two');
  });

  it('leads to the settings where a workspace has no folder', async () => {
    await menu();
    await press(/^old/);
    expect(useUiStore().editWorkspaceId).toBe('three');
  });
});

describe('the branches', () => {
  const folder = {
    path: '/Users/me/app', name: 'app', is_git_repo: true, branch: 'topic', has_remote: true,
    ahead_count: 1, behind_count: 0, main_branch: 'main', behind_main_count: 3,
  };

  it('offers only what there is to do', async () => {
    serve({ 'GET /api/git/status': [folder, { ...folder, path: '/x', name: 'notes', is_git_repo: false }] });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.querySelectorAll('li')).toHaveLength(1);
    expect(control('Push').title).toBe('Push 1 commit to the remote');
    expect(control('Rebase').title).toBe('Rebase topic on main, which has 3 new commits');
    expect(() => control('Pull')).toThrow();
  });

  it('follows the stream', async () => {
    serve({ 'GET /api/git/status': [folder] });
    const { host } = await show(WorkspaceBranches, { pinia });
    FakeEventSource.of('/api/git/stream').send('message', [{ ...folder, branch: 'next' }]);
    await settle();
    expect(host.textContent).toContain('next');
  });

  it('shows those of a workspace as soon as it is opened', async () => {
    let status = [folder];
    serve({ 'GET /api/git/status': () => status });
    const { host } = await show(WorkspaceBranches, { pinia });
    status = [{ ...folder, path: '/Users/me/site', name: 'site', branch: 'release' }];
    useConfigStore().server = { workspace_id: 'two', workspaces: two.folders } as ServerConfig;
    await settle();
    expect(host.textContent).toContain('release');
    expect(host.textContent).not.toContain('topic');
  });

  it('names the tasks that stand in the way', async () => {
    serve({
      'GET /api/git/status': [folder],
      'POST /api/git/rebase-on-main': new Refusal(409, 'Tasks still depend on this branch.', 'git_tasks_depend', {
        blocking_tasks: [{ id: 'aaaaaaaa-1', title: 'Fix the rail' }],
      }),
    });
    await show(WorkspaceBranches, { pinia });
    await press('Rebase');
    expect(toasts()).toEqual([expect.stringContaining('Tasks still depend on this branch. (Fix the rail)')]);
  });

  const branches = async (answers: Parameters<typeof serve>[0] = {}) => {
    const server = serve({ 'GET /api/git/branches': { branches: ['main', 'topic'], current: 'topic' }, ...answers });
    let changed = 0;
    await show(BranchMenu, { pinia, props: { folder: '/Users/me/app', branch: 'topic', label: 'topic', onChanged: () => { changed++; } } });
    await press('topic');
    return { server, changed: () => changed, field: document.querySelector<HTMLInputElement>('.branch-panel input')! };
  };

  it('switches to another branch', async () => {
    const { server, changed } = await branches({ 'POST /api/git/checkout': {} });
    await press('main');
    expect(server.sent('POST /api/git/checkout')).toEqual([{ workspace: '/Users/me/app', branch: 'main' }]);
    expect(changed()).toBe(1);
    expect(document.querySelector('.branch-panel')).toBeNull();
  });

  it('creates a branch only for a name that is new', async () => {
    const { server, field } = await branches({ 'POST /api/git/create-branch': {} });
    await fill(field, 'main');
    expect(() => control(/^Create/)).toThrow();
    await fill(field, 'fix/rail');
    await press(/^Create the branch/);
    expect(server.sent('POST /api/git/create-branch')).toEqual([{ workspace: '/Users/me/app', branch: 'fix/rail' }]);
  });

  it('stays open when git refuses', async () => {
    const { changed } = await branches({ 'POST /api/git/checkout': new Refusal(409, 'Commit your changes first.') });
    await press('main');
    expect(toasts()).toEqual([expect.stringContaining('Commit your changes first.')]);
    expect(document.querySelector('.branch-panel')).not.toBeNull();
    expect(changed()).toBe(0);
  });

  it('says when the branches cannot be read', async () => {
    await branches({ 'GET /api/git/branches': new Refusal(500, 'broken') });
    expect(alerts().join()).toContain('The branches could not be loaded.');
  });
});

describe('the settings of a workspace', () => {
  const dialog = async (answers: Parameters<typeof serve>[0]) => {
    const server = serve(answers);
    await show(WorkspaceDialog, { pinia });
    useUiStore().editWorkspaceId = 'two';
    await settle();
    const [name, tasks] = document.querySelectorAll<HTMLInputElement>('.app-dialog .rows input');
    return { server, name, tasks };
  };

  it('saves a limit, and nothing as "as in the settings"', async () => {
    const { server, tasks } = await dialog({ 'PUT /api/workspaces/two': two });
    await fill(tasks, '0');
    await fill(tasks, '');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_parallel: 0 }, { max_parallel: null }]);
  });

  it('keeps what was typed and says so when it is no number', async () => {
    const { server, tasks } = await dialog({});
    await fill(tasks, 'two');
    expect(server.calls).toEqual([]);
    expect(tasks.value).toBe('two');
    expect(alerts()).toEqual(['Not saved: enter a whole number, or nothing.']);
  });

  it('says when a change was not saved', async () => {
    const { name } = await dialog({ 'PUT /api/workspaces/two': new Refusal(409, 'That name is taken.') });
    await fill(name, 'app');
    expect(alerts().join()).toContain('That name is taken.');
    expect(name.value).toBe('app');
  });

  it('adds a folder, and says so beside the field when that is not possible', async () => {
    const { server } = await dialog({
      'PUT /api/workspaces/two': ({ folders }: { folders: string[] }) => ({
        '~/lib': { ...two, folders: ['/Users/me/lib', '/Users/me/site'] }, '~/site': two,
      })[folders.at(-1)!] ?? new Refusal(400, 'There is no folder at this path.', 'folder_not_found'),
    });
    const path = document.querySelector<HTMLInputElement>('.folder-chooser input')!;
    const add = async (text: string) => { await fill(path, text); await press('Add'); };
    await add('~/none');
    expect(alerts()).toEqual(['The folder was not added. There is no folder at this path.']);
    expect(path.value).toBe('~/none');
    await add('~/site');
    expect(alerts()).toEqual(['The folder was not added. It is already in this workspace.']);
    await add('~/lib');
    expect(alerts()).toEqual([]);
    expect(path.value).toBe('');
    expect(control('Remove /Users/me/lib')).toBeTruthy();
    expect(server.sent('PUT /api/workspaces/two').at(-1)).toEqual({ folders: ['/Users/me/site', '~/lib'] });
  });

  it('never takes the last folder away', async () => {
    await dialog({});
    expect((control('Remove /Users/me/site') as HTMLButtonElement).disabled).toBe(true);
  });
});
