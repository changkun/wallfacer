// The controls around workspaces: changing, setting up, and their branches.
import { beforeEach, describe, expect, it } from 'vitest';
import type { CoordinationStatus, Workspace } from '../api/types';
import { useConnection } from '../lib/connection';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useToastStore } from '../ui/toast';
import { alerts, aWorkspace, connection, control, FakeStream, field, fill, gone, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import { aRepository } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import type { Repository } from '../shipping/facts';
import BranchMenu from './BranchMenu.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
import WorkspaceDialog from './WorkspaceDialog.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';

const named = (id: string, name: string, folders: string[]): Workspace => ({ ...aWorkspace(id, folders).workspace, name });
const one = named('one', 'app', ['/Users/me/app']);
const two = named('two', 'site', ['/Users/me/site']);
const empty = named('three', 'old', []);

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', one.folders);
  useWorkspacesStore().workspaces = [{ ...one }, { ...two }, { ...empty }];
  serve({ 'GET /api/workspaces': { workspaces: [one, two, empty] } });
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
    useWorkspacesStore().counts = [{ workspace: 'two', in_progress: 2, waiting: 1 }];
    await menu();
    expect(control(/^site/).textContent).toContain('2 running, 1 waiting');
  });

  it('opens another one', async () => {
    const server = serve({ 'POST /api/workspaces/two/open': aWorkspace('two', two.folders), 'GET /tasks': [] });
    await menu();
    await press(/^site/);
    expect(server.calls.map((c) => c.call)).toContain('POST /api/workspaces/two/open');
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(document.querySelector('.workspace-panel')).toBeNull();
  });

  it('is asked for anew when it is opened, since another window may have changed it', async () => {
    serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, name: 'shop' }], folder_window: true } });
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
    serve({ 'GET /api/workspaces': () => (up ? { workspaces: [one, { ...two, name: 'shop' }] } : gone()) });
    await connection('away');
    await menu();
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(control(/^shop/)).toBeTruthy();
  });

  it('is asked for when a workspace is open that is not in it', async () => {
    const server = serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, id: 'four', name: 'new here' }] } });
    await show(WorkspaceMenu, { pinia, props: { collapsed: false } });
    expect(server.calls).toEqual([]);
    openWorkspace('four', two.folders);
    await settle();
    expect(control('Workspace: new here. Not connected.')).toBeTruthy();
  });

  it('says when it was not opened, and stays', async () => {
    serve({ 'POST /api/workspaces/two/open': new Refusal(409, 'The folder is gone.') });
    await menu();
    await press(/^site/);
    expect(toasts()).toEqual([expect.stringContaining('The folder is gone.')]);
    expect(useWorkspacesStore().activeId).toBe('one');
    expect(useUiStore().switchingWorkspace).toBe(false);
  });

  it('says where those are that have the same name', async () => {
    serve({ 'GET /api/workspaces': { workspaces: [one, { ...two, name: 'app', folders: ['/Users/me/old/app'] }] } });
    await menu();
    expect(document.querySelector('[aria-current]')!.textContent).toContain('app~');
    expect(control(/^app~\/old/)).toBeTruthy();
    expect(control('Settings of app (~/old)')).toBeTruthy();
  });

  it('is asked for again when another one was opened, which then comes first', async () => {
    const server = serve({ 'GET /api/workspaces': { workspaces: [two, one, empty] } });
    await show(WorkspaceMenu, { pinia, props: { collapsed: false } });
    openWorkspace('two', two.folders);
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
    serve({ 'GET /git/status': [folder, { ...folder, path: '/x', name: 'notes', is_git_repo: false }] });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.querySelectorAll('li')).toHaveLength(1);
    expect(control('Push').title).toBe('Push 1 commit to the remote');
    expect(control('Rebase').title).toBe('Rebase topic on main, which has 3 new commits');
    expect(() => control('Pull')).toThrow();
  });

  it('follows the stream', async () => {
    serve({ 'GET /git/status': [folder] });
    const { host } = await show(WorkspaceBranches, { pinia });
    FakeStream.of('/git/stream').send('message', [{ ...folder, branch: 'next' }]);
    await settle();
    expect(host.textContent).toContain('next');
  });

  it('shows those of a workspace as soon as it is opened', async () => {
    let status = [folder];
    serve({ 'GET /git/status': () => status });
    const { host } = await show(WorkspaceBranches, { pinia });
    status = [{ ...folder, path: '/Users/me/site', name: 'site', branch: 'release' }];
    openWorkspace('two', two.folders);
    await settle();
    expect(host.textContent).toContain('release');
    expect(host.textContent).not.toContain('topic');
  });

  it('are changed in the workspace that is open now', async () => {
    const server = serve({ 'GET /git/status': [{ ...folder, behind_count: 1 }], 'POST /git/sync': {} });
    await show(WorkspaceBranches, { pinia });
    openWorkspace('two', two.folders);
    await settle();
    await press('Pull');
    expect(server.sent('POST /git/sync')).toHaveLength(1);
    expect(toasts()).toEqual(['topic is up to date with its remote.']);
  });

  it('names the tasks that stand in the way', async () => {
    serve({
      'GET /git/status': [folder],
      'POST /git/rebase-on-main': new Refusal(409, 'Tasks still depend on this branch.', 'git_tasks_depend', {
        blocking_tasks: [{ id: 'aaaaaaaa-1', title: 'Fix the rail' }],
      }),
    });
    await show(WorkspaceBranches, { pinia });
    await press('Rebase');
    expect(toasts()).toEqual([expect.stringContaining('Tasks still depend on this branch. (Fix the rail)')]);
  });

  const landing = (id: string, title: string, over: object) => aTask({
    id, title, status: 'committing', targets: { [folder.path]: 'main' }, landing: { accepted_at: '', in: { [folder.path]: over } },
  });

  it('say why nothing lands on one, and get it going again', async () => {
    useTaskStore().replace([landing('a', 'Greet', { place: 1, held: true })]);
    let answer: unknown = { questions: [{ folder: folder.path, branch: 'main', here: 0, remote: 0, no_answer: 'fatal: could not resolve host' }] };
    const server = serve({
      'GET /git/status': [folder], 'GET /git/line-questions': () => answer,
      'POST /git/line-questions': new Refusal(409, 'Your commits change the same lines as those of the remote.', 'conflict', { files: ['greet.go', 'wave.go'] }),
    });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.textContent).toContain('Nothing lands on main: the remote does not answer.');
    expect(control('Ask again').title).toBe('fatal: could not resolve host');
    answer = { questions: [{ folder: folder.path, branch: 'main', here: 2, remote: 1 }] };
    await press('Ask again');
    expect(host.textContent).toContain('it has 2 commits here that are not on the remote, which has 1 other.');
    expect(toasts()).toEqual([expect.stringContaining('Your commits change the same lines as those of the remote. (greet.go, wave.go)')]);
    expect(server.sent('POST /git/line-questions')).toEqual([{ folder: folder.path }]);
  });

  it('are asked about only while a task stands still', async () => {
    useTaskStore().replace([landing('a', 'Greet', { place: 1 })]);
    const server = serve({ 'GET /git/status': [folder] });
    await show(WorkspaceBranches, { pinia });
    expect(server.calls.map((c) => c.call)).not.toContain('GET /git/line-questions');
  });

  it('lead to the tasks that land on them, in their order', async () => {
    useTaskStore().replace([landing('b', 'Wave', { place: 2 }), landing('a', 'Greet', { place: 1 }), aTask({ id: 'c', title: 'Rest' })]);
    await branches();
    const line = [...document.querySelectorAll('.branch-line a')];
    expect(line.map((a) => a.textContent)).toEqual(['Greet1st', 'Wave2nd']);
    expect(line[0].getAttribute('href')).toBe('/board?task=a');
  });

  const branches = async (answers: Parameters<typeof serve>[0] = {}) => {
    const server = serve({ 'GET /git/branches': { branches: ['main', 'topic'], current: 'topic' }, ...answers });
    let changed = 0;
    await show(BranchMenu, { pinia, props: { folder: '/Users/me/app', branch: 'topic', label: 'topic', onChanged: () => { changed++; } } });
    await press('topic');
    return { server, changed: () => changed, field: document.querySelector<HTMLInputElement>('.branch-panel input')! };
  };

  it('switches to another branch', async () => {
    const { server, changed } = await branches({ 'POST /git/checkout': {} });
    await press('main');
    expect(server.sent('POST /git/checkout')).toEqual([{ workspace: '/Users/me/app', branch: 'main' }]);
    expect(changed()).toBe(1);
    expect(document.querySelector('.branch-panel')).toBeNull();
  });

  it('creates a branch only for a name that is new', async () => {
    const { server, field } = await branches({ 'POST /git/create-branch': {} });
    await fill(field, 'main');
    expect(() => control(/^Create/)).toThrow();
    await fill(field, 'fix/rail');
    await press(/^Create the branch/);
    expect(server.sent('POST /git/create-branch')).toEqual([{ workspace: '/Users/me/app', branch: 'fix/rail' }]);
  });

  it('stays open when git refuses', async () => {
    const { changed } = await branches({ 'POST /git/checkout': new Refusal(409, 'Commit your changes first.') });
    await press('main');
    expect(toasts()).toEqual([expect.stringContaining('Commit your changes first.')]);
    expect(document.querySelector('.branch-panel')).not.toBeNull();
    expect(changed()).toBe(0);
  });

  it('has a dot while the branch that work lands on fails or is checked', async () => {
    const folder = { path: '/srv/api', name: 'api', is_git_repo: true, branch: 'main', has_remote: false, ahead_count: 0, behind_count: 0 };
    const failure = { commit: 'c1', subject: 'x', since: new Date().toISOString(), tasks: [], others: false, repair: null };
    const repository = aRepository({ folder: '/srv/api' });
    let state: Partial<Repository> = { failure };
    openWorkspace('one', ['/srv/api']);
    serve({ 'GET /git/status': [folder], 'GET /shipping': () => ({ repositories: [{ ...repository, ...state }], coming: [], others: [], others_total: 0 }) });
    await show(WorkspaceBranches, { pinia });
    const dot = () => document.querySelector('.branch-button [role="img"]')?.getAttribute('aria-label');
    expect(dot()).toBe('main fails');
    state = { checks: 'running' };
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(dot()).toBe('The checks of main run');
    state = { checks: 'passed' };
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(dot()).toBeUndefined();
  });

  it('says when the branches cannot be read', async () => {
    await branches({ 'GET /git/branches': new Refusal(500, 'broken') });
    expect(alerts().join()).toContain('The branches could not be loaded.');
  });
});

