// What a browser can show of the folder artifacts/ of the open workspace: web pages and
// pictures. Agents write them when they are asked to. The server gives each an address, at
// which a page runs without any rights of the console.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api } from '../api/client';
import type { ArtifactInfo, ArtifactList } from '../api/types';
import { pathIn, within } from '../lib/paths';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

export const FOLDER = 'artifacts';
const PICTURE = /\.(svg|png|jpe?g|gif|webp|avif|ico)$/i;
export const isPage = (name: string) => /\.html?$/i.test(name);

export const usePagesStore = defineStore('pages', () => {
  const workspace = useOpenWorkspaceStore();
  /** Agents work in the first folder, so that is where the pages are. */
  const home = computed(() => workspace.folders.slice(0, 1));

  // What pages are made of besides, such as their styles, is among the files.
  const list = useResource<ArtifactInfo[]>(
    async (signal) => {
      if (!home.value.length) return [];
      const { artifacts } = await api<ArtifactList>('GET', inWorkspace('/artifacts'), undefined, signal);
      return (artifacts ?? []).filter((a) => isPage(a.name) || PICTURE.test(a.name));
    },
    { forgetOn: [() => workspace.id, () => workspace.foldersKey] },
  );
  const pages = computed(() => (list.data.value ?? []).filter((a) => isPage(a.name)));

  const pathOf = (page: ArtifactInfo) => pathIn(home.value[0], `${FOLDER}/${page.path}`);
  /** What a browser can show of the file at a path, or undefined. */
  function at(path: string): ArtifactInfo | undefined {
    const label = within(path, home.value)?.label ?? '';
    return label.startsWith(`${FOLDER}/`) ? list.data.value?.find((a) => a.path === label.slice(FOLDER.length + 1)) : undefined;
  }

  // Its parts are refs, which the store would take out.
  return { list: markRaw(list), pages, pathOf, at };
});
