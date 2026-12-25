// What the tools of a text field do to its Markdown, and which of them the cursor
// is in. Each is a command on the text; how it looks is the work of live.ts.
import { syntaxTree } from '@codemirror/language';
import { EditorSelection, type ChangeSpec, type EditorState, type Line, type StateCommand, type TransactionSpec } from '@codemirror/state';

type SyntaxNode = ReturnType<ReturnType<typeof syntaxTree>['resolveInner']>;

type Inline = 'strong' | 'em' | 'strike' | 'code';
type Heading = 'h1' | 'h2' | 'h3';
export type Format = Inline | Heading | 'text' | 'link' | 'numbers' | 'bullets' | 'quote' | 'block' | 'rule';

const INLINE: Record<Inline, { node: string; markNode: string; mark: string }> = {
  strong: { node: 'StrongEmphasis', markNode: 'EmphasisMark', mark: '**' },
  // "_" does not work inside a word.
  em: { node: 'Emphasis', markNode: 'EmphasisMark', mark: '*' },
  strike: { node: 'Strikethrough', markNode: 'StrikethroughMark', mark: '~~' },
  code: { node: 'InlineCode', markNode: 'CodeMark', mark: '`' },
};
const LEVEL: Record<Heading, number> = { h1: 1, h2: 2, h3: 3 };

const QUOTE = /^\s*(?:> ?)+/;
const HEADING = /^(#{1,6})(?:\s+|$)/;
const BULLET = /^[-*+](?:\s+|$)/;
const NUMBER = /^\d+[.)](?:\s+|$)/;
const TICK = /^\[[ xX]\]\s+/;
/** An item that has only its mark yet. Below other text it is no list before its first word. */
export const BEGUN = /^(\s*)([-*+]|\d+[.)]) (\[[ xX]\] )?$/;

/** The innermost node with one of these names that holds the whole selection. */
function around(state: EditorState, names: string[]): SyntaxNode | null {
  const { from, to } = state.selection.main;
  for (const side of [-1, 1] as const) {
    for (let node: SyntaxNode | null = syntaxTree(state).resolveInner(from, side); node; node = node.parent) {
      if (names.includes(node.name) && node.from <= from && node.to >= to) return node;
    }
  }
  return null;
}

/** A line in its parts: the quote and the indent before it, its mark, and its words. */
function partsOf(line: string) {
  const quote = QUOTE.exec(line)?.[0] ?? '';
  const indent = /^\s*/.exec(line.slice(quote.length))![0];
  const rest = line.slice(quote.length + indent.length);
  const mark = (BULLET.exec(rest) ?? NUMBER.exec(rest) ?? HEADING.exec(rest))?.[0] ?? '';
  return { at: quote.length + indent.length, mark, tick: mark ? TICK.exec(rest.slice(mark.length))?.[0] ?? '' : '', rest };
}

function linesOf(state: EditorState) {
  const { from, to } = state.selection.main;
  const lines = [];
  for (let n = state.doc.lineAt(from).number; n <= state.doc.lineAt(to).number; n++) lines.push(state.doc.line(n));
  // A selection of several lines means those with words.
  const filled = lines.filter((l) => l.text.trim());
  return { all: lines, filled: filled.length ? filled : lines.slice(0, 1) };
}

// --- Words -------------------------------------------------------------------

