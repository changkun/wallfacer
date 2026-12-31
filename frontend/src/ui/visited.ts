// The views that this tab had before and after the one on screen, for two arrows that lead there as
// Back and Forward of the browser do: to the same step of the history, with what is kept in it,
// such as how far down it was read.
import { onScopeDispose, ref } from 'vue';
import { useRouter } from 'vue-router';

export function useVisited() {
  const router = useRouter();
  const isThere = (which: 'back' | 'forward') => typeof router.options.history.state[which] === 'string';
  const [before, after] = [ref(isThere('back')), ref(isThere('forward'))];
  onScopeDispose(router.afterEach(() => { [before.value, after.value] = [isThere('back'), isThere('forward')]; }));
  return {
    /** Whether there is a view to go back to. */ before,
    /** Whether one was left with Back. */ after,
    back: () => router.back(),
    forward: () => router.forward(),
  };
}
