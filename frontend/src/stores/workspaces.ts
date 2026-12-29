// The workspaces of this server, and the way from one to another.
import { defineStore } from 'pinia';
import { ref, computed, watch } from 'vue';

import { ApiError } from '../api/client';
import { call } from './call';
import { useOpenWorkspaceStore } from './openWorkspace';
import { useTaskStore } from './tasks';
import { useUiStore } from './ui';
import { onReturn } from '../lib/connection';
import { workspaceLabel, workspaceNames } from '../lib/workspaceName';
import type { TaskCounts, Workspace, WorkspaceState } from '../api/types';
import type { AppProgram, Hooks, Shipping, SpecsChoice, StartedIn } from '../api/types.gen';

export const useWorkspacesStore = defineStore('workspaces', () => {
  const opened = useOpenWorkspaceStore();

  /** All that this person may see, the one opened last first. */
  const workspaces = ref<Workspace[]>([]);
  /** Whether the list has arrived; until then an empty one says nothing. */
  const loaded = ref(false);
  const loading = ref(false);
  const error = ref<string | null>(null);
  /** Whether the server can open the folder window of the system for this browser. */
  const folderWindow = ref(true);
  /** The repository that the person started Wallfacer in, while it has no workspace. */
  const startedIn = ref<StartedIn | null>(null);
  /** The tasks at work and waiting, also in workspaces that no tab shows. One without any is left out. */
  const counts = ref<TaskCounts[]>([]);

  const activeId = computed(() => opened.id);
  function isActive(id: string): boolean {
    return id !== '' && id === activeId.value;
  }

  /** What a workspace is called, and where it is when others have the same name. */
  function partsOf(id: string): { label: string; place: string } {
    return names.value.get(id) ?? { label: '', place: '' };
  }
  /** The name of a workspace in one line, told apart from others of the same name. */
  function nameOf(id: string): string {
    const { label, place } = partsOf(id);
    return place ? `${label} (${place})` : label;
  }
  const names = computed(() => workspaceNames(workspaces.value));
  // One that was made a moment ago may not be in the list yet.
  const activeName = computed(() => {
    const open = opened.state?.workspace;
    return nameOf(activeId.value) || (open ? workspaceLabel(open.name, open.folders) : '');
  });

  function setError(e: unknown) {
    error.value = e instanceof Error ? e.message : String(e);
  }

  async function list(): Promise<void> {
    loading.value = true;
    error.value = null;
    try {
      const resp = await call('GET /api/workspaces');
      workspaces.value = resp.workspaces;
      folderWindow.value = resp.folder_window;
      startedIn.value = resp.started_in ?? null;
      loaded.value = true;
    } catch (e) {
      setError(e);
    } finally {
      loading.value = false;
    }
  }

  onReturn(() => { if (error.value) void list(); });
  // The stream tells what has become of the open one, and the list has that one too.
  watch(() => opened.state?.workspace, (now) => {
    const at = workspaces.value.findIndex((w) => w.id === now?.id);
    if (at >= 0) workspaces.value[at] = now!;
  });

  // pickFolder opens the folder window of the system and gives the path of the
  // folder chosen in it, or '' for none. Where it turns out that there is no
  // window, folderWindow says so afterwards.
  async function pickFolder(): Promise<string> {
    try {
      return (await call('POST /api/workspaces/pick-folder')).path ?? '';
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'folder_picker_unavailable')) throw e;
      folderWindow.value = false;
      return '';
    }
  }

  /** Renames a workspace, or changes its folders, its limits, how its app starts, what its hooks are or how it ships. What it has done stays with it. */
  async function update(
    id: string,
    patch: {
      name?: string;
      folders?: string[];
      max_parallel?: number | null;
      max_test_parallel?: number | null;
      max_turns_alone?: number | null;
      programs?: AppProgram[];
      shipping?: Shipping;
      shipping_of?: Record<string, Shipping>;
      hooks?: Hooks;
      hooks_of?: Record<string, Hooks>;
      specs?: SpecsChoice;
      specs_of?: Record<string, SpecsChoice>;
      recorded?: boolean;
      look_at?: string[]; linear_teams?: string[];
      notes_hidden?: boolean;
      /** the short name of the one for new tasks, or empty for the usual one */
      workflow?: string;
      shown?: boolean;
      /** of the one that it belongs to, or empty for the person alone */
      organization?: string;
    },
  ): Promise<Workspace> {
    error.value = null;
    return put(await call('PUT /api/workspaces/{id}', { id, body: patch }));
  }

  /** Writes the specs that the app has of a repository into a folder of it. */
  const moveSpecs = async (id: string, repository: string, folder: string) => put(await call('POST /api/workspaces/{id}/move-specs', { id, body: { repository, folder } }));

  /** Takes over what the server says about a workspace, which can be a new one. */
  async function put(ws: Workspace): Promise<Workspace> {
    const at = workspaces.value.findIndex((w) => w.id === ws.id);
    if (at >= 0) workspaces.value[at] = ws;
    else workspaces.value.push(ws);
    if (isActive(ws.id)) await opened.load();
    return ws;
  }

  /** Deletes a workspace with all that it has done. When it is the open one, the next takes its place. */
  async function remove(id: string): Promise<void> {
    error.value = null;
    await call('DELETE /api/workspaces/{id}', { id });
    workspaces.value = workspaces.value.filter(w => w.id !== id);
    if (isActive(id)) await openNext();
  }

  /** Leaves the open workspace, which is gone, for the first of the list that has a folder. */
  async function openNext(): Promise<void> {
    const gone = activeId.value;
    const next = workspaces.value.find((w) => w.folders.length && w.id !== gone);
    try {
      if (next) await activate(next.id);
    } finally {
      if (isActive(gone)) opened.state = null;
    }
  }

  const activate = (id: string) => open(() => call('POST /api/workspaces/{id}/open', { id }));

  /**
   * Opens the workspace of a folder. The server knows whether there is one, and makes it if not.
   * It refuses that without the organization, when there are several that it could belong to.
   */
  const openFolder = (path: string, organization?: string) => open(() => call('POST /api/workspaces/open', { body: { path, organization } }));

  // The page is covered for the whole way, or it would show the new name over
  // the old content.
  async function open(ask: () => Promise<WorkspaceState>): Promise<void> {
    error.value = null;
    const ui = useUiStore();
    ui.switchingWorkspace = true;
    try {
      opened.state = await ask();
      await useTaskStore().refresh();
    } finally {
      ui.switchingWorkspace = false;
    }
  }

  return {
    workspaces, loaded, activeId, isActive, loading, error, counts, activeName, nameOf, partsOf, folderWindow, startedIn,
    list, update, moveSpecs, put, remove, activate, openNext, openFolder, pickFolder,
  };
});