function toggleInline(state: EditorState, format: Inline): TransactionSpec | null {
  const { node: name, markNode, mark } = INLINE[format];
  const { from, to, empty, head } = state.selection.main;
  const inside = around(state, [name]);
  if (inside) {
    const marks = inside.getChildren(markNode);
    const [first, last] = [marks[0], marks.at(-1)!];
    // At its end the person wants to go on without it, not to take it away.
    if (empty && head === last.from) return { selection: { anchor: last.to } };
    return { changes: [{ from: first.from, to: first.to }, { from: last.from, to: last.to }] };
  }
  if (empty) {
    const word = state.wordAt(head);
    if (word) return { changes: [{ from: word.from, insert: mark }, { from: word.to, insert: mark }], selection: { anchor: head + mark.length } };
    if (state.sliceDoc(head - mark.length, head) === mark && state.sliceDoc(head, head + mark.length) === mark) {
      return { changes: { from: head - mark.length, to: head + mark.length } };
    }
    return { changes: { from: head, insert: mark + mark }, selection: { anchor: head + mark.length } };
  }
  // A mark reaches over one line only, and not over what makes the line a list.
  const pieces = linesOf(state).filled.map((line) => {
    const { at, mark: own, tick } = partsOf(line.text);
    const start = Math.max(from, line.from + at + own.length + tick.length);
    const text = state.sliceDoc(start, Math.max(start, Math.min(to, line.to)));
    return { from: start + (text.length - text.trimStart().length), text: text.trim() };
  }).filter((p) => p.text);
  if (!pieces.length) return null;
  const changes: ChangeSpec[] = pieces.flatMap(({ from: at, text }) => {
    const [open, close] = marksFor(format, text);
    return [{ from: at, insert: open }, { from: at + text.length, insert: close }];
  });
  const set = state.changes(changes);
  const end = pieces.at(-1)!;
  return { changes: set, selection: EditorSelection.range(set.mapPos(pieces[0].from, 1), set.mapPos(end.from + end.text.length, -1)) };
}

