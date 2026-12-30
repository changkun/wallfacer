// Whether the author has pushed since the page got the pull request. The answer that all of
// Shipping is drawn from has the last commit of each, and costs GitHub nothing more.
import { computed, onMounted, ref, watch, type Ref } from 'vue';
import { instant } from '../../lib/format';
import { useWhileSeen } from '../../ui/whileSeen';
import { useShippingStore } from '../state';
import type { Pull, PullPlace } from './draft';

const EVERY_MS = 30_000;

export function usePushed(place: Ref<PullPlace>, pull: Ref<Pull | undefined>) {
  const { page } = useShippingStore();
  onMounted(() => { if (!page.loading.value) void page.reload(); });
  useWhileSeen(() => { void page.reload(); }, EVERY_MS);

  const got = ref(0);
  watch(pull, () => { got.value = Date.now(); }, { immediate: true, flush: 'sync' });
  return computed(() => {
    const repository = page.data.value?.repositories.find((r) => r.folder === place.value.folder);
    // What GitHub told before the page got the pull request can be older than what it shows.
    if (!pull.value || !repository?.known_at || instant(repository.known_at) < got.value) return false;
    const last = page.data.value!.others.find((o) => o.repository === repository.name && o.pull?.number === place.value.number)?.pull?.head;
    return !!last && last !== pull.value.head;
  });
}
