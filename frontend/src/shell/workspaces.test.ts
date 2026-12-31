// The controls around workspaces: changing, setting up, and their branches.
import { beforeEach, describe, expect, it } from 'vitest';
import type { Workspace } from '../api/types';
import type { BranchSynced, LandingIn, LineQuestions, Task } from '../api/types.gen';
import { useConnection } from '../lib/connection';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useToastStore } from '../ui/toast';
import { anOrganization, atLatere, chess, joined } from '../../tests/organizations';
import { alerts, aWorkspace, connection, control, FakeStream, fill, gone, key, later, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aRepository } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import type { Repository } from '../shipping/facts';
import AppLayout from './AppLayout.vue';
import { useBranchesStore } from './branches';
import BranchMenu from './BranchMenu.vue';
import WorkspaceBranches from './WorkspaceBranches.vue';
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
    const groups = () => [...document.querySelectorAll('.workspace-panel [role="group"]')].map((g) => [g.getAttribute('aria-label'), ...[...g.querySelectorAll('.list-row__name')].map(wordsOf)]);
    expect(groups()).toEqual([['Chess club', 'site'], ['Only you', 'app', 'old']]);
    // The arrows go the same way.
    await key(search, 'ArrowDown');
    expect(wordsOf(document.querySelector('[aria-selected="true"]')!)).toContain('app');
    await fill(search, 'sit');
    expect(groups()).toEqual([['Chess club', 'site']]);
  });

  it('has those of an organization at latere.ai together, also while nobody is signed in', async () => {
    const [mine, studio] = [{ ...one, organization: '' }, { ...two, organization: atLatere().id }];
    useWorkspacesStore().workspaces = [mine, studio];
    serve({ 'GET /api/workspaces': { workspaces: [mine, studio] }, 'GET /api/organizations': joined([anOrganization({ name: 'Design Studio' })], { latere: [atLatere({ member: false })] }) });
    await menu();
    const groups = [...document.querySelectorAll('.workspace-panel [role="group"]')].map((g) => g.getAttribute('aria-label'));
    expect(groups).toEqual(['Design Studio · latere.ai', 'Only you']);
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
    let all = [one];
    serve({ 'GET /api/workspaces': () => ({ workspaces: all }) });
    await show(AppLayout, { pinia });
    all = [one, { ...two, id: 'four', name: 'new here' }];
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

  it.each([390, 1200])('is asked for again when another one was opened, which then comes first, %ipx wide', async (width) => {
    windowIs(width);
    let all = [one, two, empty];
    serve({ 'GET /api/workspaces': () => ({ workspaces: all }) });
    await show(AppLayout, { pinia });
    all = [two, one, empty];
    openWorkspace('two', two.folders);
    await settle();
    expect(useWorkspacesStore().workspaces[0].id).toBe('two');
  });

  it('leads to the settings where a workspace has no folder', async () => {
    const { router } = await menu();
    await press(/^old/);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=workspace&of=three');
  });

  it('leads to the settings of each, by a link that names one that is not open', async () => {
    const { router } = await menu();
    expect(control('Settings of app').getAttribute('href')).toBe('/settings?tab=workspace');
    await press('Settings of site');
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=workspace&of=two');
    expect(document.querySelector('.workspace-panel'), 'the menu is closed').toBeNull();
  });
});