function marksFor(format: Inline, text: string): [string, string] {
  const { mark } = INLINE[format];
  if (format !== 'code' || !text.includes('`')) return [mark, mark];
  const longest = Math.max(...[...text.matchAll(/`+/g)].map((m) => m[0].length));
  const fence = '`'.repeat(longest + 1);
  return [`${fence} `, ` ${fence}`];
}

function toggleLink(state: EditorState): TransactionSpec | null {
  const { from, to } = state.selection.main;
  const link = around(state, ['Link']);
  if (link) {
    const marks = link.getChildren('LinkMark');
    return { changes: [{ from: link.from, to: marks[0].to }, { from: marks[1].from, to: link.to }] };
  }
  const text = state.sliceDoc(from, to);
  if (text.includes('\n')) return null;
  if (/^https?:\/\/\S+$/.test(text)) return { changes: { from, to, insert: `[](${text})` }, selection: { anchor: from + 1 } };
  const insert = `[${text}](url)`;
  const address = from + text.length + 3;
  return { changes: { from, to, insert }, selection: text ? { anchor: address, head: address + 3 } : { anchor: from + 1 } };
}

// --- Lines -------------------------------------------------------------------

/**
 * What separates a line without a mark from a list or a quote right above it. Without
 * an empty line its words would belong there.
 */
export function gapAbove(state: EditorState, line: Line): string {
  const above = line.number > 1 ? state.doc.line(line.number - 1) : null;
  if (!above?.text.trim()) return '';
  let node: SyntaxNode | null = syntaxTree(state).resolveInner(above.to, -1);
  while (node && node.name !== 'ListItem' && node.name !== 'Blockquote') node = node.parent;
  return node ? '\n' : '';
}

type Mark = (n: number) => string;

/** Puts a mark at the start of each line in place of the one that it has. */
function remark(state: EditorState, mark: Mark, isOn: RegExp | null): TransactionSpec {
  const { filled } = linesOf(state);
  const parts = filled.map((line) => ({ line, ...partsOf(line.text) }));
  const off = isOn !== null && parts.every((p) => isOn.test(p.rest));
  return keepingPlace(state, parts.map(({ line, at, mark: own, tick }, i) => ({
    from: line.from + at, to: line.from + at + own.length + tick.length, insert: (off ? '' : mark(i + 1)) || (i || at ? '' : gapAbove(state, line)),
  })));
}

function toggleQuote(state: EditorState): TransactionSpec {
  const { all, filled } = linesOf(state);
  const off = filled.every((l) => QUOTE.test(l.text));
  return keepingPlace(state, all.map((line, i) => {
    if (!off) return { from: line.from, insert: '> ' };
    const own = /^\s*> ?/.exec(line.text)?.[0].length ?? 0;
    return { from: line.from, to: line.from + own, insert: i || QUOTE.test(line.text.slice(own)) ? '' : gapAbove(state, line) };
  }));
}

/** A cursor before the new mark goes behind it. */
function keepingPlace(state: EditorState, changes: ChangeSpec[]): TransactionSpec {
  const set = state.changes(changes);
  const { anchor, head } = state.selection.main;
  return { changes: set, selection: { anchor: set.mapPos(anchor, 1), head: set.mapPos(head, 1) } };
}

function toggleBlock(state: EditorState): TransactionSpec {
  const block = around(state, ['FencedCode']);
  if (block) {
    const { doc } = state;
    const [first, last] = [doc.lineAt(block.from), doc.lineAt(block.to)];
    const closed = block.getChildren('CodeMark').length > 1;
    return { changes: [
      { from: first.from, to: Math.min(first.to + 1, doc.length) },
      ...(closed && last.from > first.to ? [{ from: Math.max(last.from - 1, first.to + 1), to: last.to }] : []),
    ] };
  }
  const { all } = linesOf(state);
  const [from, to] = [all[0].from, all.at(-1)!.to];
  return { changes: [{ from, insert: '```\n' }, { from: to, insert: '\n```' }], selection: EditorSelection.range(from + 4, to + 4) };
}

function addRule(state: EditorState): TransactionSpec {
  const line = state.doc.lineAt(state.selection.main.to);
  const above = line.number > 1 && state.doc.line(line.number - 1).text.trim();
  // Right below a text, the dashes would make a heading of it.
  const insert = `${line.text.trim() ? '\n\n' : above ? '\n' : ''}---\n`;
  return { changes: { from: line.to, insert }, selection: { anchor: line.to + insert.length } };
}

function change(state: EditorState, format: Format): TransactionSpec | null {
  if (format === 'block') return toggleBlock(state);
  if (around(state, ['FencedCode'])) return null;
  switch (format) {
    case 'link': return toggleLink(state);
    case 'bullets': return remark(state, () => '- ', BULLET);
    case 'numbers': return remark(state, (n) => `${n}. `, NUMBER);
    case 'quote': return toggleQuote(state);
    case 'rule': return addRule(state);
    case 'text': return remark(state, () => '', null);
    case 'h1': case 'h2': case 'h3': return remark(state, () => `${'#'.repeat(LEVEL[format])} `, new RegExp(`^#{${LEVEL[format]}}(\\s|$)`));
    default: return toggleInline(state, format);
  }
}

/** Uses a tool on the selection. */
export const toggle = (format: Format): StateCommand => ({ state, dispatch }) => {
  const spec = change(state, format);
  if (!spec) return false;
  dispatch(state.update({ scrollIntoView: true, userEvent: 'input.format', ...spec }));
  return true;
};

/** The tools whose work the selection is in. */
export function formatsAt(state: EditorState): Format[] {
  if (around(state, ['FencedCode'])) return ['block'];
  const on = (Object.keys(INLINE) as Format[]).filter((f) => around(state, [INLINE[f as Inline].node]));
  if (around(state, ['Link'])) on.push('link');
  const lines = linesOf(state).filled;
  const all = (mark: RegExp) => lines.every((l) => mark.test(partsOf(l.text).rest));
  if (all(BULLET)) on.push('bullets');
  if (all(NUMBER)) on.push('numbers');
  if (lines.every((l) => QUOTE.test(l.text))) on.push('quote');
  const level = lines.length ? HEADING.exec(partsOf(lines[0].text).rest)?.[1].length : 0;
  on.push(level && level <= 3 ? `h${level}` as Heading : 'text');
  return on;
}
