// The view that this tab had before, for an arrow that leads there as Back of the browser does: to
// the same step of the history, with what is kept in it, such as how far down it was read.
import { onScopeDispose, ref } from 'vue';
import { useRouter } from 'vue-router';

export function useEarlier() {
  const router = useRouter();
  const isThere = () => typeof router.options.history.state.back === 'string';
  const there = ref(isThere());
  onScopeDispose(router.afterEach(() => { there.value = isThere(); }));
  return { /** Whether there is one. */ there, go: () => router.back() };
}
