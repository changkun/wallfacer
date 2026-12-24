// The address names the workspace (?ws=), so that a copied link opens the same
// one. On the way in, a link's workspace becomes the active one; from then on
// the address follows the active workspace.
import { onBeforeUnmount, watch } from 'vue';
import { useRouter, type RouteLocationNormalized } from 'vue-router';
import { reason } from '../ui/action';
import { useToastStore } from '../ui/toast';
import { useWorkspacesStore } from '../stores/workspaces';

export function useWorkspaceAddress() {
  const router = useRouter();
  const workspaces = useWorkspacesStore();
  const toasts = useToastStore();
  // Read before anything is loaded: the watch below rewrites the address.
  const asked = router.currentRoute.value.query.ws;

  const named = (to: RouteLocationNormalized) => ({
    path: to.path, hash: to.hash, query: { ...to.query, ws: workspaces.activeId },
  });
  const missing = (to: RouteLocationNormalized) => workspaces.activeId !== '' && to.query.ws !== workspaces.activeId;

  onBeforeUnmount(router.beforeEach((to) => (missing(to) ? named(to) : true)));
  watch(() => workspaces.activeId, () => {
    const here = router.currentRoute.value;
    if (missing(here)) void router.replace(named(here));
  });

  /** Opens the workspace the link named, once the list of workspaces is there. */
  async function openAsked() {
    if (typeof asked !== 'string' || !asked || workspaces.isActive(asked)) return;
    if (!workspaces.workspaces.some((w) => w.id === asked)) {
      toasts.push('The workspace of this link does not exist here.', { kind: 'error' });
      return;
    }
    try {
      await workspaces.activate(asked);
    } catch (e) {
      toasts.push(`The workspace of this link was not opened. ${reason(e)}`, { kind: 'error' });
    }
  }

  return { openAsked };
}
