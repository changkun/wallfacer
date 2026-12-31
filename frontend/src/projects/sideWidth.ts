// How wide the pane beside the conversation of a project is. Without a choice of the person its style
// says that, by the width of the page. What they have pulled it to is remembered, and is less while
// the conversation would have no room.
import { computed, onBeforeUnmount, onMounted, ref, type Ref } from 'vue';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useEdge } from '../ui/pull';

const WIDTH = 'wallfacer-project-side-width';
const LEAST = 300;
/** What the conversation keeps: short lines, and the room at both sides of them. */
const TALK = 400;

export function useSideWidth(pane: Ref<HTMLElement | null>) {
  const chosen = ref(Number(getStored(WIDTH)) || 0);

  /** As they are on the screen, and 0 while that is not known. */
  const own = ref(0);
  const page = ref(0);
  let sizes: ResizeObserver | undefined;
  onMounted(() => {
    const el = pane.value!;
    const measure = () => { own.value = el.offsetWidth; page.value = el.parentElement?.clientWidth ?? 0; };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    sizes = new ResizeObserver(measure);
    for (const it of [el, el.parentElement]) if (it) sizes.observe(it);
  });
  onBeforeUnmount(() => sizes?.disconnect());

  const most = () => (page.value ? Math.max(LEAST, page.value - TALK) : 1200);
  const fit = (to: number) => Math.round(Math.min(most(), Math.max(LEAST, to)));
  /** Undefined while the person has chosen none. */
  const width = computed(() => (chosen.value ? fit(chosen.value) : undefined));
  const edge = useEdge({
    size: computed(() => width.value ?? own.value), least: LEAST, most, upright: true, after: true,
    resize: (to) => { chosen.value = fit(to); },
    done: () => setStored(WIDTH, String(chosen.value)),
    reset: () => { chosen.value = 0; removeStored(WIDTH); },
  });
  return { width, edge };
}
