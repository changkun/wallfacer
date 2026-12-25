// Where the accepted work of the open workspace is. The page and the dot beside a
// branch read the same answer, which GitHub changes without telling: whoever shows
// it asks again now and then.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api } from '../api/client';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';
import type { Page } from './facts';

const NOTHING: Page = { repositories: [], coming: [], others: [], others_total: 0 };

export const useShippingStore = defineStore('shipping', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  // A task that is accepted, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}`).join());
  const page = useResource(
    (signal) => (workspace.folders.length ? api<Page>('GET', inWorkspace('/shipping'), undefined, signal) : Promise.resolve(NOTHING)),
    { reloadOn: [states, () => workspace.foldersKey], forgetOn: [() => workspace.id] },
  );
  // Its parts are refs, which the store would take out.
  return { page: markRaw(page) };
});
