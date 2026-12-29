// Asks before the person leaves a page on which something typed is not saved.
import { onMounted, onUnmounted } from 'vue';
import { useRouter } from 'vue-router';
import { useDialogStore } from '../ui/dialog';

export function useUnsaved(unsaved: () => boolean, what: string) {
  const router = useRouter();
  const dialog = useDialogStore();
  const stop = router.beforeEach((to, from) => to.path === from.path || !unsaved() || dialog.confirm({
    title: 'Discard changes?', message: what, confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true,
  }));
  const onUnload = (e: BeforeUnloadEvent) => { if (unsaved()) e.preventDefault(); };
  onMounted(() => window.addEventListener('beforeunload', onUnload));
  onUnmounted(() => { stop(); window.removeEventListener('beforeunload', onUnload); });
}
