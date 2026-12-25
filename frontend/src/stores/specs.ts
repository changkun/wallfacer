// The specs of the workspace, and the one that has the focus. Plan shows them;
// the chat, the palette and Mission Control talk about the same one.

import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import { useToastStore } from '../ui/toast';

export interface SpecMeta {
  title?: string;
  status?: string;
  track?: string;
  depends_on?: string[];
  affects?: string[];
  effort?: string;
  created?: string;
  updated?: string;
  author?: string;
  dispatched_task_id?: string | null;
  // Drift-pipeline markers, present only while a spec is in testing.
  implementation_commit?: string | null;
  testing_pending?: string | null;
  // doc marks a free-form, frontmatter-less file surfaced as a render-only
  // node: no status, no lifecycle. The backend sets it; migrating the file
  // (adopting frontmatter) turns it into a normal managed spec.
  doc?: boolean;
}

export interface SpecNode {
  path: string;
  spec: SpecMeta;
  children: string[];
  is_leaf: boolean;
  depth: number;
}

export interface SpecProgress {
  Complete: number;
  Total: number;
}

export interface SpecIndexMeta {
  path: string;
  workspace: string;
  title?: string;
  modified?: string;
}

// SpecGroup is one workspace folder's self-contained spec tree. When a
// workspace spans multiple folders that each have specs/, the navigation
// renders each group separately (keyed by workspace) instead of merging them.
export interface SpecGroup {
  workspace: string;
  label: string;
  nodes: SpecNode[];
  progress: Record<string, SpecProgress>;
  index: SpecIndexMeta | null;
}

export interface SpecTreeData {
  // Flat merged view (kept for the common single-folder case + back-compat).
  nodes: SpecNode[];
  index: SpecIndexMeta | null;
  progress: Record<string, SpecProgress>;
  // Per-folder groups; present when the server splits specs by folder.
  groups?: SpecGroup[];
}

export const useSpecStore = defineStore('specs', () => {
  const tree = ref<SpecNode[]>([]);
  const treeProgress = ref<Record<string, SpecProgress>>({});
  const treeIndex = ref<SpecIndexMeta | null>(null);
  // Per-folder spec groups (empty/single for the common one-folder workspace;
  // multiple when the workspace spans several folders with their own specs/).
  const treeGroups = ref<SpecGroup[]>([]);
  const treeLoading = ref(true);

  // Advisory stale-candidate scan results, keyed by spec path. Populated on
  // demand (plan mount + manual rescan), not on every tree poll — the scan
  // runs git log per complete spec.
  const staleCandidates = ref<Record<string, { files: string[]; reason: string }>>({});

  const focusedSpecPath = ref<string>('');
  const focusedIsIndex = ref(false);
  const focusedTaskId = ref<string>('');
  const focusedTaskTitle = ref<string>('');
  const focusedTaskPrompt = ref<string>('');

  const nodesByPath = computed(() => {
    const m = new Map<string, SpecNode>();
    for (const n of tree.value) m.set(n.path, n);
    return m;
  });

  const focusedNode = computed(() =>
    focusedSpecPath.value ? nodesByPath.value.get(focusedSpecPath.value) ?? null : null,
  );

  // First-spec bootstrap choreography: when a previously empty spec tree
  // gains its first node, auto-focus that node and surface a toast so the
  // workspace transition reads as a single fluid event.
  // Idempotent per session — reconnect-induced re-snapshots are ignored.
  let bootstrapFired = false;
  // The initial load (first applyTree) only establishes the baseline —
  // whether the workspace already has specs or none. It must never be
  // mistaken for the user creating their very first spec, or every fresh
  // page load on a populated workspace would fire the bootstrap toast.
  let initialLoadDone = false;

  function maybeFireBootstrap(nextNodes: SpecNode[]) {
    if (!initialLoadDone) {
      initialLoadDone = true;
      return;
    }
    if (bootstrapFired) return;
    if (tree.value.length > 0 || nextNodes.length === 0) return;
    bootstrapFired = true;
    const first = [...nextNodes].sort((a, b) => a.path.localeCompare(b.path))[0];
    if (!first?.path) return;
    setTimeout(() => focusSpec(first.path), 130);
    setTimeout(() => {
      try {
        useToastStore().push(
          `Your first spec was created at ${first.path}. Rename or move it anytime.`,
          { kind: 'success', timeout: 6000 },
        );
      } catch {
        // toast store not ready (e.g. tests without pinia) — silently skip
      }
    }, 160);
  }

  function applyTree(data: Partial<SpecTreeData>) {
    const nextNodes = data.nodes ?? [];
    maybeFireBootstrap(nextNodes);
    tree.value = nextNodes;
    treeIndex.value = data.index ?? null;
    treeProgress.value = data.progress ?? {};
    treeGroups.value = data.groups ?? [];
    treeLoading.value = false;
  }

  async function fetchTree() {
    try {
      const data = await api<SpecTreeData>('GET', '/api/specs/tree');
      applyTree(data);
    } catch (e) {
      console.error('spec tree:', e);
      treeLoading.value = false;
    }
  }

  interface StaleCandidatesResponse {
    candidates: { path: string; files: string[]; reason: string }[];
  }

  async function fetchStaleCandidates() {
    try {
      const data = await api<StaleCandidatesResponse>('GET', '/api/specs/stale-candidates');
      const map: Record<string, { files: string[]; reason: string }> = {};
      for (const c of data.candidates ?? []) {
        map[c.path] = { files: c.files, reason: c.reason };
      }
      staleCandidates.value = map;
    } catch (e) {
      console.error('stale candidates:', e);
    }
  }

  async function dismissAllStaleCandidates(): Promise<number> {
    const res = await api<{ dismissed: number }>('POST', '/api/specs/dismiss-stale-candidates');
    await fetchStaleCandidates();
    return res.dismissed ?? 0;
  }

  function focusSpec(path: string) {
    focusedSpecPath.value = path;
    focusedIsIndex.value = false;
    focusedTaskId.value = '';
    focusedTaskTitle.value = '';
    focusedTaskPrompt.value = '';
  }

  function focusIndex() {
    focusedSpecPath.value = treeIndex.value?.path ?? '';
    focusedIsIndex.value = true;
    focusedTaskId.value = '';
    focusedTaskTitle.value = '';
    focusedTaskPrompt.value = '';
  }

  function focusTask(id: string, title: string, prompt: string) {
    focusedSpecPath.value = '';
    focusedIsIndex.value = false;
    focusedTaskId.value = id;
    focusedTaskTitle.value = title;
    focusedTaskPrompt.value = prompt;
  }

  return {
    tree, treeProgress, treeIndex, treeGroups, treeLoading, staleCandidates,
    focusedSpecPath, focusedIsIndex, focusedNode, focusedTaskId, focusedTaskTitle, focusedTaskPrompt,
    applyTree, fetchTree, fetchStaleCandidates, dismissAllStaleCandidates, focusSpec, focusIndex, focusTask,
  };
});
