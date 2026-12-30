// What stands beside the tabs of a project: a filter for the names in the open one, and "+", which
// makes what the tab has. Where they are drawn depends on the room.
import { computed, ref, watch, type Ref } from 'vue';
import { useRouter } from 'vue-router';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { t } from '../i18n';
import { MAP, SPECS } from '../lib/links';
import { useUiStore } from '../stores/ui';
import type { MenuItem } from '../ui/AppMenu.vue';
import { ALL, useProjectsStore } from './projects';
import type { PageTab } from './sideTab';

export type SideTools = ReturnType<typeof useSideTools>;

export function useSideTools(project: () => string, tab: Ref<PageTab>) {
  const router = useRouter();
  const ui = useUiStore();
  const chatWindow = useChatWindowStore();
  const projects = useProjectsStore();

  const filters = ref(false);
  const words = ref('');
  /** A note is begun, and its field is there. */
  const noting = ref(false);
  function filter(on: boolean) {
    filters.value = on;
    words.value = '';
  }
  const FINDS: Record<PageTab, string> = { chat: t('Filter chat'), work: t('Filter work'), plan: t('Filter plan'), notes: t('Filter notes') };
  const finds = computed(() => FINDS[tab.value]);
  watch(tab, () => { filter(false); noting.value = false; });

  const NEW: Record<Exclude<PageTab, 'chat'>, { label: string; run: () => void }> = {
    work: { label: t('New task'), run: () => { ui.newTask = true; } },
    plan: { label: t('New spec'), run: () => { chatWindow.begin({ text: NEW_SPEC }); } },
    notes: { label: t('New note'), run: () => { noting.value = true; } },
  };
  const add = computed(() => (tab.value === 'chat' ? undefined : NEW[tab.value]));

  /** The plan has a page of its own, with the specs of all projects and as a map. */
  const more = computed<MenuItem<'all' | 'map'>[]>(() => (tab.value !== 'plan' ? [] : [
    ...(projects.several ? [{ id: 'all', label: t('All projects'), icon: 'plan' } as const] : []), { id: 'map', label: t('Map'), icon: 'graph' },
  ]));
  function go(to: 'all' | 'map') {
    projects.show(to === 'all' ? ALL : project());
    void router.push(to === 'all' ? SPECS : MAP);
  }
  return { filters, words, filter, finds, noting, add, more, go };
}
