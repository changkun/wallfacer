// The names of the nodes on the drawing. They have the same size however far
// the graph is zoomed out, so there is not always room for all of them: those
// that matter most get it first, and zooming in brings the others.
import type { Point } from '../../ui/view';

/** What a letter takes where the text cannot be measured. */
const LETTER = 5.9;
export const LINE = 13;
/** From the middle of a node to the first line of its name, below the ring of those that wait. */
export const BELOW = 27;
/** The widest and the narrowest line of a name. */
const WIDEST = 124;
const NARROWEST = 65;
/** What stays free between two names. */
const APART = 3;
/** A word of this length is not broken for being too long for its line. */
const WORD = 14;
/** A line may break beside each Chinese character, but not before a mark that ends a clause. */
const PIECES = /\p{Script=Han}[，。、：；！？）”》]*|[^\p{Script=Han}]+/gu;

/** How wide a text is on the screen. */
export type WidthOf = (text: string) => number;
const guess: WidthOf = (text) => text.length * LETTER;

/** The name in lines of at most that width, the last one cut off when it is too long. */
export function wrap(name: string, room: number, lines = 2, widthOf: WidthOf = guess): string[] {
  const fits = (text: string) => widthOf(text) <= room;
  /** The beginning of a text that fits, with what comes after it. */
  const cut = (text: string, end = '') => {
    let n = text.length;
    while (n > 1 && !fits(text.slice(0, n).trimEnd() + end)) n--;
    return text.slice(0, n);
  };
  const all: string[] = [];
  const pieces = name.split(/\s+/).filter(Boolean).flatMap((text) => (text.match(PIECES) ?? []).map((word, i) => ({ word, gap: i ? '' : ' ' })));
  for (const { word, gap } of pieces) {
    const last = all.at(-1);
    if (last !== undefined && fits(last + gap + word)) all[all.length - 1] = last + gap + word;
    else if (fits(word) || word.length <= WORD) all.push(word);
    else for (let rest = word; rest;) {
      const part = cut(rest);
      all.push(part);
      rest = rest.slice(part.length);
    }
  }
  if (all.length <= lines) return all;
  return [...all.slice(0, lines - 1), `${cut(all[lines - 1], '…').trimEnd()}…`];
}

/**
 * The lines to write below each node, for those whose name has room. at is
 * where the nodes are on the screen, in the order in which they matter.
 */
export function namesWithRoom(at: { id: string; name: string; point: Point; always?: boolean }[], widthOf: WidthOf = guess): Map<string, string[]> {
  /** As wide as reaches half the way to the nodes beside it. */
  const roomFor = ({ x, y }: Point) => {
    const beside = at.filter(({ point: p }) => p.x !== x && Math.abs(p.y - y) < BELOW).map(({ point: p }) => Math.abs(p.x - x));
    return Math.min(WIDEST, Math.max(NARROWEST, Math.min(...beside) - APART));
  };
  type Box = { left: number; right: number; top: number; bottom: number };
  // A mark is never written over.
  const taken: { id: string; box: Box }[] = at.map(({ id, point: { x, y } }) => ({ id, box: { left: x - 7, right: x + 7, top: y - 7, bottom: y + 7 } }));
  const shown = new Map<string, string[]>();
  for (const { id, name, point, always } of at) {
    const room = always ? WIDEST : roomFor(point);
    // One line, where there is no room for two.
    for (const most of [2, 1]) {
      const lines = wrap(name, room, most, widthOf);
      const half = Math.max(...lines.map(widthOf), LETTER) / 2;
      const box = { left: point.x - half, right: point.x + half, top: point.y + BELOW - 10, bottom: point.y + BELOW + (lines.length - 1) * LINE + 3 };
      const free = taken.every((t) => t.id === id || t.box.left > box.right + APART - 1 || t.box.right < box.left - APART + 1 || t.box.top > box.bottom || t.box.bottom < box.top);
      if (!free && !always) continue;
      taken.push({ id, box });
      shown.set(id, lines);
      break;
    }
  }
  return shown;
}
