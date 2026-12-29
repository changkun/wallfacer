// The history of a repository as a wall. A release is a finished course of bricks, as high as it
// had commits; what is not released are the courses on top, which are not finished yet.
import { releases } from './answer';
import { factOf, type Repository } from './facts';
import { needsPerson, type Work } from './needs';

/** Courses that a wall has at most, so that the page below it stays in sight. */
const HEIGHT = 13;
/** Releases that it shows; the tab has the older ones. */
const RELEASES = 6;
/** How much shorter each open course is than the one below it. */
const STEP = 0.21;
/** The commits that one course can stand for. In a wide window it has about 20 bricks, so a small wall has one for each. */
const COMMITS = [20, 50, 100, 200, 500, 1000, 2000, 5000, 10_000, 50_000];

export interface Finished { release: Repository['releases'][number]; courses: number }
export interface Wall {
  /** How far each open course goes, from 0 to 1, the lowest first. */
  open: number[];
  /** The newest first. */
  finished: Finished[];
}

/** Steps that go down to the right and have the area of so many courses. */
function steps(area: number): number[] {
  const lengths = (top: number) => Array.from({ length: Math.ceil(top / STEP) }, (_, i) => Math.min(1, top - i * STEP));
  let [low, high] = [0, area + 1 / STEP];
  for (let i = 0; i < 40; i++) {
    const middle = (low + high) / 2;
    if (lengths(middle).reduce((sum, l) => sum + l, 0) < area) low = middle; else high = middle;
  }
  // Laid by hand: each second one goes a little further, and the one above it less.
  return lengths(high).filter((l) => l > 0.04).map((l, i, all) => (i && i + (i % 2) < all.length ? l + (i % 2 ? 0.035 : -0.035) : l));
}

export function wallOf(repository: Repository): Wall {
  const open = releases(repository) ? repository.waiting_total : repository.course.kinds.reduce((n, k) => n + k.commits, 0);
  const built = (each: number): Wall => ({
    open: steps(open / each),
    finished: repository.releases.slice(0, RELEASES).map((release) => ({ release, courses: Math.max(1, Math.round(release.commits / each)) })),
  });
  const height = (wall: Wall) => wall.open.length + wall.finished.reduce((n, f) => n + f.courses, 0);
  return COMMITS.map(built).find((wall) => height(wall) <= HEIGHT) ?? built(COMMITS.at(-1)!);
}

/** How a brick that is not in the wall yet looks: it waits for the person, is broken, or is being made. */
export type Brick = 'waits' | 'broken' | 'made';

export function brickOf(work: Work): Brick {
  const { dot } = factOf(work.work, work.repository.branch);
  if (dot === 'err') return 'broken';
  return needsPerson(work) ? 'waits' : 'made';
}

/** Widths of the bricks of a course. They are masonry and stand for nothing, and stay the same for the same name. */
export function bricks(name: string, n: number): number[] {
  let seed = [...name].reduce((sum, c) => (sum * 31 + c.codePointAt(0)!) % 2147483647, 7);
  const next = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  return Array.from({ length: n }, () => Math.round(34 + next() ** 1.7 * 98));
}
