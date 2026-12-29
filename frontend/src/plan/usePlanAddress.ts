// The address names what is open in the plan, so that it can be linked to and
// Back returns to it. The focus of the store follows the address; when
// something else moves the focus, the address follows that.
import { computed, onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { COLUMNS, MAP, PLAN, promptLink, specLink, SPECS } from '../lib/links';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useSpecLink } from './useSpecLink';
import type { PlanView } from './view';

const text = (value: unknown) => (typeof value === 'string' ? value : '');

/** The address of what has the focus, or of the list while nothing has it. */
export function useFocusedLink() {
  const specs = useSpecStore();
  const link = useSpecLink();
  return () => {
    if (specs.focusedTaskId) return promptLink(specs.focusedTaskId);
    return specs.focusedSpecPath ? link(specs.focusedSpecPath, specs.focusedSpecFolder) : SPECS;
  };
}

/** Links from before the address had a query. */
const linkedBefore = (hash: string) => /^#(?:plan|spec)\/(.+)$/.exec(hash)?.[1];

/**
 * An address that names neither a view nor what is open, such as that of the navigation, gets the
 * view that the person chose last, in place of itself: Back then leads to what was seen before. As
 * the list, the plan is found as it was left.
 */
export function useWholeAddress(chosen: () => PlanView['layout']) {
  const route = useRoute();
  const router = useRouter();
  const focused = useFocusedLink();
  const link = { list: undefined, columns: COLUMNS, map: MAP };
  const names = () => route.path !== PLAN || !!(route.query.spec || route.query.task || route.query.view);
  let left: ReturnType<typeof focused> | undefined = focused();
  watch(() => route.fullPath, () => {
    const old = linkedBefore(route.hash);
    if (!names()) void router.replace(old ? specLink(decodeURIComponent(old)) : link[chosen()] ?? left ?? SPECS);
    left = undefined;
  }, { immediate: true });
}

export function usePlanAddress() {
  const route = useRoute();
  const router = useRouter();
  const specs = useSpecStore();
  const tasks = useTaskStore();
  const focused = useFocusedLink();

  const spec = computed(() => (route.path === PLAN ? text(route.query.spec) : ''));
  const folder = computed(() => text(route.query.folder));
  const task = computed(() => (route.path === PLAN && !spec.value ? text(route.query.task) : ''));

  function followAddress() {
    if (task.value) {
      const known = tasks.find(task.value);
      if (specs.focusedTaskId !== task.value || known) specs.focusTask(task.value, known ? taskName(known) : '');
      return;
    }
    const same = specs.focusedSpecPath === spec.value && (!folder.value || specs.focusedSpecFolder === folder.value);
    if (!same || specs.focusedTaskId) specs.focusSpec(spec.value, folder.value);
  }

  onMounted(() => {
    // An address without anything is about to be completed, see useWholeAddress.
    if (spec.value || task.value || route.query.view) followAddress();
    watch([spec, folder, task, () => tasks.find(task.value)], () => { if (route.path === PLAN) followAddress(); });
    watch([() => specs.focusedSpecPath, () => specs.focusedTaskId], ([path, id]) => {
      if (route.path === PLAN && (path !== spec.value || id !== task.value)) void router.push(focused());
    });
  });

  return { spec, folder, task };
}
