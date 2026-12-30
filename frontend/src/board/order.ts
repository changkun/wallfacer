// The orders in which the board can show its tasks, beside the one the person has put them in.
import type { Placed } from './placed';
import type { OrderBy } from './view';

const VALUE: Record<Exclude<OrderBy, 'hand'>, (card: Placed) => number> = { newest: (c) => c.made, changed: (c) => c.changed };

/** The latest first. Those of the same time keep their order. */
export function ordered(cards: Placed[], by: OrderBy): Placed[] {
  if (by === 'hand') return cards;
  const value = VALUE[by];
  return [...cards].sort((a, b) => value(b) - value(a));
}
