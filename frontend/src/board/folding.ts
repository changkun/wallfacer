// Which columns of a board are folded into narrow strips. Only a person folds a column, never the
// board, so nothing moves while they look at it; the browser keeps their choice. A phone shows
// one column at a time, which has its whole width.
import { computed } from 'vue';
import { useMedia } from '../lib/useSize';
import { useTurned } from '../ui/groups';

export function useFolding(key: string) {
  const onPhone = useMedia('(max-width: 768px)');
  const { turned, turn } = useTurned(key);
  const canFold = computed(() => !onPhone.value);
  return { canFold, isFolded: (id: string) => canFold.value && turned.value.has(id), turn };
}
