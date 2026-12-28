// The folders of the workspace as the page lists them: what is in each folder
// that was opened, as one list of rows from top to bottom. It outlives the
// page, so that the same folders are open when the person comes back.
import { defineStore } from 'pinia';
import { computed, reactive, ref, watch } from 'vue';
import type { FileEntry } from '../api/types';
import { api } from '../api/client';
import { basename, folderNames } from '../lib/paths';
import { reason } from '../ui/action';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';

export interface FileRow {
  /** The path, after the folder of the workspace: one of these may lie in another. */
  id: string;
  path: string;
  name: string;
  /** The folder of the workspace that it is in. */
  root: string;
  isFolder: boolean;
  open: boolean;
  /** 1 for a folder of the workspace. */
  level: number;
  /** The row of the folder that holds it. */
  parent: string;
  /** Its place among its neighbors, from 1, and how many they are. */
  place: number;
  of: number;
  /** What an open folder says instead of its content. */
  note: 'loading' | 'empty' | 'failed' | '';
  problem: string;
}

const inside = (folder: string, name: string) => `${folder.replace(/[\\/]+$/, '')}/${name}`;
// Git's own data; the server refuses to change it.
const shown = (entry: FileEntry) => entry.name !== '.git';

export const useFileTreeStore = defineStore('fileTree', () => {
  const workspace = useOpenWorkspaceStore();
  const entries = reactive(new Map<string, FileEntry[]>());
  const problems = reactive(new Map<string, string>());
  const open = reactive(new Set<string>());
  /** The list is to have the focus as soon as it is there. */
  const wanted = ref(false);

  const asked = new Map<string, number>();
  async function load(root: string, folder: string) {
    const turn = (asked.get(folder) ?? 0) + 1;
    asked.set(folder, turn);
    try {
      const list = await api<FileEntry[]>('GET', inWorkspace(`/explorer/tree?${new URLSearchParams({ workspace: root, path: folder })}`));
      if (asked.get(folder) !== turn) return;
      entries.set(folder, list.filter(shown));
      problems.delete(folder);
    } catch (e) {
      if (asked.get(folder) === turn) problems.set(folder, reason(e));
    }
  }

  // The folders of a workspace are open at first.
  const met = new Set<string>();
  watch(() => workspace.foldersKey, () => {
    for (const root of workspace.folders) {
      if (met.has(root)) continue;
      met.add(root);
      open.add(root);
      void load(root, root);
    }
  }, { immediate: true });

  const names = computed(() => folderNames(workspace.folders));

  const rows = computed(() => {
    const list: FileRow[] = [];
    function add(root: string, path: string, name: string, isFolder: boolean, level: number, parent: string, place: number, of: number) {
      const id = `${root}\n${path}`;
      const isOpen = isFolder && open.has(path);
      const content = isOpen ? entries.get(path) : undefined;
      const problem = isOpen ? problems.get(path) ?? '' : '';
      const note = !isOpen ? '' : problem ? 'failed' : !content ? 'loading' : content.length ? '' : 'empty';
      list.push({ id, path, name, root, isFolder, open: isOpen, level, parent, place, of, note, problem });
      content?.forEach((entry, i) => add(root, inside(path, entry.name), entry.name, entry.type === 'dir', level + 1, id, i + 1, content.length));
    }
    workspace.folders.forEach((root, i) => add(root, root, names.value.get(root)!, true, 1, '', i + 1, workspace.folders.length));
    return list;
  });

  const openRows = computed(() => rows.value.filter((row) => row.open));

  function toggle(row: FileRow) {
    if (row.open) {
      open.delete(row.path);
      return;
    }
    open.add(row.path);
    // Those in it that were left open come back with it.
    for (const at of openRows.value) if (at.id === row.id || at.id.startsWith(`${row.id}/`)) void load(at.root, at.path);
  }

  /** Opens the folders that a file is in, so that its row is there. */
  function reveal(root: string, path: string) {
    const steps = path.slice(root.replace(/[\\/]+$/, '').length + 1).split(/[\\/]/).slice(0, -1);
    let folder = root;
    for (const step of ['', ...steps]) {
      if (step) folder = inside(folder, step);
      if (open.has(folder)) continue;
      open.add(folder);
      void load(root, folder);
    }
  }

  /** Reads the open folders again, or those of them that are named. */
  function lookAgain(folders: string[] | null) {
    for (const row of openRows.value) if (!folders || folders.includes(row.path)) void load(row.root, row.path);
  }

  /** The path as a person knows it: from the name of the folder of the workspace on. */
  function placeOf(root: string, path: string): string {
    return `${names.value.get(root) ?? basename(root)}${path.slice(root.replace(/[\\/]+$/, '').length)}`;
  }

  return { rows, wanted, openFolders: computed(() => openRows.value.map((row) => row.path)), toggle, reveal, lookAgain, load, placeOf };
});