describe('the branches', () => {
  const folder = {
    path: '/Users/me/app', name: 'app', is_git_repo: true, branch: 'topic', has_remote: true,
    ahead_count: 1, behind_count: 0, main_branch: 'main', behind_main_count: 3,
  };

  it('has one button for the commits of both sides', async () => {
    const server = serve({ 'GET /git/status': [{ ...folder, behind_count: 2 }, { ...folder, path: '/x', name: 'notes', is_git_repo: false }], 'POST /git/sync': { got: 2 } });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.querySelectorAll('li')).toHaveLength(1);
    expect(textsIn(control('Sync topic: pull 2 commits, push 1 commit'))).toBe('Sync 2 1');
    expect(control('Rebase topic on main, which has 3 new commits')).toBeTruthy();
    await press(/^Sync topic/);
    expect(server.sent('POST /git/sync')).toEqual([{ workspace: folder.path }]);
    expect(toasts(), 'the commits are gone from the button').toEqual([]);
  });

  it('counts only the side that has commits', async () => {
    serve({ 'GET /git/status': [folder] });
    await show(WorkspaceBranches, { pinia });
    expect(textsIn(control('Sync topic: push 1 commit'))).toBe('Sync 1');
  });

  it('offers nothing where nothing would change', async () => {
    serve({ 'GET /git/status': [{ ...folder, ahead_count: 0, behind_main_count: 0 }] });
    const { host } = await show(WorkspaceBranches, { pinia });
    expect(host.textContent).toContain('topic');
    expect([...host.querySelectorAll('button')].map((b) => b.textContent!.trim())).toEqual(['topic']);
  });

  it('syncs from the narrow sidebar too', async () => {
    const server = serve({ 'GET /git/status': [{ ...folder, ahead_count: 1, behind_count: 2 }], 'POST /git/sync': { got: 2 } });
    const { host } = await show(WorkspaceBranches, { pinia, props: { folded: true } });
    expect(host.textContent).not.toContain('topic');
    expect(textsIn(control(/^Sync topic/))).toBe('3'); // one number, because two do not fit
    await press('Sync topic: pull 2 commits, push 1 commit');
    expect(server.sent('POST /git/sync')).toHaveLength(1);
  });

  it('has room for a large number of commits in the narrow sidebar', async () => {
    serve({ 'GET /git/status': [folder] });
    const { host } = await show(WorkspaceBranches, { pinia, props: { folded: true } });
    const drawn = async (commits: number) => {
      serve({ 'GET /git/status': [{ ...folder, ahead_count: 0, behind_count: commits, behind_main_count: commits }] });
      await useBranchesStore().folders.reload();
      await settle();
      return [...host.querySelectorAll('button')].map((b) => [textsIn(b), !!b.querySelector('svg')]);
    };
    expect(await drawn(99)).toEqual([['99', true], ['99', true]]);
    expect(await drawn(303)).toEqual([['303', false], ['303', false]]);
  });

  it('shows what goes on, also of a sync that another window has started', async () => {
    const { answer, give } = later<BranchSynced>();
    serve({ 'GET /git/status': [folder], 'POST /git/sync': () => answer });
    await show(WorkspaceBranches, { pinia });
    await press(/^Sync topic/);
    const button = () => control(/^Sync topic/) as HTMLButtonElement;
    expect([textsIn(button()), button().disabled]).toEqual(['Syncing', true]);
    give({ got: 1 });
    await settle();
    expect(textsIn(button())).toBe('Sync 1');
    FakeStream.of('/git/stream').send('message', [{ ...folder, ahead_count: 0, syncing: true }]);
    await settle();
    expect([textsIn(button()), button().disabled]).toEqual(['Syncing', true]);
  });

  it('leads to the task that resolves a conflict until that is over', async () => {
    const syncs = { folder: folder.path, branch: 'topic', commit: 'c1', onto: 'refs/remotes/origin/topic' };
    const sync = (over: Partial<Task>) => useTaskStore().replace([aTask({ id: 't6', syncs: { ...syncs, folder: '/other' }, status: 'waiting' }), aTask({ id: 't7', syncs, ...over })]);
    let ahead = 1;
    serve({ 'GET /git/status': () => [{ ...folder, ahead_count: ahead }] });
    const { host, router } = await show(WorkspaceBranches, { pinia });
    sync({ status: 'in_progress' });
    await settle();
    expect(textsIn(control('An agent is resolving conflicts in topic'))).toBe('Resolving');
    expect(() => control(/^Rebase/), 'the task has the commits').toThrow();
    sync({ status: 'waiting' });
    await settle();
    expect(textsIn(control('Review the conflicts in topic'))).toBe('Review');
    await press('Review the conflicts in topic');
    expect(router.currentRoute.value.fullPath).toBe('/board?task=t7');
    for (const over of [{ status: 'cancelled' }, { status: 'waiting', archived: true }] as const) {
      sync(over);
      await settle();
      expect(textsIn(control(/^Sync topic/)), over.status).toBe('Sync 1');
    }
    sync({ status: 'committing' });
    await settle();
    ahead = 0;
    sync({ status: 'done' });
    await settle();
    expect(host.textContent, 'the counts are those after the merge').not.toContain('Sync');
  });

  it('leads there from the narrow sidebar too', async () => {
    serve({ 'GET /git/status': [folder] });
    useTaskStore().replace([aTask({ id: 't7', status: 'waiting', syncs: { folder: folder.path, branch: 'topic', commit: 'c1', onto: 'refs/remotes/origin/topic' } })]);
    const { router } = await show(WorkspaceBranches, { pinia, props: { folded: true } });
    await press('Review the conflicts in topic');
    expect(router.currentRoute.value.fullPath).toBe('/board?task=t7');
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
    const server = serve({ 'GET /git/status': [{ ...folder, behind_count: 1 }], 'POST /git/sync': { got: 1 } });
    await show(WorkspaceBranches, { pinia });
    openWorkspace('two', two.folders);
    await settle();
    await press(/^Sync topic/);
    expect(server.sent('POST /git/sync')).toHaveLength(1);
  });

  it('says why git changed nothing', async () => {
    serve({
      'GET /git/status': [folder],
      'POST /git/sync': new Refusal(409, 'Your changes without a commit are in the way.', 'git_changes_in_the_way', { files: ['greet.go'] }),
      'POST /git/rebase-on-main': new Refusal(409, 'A task is being merged in this repository. Try again in a moment.', 'git_work_lands'),
    });
    await show(WorkspaceBranches, { pinia });
    await press(/^Rebase topic/);
    await press(/^Sync topic/);
    expect(toasts()).toEqual([
      'Rebase failed. A task is being merged in this repository. Try again in a moment.',
      'Sync failed. Your changes without a commit are in the way. (greet.go)',
    ]);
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
    expect(host.textContent).toContain('Merging into main is paused: local and remote have diverged.');
    expect(control('Sync').title).toBe('2 local commits, 1 remote commit');
    expect(toasts()).toEqual([expect.stringContaining('Your commits change the same lines as those of the remote. (greet.go, wave.go)')]);
    expect(server.sent('POST /git/line-questions')).toEqual([{ folder: folder.path }]);
    // The branch that is checked out has its button already.
    FakeStream.of('/git/stream').send('message', [{ ...folder, branch: 'main', behind_count: 1 }]);
    await settle();
    expect(host.textContent).toContain('Merging into main is paused');
    expect(() => control('Sync')).toThrow();
    expect(control(/^Sync main/)).toBeTruthy();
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
    await press(/^Create “/);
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
    const failure = { commit: 'c1', subject: 'x', since: new Date().toISOString(), tasks: [], others: false, repair: null, waits: true };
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
