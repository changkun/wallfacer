// How an open task lies over the page that it was opened on: as a panel at the right, beside which
// that page is still used, or over all of it. The person chooses the second for as long as a task is
// open, also over a reload. The panel can be moved to the left, where it floats over the page, until
// the tab is loaded again. A window without the room for two panes has no panel.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router';
import { taskIn } from '../../lib/links';
import { getStored, removeStored, setStored } from '../../lib/storage';
import { ONE_PANE, useMedia } from '../../lib/useSize';

const WIDTH = 'wallfacer-task-width';
const WHOLE = 'wallfacer-task-whole';
export const LEAST = 440;
const USUAL = 560;

export const useTaskPlaceStore = defineStore('taskPlace', () => {
  const narrow = useMedia(ONE_PANE);
  const filled = ref(false);
  try { filled.value = sessionStorage.getItem(WHOLE) === '1'; } catch { /* denied */ }
  /** It lies over all of the page. */
  const whole = computed(() => narrow.value || filled.value);
  /** There is a choice. */
  const canBePanel = computed(() => !narrow.value);

  function fill(on: boolean) {
    filled.value = on;
    try {
      if (on) sessionStorage.setItem(WHOLE, '1'); else sessionStorage.removeItem(WHOLE);
    } catch { /* denied */ }
  }

  /** What the person has chosen for the panel, in pixels. */
  const width = ref(Math.max(LEAST, Number(getStored(WIDTH)) || USUAL));
  const keep = () => setStored(WIDTH, String(width.value));
  const reset = () => { width.value = USUAL; removeStored(WIDTH); };

  /** How far the person has moved the panel from its place at the right, in pixels. It is docked there with 0. */
  const away = ref(0);

  return { whole, canBePanel, fill, width, keep, reset, away };
});

/** Whether the page lies below an open task, and nothing of it is seen or used. */
export function useIsBelow() {
  const route = useRoute();
  const place = useTaskPlaceStore();
  return computed(() => place.whole && !!taskIn(route));
}

/** Whether a card or a row leads to the task that is open beside it. It is marked, with aria-current="true", and TaskPlace brings it into sight. */
export function useIsOpenHere(to: () => RouteLocationRaw) {
  const route = useRoute();
  const router = useRouter();
  return computed(() => {
    const open = taskIn(route);
    return !!open && open === taskIn(router.resolve(to()));
  });
}
