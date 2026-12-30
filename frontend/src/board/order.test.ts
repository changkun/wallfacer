import { describe, expect, it } from 'vitest';
import { aTask } from '../../tests/task';
import { ordered } from './order';
import type { Placed } from './placed';

const card = (id: string, made: number, changed: number): Placed => ({ id, task: aTask({ id }), tags: [], place: 0, made, changed });
const cards = [card('a', 1, 9), card('b', 3, 1), card('c', 2, 5)];
const ids = (all: Placed[]) => all.map((c) => c.id).join(' ');

describe('the cards in an order', () => {
  it('stay as the person has put them', () => {
    expect(ids(ordered(cards, 'hand'))).toBe('a b c');
  });

  it('have the newest or the last changed first', () => {
    expect([ids(ordered(cards, 'newest')), ids(ordered(cards, 'changed'))]).toEqual(['b c a', 'a c b']);
  });

  it('keep the order of equal ones', () => {
    expect(ids(ordered([card('a', 1, 2), card('b', 1, 2), card('c', 4, 2)], 'newest'))).toBe('c a b');
  });
});
