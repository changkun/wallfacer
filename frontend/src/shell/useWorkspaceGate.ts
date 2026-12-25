import { computed, type ComputedRef } from 'vue';
import { useRoute } from 'vue-router';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

// useWorkspaceGate reports whether the page shows a workspace while none is
// open. App.vue then shows FirstRunPage in its place. AppLayout shows neither
// before it is known what the tab opens, so that page never appears for a moment
// first.
export function useWorkspaceGate(): ComputedRef<boolean> {
  const route = useRoute();
  const workspace = useOpenWorkspaceStore();
  return computed(() => route.meta?.needsWorkspace === true && workspace.folders.length === 0);
}
