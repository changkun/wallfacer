// Which part of its page a project shows. The address names it, and the browser keeps for each
// project the one that was open last beside the conversation. In a narrow window the conversation is one of the tabs, and comes first.
import { computed, type Ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import { taskIn } from '../lib/links';
import { getStored, setStored } from '../lib/storage';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

export type SideTab = 'work' | 'plan' | 'notes';
export type PageTab = 'chat' | SideTab;

export const TABS: Record<PageTab, string> = { chat: t('Chat'), work: t('Work'), plan: t('Plan'), notes: t('Notes') };
const BESIDE: readonly SideTab[] = ['work', 'plan', 'notes'];
const isBeside = (tab: unknown): tab is SideTab => BESIDE.includes(tab as SideTab);

const KEY = 'wallfacer-project-tab:';

export function useSideTab(project: () => string, narrow: Ref<boolean>) {
  const route = useRoute();
  const router = useRouter();
  const workspace = useOpenWorkspaceStore();
  const key = () => `${KEY}${workspace.id}:${project()}`;
  const tab = computed<PageTab>({
    get: (before) => {
      const { tab: named } = route.query;
      // The address has the tab of the task then that lies over the page.
      if (before && taskIn(route)) return before;
      if (isBeside(named) && !taskIn(route)) return named;
      const last = getStored(key());
      return narrow.value ? 'chat' : isBeside(last) ? last : 'work';
    },
    set: (to) => {
      if (isBeside(to)) setStored(key(), to);
      const { view: _view, tab: _tab, ...rest } = route.query;
      void router.replace({ query: { ...rest, ...(to !== 'chat' && { tab: to }) } });
    },
  });
  const tabs = computed(() => (narrow.value ? ['chat' as const, ...BESIDE] : BESIDE));
  return { tab, tabs };
}
