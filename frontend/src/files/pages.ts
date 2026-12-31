// The pages that the server keeps for the open workspace, which a person knows as artifacts: slides,
// reports, charts and pictures that agents made to be looked at. Each has an address, at which it runs without any
// rights of the console.
import { defineStore } from 'pinia';
import { computed, markRaw, watch } from 'vue';
import type { PageFile } from '../api/types';
import { basename, inFolder, pathIn, type Place } from '../lib/paths';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** What a person calls a page, from its place in the folder of the pages. */
export const pageName = (place: string) => place.replace(/([\\/]index)?\.html?$/i, '');
/** The server shows no hidden file as a page. */
export const isWebPage = (path: string) => /(^|[\\/])[^.\\/][^\\/]*\.html?$/i.test(path);

export const usePagesStore = defineStore('pages', () => {
  const workspace = useOpenWorkspaceStore();
  const list = useResource<PageFile[]>(
    async (signal) => (workspace.id ? (await call('GET /pages', { signal })).pages : []),
    { forgetOn: [() => workspace.id, () => workspace.foldersKey] },
  );

  /** Whether the server keeps it. Any other is a file of a repository. */
  const isKept = (page: PageFile) => page.folder === workspace.pagesFolder;
  const pages = computed(() => (list.data.value ?? []).filter((page) => !page.part));

  const pathOf = (page: PageFile) => pathIn(page.folder, page.path);
  /** The one that is kept at a path, or a part of one, or undefined. */
  const at = (path: string) => list.data.value?.find((page) => pathOf(page) === path);
  const nameOf = (page: PageFile) => pageName(page.path);

  /** Their names as the search has those of files. */
  const names = computed(() => pages.value.map((page) => `${basename(page.folder)}/${page.path}`));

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
  return { list: markRaw(list), pages, names, isKept, pathOf, at, called, refresh, nameOf };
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
