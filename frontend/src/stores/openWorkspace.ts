// The workspace that this tab shows, and the address of the requests about it.
// Another tab may show another one. To go to one, see stores/workspaces.ts.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import type { Workspace, WorkspaceState } from '../api/types';
import { folderNames, inArchive, inFolder, pathIn, withoutArchive, type Inside } from '../lib/paths';
import { call } from './call';

export const useOpenWorkspaceStore = defineStore('openWorkspace', () => {
  /** What the server says about it, apart from its tasks. Null while none is open. */
  const state = ref<WorkspaceState | null>(null);
  const id = computed(() => state.value?.workspace.id ?? '');
  const folders = computed(() => state.value?.workspace.folders ?? []);
  // Compared by content, so that a new answer with the same folders reloads nothing.
  const foldersKey = computed(() => folders.value.join('\n'));
  const names = computed(() => (folders.value.length > 1 ? folderNames(folders.value) : new Map<string, string>()));
  /** What to call a folder, or '' while the workspace has no other. */
  const folderName = (folder: string) => names.value.get(folder) ?? '';
  /** Where the server keeps its pages, or ''. */
  const pagesFolder = computed(() => state.value?.pages ?? '');
  /** Where the specs of each folder are. */
  const specsAt = computed(() => state.value?.workspace.specs_at ?? {});
  /** The folders with specs that are in the app. */
  const specFolders = computed(() => Object.values(specsAt.value).filter((at) => !at.folder).map((at) => at.dir));
  /** The folders whose files can be opened. */
  const openable = computed(() => [...folders.value, ...pagesFolder.value ? [pagesFolder.value] : [], ...specFolders.value]);

  /** By what a spec is known whose file is at this path: its folder, and its path as every link and comment has it. */
  function specIn(file: string): { folder: string; path: string } | null {
    for (const [folder, { dir }] of Object.entries(specsAt.value)) {
      const at = inFolder(file, dir);
      if (at) return { folder, path: withoutArchive(`specs/${at.label}`) };
    }
    return null;
  }

  /** The file of a spec, by its path in links. */
  function fileOf(folder: string, spec: string, archived = false): string {
    const { dir } = specsAt.value[folder] ?? { dir: `${folder}/specs` };
    return pathIn(dir, (archived ? inArchive(spec) : spec).replace(/^specs\//, ''));
  }

  /** The page or the spec in the app that is at this path, or null. */
  function inApp(file: string): Inside | null {
    for (const folder of specFolders.value) {
      const at = inFolder(file, folder);
      if (at) return { ...at, label: `specs/${at.label}` };
    }
    return inFolder(file, pagesFolder.value);
  }

  let asked = 0;
  /** Asks the server again. */
  async function load(): Promise<void> {
    const [mine, here] = [++asked, id.value];
    if (!here) return;
    try {
      const got = await call('GET ');
      // A later request, or another workspace opened meanwhile, knows better.
      if (mine === asked && here === id.value) state.value = got;
    } catch {
      // The stream of its tasks says when the server or the workspace is gone.
    }
  }

  /** Takes what the stream of its tasks says, which is newer than the answer to any request before it. */
  function tell(now: WorkspaceState) {
    if (now.workspace.id !== id.value) return;
    asked++;
    state.value = now;
  }

  return { state, id, folders, folderName, foldersKey, pagesFolder, specsAt, specFolders, openable, specIn, fileOf, inApp, load, tell };
});

/** The workspace that is open now, for what goes on with it when another one is opened. */
export const here = () => inWorkspace('');
/** The same for another workspace, for a call that is about it. */
export const at = ({ org, id }: Pick<Workspace, 'org' | 'id'>) => `/api/o/${encodeURIComponent(org)}/w/${encodeURIComponent(id)}`;

/** The address of a request about the open workspace. Without one the server answers that there is none. */
export function inWorkspace(path: string): string {
  const of = useOpenWorkspaceStore().state?.workspace;
  return at(of ?? { org: 'local', id: 'none' }) + path;
}
