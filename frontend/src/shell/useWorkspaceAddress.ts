// The address names the workspace (?ws=), so that a copied link opens the same
// one, and two tabs can show two. On the way in the tab opens the one that its
// link names; from then on the address follows the open workspace.
import { computed, onBeforeUnmount, ref, watch, type ComputedRef } from 'vue';
import { useRouter, type RouteLocationNormalized } from 'vue-router';
import { reason } from '../ui/action';
import { useToastStore } from '../ui/toast';
import { useWorkspacesStore } from '../stores/workspaces';

/**
 * Opens the first workspace of the tab as soon as the list of them has arrived.
 * The answer is whether it is known what the tab shows. No page is there before:
 * one without a workspace would ask in vain, and one that lets go of what it
 * showed of the last workspace would take what the link names out of the address.
 */
export function useWorkspaceAddress(): ComputedRef<boolean> {
  const router = useRouter();
  const workspaces = useWorkspacesStore();
  const toasts = useToastStore();
  // Read before anything is loaded: the watch below rewrites the address.
  const asked = router.currentRoute.value.query.ws;
  const started = ref(false);

  const named = (to: RouteLocationNormalized) => ({
    path: to.path, hash: to.hash, query: { ...to.query, ws: workspaces.activeId },
  });
  const missing = (to: RouteLocationNormalized) => workspaces.activeId !== '' && to.query.ws !== workspaces.activeId;

  onBeforeUnmount(router.beforeEach((to) => (missing(to) ? named(to) : true)));
  watch(() => workspaces.activeId, () => {
    const here = router.currentRoute.value;
    if (missing(here)) void router.replace(named(here));
  });

  async function openFirst() {
    if (typeof asked === 'string' && asked) {
      if (await opened(asked)) return;
    }
    // The server lists the one first that was opened last.
    const last = workspaces.workspaces.find((w) => w.folders.length && w.id !== asked);
    if (last) await opened(last.id);
  }

  async function opened(id: string): Promise<boolean> {
    const linked = id === asked;
    if (!workspaces.workspaces.some((w) => w.id === id)) {
      toasts.push('The workspace of this link does not exist here.', { kind: 'error' });
      return false;
    }
    try {
      await workspaces.activate(id);
      return true;
    } catch (e) {
      toasts.push(`${linked ? 'The workspace of this link' : `The workspace ${workspaces.nameOf(id)}`} was not opened. ${reason(e)}`, { kind: 'error' });
      return false;
    }
  }

  watch(() => workspaces.loaded, async (there) => {
    if (!there || started.value) return;
    if (!workspaces.activeId) await openFirst();
    started.value = true;
  }, { immediate: true });

  // While the list cannot be had, the first-run page says why.
  return computed(() => started.value || !!workspaces.error || workspaces.activeId !== '');
}
