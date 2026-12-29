import { computed } from 'vue';
import { useHead } from '@unhead/vue';
import { useRoute } from 'vue-router';
import { useWorkspacesStore } from '../stores/workspaces';
import { useWorkNow } from '../task/now';
import { pageOf } from './nav';

/** Titles the browser's tab with the number of the tasks that wait for the person, the page and the workspace: "(2) Schedule · demo · Wallfacer". */
export function usePageTitle() {
  const route = useRoute();
  const { needs } = useWorkNow();
  const workspaces = useWorkspacesStore();
  useHead(computed(() => {
    const names = [pageOf(route)?.label, workspaces.activeName, 'Wallfacer'].filter(Boolean).join(' · ');
    return { title: needs.value.length ? `(${needs.value.length}) ${names}` : names };
  }));
}
