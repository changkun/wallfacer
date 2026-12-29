// The specs of the workspace, folder by folder, and the one that has the focus.
// Plan shows them; the chat and the palette talk about the
// same one. Two folders can have a spec at the same path, so a spec is known by
// both.
import { defineStore } from 'pinia';
import { computed, ref, shallowRef, watch } from 'vue';
import type { SpecGroup, SpecIndex, SpecNode, SpecProgress, SpecStaleCandidate, SpecStatus, SpecTree } from '../api/types';
import { onReturn } from '../lib/connection';
import { reason } from '../ui/action';
import { call } from './call';
import { useOpenWorkspaceStore } from './openWorkspace';

export type Spec = SpecNode & {
  workspace: string;
  /** Its status as it is shown. A complete one whose code has changed since is outdated, whether somebody has said so or not. */
  state: SpecStatus;
};

/** The specs of one folder of the workspace. */
export interface SpecFolder {
  workspace: string;
  label: string;
  nodes: Spec[];
  progress: Record<string, SpecProgress>;
  /** Its specs/README.md. */
  roadmap?: SpecIndex;
}

export const useSpecStore = defineStore('specs', () => {
  const answered = shallowRef<SpecGroup[]>([]);
  const folders = computed<SpecFolder[]>(() => answered.value.map(({ workspace, label, nodes, progress, index }) => ({
    workspace, label, progress, roadmap: index, nodes: nodes.map((node) => ({ ...node, workspace, state: changesOf(node) ? 'stale' : node.spec.status })),
  })));
  /** The specs of all folders. */
  const tree = computed(() => folders.value.flatMap((f) => f.nodes));
  /** Whether the server has answered for this workspace. */
  const loaded = ref(false);
  const loading = ref(false);
  /** Why the last load failed. What was there before stays. */
  const error = ref('');

  const focusedSpecPath = ref('');
  const askedFolder = ref('');
  const focusedTaskId = ref('');
  const focusedTaskTitle = ref('');

  /** The workspace has none, and no roadmap either. Only the server can say so; a failed load does not. */
  const none = computed(() => loaded.value && !folders.value.some((f) => f.nodes.length || f.roadmap));

  /** The spec at a path; without a folder, the first folder that has one. */
  function find(path: string, folder = ''): Spec | undefined {
    return folders.value.find((f) => (!folder || f.workspace === folder) && f.nodes.some((n) => n.path === path))
      ?.nodes.find((n) => n.path === path);
  }
  const roadmapAt = (path: string, folder = '') => folders.value
    .find((f) => f.roadmap?.path === path && (!folder || f.workspace === folder))?.roadmap;

  const focusedNode = computed(() => (focusedSpecPath.value ? find(focusedSpecPath.value, askedFolder.value) : undefined));
  const focusedIndex = computed(() => (focusedSpecPath.value ? roadmapAt(focusedSpecPath.value, askedFolder.value) : undefined));
  const focusedSpecFolder = computed(() => focusedNode.value?.workspace ?? focusedIndex.value?.workspace ?? askedFolder.value);

  function applyTree(answer: Partial<SpecTree>) {
    answered.value = answer.groups ?? [];
    loaded.value = true;
    error.value = '';
  }

  // An answer that a later request, or another workspace, has overtaken is dropped.
  let asked = 0;
  async function fetchTree() {
    const mine = ++asked;
    loading.value = true;
    try {
      const answer = await call('GET /specs/tree');
      if (mine === asked) applyTree(answer);
    } catch (e) {
      if (mine === asked) error.value = reason(e);
    }
    if (mine === asked) loading.value = false;
  }

  onReturn(() => { if (error.value) void fetchTree(); });

  // Another workspace has other specs, whichever page is shown.
  watch(() => useOpenWorkspaceStore().foldersKey, (_now, before) => { if (before) clear(); }, { flush: 'sync' });
  function clear() {
    asked++;
    askedStale++;
    loading.value = false;
    answered.value = [];
    loaded.value = false;
    error.value = '';
    stale.value = [];
    focusSpec('');
  }

  /** How many of the specs below one are complete. */
  const progressOf = ({ workspace, path }: Spec): SpecProgress | undefined => folders.value.find((f) => f.workspace === workspace)?.progress[path];

  // Asked for apart from the tree: the server reads the history of git for it.
  const stale = ref<SpecStaleCandidate[]>([]);
  /** Why the last comparison with the code failed. */
  const staleError = ref('');
  let askedStale = 0;
  /**
   * What has changed since a complete spec was last updated. The server names
   * only the path, so nothing is said where two folders have the same one.
   */
  function changesOf({ path, spec }: SpecNode): SpecStaleCandidate | undefined {
    const candidate = spec.status === 'complete' ? stale.value.find((c) => c.path === path) : undefined;
    return candidate && answered.value.filter((g) => g.nodes.some((n) => n.path === path)).length === 1 ? candidate : undefined;
  }
  async function findStale() {
    const mine = ++askedStale;
    try {
      const { candidates } = await call('GET /specs/stale-candidates');
      if (mine === askedStale) [stale.value, staleError.value] = [candidates, ''];
    } catch (e) {
      if (mine === askedStale) staleError.value = reason(e);
    }
  }

  /** Gives a spec, or the roadmap of a folder, the focus; '' takes it away. */
  function focusSpec(path: string, folder = '') {
    focusedSpecPath.value = path;
    askedFolder.value = folder;
    focusedTaskId.value = '';
    focusedTaskTitle.value = '';
  }

  function focusTask(id: string, title: string) {
    focusSpec('');
    focusedTaskId.value = id;
    focusedTaskTitle.value = title;
  }

  return {
    folders, tree, none, loaded, loading, error, find, progressOf, applyTree, fetchTree,
    stale, staleError, changesOf, findStale,
    focusedSpecPath, focusedSpecFolder, focusedNode, focusedIndex, focusedTaskId, focusedTaskTitle, focusSpec, focusTask,
  };
});