describe('the settings of a workspace', () => {
  const ALONE: CoordinationStatus = { available: false, opted_in: false, signed_in: false, connected: false, auth_rejected: false };
  const dialog = async (answers: Parameters<typeof serve>[0]) => {
    const server = serve({ 'GET /api/coordination/status': ALONE, ...answers });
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

  it('says how its app starts, and changes it', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': (body: object) => ({ ...two, ...body }) });
    expect(document.body.textContent).toContain('The first preview of a task proposes it.');
    await press('Say it now…');
    await fill(field('Start with'), 'make dev');
    await press('Save');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ programs: [{ name: 'app', folder: two.folders[0], within: '', prepare: '', start: 'make dev', variables: '' }] }]);
    expect(document.querySelector('.programs code')!.textContent).toBe('make dev');
    expect(control('Change…')).toBeTruthy();
  });

  it('saves how long tasks talk without a person', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': two });
    await fill([...document.querySelectorAll('.app-dialog .rows label')].find((l) => l.textContent?.includes('Turns without you'))!.querySelector('input')!, '8');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_turns_alone: 8 }]);
  });

  it('keeps from the agents that there are notes', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': () => ({ ...two, notes_hidden: true }) });
    await press('Agents know the notes');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ notes_hidden: true }]);
    expect(control('Agents know the notes').getAttribute('aria-checked')).toBe('false');
  });

  it('shows the workspace to the organization whose server the computer has joined', async () => {
    const joined = { server: 'https://team.example.com', person_id: 'ada', person: 'Ada', organization: 'Acme' };
    const { server } = await dialog({
      'GET /api/coordination/status': { ...ALONE, joined }, 'PUT /api/workspaces/two': ({ shown }: { shown: boolean }) => ({ ...two, shown }),
    });
    expect(control('Show it to Acme').getAttribute('aria-checked')).toBe('false');
    await press('Show it to Acme');
    expect(control('Show it to Acme').getAttribute('aria-checked')).toBe('true');
    await press('Show it to Acme');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ shown: true }, { shown: false }]);
  });

  it('offers to show it to nobody without such a server, and says when it does not know', async () => {
    await dialog({});
    expect(() => control(/^Show it to/)).toThrow();
    expect(alerts()).toEqual([]);
    await dialog({ 'GET /api/coordination/status': new Refusal(500, 'broken') });
    expect(alerts().join()).toContain('Whether you can show this workspace to others could not be loaded.');
  });

  it('keeps what was typed and says so when it is no number', async () => {
    const { server, tasks } = await dialog({});
    await fill(tasks, 'two');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([]);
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

  it('says how work ships, and saves each change of the sentence', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': ({ shipping }: Partial<Workspace>) => ({ ...two, shipping }) });
    await press('How work lands');
    await press('by a push');
    await fill(field('Command that has to pass first'), ' make check ');
    await press('What a release is');
    await press('A tag is a release');
    await fill(field('Command that makes the release'), 'make release V={version}');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([
      { shipping: { land: 'push', check: '', release: 'none', command: '' } },
      { shipping: { land: 'push', check: 'make check', release: 'none', command: '' } },
      { shipping: { land: 'push', check: 'make check', release: 'tag', command: '' } },
      { shipping: { land: 'push', check: 'make check', release: 'tag', command: 'make release V={version}' } },
    ]);
    // Only the repositories of the workspace that is open can be asked.
    expect(server.calls.map((c) => c.call)).not.toContain('GET /shipping/proposals');
    expect(() => control('Different for a repository')).toThrow();
  });

  it('keeps a command that the server does not take, and says why', async () => {
    const tag = { land: 'here', check: '', release: 'tag', command: '' } as const;
    useWorkspacesStore().workspaces = [{ ...two, shipping: tag }];
    await dialog({ 'PUT /api/workspaces/two': new Refusal(422, 'The command needs {version}.') });
    await fill(field('Command that makes the release'), 'make release');
    expect(alerts().join()).toContain('The command needs {version}.');
    expect((field('Command that makes the release') as HTMLInputElement).value).toBe('make release');
  });

  it('lets one repository differ, and follow the others again', async () => {
    const both = { ...two, folders: ['/srv/api', '/srv/web'], shipping: { land: 'push', check: '', release: 'none', command: '' } as const };
    useWorkspacesStore().workspaces = [both];
    const { server } = await dialog({ 'PUT /api/workspaces/two': ({ shipping_of }: Partial<Workspace>) => ({ ...both, shipping_of }) });
    await press('Different for a repository');
    await press(/^web/);
    const web = document.querySelector('[aria-label="How web ships"]')!;
    await press('How work lands', web);
    await press('by a pull request');
    await press('Ship web like the others');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([
      { shipping_of: { '/srv/web': both.shipping } },
      { shipping_of: { '/srv/web': { ...both.shipping, land: 'pull' } } },
      { shipping_of: {} },
    ]);
    expect(document.querySelector('[aria-label="How web ships"]')).toBeNull();
  });

  it('never takes the last folder away', async () => {
    await dialog({});
    expect((control('Remove /Users/me/site') as HTMLButtonElement).disabled).toBe(true);
  });
});
