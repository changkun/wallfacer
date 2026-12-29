// Which columns of a board are folded into narrow strips. Only a person folds a column, never the
// board, so nothing moves while they look at it; the browser keeps their choice. A phone shows
// one column at a time, which has its whole width.
import { computed } from 'vue';
import { useMedia } from '../lib/useSize';
import { useTurned } from '../ui/groups';

/** A phone, on which the board is one column with the names of all above it (BoardFrame). */
export const ONE_COLUMN = '(max-width: 768px)';

export function useFolding(key: string) {
  const onPhone = useMedia(ONE_COLUMN);
  const { turned, turn } = useTurned(key);
  const canFold = computed(() => !onPhone.value);
  return { canFold, isFolded: (id: string) => canFold.value && turned.value.has(id), turn };
}
