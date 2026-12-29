// The specs as something that a page loads, see ui/LoadState: the store has them for all pages.
import { computed, toRef } from 'vue';
import { useSpecStore } from '../stores/specs';

export function useSpecsLoad() {
  const specs = useSpecStore();
  return {
    data: computed({ get: () => (specs.loaded ? specs.folders : undefined), set: () => {} }),
    error: toRef(specs, 'error'),
    loading: toRef(specs, 'loading'),
    reload: specs.fetchTree,
  };
}
