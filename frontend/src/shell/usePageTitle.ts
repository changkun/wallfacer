import { computed, type Ref } from 'vue';
import { useHead } from '@unhead/vue';
import { useRoute } from 'vue-router';
import { PRODUCT } from '../lib/product';
import { useWorkspacesStore } from '../stores/workspaces';
import { useInboxStore } from '../inbox/inbox';
import { usePlaceName } from './placeName';

/**
 * Titles the browser's tab with how much waits for the person, the page or its project, and the
 * workspace: "(2) Schedule · demo · Wallfacer". The first page has only the name of the product.
 */
export function usePageTitle(first: Ref<boolean>) {
  const route = useRoute();
  const inbox = useInboxStore();
  const nameOf = usePlaceName();
  const workspaces = useWorkspacesStore();
  useHead(computed(() => {
    const names = [first.value ? '' : nameOf(route), workspaces.activeName, PRODUCT].filter(Boolean).join(' · ');
    return { title: inbox.count ? `(${inbox.count}) ${names}` : names };
  }));
}
