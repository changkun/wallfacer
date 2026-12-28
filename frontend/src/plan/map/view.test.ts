import { expect, test } from 'vitest';
import { MARGIN, neighbour, reveal } from './view';

const seen = (view: { x: number; y: number; scale: number }, p: { x: number; y: number }) => ({ x: p.x * view.scale + view.x, y: p.y * view.scale + view.y });

test('a node that is out of sight is brought in, and one in sight moves nothing', () => {
  const area = { width: 400, height: 300 };
  const view = { x: 0, y: 0, scale: 1 };
  expect(seen(reveal(view, { x: 900, y: -40 }, area), { x: 900, y: -40 })).toEqual({ x: 400 - MARGIN.side, y: MARGIN.top });
  expect(reveal(view, { x: 200, y: 100 }, area)).toEqual(view);
});

test('an arrow key goes to the near node in its direction', () => {
  const at = new Map([['a', { x: 0, y: 0 }], ['b', { x: 100, y: 10 }], ['c', { x: 100, y: 300 }], ['d', { x: 220, y: 0 }]]);
  expect(neighbour(at, 'a', 'ArrowRight')).toBe('b');
  expect(neighbour(at, 'b', 'ArrowDown')).toBe('c');
  expect(neighbour(at, 'd', 'ArrowLeft')).toBe('b');
  expect(neighbour(at, 'a', 'ArrowLeft')).toBeNull();
  expect(neighbour(at, 'a', 'x')).toBeNull();
});
