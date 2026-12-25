import { expect, it } from 'vitest';
import { hueOf } from './hue';

it('gives a name the same color however it is written', () => {
  expect(hueOf('Reports')).toBe(hueOf(' reports'));
  expect(hueOf('报告')).toBe(hueOf('报告'));
});

it('uses every color, and about as often', () => {
  const uses = new Map<string, number>();
  for (let i = 0; i < 600; i++) uses.set(hueOf(`tag-${i}`), (uses.get(hueOf(`tag-${i}`)) ?? 0) + 1);
  expect([...uses.keys()].sort()).toEqual([1, 2, 3, 4, 5, 6].map((n) => `var(--hue-${n})`));
  expect(Math.min(...uses.values())).toBeGreaterThan(60);
});
