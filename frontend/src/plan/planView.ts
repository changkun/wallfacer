// The two views of the plan: the list of the specs with the open one beside it, and the map
// of specs and tasks. The address names what is open, and a map that was chosen is what the
// plan opens with until the list is.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { PLAN } from '../lib/links';
import { getStored, setStored } from '../lib/storage';

export type PlanView = 'list' | 'map';
const KEY = 'wallfacer-plan-view';

const useChosenView = defineStore('planView', () => {
  const chosen = ref<PlanView>(getStored(KEY) === 'map' ? 'map' : 'list');
  function choose(view: PlanView) {
    chosen.value = view;
    setStored(KEY, view);
  }
  return { chosen, choose };
});

export function usePlanView() {
  const route = useRoute();
  const router = useRouter();
  const kept = useChosenView();
  return computed<PlanView>({
    get() {
      if (route.query.view === 'map') return 'map';
      return route.query.spec || route.query.task || route.query.view ? 'list' : kept.chosen;
    },
    set(view) {
      kept.choose(view);
      void router.push({ path: PLAN, query: view === 'map' ? { view } : {} });
    },
  });
}
