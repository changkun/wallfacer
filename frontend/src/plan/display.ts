// How this person has the plan show its specs. Which of its two layouts is open is in the
// address; one that was chosen is what the plan opens with until the other is.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { PLAN } from '../lib/links';
import { useProjectsStore } from '../projects/projects';
import { useDisplay } from '../stores/display';
import { STANDARD, type PlanView } from './view';

export function usePlanDisplay() {
  const route = useRoute();
  const router = useRouter();
  const projects = useProjectsStore();
  const kept = useDisplay<PlanView>('plan', STANDARD);

  const layout = computed<PlanView['layout']>(() => {
    if (route.query.view === 'map') return 'map';
    return route.query.spec || route.query.task || route.query.view ? 'list' : kept.view.value.layout;
  });
  const view = computed<PlanView>(() => {
    const chosen = kept.view.value;
    // The groups of the projects are not there while the page shows only one.
    return { ...chosen, layout: layout.value, group: chosen.group === 'project' && !projects.together ? STANDARD.group : chosen.group };
  });
  const open = (to: PlanView['layout']) => router.push({ path: PLAN, query: to === 'map' ? { view: to } : {} });

  function change(to: Partial<PlanView>) {
    const moves = to.layout && to.layout !== layout.value;
    kept.change(to);
    if (moves) void open(to.layout!);
  }
  function reset() {
    const moves = layout.value !== STANDARD.layout;
    kept.reset();
    if (moves) void open(STANDARD.layout);
  }
  return { view, changed: kept.changed, change, reset };
}
