// Where the bricks of a wall lie. The wall grows from both sides towards the person, who
// stands at the lowest open place. Bricks are laid in the order in which the tasks landed, so
// that a new one takes a free place and moves no other.

/** The height of a brick, and the room between two. */
export const BRICK = 24;
export const GAP = 5;
/** Room at the lowest open place, in which the person stands. */
const STAND = 92;
/** How far a brick stays behind the end of the one under it. */
const STEP = 8;
const LEFT_FIRST = 40;

export interface Brick {
  /** The course, 0 at the bottom. */
  course: number;
  x: number;
  width: number;
}

type Side = 'left' | 'right';

/** The bricks of one course end at left, and begin again at right. */
interface Course { left: number; right: number }

export interface Wall {
  bricks: Brick[];
  /** Free places for work that is not finished, the nearest to the person first. */
  open: Brick[];
  /** Where the person stands: the middle, and the course they stand in. */
  person: { x: number; course: number };
  /** How many courses there are. */
  courses: number;
}

/** Lays bricks of these widths, the oldest first, in a wall that is `room` wide, and finds places for up to `open` more of `openWidth`. */
export function lay(widths: number[], room: number, open: number, openWidth = 88): Wall {
  // Before the page is laid out it has no width, and no course would ever be open.
  if (room < STAND) return { bricks: [], open: [], person: { x: room / 2, course: 0 }, courses: 0 };
  const courses: Course[] = [];
  const at = (n: number) => courses[n] ?? { left: 0, right: room };
  const isClosed = (n: number) => at(n).left >= at(n).right;

  /** Whether a brick of this width lies on others over its whole length. */
  function isCarried(n: number, side: Side, width: number): boolean {
    if (n === 0 || isClosed(n - 1)) return true;
    const below = at(n - 1);
    return side === 'left' ? at(n).left + width <= below.left - GAP - STEP : at(n).right - width >= below.right + GAP + STEP;
  }
  // A course is begun this much later than the one below it. The more, the flatter are the
  // slopes, so that a wide wall is no higher than a narrow one. The two differ, because a wall
  // that is its own mirror looks like a pattern.
  const later = { left: Math.max(46, room / 12), right: Math.max(70, room / 8.5) };
  /** The smaller, the sooner a place is taken. */
  const turn = (n: number, side: Side) => (side === 'left' ? n * later.left + at(n).left : n * later.right + LEFT_FIRST + room - at(n).right);
  function places(width: number) {
    const free: { n: number; side: Side }[] = [];
    for (let n = 0; n <= courses.length; n++) {
      if (isClosed(n)) continue;
      for (const side of ['left', 'right'] as const) {
        const fits = at(n).left + width <= at(n).right;
        // The lowest open course takes a brick of any width, which closes it.
        if ((fits || isLowest(n)) && isCarried(n, side, width)) free.push({ n, side });
      }
    }
    return free;
  }
  const isLowest = (n: number) => n === 0 || isClosed(n - 1);

  const bricks = widths.map((asked): Brick => {
    const { n, side } = places(asked).reduce((a, b) => (turn(b.n, b.side) < turn(a.n, a.side) ? b : a));
    const course = (courses[n] ??= at(n));
    const rest = course.right - course.left - asked - GAP;
    if (isLowest(n) && rest < STAND) {
      const brick = { course: n, x: course.left, width: course.right - course.left };
      course.left = course.right;
      return brick;
    }
    const x = side === 'left' ? course.left : course.right - asked;
    if (side === 'left') course.left += asked + GAP; else course.right -= asked + GAP;
    return { course: n, x, width: asked };
  });

  let lowest = 0;
  while (isClosed(lowest)) lowest++;
  const person = { x: (at(lowest).left + at(lowest).right) / 2, course: lowest };
  /** The place after this many others at the end of a course. */
  const place = (n: number, side: Side, after = 0): Brick =>
    ({ course: n, x: side === 'left' ? at(n).left + after * (openWidth + GAP) : at(n).right - openWidth - after * (openWidth + GAP), width: openWidth });
  const above = places(openWidth).filter(({ n }) => n !== lowest).map(({ n, side }) => place(n, side));
  // The lowest course has room for several while little has been built.
  const left = at(lowest).right - at(lowest).left - STAND;
  const beside = Math.min(Math.floor(left / 2 / (openWidth + GAP)), Math.max(1, Math.ceil((open - above.length) / 2)));
  const low = Array.from({ length: Math.max(0, beside) }, (_, i) => [place(lowest, 'left', i), place(lowest, 'right', i)]).flat();
  const far = (b: Brick) => Math.abs(b.x + b.width / 2 - person.x);
  return { bricks, open: [...low, ...above].sort((a, b) => far(a) - far(b)).slice(0, open), person, courses: courses.length };
}
