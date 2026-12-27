// The rules that hold for the open workspace, in step with the stream of its tasks. The
// server decides what they allow; this only says it.
import { defineStore } from 'pinia';
import { ref, watch } from 'vue';
import type { BoardRules } from '../api/types';
import type { AutomationSwitches } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const useRulesStore = defineStore('rules', () => {
  /** null when none holds, or while that is not known. */
  const here = ref<BoardRules | null>(null);
  // At once, so that no rule is shown for a workspace that it does not hold for.
  watch(() => useOpenWorkspaceStore().id, () => { here.value = null; }, { flush: 'sync' });

  /** Whose rule keeps a switch of the automation from doing something, or ''. */
  const against = (automation: keyof AutomationSwitches) => (here.value?.idle.includes(automation) ? here.value.organization : '');

  return { here, against };
});
