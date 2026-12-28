import { expect, test } from 'vitest';
import { fit, LARGEST, zoom } from '../../ui/view';
import { MARGIN, neighbour, reveal } from './view';

const seen = (view: { x: number; y: number; scale: number }, p: { x: number; y: number }) => ({ x: p.x * view.scale + view.x, y: p.y * view.scale + view.y });

test.each([[390, 420], [760, 560], [1100, 700]])('a wide graph is wholly in sight at %i by %i, with room for its names', (width, height) => {
  const corners = [{ x: 0, y: 0 }, { x: 2400, y: 0 }, { x: 0, y: 900 }, { x: 2400, y: 900 }];
  const view = fit(corners, { width, height }, MARGIN);
  for (const p of corners.map((c) => seen(view, c))) {
    expect(p.x).toBeGreaterThanOrEqual(MARGIN.side - 0.01);
    expect(p.x).toBeLessThanOrEqual(width - MARGIN.side + 0.01);
    expect(p.y).toBeGreaterThanOrEqual(MARGIN.top - 0.01);
    expect(p.y).toBeLessThanOrEqual(height - MARGIN.bottom + 0.01);
  }
});

test('a small graph is not blown up, and one node is in the middle', () => {
  const view = fit([{ x: 50, y: 50 }], { width: 400, height: 300 }, MARGIN);
  expect(view.scale).toBe(1);
  expect(seen(view, { x: 50, y: 50 }).x).toBe(200);
});

test('zooming keeps what is under the pointer there, and has an end', () => {
  const view = { x: 10, y: 20, scale: 0.5 };
  const under = { x: (200 - view.x) / view.scale, y: (100 - view.y) / view.scale };
  expect(seen(zoom(view, 1.7, { x: 200, y: 100 }), under)).toEqual({ x: expect.closeTo(200), y: expect.closeTo(100) });
  expect(zoom(view, 1000, { x: 0, y: 0 }).scale).toBe(LARGEST);
});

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
