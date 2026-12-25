// The workspaces of this server and which of them is active. A workspace is a
// name and a set of folders under an id that stays when either changes.
import { defineStore } from 'pinia';
import { ref, computed } from 'vue';

import { api } from '../api/client';
import { useConfigStore } from './config';
import { useTaskStore } from './tasks';
import { useUiStore } from './ui';
import { workspaceLabel, workspaceNames } from '../lib/workspaceName';
import type { ServerConfig, Workspace } from '../api/types';

export const useWorkspacesStore = defineStore('workspaces', () => {
  const workspaces = ref<Workspace[]>([]);
  const loading = ref(false);
  const error = ref<string | null>(null);

  // The active workspace is whatever the server reports in /api/config
  // (workspace_id) — the single source of truth. Deriving it (rather than
  // caching a per-fetch `active` flag) keeps the sidebar, settings, and picker
  // in agreement no matter which path performed the switch. Components should
  // determine "is this workspace active" via isActive(), not the DTO's stale
  // `active` field.
  const activeId = computed(() => useConfigStore().workspaceId);
  function isActive(id: string): boolean {
    return id !== '' && id === activeId.value;
  }

  const active = computed(() =>
    workspaces.value.find(w => w.id === activeId.value) ?? null,
  );

  /** The name of a workspace, told apart from others of the same name. */
  function nameOf(id: string): string {
    return names.value.get(id) ?? '';
  }
  const names = computed(() => workspaceNames(workspaces.value));
  // The registry may not be there yet; the configuration names the folders.
  const activeName = computed(() => {
    const folders = useConfigStore().folders;
    return nameOf(activeId.value) || (folders.length ? workspaceLabel(undefined, folders) : '');
  });

  function setError(e: unknown) {
    error.value = e instanceof Error ? e.message : String(e);
  }

  // list loads the full workspace registry and the active id.
  async function list(): Promise<void> {
    loading.value = true;
    error.value = null;
    try {
      const resp = await api<{ workspaces: Workspace[]; active_id: string }>(
        'GET', '/api/workspaces');
      workspaces.value = resp.workspaces ?? [];
    } catch (e) {
      setError(e);
    } finally {
      loading.value = false;
    }
  }

  // create registers a new workspace. It does NOT activate it; the returned
  // DTO carries the new id for callers that want to activate next.
  async function create(name: string, folders: string[]): Promise<Workspace> {
    error.value = null;
    const ws = await api<Workspace>('POST', '/api/workspaces', { name, folders });
    workspaces.value.push(ws);
    return ws;
  }

  // update renames and/or replaces the folders of a workspace in place.
  // History is preserved server-side; the returned DTO replaces the local copy.
  async function update(
    id: string,
    patch: {
      name?: string;
      folders?: string[];
      max_parallel?: number | null;
      max_test_parallel?: number | null;
    },
  ): Promise<Workspace> {
    error.value = null;
    const ws = await api<Workspace>('PUT', `/api/workspaces/${id}`, patch);
    const idx = workspaces.value.findIndex(w => w.id === id);
    if (idx >= 0) workspaces.value[idx] = ws;
    // Editing the ACTIVE workspace's folders changes the active folder set
    // server-side; refetch config so config.workspaces updates and every
    // folder-derived view reacts (the Mission Control graph and spec tree watch
    // it). Without this they stay stale until a tab switch re-mounts them.
    if (patch.folders !== undefined && isActive(id)) {
      await useConfigStore().load();
    }
    return ws;
  }

  // remove permanently deletes a workspace and wipes its data. The active
  // workspace may be deleted: the server auto-switches the board (to the next
  // workspace or the empty state) and returns the resulting config, which we
  // apply so the sidebar + board reflect the deletion in one round-trip.
  async function remove(id: string): Promise<void> {
    error.value = null;
    const config = await api<ServerConfig>('DELETE', `/api/workspaces/${id}`);
    workspaces.value = workspaces.value.filter(w => w.id !== id);
    await show(config);
  }

  // Shows what the server has open now. The stream does the same for a switch
  // made in another tab.
  async function show(server: ServerConfig): Promise<void> {
    const config = useConfigStore();
    const before = config.workspaceId;
    config.server = server;
    if (config.workspaceId === before) return;
    const tasks = useTaskStore();
    tasks.clear();
    if (config.folders.length) await tasks.refresh();
    else tasks.replace([]);
  }

  async function activate(id: string): Promise<void> {
    error.value = null;
    // Raise the blocking overlay for the whole switch so the UI never paints
    // the new active state over stale old content; lower it in finally even on
    // failure.
    const ui = useUiStore();
    ui.switchingWorkspace = true;
    try {
      const config = await api<ServerConfig>('POST', `/api/workspaces/${id}/activate`);
      await show(config);
    } finally {
      ui.switchingWorkspace = false;
    }
  }

  return {
    workspaces, activeId, isActive, loading, error, active, activeName, nameOf,
    list, create, update, remove, activate,
  };
});
