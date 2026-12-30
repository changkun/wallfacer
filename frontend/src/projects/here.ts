// The project that the page on screen is about, for what marks it in the navigation.
import { computed, watch } from 'vue';
import { useRoute } from 'vue-router';
import { PLAN, projectOf } from '../lib/links';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { FIRST, useProjectsStore } from './projects';

/** Undefined on a page that is about none, or about all. */
export function useProjectHere() {
  const route = useRoute();
  const projects = useProjectsStore();
  const specs = useSpecStore();
  const tasks = useTaskStore();

  /** The plan is about the project of what is open in it, or about the one that it shows. */
  function ofPlan(): string | undefined {
    const { spec, folder, task } = route.query;
    const open = spec ? specs.find(String(spec), folder ? String(folder) : undefined) : task ? tasks.find(String(task)) : undefined;
    if (open) return open.project ?? FIRST;
    return projects.shown?.id ?? (projects.several ? undefined : FIRST);
  }
  return computed(() => projectOf(route.path) ?? (route.path === PLAN ? ofPlan() : undefined));
}

/** Keeps which project was open last, for the ways that lead to a conversation and name none. */
export function useLastProject() {
  const route = useRoute();
  const projects = useProjectsStore();
  watch(() => projectOf(route.path), (id) => { if (id !== undefined) projects.wasOpen(id); }, { immediate: true });
}
