// The way back from one thing that has an address of its own, such as a task, to where the person
// came from, which can be any page. From one such thing to the next it stays the same, and Back of
// the browser goes through them one by one.
import { computed, shallowRef, watch } from 'vue';
import { useRouter, type RouteLocation, type RouteLocationRaw } from 'vue-router';
import { useOneThing } from '../ui/bar';
import { pageOf } from './nav';

interface OpenThing {
  /** Tells what the address names from others of its kind, and is empty while it names none. */
  id: () => string;
  /** Whether an address names one of that kind. */
  isOne: (to: RouteLocation) => boolean;
  /** Where the way leads whoever came from outside of the console. */
  below: () => RouteLocationRaw;
}

/** Puts the way back into the bar, with the name of the page that it leads to. */
export function useCameFrom({ id, isOne, below }: OpenThing) {
  const router = useRouter();
  /** The address before this one in the history of the tab. A reload keeps it. */
  const before = () => { const at = router.options.history.state.back; return typeof at === 'string' ? at : ''; };
  /** Where the person came from, unless it was from outside of the console. */
  const from = shallowRef('');
  watch(id, (now, was) => {
    const at = before();
    if (!now || !was) from.value = '';
    if (now && at && !isOne(router.resolve(at))) from.value = at;
  }, { immediate: true, flush: 'sync' });

  const to = computed(() => from.value || below());
  function leave() {
    if (from.value && from.value === before()) router.back();
    else void router.replace(to.value);
  }
  useOneThing(() => (id() ? { label: pageOf(router.resolve(to.value))?.label ?? 'Back', to: to.value, over: true, leave } : undefined));
  return { leave };
}
