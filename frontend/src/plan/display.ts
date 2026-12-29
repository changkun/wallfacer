// How this person has the plan show its specs. Which of its layouts is open is in the address;
// the one that was chosen last is what the plan opens with, see useWholeAddress.
import { computed } from 'vue';
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router';
import { COLUMNS, MAP } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import { useProjectsStore } from '../projects/projects';
import { useDisplay } from '../stores/display';
import { useFocusedLink } from './usePlanAddress';
import { STANDARD, VALUES, type PlanView } from './view';

export function usePlanDisplay() {
  const route = useRoute();
  const router = useRouter();
  const projects = useProjectsStore();
  const focused = useFocusedLink();
  const onPhone = useMedia(PHONE);
  const kept = useDisplay<PlanView>('plan', STANDARD, VALUES);

  const layout = computed<PlanView['layout']>(() => {
    const { spec, task, view } = route.query;
    const asked = view === 'map' || view === 'columns' ? view : spec || task || view ? 'list' : kept.view.value.layout;
    return asked === 'columns' && onPhone.value ? 'list' : asked;
  });
  const view = computed<PlanView>(() => {
    const chosen = kept.view.value;
    // The groups of the projects are not there while the page shows only one.
    return { ...chosen, layout: layout.value, group: chosen.group === 'project' && !projects.together ? STANDARD.group : chosen.group };
  });

  function change(to: Partial<PlanView>) {
    const moves = to.layout && to.layout !== layout.value;
    kept.change(to);
    // The list is found as it was left.
    const address: Record<PlanView['layout'], () => RouteLocationRaw> = { list: focused, columns: () => COLUMNS, map: () => MAP };
    if (moves) void router.push(address[to.layout!]());
  }
  return { view, onPhone, change };
}
