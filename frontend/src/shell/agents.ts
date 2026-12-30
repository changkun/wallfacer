// The agents that work in the open workspace. The stream of the tasks keeps them.
import { defineStore } from 'pinia';
import { ref, watch } from 'vue';
import type { AgentAtWork } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const useAgentsStore = defineStore('agents-at-work', () => {
  const workspace = useOpenWorkspaceStore();
  const all = ref<AgentAtWork[]>([]);
  watch(() => workspace.id, () => { all.value = []; }, { flush: 'sync' });
  return { all };
});
