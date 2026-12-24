import { computed, type ComputedRef } from 'vue';
import { useRoute } from 'vue-router';
import { useTaskStore } from '../stores/tasks';

// useWorkspaceGate reports whether the page shows a workspace while none is
// open. App.vue then shows FirstRunPage in its place. It says no until the
// configuration is known, so that page never appears for a moment first.
export function useWorkspaceGate(): ComputedRef<boolean> {
  const route = useRoute();
  const store = useTaskStore();
  return computed(
    () =>
      route.meta?.needsWorkspace === true &&
      store.config != null &&
      (store.config.workspaces?.length ?? 0) === 0,
  );
}
