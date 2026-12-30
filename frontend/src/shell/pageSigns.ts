// The signs of the pages in the navigation: how much waits for the person at the Inbox, and with a
// dot that tasks have come up at the Board. They are the same in the sidebar and in the bar at the
// foot of a phone.
import { computed } from 'vue';
import { useInboxStore } from '../inbox/inbox';
import type { PageSign } from '../ui/pageSign';
import { useNewTasks } from './useNewTasks';
import { t } from '../i18n';

/** By the ID of the page. */
export function usePageSigns() {
  const inbox = useInboxStore();
  const hasNewTasks = useNewTasks();
  return computed<Partial<Record<string, PageSign>>>(() => ({
    inbox: inbox.count ? { count: inbox.count, text: t('{0} waiting', inbox.count) } : undefined,
    board: hasNewTasks.value ? { text: t('New tasks') } : undefined,
  }));
}
