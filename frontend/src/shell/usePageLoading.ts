// The code of a page is fetched when the page is first opened. The server is
// on this machine, so all of it can be fetched at the start; then every page
// still opens when the server is stopped, and says itself what is missing.
import { onBeforeUnmount, onMounted } from 'vue';
import { useRouter, type RouteLocationNormalized } from 'vue-router';
import { useToastStore } from '../ui/toast';
import { pageOf } from './nav';
import { t } from '../i18n';

export function usePageLoading() {
  const router = useRouter();
  const toasts = useToastStore();

  onMounted(async () => {
    for (const { components } of router.getRoutes()) {
      const load = components?.default;
      if (typeof load !== 'function') continue;
      try {
        await (load as () => Promise<unknown>)();
      } catch {
        return; // No server now; the page's own fetch will say so.
      }
    }
  });

  onBeforeUnmount(router.onError((_error, to: RouteLocationNormalized) => {
    const page = pageOf(to)?.label;
    toasts.push(page ? t('{0} could not be opened. Wallfacer is not responding.', page) : t('The page could not be opened. Wallfacer is not responding.'), { kind: 'error' });
  }));
}
