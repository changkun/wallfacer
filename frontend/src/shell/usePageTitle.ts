import { computed } from 'vue';
import { useHead } from '@unhead/vue';
import { useRoute } from 'vue-router';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { pageOf } from './nav';

/** Titles the browser's tab with the running tasks, the page and the workspace: "(2) Routines · demo · Wallfacer". */
export function usePageTitle() {
  const route = useRoute();
  const tasks = useTaskStore();
  const workspaces = useWorkspacesStore();
  useHead(computed(() => {
    const running = tasks.counts.running;
    const names = [pageOf(route.path)?.label, workspaces.activeName, 'Wallfacer'].filter(Boolean).join(' · ');
    return { title: running > 0 ? `(${running}) ${names}` : names };
  }));
}
