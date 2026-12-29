// The orders in which the board can show its tasks, beside the one the person has put them in.
import type { Placed } from './placed';
import type { OrderBy } from './view';

const IMPACT = /^impact:\s*(\d+(?:\.\d+)?)$/i;

/** The highest impact that a task carries, as the tag impact:N. */
function impactOf({ tags }: Pick<Placed, 'tags'>): number {
  const values = tags.map((tag) => Number(IMPACT.exec(tag)?.[1] ?? NaN)).filter((n) => !Number.isNaN(n));
  return values.length ? Math.max(...values) : -Infinity;
}

const VALUE: Record<Exclude<OrderBy, 'hand'>, (card: Placed) => number> = {
  newest: (c) => c.made, changed: (c) => c.changed, cost: (c) => c.task?.usage.cost_usd ?? 0, impact: impactOf,
};

/** The highest value first. Those of the same value keep their order, and those without one come last. */
export function ordered(cards: Placed[], by: OrderBy): Placed[] {
  if (by === 'hand') return cards;
  const value = new Map(cards.map((c) => [c, VALUE[by](c)]));
  // Two that have none give NaN, which sort takes as equal.
  return [...cards].sort((a, b) => value.get(b)! - value.get(a)! || 0);
}
