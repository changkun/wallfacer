// What the search shows, what it finds and in which order. A name that contains
// the text comes first, then one that has its letters in order, then text inside
// a thing.
import type { MenuItem } from '../ui/AppMenu.vue';
import type { Glyph } from '../lib/labels';
import type { IconName } from '../ui/icons';

export type PaletteAction = MenuItem & { run: () => unknown };

export interface PaletteRow {
  id: string;
  title: string;
  icon: IconName;
  /** Drawn in place of the icon; the context says the same in words. */
  state?: Glyph;
  /** Behind the name, for example the state of a task and its age. */
  context?: string;
  /** Text inside the thing around what was found. */
  snippet?: string;
  /** The keys that do the same everywhere in the console. */
  keys?: string[];
  run: () => unknown;
  /** Other words that find it. */
  also?: string[];
  /** What else can be done with it. */
  more?: PaletteAction[];
}

/** The things of one type, wherever they come from. */
export interface PaletteSource {
  id: string;
  label: string;
  /** Said when there are none at all. */
  none: string;
  /** What answers the text, best first; without a text the newest. */
  rows: (query: string, limit: number) => PaletteRow[];
  total: () => number;
  loading: () => boolean;
  /** Why they could not be loaded, or ''. */
  error: () => string;
}

/** How well text answers the query: 0 for not at all, more for earlier and closer together. */
export function nameScore(text: string, query: string): number {
  const name = text.toLowerCase();
  const wanted = query.trim().toLowerCase();
  if (!wanted) return 1;
  const at = name.indexOf(wanted);
  if (at === 0) return 10_000;
  if (at > 0) return (/[\s/_.-]/.test(name[at - 1]) ? 9_000 : 8_000) - Math.min(at, 900);
  let from = 0;
  let gaps = 0;
  for (const letter of wanted.replace(/\s+/g, '')) {
    const next = name.indexOf(letter, from);
    if (next < 0) return 0;
    if (from > 0) gaps += next - from;
    from = next + 1;
  }
  // Letters that lie far apart are a coincidence, not a match.
  return gaps > wanted.length * 2 ? 0 : 1_000 - gaps;
}

/** The items that answer the query, best first; with no query, as they are. */
export function find<T>(items: readonly T[], query: string, limit: number, words: (item: T) => { name: string; text?: string[] }): T[] {
  if (!query.trim()) return items.slice(0, limit);
  const wanted = query.trim().toLowerCase();
  return items
    .map((item) => {
      const { name, text = [] } = words(item);
      return { item, name, score: nameScore(name, query) || (text.some((t) => t.toLowerCase().includes(wanted)) ? 1 : 0) };
    })
    .filter((m) => m.score > 0)
    .sort((a, b) => b.score - a.score || a.name.localeCompare(b.name))
    .slice(0, limit)
    .map((m) => m.item);
}

/** Those of the texts that have a word of the query which the name does not have. */
export function beside(name: string, texts: readonly string[], query: string): string | undefined {
  const has = (text: string, word: string) => text.toLowerCase().includes(word);
  const missing = query.toLowerCase().split(/\s+/).filter((w) => w && !has(name, w));
  return texts.filter((t) => missing.some((w) => has(t, w))).join(' · ') || undefined;
}

const BEFORE = 24;
const AFTER = 200;

/** The part of the first text that contains the query, on one line and with a few words before it. */
export function excerpt(texts: readonly string[], query: string): string | undefined {
  const wanted = query.trim().toLowerCase();
  for (const text of texts) {
    const line = text.replace(/\s+/g, ' ').trim();
    const at = line.toLowerCase().indexOf(wanted);
    if (at < 0) continue;
    const from = Math.max(0, at - BEFORE);
    // It begins with a whole word where there is one, and never with half a character.
    const lead = from ? line.slice(from, at).replace(/^[\udc00-\udfff]/, '').replace(/^\S* /, '') : line.slice(0, at);
    const part = lead + line.slice(at, at + AFTER).replace(/[\ud800-\udbff]$/, '');
    return from ? `…${part}` : part;
  }
  return undefined;
}
