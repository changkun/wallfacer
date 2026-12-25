import { beforeEach, describe, expect, it, vi } from 'vitest';
import { aWorkspace, Refusal, serve, settle, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Workspace } from '../api/types';
import { useConfigStore } from './config';
import { inWorkspace, useOpenWorkspaceStore } from './openWorkspace';
import { useTaskStore } from './tasks';
import { useUiStore } from './ui';
import { useWorkspacesStore } from './workspaces';

const ws = (id: string, over: Partial<Workspace> = {}): Workspace => ({ id, org: 'local', name: id, folders: [`/${id}`], dormant: false, ...over });
const list = (...workspaces: Workspace[]) => ({ 'GET /api/workspaces': { workspaces, folder_window: true } });
/** An answer that is given later. */
function later<T>() {
  let give!: (value: T) => void;
  const answer = new Promise<T>((resolve) => { give = resolve; });
  return { answer, give };
}

beforeEach(() => { stores(); });

describe('what the server says about itself and the open workspace', () => {
  it('is not set back by an answer that a later one has overtaken', async () => {
    const config = useConfigStore();
    const answers = [later<unknown>(), later<unknown>()];
    let asked = 0;
    serve({ 'GET /api/config': () => answers[asked++].answer });
    const loads = [config.load(), config.load()];
    answers[1].give({ autopush: true });
    answers[0].give({ autopush: false });
    await Promise.all(loads);
    expect(config.server?.autopush).toBe(true);
  });

  it('is not taken for that of another workspace opened meanwhile', async () => {
    const opened = useOpenWorkspaceStore();
    const { answer, give } = later<unknown>();
    serve({ 'GET /': () => answer });
    const late = opened.load();
    opened.state = aWorkspace('two', ['/two']);
    give(aWorkspace('one', ['/one']));
    await late;
    expect(opened.id).toBe('two');
  });
});

describe('the address of a request', () => {
  it('names the organization and the workspace', () => {
    useOpenWorkspaceStore().state = { ...aWorkspace('w1', ['/a']), workspace: ws('w1', { org: 'a team/b' }) };
    expect(inWorkspace('/tasks?archived=true')).toBe('/api/o/a%20team%2Fb/w/w1/tasks?archived=true');
  });
});

describe('a workspace that is changed', () => {
  it('is shown as the server answers it', async () => {
    const server = serve({ 'PUT /api/workspaces/two': ws('two', { name: 'Renamed', folders: ['/a', '/b'] }) });
    const store = useWorkspacesStore();
    store.workspaces = [ws('one'), ws('two')];
    await store.update('two', { name: 'Renamed', folders: ['/a', '/b'] });
    expect(server.calls.map((c) => [c.call, c.body])).toEqual([['PUT /api/workspaces/two', { name: 'Renamed', folders: ['/a', '/b'] }]]);
    expect(store.nameOf('two')).toBe('Renamed');
  });

  // The files, the specs and the map are loaded anew when the folders change.
  it('is asked for again when it is the open one', async () => {
    serve({ 'PUT /api/workspaces/one': ws('one', { folders: ['/a', '/b'] }), 'GET /': aWorkspace('one', ['/a', '/b'], { parallel_limit: 2 }) });
    await useWorkspacesStore().update('one', { folders: ['/a', '/b'], max_parallel: 2 });
    expect(useOpenWorkspaceStore().folders).toEqual(['/a', '/b']);
    expect(useOpenWorkspaceStore().state?.parallel_limit).toBe(2);
  });
});

describe('going to another workspace', () => {
  it('shows its tasks, and asks from then on about it', async () => {
    const server = serve({ 'POST /api/workspaces/two/open': aWorkspace('two', ['/two']), 'GET /tasks': [aTask({ id: 'new' })] });
    const store = useWorkspacesStore();
    await store.activate('two');
    expect([store.isActive('two'), store.isActive('one')]).toEqual([true, false]);
    expect(useTaskStore().tasks.map((t) => t.id)).toEqual(['new']);
    expect(server.calls.map((c) => c.call)).toEqual(['POST /api/workspaces/two/open', 'GET /tasks']);
  });

  it('shows none of the tasks of the one before while the new ones load', async () => {
    useTaskStore().replace([aTask({ id: 'old' })]);
    const { answer, give } = later<unknown>();
    serve({ 'POST /api/workspaces/two/open': aWorkspace('two', ['/two']), 'GET /tasks': () => answer });
    const store = useWorkspacesStore();
    const switching = store.activate('two');
    await vi.waitFor(() => expect(store.activeId).toBe('two'));
    expect(useTaskStore().tasks).toEqual([]);
    give([aTask({ id: 'new' })]);
    await switching;
    expect(useTaskStore().tasks.map((t) => t.id)).toEqual(['new']);
  });

  // Or the page would show the new name over the old content.
  it('covers the page until it is done', async () => {
    const { answer, give } = later<unknown>();
    serve({ 'POST /api/workspaces/two/open': () => answer, 'GET /tasks': [] });
    const switching = useWorkspacesStore().activate('two');
    expect(useUiStore().switchingWorkspace).toBe(true);
    give(aWorkspace('two', ['/two']));
    await switching;
    expect(useUiStore().switchingWorkspace).toBe(false);
  });

  it('uncovers the page when it fails, and stays where it was', async () => {
    serve({ 'POST /api/workspaces/two/open': new Refusal(409, 'The folder is gone.') });
    const store = useWorkspacesStore();
    await expect(store.activate('two')).rejects.toThrow('The folder is gone.');
    expect(useUiStore().switchingWorkspace).toBe(false);
    expect(store.activeId).toBe('one');
  });
});

describe('a workspace that is deleted', () => {
  const remove = async (id: string, workspaces: Workspace[]) => {
    const server = serve({ [`DELETE /api/workspaces/${id}`]: {}, 'POST /api/workspaces/three/open': aWorkspace('three', ['/three']), 'GET /tasks': [], ...list() });
    const store = useWorkspacesStore();
    store.workspaces = workspaces;
    await store.remove(id);
    await settle();
    return { store, calls: server.calls.map((c) => c.call) };
  };

  it('gives its place to the next one that has a folder', async () => {
    const { store } = await remove('one', [ws('one'), ws('two', { folders: [] }), ws('three')]);
    expect(store.activeId).toBe('three');
    expect(store.workspaces.map((w) => w.id)).toEqual(['two', 'three']);
  });

  it('leaves the tab without one when there is no other', async () => {
    const { store } = await remove('one', [ws('one')]);
    expect(store.activeId).toBe('');
  });

  it('changes nothing for the tab when it is not the open one', async () => {
    const { store, calls } = await remove('two', [ws('one'), ws('two')]);
    expect(store.activeId).toBe('one');
    expect(calls).toEqual(['DELETE /api/workspaces/two']);
  });
});
