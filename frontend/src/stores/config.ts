// How the server is set up: the open workspace with its folders, the harnesses
// it can run, the switches of the automation, and whether it knows accounts.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { ServerConfig } from '../api/types';

export const useConfigStore = defineStore('config', () => {
  /** Null until the server has answered once. */
  const server = ref<ServerConfig | null>(null);
  const workspaceId = computed(() => server.value?.workspace_id ?? '');
  /** The folders of the open workspace. */
  const folders = computed(() => server.value?.workspaces ?? []);
  // Compared by content, so that a new answer with the same folders reloads nothing.
  const foldersKey = computed(() => folders.value.join('\n'));

  /** How many tasks run and wait in each workspace whose tasks are loaded, as the stream says it. */
  function setGroups(groups: ServerConfig['active_groups']) {
    if (server.value) server.value = { ...server.value, active_groups: groups ?? [] };
  }

  let asked = 0;
  async function load(): Promise<void> {
    const [mine, here] = [++asked, workspaceId.value];
    try {
      const got = await api<ServerConfig>('GET', '/api/config');
      // A later request, or a workspace opened meanwhile, knows better.
      if (mine === asked && here === workspaceId.value) server.value = got;
    } catch {
      // The banner over the page says that the server does not answer.
    }
  }

  return { server, workspaceId, folders, foldersKey, setGroups, load };
});
