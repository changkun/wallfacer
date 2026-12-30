// How large a logo looks: the side of a square as large as what a band around it would hold.
// A star and a square of the same width do not look the same, and by this measure they are not.
import { pointsOnPath } from 'points-on-path';

type Point = [number, number];

const NUMBER = String.raw`[-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?`;
const ARC = new RegExp(String.raw`(${NUMBER})[\s,]*(${NUMBER})[\s,]*(${NUMBER})[\s,]*([01])[\s,]*([01])[\s,]*(${NUMBER})[\s,]*(${NUMBER})`, 'gi');
/** The two flags of an arc may stand without a space, which the library does not read. */
const spaced = (d: string) => d.replace(/([aA])([^a-df-zA-DF-Z]*)/g, (_, a: string, numbers: string) => a + numbers.replace(ARC, '$1 $2 $3 $4 $5 $6 $7 '));

/** The points at the outside of the paths and circles of a drawing. */
function outline(art: string): Point[] {
  const all: Point[] = [];
  for (const [, d] of art.matchAll(/<path[^>]*?\sd="([^"]+)"/g)) for (const run of pointsOnPath(spaced(d), 0.05)) all.push(...run);
  for (const [, x, y, r] of art.matchAll(/<circle cx="([\d.]+)" cy="([\d.]+)" r="([\d.]+)"/g)) {
    for (let a = 0; a < 2 * Math.PI; a += Math.PI / 30) all.push([Number(x) + Number(r) * Math.cos(a), Number(y) + Number(r) * Math.sin(a)]);
  }
  all.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const turn = (o: Point, a: Point, b: Point) => (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
  const half = (points: Point[]) => {
    const kept: Point[] = [];
    for (const p of points) {
      while (kept.length > 1 && turn(kept.at(-2)!, kept.at(-1)!, p) <= 0) kept.pop();
      kept.push(p);
    }
    return kept.slice(0, -1);
  };
  return [...half(all), ...half([...all].reverse())];
}

export function seen(art: string): { size: number; width: number; height: number; middle: Point } {
  const around = outline(art);
  const xs = around.map(([x]) => x);
  const ys = around.map(([, y]) => y);
  const [left, right, top, bottom] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
  const twice = around.reduce((sum, [x, y], i) => sum + x * around[(i + 1) % around.length][1] - around[(i + 1) % around.length][0] * y, 0);
  return { size: Math.sqrt(Math.abs(twice) / 2), width: right - left, height: bottom - top, middle: [(left + right) / 2, (top + bottom) / 2] };
}
