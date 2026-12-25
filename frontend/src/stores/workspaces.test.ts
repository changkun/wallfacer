import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';

const { apiMock } = vi.hoisted(() => ({ apiMock: vi.fn() }));
vi.mock('../api/client', async (original) => ({ ...await original<object>(), api: apiMock }));

import { useWorkspacesStore } from './workspaces';
import { useConfigStore } from './config';
import { useTaskStore } from './tasks';
import { useUiStore } from './ui';
import { aTask } from '../../tests/task';

function ws(over: Partial<{ id: string; name: string; folders: string[]; dormant: boolean; active: boolean }> = {}) {
  return { id: 'w1', name: 'One', folders: ['/a'], dormant: false, active: false, ...over };
}

beforeEach(() => {
  setActivePinia(createPinia());
  apiMock.mockReset();
  apiMock.mockResolvedValue({});
});

describe('the configuration', () => {
  it('is not set back by an answer that a later one or a change of the workspace has overtaken', async () => {
    const answers: ((config: unknown) => void)[] = [];
    apiMock.mockImplementation(() => new Promise((resolve) => { answers.push(resolve); }));
    const config = useConfigStore();
    const loads = [config.load(), config.load()];
    answers[1]({ workspace_id: 'w1', autotest: true });
    answers[0]({ workspace_id: 'w1', autotest: false });
    await Promise.all(loads);
    expect(config.server?.autotest).toBe(true);
    const late = config.load();
    config.server = { workspace_id: 'w2' } as never;
    answers[2]({ workspace_id: 'w1' });
    await late;
    expect(config.workspaceId).toBe('w2');
  });
});

describe('workspaces store list', () => {
  it('populates workspaces; active derives from the config workspace_id', async () => {
    apiMock.mockResolvedValueOnce({
      workspaces: [ws({ id: 'w1' }), ws({ id: 'w2', name: 'Two' })],
      active_id: 'w1',
    });
    const store = useWorkspacesStore();
    await store.list();
    expect(store.workspaces).toHaveLength(2);

    // No active workspace until config reports one.
    expect(store.activeId).toBe('');
    useConfigStore().server = { workspace_id: 'w1' } as never;
    expect(store.activeId).toBe('w1');
    expect(store.active?.name).toBe('One');
    expect(store.isActive('w1')).toBe(true);
    expect(store.isActive('w2')).toBe(false);
  });

  // Regression: the sidebar (config) and settings (registry) must never
  // disagree on which workspace is active. Active state follows config's
  // workspace_id, NOT the per-fetch DTO `active` flag, which goes stale when a
  // switch happens via a path that does not re-fetch the registry.
  it('follows config workspace_id, ignoring a stale DTO active flag', async () => {
    apiMock.mockResolvedValueOnce({
      // DTO says w1 is active (fetched when w1 was active)...
      workspaces: [ws({ id: 'w1', active: true }), ws({ id: 'w2', name: 'Two', active: false })],
      active_id: 'w1',
    });
    const store = useWorkspacesStore();
    await store.list();
    // ...but the server has since switched to w2 (config refreshed elsewhere).
    useConfigStore().server = { workspace_id: 'w2' } as never;
    expect(store.activeId).toBe('w2');
    expect(store.isActive('w2')).toBe(true);
    expect(store.isActive('w1')).toBe(false);
  });
});

