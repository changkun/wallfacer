// The agents that work in the open workspace. The stream of the tasks keeps them, and brings all of
// them again when it begins anew.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import type { AgentAction, AgentAtWork } from '../api/types.gen';
import { useOpenWorkspaceStore } from './openWorkspace';

/** What is done for each task now, by its ID. When several agents work on one, that is the tool that was taken up last. */
export function actionsOf(agents: AgentAtWork[]): Map<string, AgentAction> {
  const actions = new Map<string, AgentAction>();
  for (const { kind, id, action } of agents) {
    const other = actions.get(id);
    if (kind !== 'task' || !action) continue;
    if (!other || (action.tool && (!other.tool || action.since > other.since))) actions.set(id, action);
  }
  return actions;
}

export const useAgentsStore = defineStore('agents-at-work', () => {
  const workspace = useOpenWorkspaceStore();
  const all = ref<AgentAtWork[]>([]);
  watch(() => workspace.id, () => { all.value = []; }, { flush: 'sync' });
  return { all, actions: computed(() => actionsOf(all.value)) };
});
