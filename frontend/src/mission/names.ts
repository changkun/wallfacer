// The names of the nodes on the drawing. They have the same size however far
// the graph is zoomed out, so there is not always room for all of them: those
// that matter most get it first, and zooming in brings the others.
import type { Point } from './view';

const LETTER = 5.9;
export const LINE = 13;
/** From the middle of a node to the first line of its name. */
export const BELOW = 22;
const LONGEST = 21;
const SHORTEST = 11;
/** A word of this length is not broken for being too long for its line. */
const WORD = 14;

/** The name in lines of at most that many letters, the last one cut off when it is too long. */
export function wrap(name: string, letters: number, lines = 2): string[] {
  const all: string[] = [];
  for (const word of name.split(/\s+/).filter(Boolean)) {
    const last = all.at(-1);
    if (last !== undefined && last.length + 1 + word.length <= letters) all[all.length - 1] = `${last} ${word}`;
    else if (word.length <= Math.max(letters, WORD)) all.push(word);
    else for (let i = 0; i < word.length; i += letters) all.push(word.slice(i, i + letters));
  }
  if (all.length <= lines) return all;
  const kept = all.slice(0, lines);
  const last = kept[lines - 1];
  kept[lines - 1] = `${last.length < letters ? last : last.slice(0, letters - 1).trimEnd()}…`;
  return kept;
}

/**
 * The lines to write below each node, for those whose name has room. at is
 * where the nodes are on the screen, in the order in which they matter.
 */
export function namesWithRoom(at: { id: string; name: string; point: Point; always?: boolean }[]): Map<string, string[]> {
  /** As many as reach half the way to the nodes beside it. */
  const lettersFor = ({ x, y }: Point) => {
    const beside = at.filter(({ point: p }) => p.x !== x && Math.abs(p.y - y) < BELOW).map(({ point: p }) => Math.abs(p.x - x));
    return Math.round(Math.min(LONGEST, Math.max(SHORTEST, Math.min(...beside) / LETTER)));
  };
  type Box = { left: number; right: number; top: number; bottom: number };
  // A mark is never written over.
  const taken: { id: string; box: Box }[] = at.map(({ id, point: { x, y } }) => ({ id, box: { left: x - 7, right: x + 7, top: y - 7, bottom: y + 7 } }));
  const shown = new Map<string, string[]>();
  for (const { id, name, point, always } of at) {
    const letters = always ? LONGEST : lettersFor(point);
    // One line, where there is no room for two.
    for (const most of [2, 1]) {
      const lines = wrap(name, letters, most);
      const half = (Math.max(...lines.map((l) => l.length), 1) * LETTER) / 2;
      const box = { left: point.x - half, right: point.x + half, top: point.y + BELOW - 10, bottom: point.y + BELOW + (lines.length - 1) * LINE + 3 };
      const free = taken.every((t) => t.id === id || t.box.left > box.right || t.box.right < box.left || t.box.top > box.bottom || t.box.bottom < box.top);
      if (!free && !always) continue;
      taken.push({ id, box });
      shown.set(id, lines);
      break;
    }
  }
  return shown;
}
