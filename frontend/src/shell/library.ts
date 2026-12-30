// The Library: which of its pages a person used last, where its entry leads.
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { getStored, setStored } from '../lib/storage';
import { LIBRARY_PAGES, pageAt, type NavItem } from './nav';
import { t } from '../i18n';

const KEY = 'wallfacer-library';
const isOne = (page: NavItem | undefined) => !!page && LIBRARY_PAGES.includes(page);

export function useLibrary() {
  const route = useRoute();
  const last = ref(getStored(KEY));
  const open = computed(() => { const page = pageAt(route.path); return isOne(page) ? page : undefined; });
  watch(open, (page) => {
    if (!page) return;
    last.value = page.id;
    setStored(KEY, page.id);
  }, { immediate: true });
  return {
    /** The one on screen. */
    open,
    entry: computed((): NavItem => ({ id: 'library', label: t('Library'), icon: 'folder', to: (LIBRARY_PAGES.find((p) => p.id === last.value) ?? LIBRARY_PAGES[0]).to })),
  };
}
