// How many errors in production wait for the person. The stream of the tasks says it, so
// that the rail knows it on every page and nothing is asked for that.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { plural } from '../lib/format';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export const useWaitingErrors = defineStore('waitingErrors', () => {
  const workspace = useOpenWorkspaceStore();
  const count = ref(0);
  watch(() => workspace.id, () => { count.value = 0; }, { flush: 'sync' });
  /** What the navigation says about them, and '' for none. */
  const words = computed(() => (count.value ? `${plural(count.value, 'new error')} in production` : ''));
  return { count, words };
});
