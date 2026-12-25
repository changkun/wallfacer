import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { BOARD } from '../lib/links';
import { useTaskStore } from '../stores/tasks';

/** Whether tasks have come up since the person last had the board on screen. */
export function useNewTasks() {
  const route = useRoute();
  const tasks = useTaskStore();
  const seen = ref(new Set<string>());
  const ids = computed(() => tasks.tasks.map((t) => t.id));
  // The first list to arrive is what was there, not news.
  watch([ids, () => route.path, () => tasks.loaded], ([now, path], [, , known]) => {
    if (path === BOARD || !known) seen.value = new Set(now);
  }, { immediate: true });
  return computed(() => ids.value.some((id) => !seen.value.has(id)));
}
