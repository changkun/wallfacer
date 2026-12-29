// The controls around workspaces: changing, setting up, and their branches.
import { beforeEach, describe, expect, it } from 'vitest';
import type { Workspace } from '../api/types';
import type { LandingIn, LineQuestions } from '../api/types.gen';
import { useConnection } from '../lib/connection';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { anOrganization, chess, joined } from '../../tests/organizations';
import { alerts, aWorkspace, connection, control, FakeStream, field, fill, gone, key, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, wordsOf, type Answers } from '../../tests/page';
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
    expect(control('Workspace: app')).toBeTruthy();
    expect(document.querySelector('[aria-current]')!.textContent).toContain('app');
  });

  it('shows what goes on in the others', async () => {
    useWorkspacesStore().counts = [{ workspace: 'two', in_progress: 2, waiting: 1 }];
    await menu();
    expect(control(/^site/).textContent).toContain('2 running, 1 waiting');
  });

  it('has them by whom they belong to, once that is not the same for all', async () => {
    const [mine, club] = [{ ...one, organization: '' }, { ...two, organization: chess().id }];
    useWorkspacesStore().workspaces = [mine, club, { ...empty, organization: 'https://left.example.com/x' }];
    serve({ 'GET /api/workspaces': { workspaces: [mine, club, empty] }, 'GET /api/organizations': joined([anOrganization(), chess()]) });
    await menu();
    const search = document.querySelector<HTMLInputElement>('[role="combobox"]')!;
    const groups = () => [...document.querySelectorAll('.workspace-panel [role="group"]')].map((g) => [g.getAttribute('aria-label'), ...[...g.querySelectorAll('.workspace-label')].map(wordsOf)]);
    expect(groups()).toEqual([['Chess club', 'site'], ['Only you', 'app', 'old']]);
    // The arrows go the same way.
    await key(search, 'ArrowDown');
    expect(wordsOf(document.querySelector('[aria-selected="true"]')!)).toContain('app');
    await fill(search, 'sit');
    expect(groups()).toEqual([['Chess club', 'site']]);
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
    expect(server.sent('GET /api/workspaces')).toEqual([]);
    openWorkspace('four', two.folders);
    await settle();
    expect(control('Workspace: new here')).toBeTruthy();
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
    expect(server.sent('GET /api/workspaces')).toHaveLength(1);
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
    expect(control('Push 1 commit to the remote').textContent!.replace(/\s+/g, '')).toBe('Push1');
    expect(control('Rebase topic on main, which has 3 new commits')).toBeTruthy();
    expect(() => control(/^Pull/)).toThrow();
  });

  it('offers nothing where nothing would change', async () => {
    serve({ 'GET /git/status': [{ ...folder, ahead_count: 0, behind_main_count: 0 }] });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.textContent).toContain('topic');
    expect([...host.querySelectorAll('button')].map((b) => b.textContent!.trim())).toEqual(['topic']);
  });

  it('says in the narrow sidebar too that there are commits to pull, and pulls them', async () => {
    const server = serve({ 'GET /git/status': [{ ...folder, ahead_count: 0, behind_count: 2 }], 'POST /git/sync': {} });
    const { host } = await show(WorkspaceBranches, { pinia, props: { folded: true } });
    expect(host.textContent).not.toContain('topic');
    await press('Pull 2 commits from the remote');
    expect(server.sent('POST /git/sync')).toHaveLength(1);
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
    await press('Pull 1 commit from the remote');
    expect(server.sent('POST /git/sync')).toHaveLength(1);
    expect(toasts()).toEqual(['topic is up to date with its remote.']);
  });

  it('says why git changed nothing', async () => {
    serve({
      'GET /git/status': [folder],
      'POST /git/rebase-on-main': new Refusal(409, 'A task is being merged in this repository. Try again in a moment.', 'git_work_lands'),
    });
    await show(WorkspaceBranches, { pinia });
    await press(/^Rebase topic/);
    expect(toasts()).toEqual([expect.stringContaining('A task is being merged in this repository. Try again in a moment.')]);
  });

  const landing = (id: string, title: string, over: LandingIn) => aTask({
    id, title, status: 'committing', targets: { [folder.path]: 'main' }, landing: { accepted_at: '', in: { [folder.path]: over } },
  });

  it('say why nothing lands on one, and get it going again', async () => {
    useTaskStore().replace([landing('a', 'Greet', { place: 1, held: true })]);
    let answer: LineQuestions = { questions: [{ folder: folder.path, branch: 'main', here: 0, remote: 0, no_answer: 'fatal: could not resolve host' }] };
    const server = serve({
      'GET /git/status': [folder], 'GET /git/line-questions': () => answer,
      'POST /git/line-questions': new Refusal(409, 'Your commits change the same lines as those of the remote.', 'conflict', { files: ['greet.go', 'wave.go'] }),
    });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.textContent).toContain('Merging into main is paused: the remote is unreachable.');
    expect(control('Retry').title).toBe('fatal: could not resolve host');
    answer = { questions: [{ folder: folder.path, branch: 'main', here: 2, remote: 1 }] };
    await press('Retry');
    expect(host.textContent).toContain('local and remote have diverged (2 local commits, 1 remote commit)');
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

  const branches = async <Call extends string>(answers?: Answers<Call>) => {
    const server = serve({ 'GET /git/branches': { branches: ['main', 'topic'], current: 'topic' } }, answers);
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
    expect(dot()).toBe('main is failing');
    state = { checks: 'running' };
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(dot()).toBe('Checks on main are running');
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
  const dialog = async <Call extends string>(answers: Answers<Call>) => {
    const server = serve({ 'GET /api/organizations': joined([]) }, answers);
    await show(WorkspaceDialog, { pinia });
    useUiStore().editWorkspaceId = 'two';
    await settle();
    const [name, tasks] = document.querySelectorAll<HTMLInputElement>('.app-dialog .rows input');
    return { server, name, tasks };
  };

  it('are what another window has made of them, and what is being typed stays', async () => {
    const both = { components: { WorkspaceMenu, WorkspaceDialog }, template: '<WorkspaceMenu :collapsed="false" /><WorkspaceDialog />' };
    serve({ 'GET /api/organizations': joined([]), 'GET /shipping/proposals': { proposals: [] }, 'GET /hooks': { files: [] } });
    await show(both, { pinia });
    useUiStore().editWorkspaceId = 'one';
    await settle();
    await press('Add hook');
    const command = field('Command') as HTMLInputElement;
    command.value = 'make ch';
    command.dispatchEvent(new Event('input'));
    const open = useOpenWorkspaceStore();
    open.tell({ ...open.state!, workspace: named('one', 'renamed', [...one.folders, '/Users/me/lib']) });
    await settle();
    expect(control('Workspace: renamed')).toBeTruthy();
    expect(control('Remove /Users/me/lib')).toBeTruthy();
    expect(command.value).toBe('make ch');
  });

  it('saves a limit, and shows the one of the settings while there is none', async () => {
    const { server, tasks } = await dialog({
      'GET /api/env': { max_parallel_tasks: 3, max_test_parallel_tasks: 2 }, 'PUT /api/workspaces/two': (body: Partial<Workspace>) => ({ ...two, ...body }),
    });
    const rows = () => [...document.querySelectorAll('.app-dialog label.row')].slice(1, 4).map((row) => `${textsIn(row)} (${row.querySelector('input')!.placeholder})`);
    expect(rows()).toEqual(['Parallel tasks (3)', 'Parallel tests (2)', 'Turns without you before a pause (5)']);
    await fill(tasks, '0');
    expect(rows()[0]).toBe('Parallel tasks Saved No limit (3)');
    await fill(tasks, '');
    expect(rows()[0]).toBe('Parallel tasks Saved (3)');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_parallel: 0 }, { max_parallel: null }]);
  });

  it('sets and edits the start command', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': (body: object) => ({ ...two, ...body }) });
    expect(document.body.textContent).toContain('No start command set');
    await press('Add command');
    await fill(field('Start command'), 'make dev');
    await press('Save');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ programs: [{ name: 'app', folder: two.folders[0], within: '', start: 'make dev', variables: '' }] }]);
    expect(document.querySelector('.programs code')!.textContent).toBe('make dev');
    expect(control('Edit')).toBeTruthy();
  });

  it('saves how long tasks talk without a person', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': two });
    await fill([...document.querySelectorAll('.app-dialog .rows label')].find((l) => l.textContent?.includes('Turns without you before a pause'))!.querySelector('input')!, '8');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_turns_alone: 8 }]);
  });

  it('keeps from the agents that there are notes', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': () => ({ ...two, notes_hidden: true }) });
    await press('Share notes with agents');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ notes_hidden: true }]);
    expect(control('Share notes with agents').getAttribute('aria-checked')).toBe('false');
  });

  it('keeps what was typed and says so when it is no number', async () => {
    const { server, tasks } = await dialog({});
    await fill(tasks, 'two');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([]);
    expect(tasks.value).toBe('two');
    expect(alerts()).toEqual(['Not saved. Enter a whole number of 0 or more, or leave it empty.']);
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
        '~/lib': named('two', 'site', ['/Users/me/lib', '/Users/me/site']), '~/site': two,
      })[folders.at(-1)!] ?? new Refusal(400, 'There is no folder at this path.', 'folder_not_found'),
    });
    const path = document.querySelector<HTMLInputElement>('.folder-chooser input')!;
    const add = async (text: string) => { await fill(path, text); await press('Add'); };
    await add('~/none');
    expect(alerts()).toEqual(['The folder was not added. There is no folder at this path.']);
    expect(path.value).toBe('~/none');
    await add('~/site');
    expect(alerts()).toEqual(['The folder was not added. This folder is already in the workspace.']);
    await add('~/lib');
    expect(alerts()).toEqual([]);
    expect(path.value).toBe('');
    expect(control('Remove /Users/me/lib')).toBeTruthy();
    expect(server.sent('PUT /api/workspaces/two').at(-1)).toEqual({ folders: ['/Users/me/site', '~/lib'] });
  });

  it('has the way from a finished task to a release, and saves each change of a step', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': ({ shipping }: Partial<Workspace>) => ({ ...two, shipping }) });
    await press(/^Merge/);
    await press(/^Push/);
    await press(/^Release/);
    await press(/^Version tag/);
    await fill(field('Release command'), 'make release V={version}');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([
      { shipping: { land: 'push', release: 'none', command: '' } },
      { shipping: { land: 'push', release: 'tag', command: '' } },
      { shipping: { land: 'push', release: 'tag', command: 'make release V={version}' } },
    ]);
    // Only the repositories of the workspace that is open can be asked.
    expect(server.calls.map((c) => c.call)).not.toContain('GET /shipping/proposals');
    expect(() => control('Override for a repository')).toThrow();
  });

  it('names the files that a person looks at, and has commits say who accepted the work', async () => {
    const { server } = await dialog({ 'PUT /api/workspaces/two': (patch: Partial<Workspace>) => (patch.look_at?.includes('../else') ? new Refusal(422, 'One of the paths names nothing.') : { ...two, ...patch, look_at: ['db/'] }) });
    const paths = field('Files a person must review') as HTMLTextAreaElement;
    await fill(paths, ' db/ \n\n');
    expect(paths.value).toBe('db/');
    await fill(paths, 'db/\n../else');
    expect(alerts().join()).toContain('One of the paths names nothing.');
    expect(paths.value).toBe('db/\n../else');
    await press('Record approval in commits');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ look_at: [' db/ ', '', ''] }, { look_at: ['db/', '../else'] }, { recorded: true }]);
    expect(control('Record approval in commits').getAttribute('aria-checked')).toBe('true');
  });

  it('names the teams in Linear whose issues are offered', async () => {
    openWorkspace('one', one.folders, { linear: true });
    let taken = false;
    useWorkspacesStore().workspaces = [{ ...two, linear_teams: ['OLD'] }];
    const { server } = await dialog({
      'GET /api/linear/teams': { teams: [{ key: 'ENG', name: 'Engineering' }, { key: 'OPS', name: 'Operations' }] },
      'PUT /api/workspaces/two': (patch: Partial<Workspace>) => (taken ? { ...two, ...patch } : new Refusal(500, 'The disk is full.')),
    });
    const isOn = (team: string) => control(team).getAttribute('aria-checked') === 'true';
    expect(document.body.textContent).toContain('Issues from1 team');
    await press('Engineering');
    expect(alerts().join()).toContain('The disk is full.');
    expect(isOn('Engineering')).toBe(false);
    taken = true;
    await press('Engineering');
    expect(isOn('Engineering')).toBe(true);
    // A team that the person is in no more can only be taken away.
    await press('You are not in this team');
    expect(server.sent('PUT /api/workspaces/two').slice(1)).toEqual([{ linear_teams: ['OLD', 'ENG'] }, { linear_teams: ['ENG'] }]);
    expect(document.body.textContent).not.toContain('OLD');
    await press('Engineering');
    expect(document.body.textContent).toContain('Issues fromAll teams');
  });

  it('has no word about Linear where it is not connected, and says when the teams could not be read', async () => {
    const { server } = await dialog({});
    expect(document.body.textContent).not.toContain('Linear');
    expect(server.calls.map((c) => c.call)).not.toContain('GET /api/linear/teams');
    openWorkspace('one', one.folders, { linear: true });
    serve({ 'GET /api/linear/teams': new Refusal(502, 'Linear did not answer.') });
    await settle();
    expect(alerts().join()).toContain('The teams could not be loaded. Linear did not answer.');
  });

  it('keeps a command that the server does not take, and says why', async () => {
    const tag = { land: 'here', release: 'tag', command: '' } as const;
    useWorkspacesStore().workspaces = [{ ...two, shipping: tag }];
    await dialog({ 'PUT /api/workspaces/two': new Refusal(422, 'The command needs {version}.') });
    await press(/^Release/);
    await fill(field('Release command'), 'make release');
    expect(alerts().join()).toContain('The command needs {version}.');
    expect((field('Release command') as HTMLInputElement).value).toBe('make release');
  });

  it('lets one repository differ, and follow the others again', async () => {
    const both = { ...named('two', 'site', ['/srv/api', '/srv/web']), shipping: { land: 'push', release: 'none', command: '' } as const };
    useWorkspacesStore().workspaces = [both];
    const { server } = await dialog({ 'PUT /api/workspaces/two': ({ shipping_of }: Partial<Workspace>) => ({ ...both, shipping_of }) });
    await press('Override for a repository');
    await press(/^web/);
    const web = document.querySelector('section[aria-label="web"]')!;
    await press(/^Merge/, web);
    await press(/^Pull request/, web);
    await press('Use the workspace setup for web');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([
      { shipping_of: { '/srv/web': both.shipping } },
      { shipping_of: { '/srv/web': { ...both.shipping, land: 'pull' } } },
      { shipping_of: {} },
    ]);
    expect(document.querySelector('section[aria-label="web"]')).toBeNull();
  });

  it('asks before a folder goes that has specs in the app', async () => {
    const both = named('two', 'site', ['/srv/api', '/srv/web']);
    both.specs_at['/srv/web'] = { folder: '', dir: '/kept/specs/web/specs', kept: 2 };
    useWorkspacesStore().workspaces = [both];
    const { server } = await dialog({ 'PUT /api/workspaces/two': two });
    await press('Remove /srv/web');
    expect(alerts()).toEqual([expect.stringContaining('2 specs in the app will be hidden until you add the folder again.')]);
    expect(server.sent('PUT /api/workspaces/two')).toEqual([]);
    await press('Remove');
    expect(server.sent('PUT /api/workspaces/two')).toEqual([{ folders: ['/srv/api'] }]);
  });

  it('says how many specs a deleted workspace takes along, without those that another one has', async () => {
    const both = named('two', 'site', ['/srv/api', '/srv/web']);
    for (const folder of both.folders) both.specs_at[folder] = { folder: '', dir: `/kept/specs/${folder}/specs`, kept: 2 };
    useWorkspacesStore().workspaces = [both, named('one', 'api', ['/srv/api'])];
    await dialog({});
    await press(/^Delete workspace/);
    expect(useDialogStore().active?.message).toContain('its tasks, chats, notes, working copies and 2 specs in the app.');
  });

  it('never takes the last folder away', async () => {
    await dialog({});
    expect((control('Remove /Users/me/site') as HTMLButtonElement).disabled).toBe(true);
  });
});
