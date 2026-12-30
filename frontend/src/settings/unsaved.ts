// Asks before the person leaves a page on which something typed is not saved.
import { onMounted, onUnmounted } from 'vue';
import { useRouter, type RouteLocationNormalized } from 'vue-router';
import { useDialogStore } from '../ui/dialog';

type Way = (to: RouteLocationNormalized, from: RouteLocationNormalized) => boolean;
const samePath: Way = (to, from) => to.path === from.path;

/** stays tells the ways on which what is typed is still there. */
export function useUnsaved(unsaved: () => boolean, what: string, stays: Way = samePath) {
  const router = useRouter();
  const dialog = useDialogStore();
  const stop = router.beforeEach((to, from) => stays(to, from) || !unsaved() || dialog.discard(what));
  const onUnload = (e: BeforeUnloadEvent) => { if (unsaved()) e.preventDefault(); };
  onMounted(() => window.addEventListener('beforeunload', onUnload));
  onUnmounted(() => { stop(); window.removeEventListener('beforeunload', onUnload); });
}
