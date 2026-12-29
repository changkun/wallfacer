import { describe, expect, it } from 'vitest';
import { aTask } from '../../tests/task';
import { ordered } from './order';
import type { Placed } from './placed';

const card = (id: string, over: Partial<Placed> = {}): Placed => ({ id, task: aTask({ id }), tags: [], place: 0, made: 0, changed: 0, ...over } as Placed);
const tagged = (id: string, ...tags: string[]) => card(id, { tags });
const ids = (cards: Placed[]) => cards.map((c) => c.id).join(' ');

describe('the cards in an order', () => {
  it('stay as the person has put them', () => {
    expect(ids(ordered([tagged('a', 'impact:1'), tagged('b', 'impact:9')], 'hand'))).toBe('a b');
  });

  it('have the highest impact first, by the tag that the card shows', () => {
    expect(ids(ordered([tagged('a', 'impact:1'), tagged('b', 'ui', 'impact:10'), tagged('c', 'Impact: 5')], 'impact'))).toBe('b c a');
  });

  it('have those without an impact last, in their order', () => {
    expect(ids(ordered([tagged('a'), tagged('b', 'impact:3'), tagged('c'), tagged('d', 'impact:7')], 'impact'))).toBe('d b a c');
  });

  it('keep the order of equal ones', () => {
    expect(ids(ordered([tagged('a', 'impact:5'), tagged('b', 'impact:5'), tagged('c', 'impact:high')], 'impact'))).toBe('a b c');
  });

  it('have the newest, the last changed or the most expensive first', () => {
    const usage = (cost_usd: number) => aTask({ usage: { ...aTask().usage, cost_usd } });
    const cards = [card('a', { made: 1, changed: 9, task: usage(2) }), card('b', { made: 3, changed: 1, task: usage(1) }), card('c', { made: 2, changed: 5, task: usage(3) })] as Placed[];
    expect([ids(ordered(cards, 'newest')), ids(ordered(cards, 'changed')), ids(ordered(cards, 'cost'))]).toEqual(['b c a', 'a c b', 'c a b']);
  });
});
