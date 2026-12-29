import { computed, type Ref } from 'vue';
import { useHead } from '@unhead/vue';
import { useRoute } from 'vue-router';
import { PRODUCT } from '../lib/product';
import { useWorkspacesStore } from '../stores/workspaces';
import { useWorkNow } from '../task/now';
import { pageOf } from './nav';

/** Titles the browser's tab with the number of the tasks that wait for the person, the page and the workspace: "(2) Schedule · demo · Wallfacer". The first page has only the name of the product. */
export function usePageTitle(first?: Ref<boolean>) {
  const route = useRoute();
  const { needs } = useWorkNow();
  const workspaces = useWorkspacesStore();
  useHead(computed(() => {
    const names = [first?.value ? '' : pageOf(route)?.label, workspaces.activeName, PRODUCT].filter(Boolean).join(' · ');
    return { title: needs.value.length ? `(${needs.value.length}) ${names}` : names };
  }));
}
