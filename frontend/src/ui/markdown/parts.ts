// Entries of a list in the text in whose place the screen draws something of its own, such as
// what is to be done with its button. The text keeps the entry. Nobody writes in one of
// them: the cursor goes over it, and what is typed beside it is a line of its own.
import { EditorSelection, EditorState, RangeSet, StateEffect, StateField, type Extension, type Range, type Text } from '@codemirror/state';
import { Decoration, EditorView, WidgetType, type DecorationSet } from '@codemirror/view';

export interface Part {
  id: string;
  /** The words of its entry. */
  words: string;
}
/** Those of a field. One whose entry is not there is drawn after the others, or else below the heading. */
export interface Parts {
  list: Part[];
  heading: string;
  /** Where the screen draws a part. The same one for as long as the part is there. */
  host: (id: string) => HTMLElement;
}

const ENTRY = /^(?:[-*+]|\d+[.)])[ \t]+(?:\[[ xX]\][ \t]+)?(.*)$/;
/** Words as they are compared: without marks and case. */
const plain = (words: string) => words.replace(/[*_`~\\]/g, '').replace(/\s+/g, ' ').trim().toLowerCase();

class Host extends WidgetType {
  constructor(readonly dom: HTMLElement) { super(); }
  override eq(other: Host) { return other.dom === this.dom; }
  toDOM() { return this.dom; }
}

interface Placed {
  parts: Parts;
  /** The lines that are drawn, by where they begin, with where they end. */
  lines: Map<number, number>;
  shown: DecorationSet;
  solid: RangeSet<Decoration>;
}

function place(doc: Text, parts: Parts): Placed {
  const left = new Map<string, Part[]>();
  for (const part of parts.list) left.set(plain(part.words), [...left.get(plain(part.words)) ?? [], part]);
  const lines = new Map<number, number>();
  const solid: Range<Decoration>[] = [];
  const rest = new Set(parts.list);
  let end = doc.length;
  let below = false;
  for (let n = 1; n <= doc.lines && left.size; n++) {
    const line = doc.line(n);
    if (!lines.size && plain(line.text.replace(/^#+/, '')) === plain(parts.heading) && line.text.startsWith('#')) [end, below] = [line.to, true];
    const part = left.get(plain(ENTRY.exec(line.text)?.[1] ?? ''))?.shift();
    if (!part) continue;
    rest.delete(part);
    lines.set(line.from, line.to);
    solid.push(Decoration.replace({ widget: new Host(parts.host(part.id)), block: true }).range(line.from, line.to));
    [end, below] = [line.to, true];
  }
  if (!below) end = doc.length;
  const more = [...rest].map((part, i) => Decoration.widget({ widget: new Host(parts.host(part.id)), block: true, side: 1 + i }).range(end));
  return { parts, lines, shown: Decoration.set([...solid, ...more], true), solid: RangeSet.of(solid, true) };
}

export const setParts = StateEffect.define<Parts>();
const NONE: Parts = { list: [], heading: '', host: () => document.createElement('div') };

const partsField = StateField.define<Placed>({
  create: (state) => place(state.doc, NONE),
  update(now, tr) {
    const parts = tr.effects.find((e) => e.is(setParts))?.value as Parts | undefined;
    return parts || tr.docChanged ? place(tr.newDoc, parts ?? now.parts) : now;
  },
  provide: (field) => [
    EditorView.decorations.from(field, (placed) => placed.shown),
    EditorView.atomicRanges.of((view) => view.state.field(field).solid),
  ],
});

/** Whether the screen draws the line that begins there. */
export const isPart = (state: EditorState, from: number) => !!state.field(partsField, false)?.lines.has(from);

/** What is typed at the edge of a part goes on a line of its own, and nothing joins a line to one. */
const apart = EditorState.transactionFilter.of((tr) => {
  const lines = tr.startState.field(partsField, false)?.lines;
  if (!lines?.size || !tr.docChanged || !(tr.isUserEvent('input') || tr.isUserEvent('delete'))) return tr;
  const { doc } = tr.startState;
  let ours = false;
  const changes: { from: number; to: number; insert: Text | string }[] = [];
  tr.changes.iterChanges((from, to, _from, _to, insert) => {
    const words = insert.toString();
    const at = doc.lineAt(from);
    const isWhole = from <= at.from && to >= at.to;
    if (from === to && lines.has(at.from) && from === at.to && !words.startsWith('\n')) {
      ours = true;
      changes.push({ from, to, insert: `\n${words}` });
    } else if (from === to && lines.has(at.from) && from === at.from && !words.endsWith('\n')) {
      ours = true;
      changes.push({ from, to, insert: `${words}\n` });
    } else if (!words && to === from + 1 && to > at.to && !isWhole && (lines.has(at.from) || lines.has(to))) {
      ours = true; // Only the break between the two would go.
    } else {
      changes.push({ from, to, insert });
    }
  });
  if (!ours) return tr;
  if (!changes.length) return [];
  const [{ from, insert }] = changes;
  const words = insert.toString();
  const head = from + words.length - (words.endsWith('\n') && !words.startsWith('\n') ? 1 : 0);
  return { changes, selection: EditorSelection.cursor(head), userEvent: 'input.type', scrollIntoView: true };
});

export const parts = (now: Parts = NONE): Extension => [partsField.init((state) => place(state.doc, now)), apart];
