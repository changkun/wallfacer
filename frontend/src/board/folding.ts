// How the columns of a board stand. In a wide window they are side by side, and a person folds one
// into a narrow strip, which their browser keeps; the board never folds one, so nothing moves while
// they look at it. A phone has one page with a part for each column that has a task, in the order of
// BELOW_EACH_OTHER. What waits is a card there, with its steps, and all else a line. What is done is
// its head alone until they open it.
import { computed } from 'vue';
import { useMedia } from '../lib/useSize';
import { useTurned, type Group } from '../ui/groups';
import { BELOW_EACH_OTHER } from './columns';

/** A phone, where the columns have no room beside each other. */
export const ONE_COLUMN = '(max-width: 768px)';

/** keyOf tells the columns of one kind from those of another, for what the browser keeps. */
export function useFolding<G extends Group<unknown>>(key: string, all: () => G[], keyOf: (id: string) => string = (id) => id) {
  const onPhone = useMedia(ONE_COLUMN);
  const folded = useTurned(key);
  const opened = useTurned();
  const isClosed = (id: string) => id === 'done' && !opened.turned.value.has(id);
  const parts = () => BELOW_EACH_OTHER.flatMap((id) => all().filter((c) => c.id === id && c.shown.length))
    .map((c) => ({ ...c, canFold: c.id === 'done', folded: isClosed(c.id), inLines: c.id !== 'waiting' }));
  const beside = () => all().map((c) => ({ ...c, canFold: true, folded: folded.turned.value.has(keyOf(c.id)), inLines: false }));
  return {
    onPhone,
    columns: computed(() => (onPhone.value ? parts() : beside())),
    turn: (id: string) => { if (onPhone.value) opened.turn(id); else folded.turn(keyOf(id)); },
  };
}