describe('workspaces store update', () => {
  it('replaces the local copy with the server DTO', async () => {
    apiMock.mockResolvedValueOnce({
      workspaces: [ws({ id: 'w1', name: 'One' })],
      active_id: 'w1',
    });
    const store = useWorkspacesStore();
    await store.list();

    apiMock.mockResolvedValueOnce(ws({ id: 'w1', name: 'Renamed', folders: ['/a', '/b'] }));
    const out = await store.update('w1', { name: 'Renamed', folders: ['/a', '/b'] });
    expect(apiMock).toHaveBeenLastCalledWith('PUT', '/api/workspaces/w1', { name: 'Renamed', folders: ['/a', '/b'] });
    expect(out.name).toBe('Renamed');
    expect(store.workspaces[0].name).toBe('Renamed');
    expect(store.workspaces[0].folders).toEqual(['/a', '/b']);
  });

  // Editing the ACTIVE workspace's folders must refetch /api/config so
  // folder-derived views (Mission Control graph, spec tree) refresh instead of
  // staying stale until a tab switch.
  it('refetches config when the active workspace folders change', async () => {
    apiMock.mockResolvedValueOnce({ workspaces: [ws({ id: 'w1' })], active_id: 'w1' });
    const store = useWorkspacesStore();
    await store.list();
    useConfigStore().server = { workspace_id: 'w1' } as never; // w1 is active

    apiMock.mockReset();
    apiMock.mockResolvedValueOnce(ws({ id: 'w1', folders: ['/a', '/b'] })); // PUT
    apiMock.mockResolvedValueOnce({ workspaces: ['/a', '/b'], workspace_id: 'w1' }); // GET /api/config
    await store.update('w1', { folders: ['/a', '/b'] });
    expect(apiMock).toHaveBeenCalledWith('GET', '/api/config');
  });

  it('does NOT refetch config when a non-active workspace is edited', async () => {
    apiMock.mockResolvedValueOnce({ workspaces: [ws({ id: 'w1' }), ws({ id: 'w2' })], active_id: 'w1' });
    const store = useWorkspacesStore();
    await store.list();
    useConfigStore().server = { workspace_id: 'w1' } as never; // w1 active, edit w2

    apiMock.mockReset();
    apiMock.mockResolvedValueOnce(ws({ id: 'w2', folders: ['/c'] }));
    await store.update('w2', { folders: ['/c'] });
    expect(apiMock).not.toHaveBeenCalledWith('GET', '/api/config');
  });
});

describe('workspaces store activate', () => {
  it('switches active id from the returned config and refreshes the board', async () => {
    apiMock.mockResolvedValueOnce({
      workspaces: [ws({ id: 'w1', active: true }), ws({ id: 'w2', name: 'Two' })],
      active_id: 'w1',
    });
    const store = useWorkspacesStore();
    await store.list();

    apiMock
      .mockResolvedValueOnce({ workspaces: ['/c'], workspace_id: 'w2' }) // activate -> config
      .mockResolvedValueOnce([]); // fetchTasks
    await store.activate('w2');

    expect(apiMock).toHaveBeenCalledWith('POST', '/api/workspaces/w2/activate', undefined);
    expect(store.activeId).toBe('w2');
    expect(store.active?.id).toBe('w2');
    expect(store.isActive('w2')).toBe(true);
    expect(store.isActive('w1')).toBe(false);
    // The tasks store (config-bearing) reflects the switch.
    expect(useConfigStore().server?.workspace_id).toBe('w2');
  });

  it('shows none of the tasks of the workspace before while the new ones load', async () => {
    const store = useWorkspacesStore();
    useTaskStore().replace([aTask({ id: 'old' })]);
    let answer!: (tasks: unknown) => void;
    apiMock
      .mockResolvedValueOnce({ workspaces: ['/c'], workspace_id: 'w2' })
      .mockReturnValueOnce(new Promise((r) => { answer = r; }));
    const switching = store.activate('w2');
    await vi.waitFor(() => expect(store.activeId).toBe('w2'));
    expect(useTaskStore().tasks).toEqual([]);
    answer([aTask({ id: 'new' })]);
    await switching;
    expect(useTaskStore().tasks.map((t) => t.id)).toEqual(['new']);
  });

  // The blocking overlay (ui.switchingWorkspace) must be raised for the whole
  // switch and lowered after, so the UI never paints the new active state over
  // stale old content mid-switch.
  it('raises ui.switchingWorkspace during the switch and lowers it after', async () => {
    const store = useWorkspacesStore();
    const ui = useUiStore();

    // Capture the flag at the moment the activate request is in flight.
    let flagDuringActivate = false;
    apiMock.mockImplementation((_method: string, path: string) => {
      if (path.endsWith('/activate')) {
        flagDuringActivate = ui.switchingWorkspace;
        return Promise.resolve({ workspaces: ['/c'], workspace_id: 'w2' });
      }
      return Promise.resolve([]); // fetchTasks
    });

    expect(ui.switchingWorkspace).toBe(false);
    await store.activate('w2');

    expect(flagDuringActivate).toBe(true);
    expect(ui.switchingWorkspace).toBe(false);
  });

  // Failures must still lower the overlay (the finally branch), else the UI
  // stays blocked forever after a bad switch.
  it('lowers ui.switchingWorkspace even when activate fails', async () => {
    const store = useWorkspacesStore();
    const ui = useUiStore();
    apiMock.mockRejectedValueOnce(new Error('boom'));

    await expect(store.activate('w2')).rejects.toThrow('boom');
    expect(ui.switchingWorkspace).toBe(false);
  });
});
