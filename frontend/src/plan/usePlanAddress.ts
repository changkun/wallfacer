// The address names what is open in the plan, so that it can be linked to and
// Back returns to it. The focus of the store follows the address; when
// something else moves the focus, the address follows that.
import { computed, onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { PLAN, promptLink, specLink } from '../lib/links';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useSpecLink } from './useSpecLink';

const text = (value: unknown) => (typeof value === 'string' ? value : '');

export function usePlanAddress() {
  const route = useRoute();
  const router = useRouter();
  const specs = useSpecStore();
  const tasks = useTaskStore();
  const link = useSpecLink();

  const spec = computed(() => (route.path === PLAN ? text(route.query.spec) : ''));
  const folder = computed(() => text(route.query.folder));
  const task = computed(() => (route.path === PLAN && !spec.value ? text(route.query.task) : ''));

  /** The address of what has the focus. */
  const focused = () => {
    if (specs.focusedTaskId) return promptLink(specs.focusedTaskId);
    if (!specs.focusedSpecPath) return { path: PLAN };
    return link(specs.focusedSpecPath, specs.focusedSpecFolder);
  };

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
    // Links from before the address had a query.
    const old = /^#(?:plan|spec)\/(.+)$/.exec(route.hash);
    if (old) {
      void router.replace(specLink(decodeURIComponent(old[1])));
    } else if (route.path === PLAN && !spec.value && !task.value && !route.query.view && (specs.focusedSpecPath || specs.focusedTaskId)) {
      // Coming back to the plan finds it as it was left.
      void router.replace(focused());
    } else {
      followAddress();
    }

    watch([spec, folder, task, () => tasks.find(task.value)], () => { if (route.path === PLAN) followAddress(); });
    watch([() => specs.focusedSpecPath, () => specs.focusedTaskId], ([path, id]) => {
      if (route.path === PLAN && (path !== spec.value || id !== task.value)) void router.push(focused());
    });
  });

  return { spec, folder, task };
}
