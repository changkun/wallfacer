import { describe, expect, it } from 'vitest';
import { GAP, lay, type Brick } from './lay';

/** Widths as real tasks have them: many short ones, a few long. The same for each run. */
function widths(n: number): number[] {
  let seed = 11;
  return Array.from({ length: n }, () => {
    seed = (seed * 16807) % 2147483647;
    return 30 + Math.round(90 * (seed / 2147483647) ** 2);
  });
}

const end = (b: Brick) => b.x + b.width;
const inCourse = (bricks: Brick[], course: number) => bricks.filter((b) => b.course === course).sort((a, b) => a.x - b.x);

const CASES = [340, 700, 1000, 1210, 1900].flatMap((room) => [0, 1, 7, 40, 130, 200].map((n) => [n, room] as const));

it('is empty while there is no room for the person', () => {
  expect(lay(widths(7), 0, 6)).toEqual({ bricks: [], open: [], person: { x: 0, course: 0 }, courses: 0 });
});

describe.each(CASES)('a wall of %i tasks in %ipx', (n, room) => {
  const wall = lay(widths(n), room, 6);
  const all = [...wall.bricks, ...wall.open];

  it('has a brick for each task, and no two in one place', () => {
    expect(wall.bricks).toHaveLength(n);
    for (let c = 0; c <= wall.courses; c++) {
      const row = inCourse(all, c);
      row.slice(1).forEach((b, i) => expect(b.x).toBeGreaterThanOrEqual(end(row[i])));
    }
  });

  // An end of a brick may lie over the narrow gap between two others.
  it('has nothing that hangs in the air', () => {
    for (const b of all.filter(({ course }) => course > 0)) {
      const below = inCourse(all, b.course - 1).filter((u) => end(u) > b.x && u.x < end(b));
      const [first, last] = [below[0], below.at(-1)!];
      expect(first.x - b.x).toBeLessThanOrEqual(GAP);
      expect(end(b) - end(last)).toBeLessThanOrEqual(GAP);
      below.slice(1).forEach((u, i) => expect(u.x - end(below[i])).toBeLessThanOrEqual(GAP));
    }
  });

  it('leaves the person room where they stand', () => {
    const { x, course } = wall.person;
    for (const b of inCourse(all, course)) expect(end(b) <= x - 27 || b.x >= x + 27).toBe(true);
  });

  it('keeps every brick where it is when one more is laid', () => {
    expect(lay([...widths(n), 64], room, 6).bricks.slice(0, n)).toEqual(wall.bricks);
  });
});
