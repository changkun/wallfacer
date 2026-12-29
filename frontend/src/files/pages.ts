// The pages of the open workspace: slides, reports, charts and pictures that agents made for a
// person to look at. The server keeps them, and gives each an address, at which it runs without
// any rights of the console. Those in the folder artifacts/ of a repository are here as well.
import { defineStore } from 'pinia';
import { computed, markRaw, watch } from 'vue';
import type { PageFile } from '../api/types';
import { basename, folderNames, inFolder, pathIn, type Place } from '../lib/paths';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** What a person calls a page, from its place in the folder of the pages. */
export const pageName = (place: string) => place.replace(/([\\/]index)?\.html?$/i, '');
const isWebPage = (page: PageFile) => /\.html?$/i.test(page.path);

export const usePagesStore = defineStore('pages', () => {
  const workspace = useOpenWorkspaceStore();
  const list = useResource<PageFile[]>(
    async (signal) => (workspace.id ? (await call('GET /pages', { signal })).pages : []),
    { forgetOn: [() => workspace.id, () => workspace.foldersKey] },
  );

  /** Whether the server keeps it. Any other is a file of a repository. */
  const isKept = (page: PageFile) => page.folder === workspace.pagesFolder;
  // A repository can have a folder of this name for something else, with hundreds of pictures.
  const pages = computed(() => (list.data.value ?? []).filter((page) => !page.part && (isKept(page) || isWebPage(page))));

  const pathOf = (page: PageFile) => pathIn(page.folder, page.path);
  /** What a browser can show of the file at a path, or undefined. */
  const at = (path: string) => list.data.value?.find((page) => pathOf(page) === path);

  const repositories = computed(() => folderNames(workspace.folders));
  const nameOf = (page: PageFile) => pageName(isKept(page) ? page.path : page.path.replace(/^artifacts\//, ''));
  /** The repository that it is in, where that is a question. */
  const repositoryOf = (page: PageFile) => (workspace.folders.length > 1 ? repositories.value.get(page.folder) ?? '' : '');

  /** The names of those that the server keeps, as the search has those of files. */
  const names = computed(() => pages.value.filter(isKept).map((page) => `${basename(page.folder)}/${page.path}`));

  /** The page that an agent means by a name: its file in the folder where the server keeps it, or the whole path. */
  function called(name: string): Place | null {
    const folder = workspace.pagesFolder;
    const { path } = inFolder(name, folder) ?? { path: pathIn(folder, name) };
    return at(path) ? { folder, path, label: basename(path) } : null;
  }

  let reading = true;
  const isRead = () => queueMicrotask(() => { reading = false; });
  isRead();
  /** Reads the list again, once for all that ask in the same moment. */
  function refresh() {
    if (reading) return;
    reading = true;
    isRead();
    void list.reload();
  }

  // Its parts are refs, which the store would take out.
  return { list: markRaw(list), pages, names, isKept, isWebPage, pathOf, at, called, refresh, nameOf, repositoryOf };
});

const SHOWN = /\.(?:html?|svg|png|jpe?g|gif|webp|avif)\b/gi;

/**
 * Finds the pages that are named in a text. The list of them is read when a file of such a
 * kind is named, and again when the next one is, which can have been written since.
 */
export function usePagesIn(text: () => string): (name: string) => Place | null {
  const files = computed(() => text().match(SHOWN)?.length ?? 0);
  watch(files, (n) => { if (n) usePagesStore().refresh(); }, { immediate: true });
  return (name) => (files.value ? usePagesStore().called(name) : null);
}
