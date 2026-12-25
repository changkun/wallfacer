import { computed, type ComputedRef } from 'vue';
import { useRoute } from 'vue-router';
import { useConfigStore } from '../stores/config';

// useWorkspaceGate reports whether the page shows a workspace while none is
// open. App.vue then shows FirstRunPage in its place. It says no until the
// configuration is known, so that page never appears for a moment first.
export function useWorkspaceGate(): ComputedRef<boolean> {
  const route = useRoute();
  const config = useConfigStore();
  return computed(
    () =>
      route.meta?.needsWorkspace === true &&
      config.server != null &&
      (config.server.workspaces?.length ?? 0) === 0,
  );
}
