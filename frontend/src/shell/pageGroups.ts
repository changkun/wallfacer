// The pages that share an entry of the navigation: which of them is on screen, and which a person
// used last, where the entry leads.
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { getStored, setStored } from '../lib/storage';
import { PAGE_GROUPS, pageAt, type NavGroup, type NavItem } from './nav';

const keyOf = (group: NavGroup) => `wallfacer-${group.id}`;

export function usePageGroups() {
  const route = useRoute();
  /** The page on screen that is one of them, with those beside it. */
  const open = computed(() => {
    const page = pageAt(route.path);
    const group = page && PAGE_GROUPS.find((g) => g.pages.includes(page));
    return group && { group, page };
  });
  const last = ref(Object.fromEntries(PAGE_GROUPS.map((g) => [g.id, getStored(keyOf(g))])));
  watch(open, (now) => {
    if (!now) return;
    last.value[now.group.id] = now.page.id;
    setStored(keyOf(now.group), now.page.id);
  }, { immediate: true });
  const entries = computed(() => PAGE_GROUPS.map(({ id, label, icon, pages }): NavItem => ({ id, label, icon, to: (pages.find((p) => p.id === last.value[id]) ?? pages[0]).to })));
  return { open, entries };
}
