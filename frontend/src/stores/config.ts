// How the server is set up: the harnesses it can run, whether it pushes, and
// whether it knows accounts. What belongs to one workspace is in
// stores/openWorkspace.ts.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api } from '../api/client';
import type { ServerConfig } from '../api/types';

export const useConfigStore = defineStore('config', () => {
  /** Null until the server has answered once. */
  const server = ref<ServerConfig | null>(null);

  let asked = 0;
  async function load(): Promise<void> {
    const mine = ++asked;
    try {
      const got = await api<ServerConfig>('GET', '/api/config');
      if (mine === asked) server.value = got;
    } catch {
      // The banner over the page says that the server does not answer.
    }
  }

  return { server, load };
});
