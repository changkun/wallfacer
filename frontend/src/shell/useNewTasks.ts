import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { BOARD } from '../lib/links';
import { FIRST, useProjectsStore } from '../projects/projects';
import { useTaskStore } from '../stores/tasks';

/** Whether tasks have come up that the person has not had on screen, on the board or on the page of their project. */
export function useNewTasks() {
  const route = useRoute();
  const tasks = useTaskStore();
  const projects = useProjectsStore();
  const seen = ref(new Set<string>());
  const known = computed(() => tasks.tasks.map((t) => ({ id: t.id, project: t.project ?? FIRST })));
  // The first list to arrive is what was there, not news.
  watch([known, () => route.path, () => projects.here, () => tasks.loaded], ([now, path, here], [, , , before]) => {
    const all = path === BOARD || !before;
    seen.value = new Set(now.filter((t) => all || t.project === here || seen.value.has(t.id)).map((t) => t.id));
  }, { immediate: true });
  return computed(() => known.value.some((t) => !seen.value.has(t.id)));
}
