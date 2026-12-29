// Shows Markdown as it reads while it is written. The text of the editor stays the
// Markdown; what is here only lies over it, and hides a mark until the cursor
// touches what the mark belongs to.
import { ensureSyntaxTree, syntaxTree } from '@codemirror/language';
import { EditorSelection, EditorState, Prec, RangeSet, StateEffect, StateField, type Extension, type Line, type Range } from '@codemirror/state';
import { Decoration, EditorView, keymap, WidgetType, type DecorationSet } from '@codemirror/view';
import { renderMarkdown } from '../../lib/markdown';
import { enhanceMermaid } from '../diagram/diagrams';
import { BEGUN } from './formats';
import { chipFor } from './named';
import { isPart, setParts } from './parts';

type SyntaxNode = ReturnType<ReturnType<typeof syntaxTree>['resolveInner']>;

/** How long the text may be read for one key. The rest follows when the editor has time. */
const BUDGET = 60;

class ListMark extends WidgetType {
  constructor(readonly text: string) { super(); }
  override eq(other: ListMark) { return other.text === this.text; }
  toDOM() {
    const mark = document.createElement('span');
    mark.className = 'md-mark';
    mark.textContent = this.text;
    return mark;
  }
  override ignoreEvent() { return false; }
}

class Tick extends WidgetType {
  constructor(readonly done: boolean) { super(); }
  override eq(other: Tick) { return other.done === this.done; }
  toDOM(view: EditorView) {
    const mark = document.createElement('span');
    mark.className = 'md-mark';
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.checked = this.done;
    box.tabIndex = -1;
    box.setAttribute('aria-label', 'Done');
    box.addEventListener('change', () => {
      const line = view.state.doc.lineAt(view.posAtDOM(mark));
      const at = line.from + line.text.indexOf('[') + 1;
      view.dispatch({ changes: { from: at, to: at + 1, insert: box.checked ? 'x' : ' ' }, userEvent: 'input.format' });
    });
    mark.append(box);
    return mark;
  }
}

class Rule extends WidgetType {
  override eq() { return true; }
  toDOM() {
    const rule = document.createElement('span');
    rule.className = 'md-rule';
    return rule;
  }
  override ignoreEvent() { return false; }
}

/** A table or a diagram, drawn. A press on it goes to its source. */
class Drawn extends WidgetType {
  constructor(readonly source: string) { super(); }
  override eq(other: Drawn) { return other.source === this.source; }
  toDOM(view: EditorView) {
    const drawn = document.createElement('div');
    drawn.className = 'prose-content md-drawn';
    drawn.innerHTML = renderMarkdown(this.source);
    void enhanceMermaid(drawn, { canEnlarge: false }).then(() => { view.requestMeasure(); });
    drawn.addEventListener('mousedown', (e) => {
      e.preventDefault();
      view.dispatch({ selection: { anchor: view.posAtDOM(drawn) } });
      view.focus();
    });
    return drawn;
  }
}

const HIDDEN = Decoration.replace({});
const word = (name: string) => Decoration.mark({ class: `md-${name}` });
const WORDS: Record<string, { style: Decoration; mark: string }> = {
  StrongEmphasis: { style: word('strong'), mark: 'EmphasisMark' },
  Emphasis: { style: word('em'), mark: 'EmphasisMark' },
  Strikethrough: { style: word('strike'), mark: 'StrikethroughMark' },
  InlineCode: { style: word('code'), mark: 'CodeMark' },
};
const LINK = word('link');

interface Layer {
  shown: DecorationSet;
  /** What is never shown as it was typed: the cursor steps over it. */
  solid: RangeSet<Decoration>;
}

/** How a line looks as a whole. */
interface Look {
  line: Line;
  classes: Set<string>;
  /** In how many lists it is. */
  depth: number;
  /** What stands before its words, and what is shown there. */
  before?: { from: number; to: number; mark?: WidgetType };
}

const spacesAt = (text: string, at = 0) => /^[ \t]*/.exec(text.slice(at))![0].length;
const QUOTES = /^(?:\s*> ?)+/;

class Drawing {
  readonly #shown: Range<Decoration>[] = [];
  readonly #solid: Range<Decoration>[] = [];
  readonly #looks = new Map<number, Look>();
  /** The numbers of ordered lists as they are read, whatever number was typed. */
  readonly #numbers = new Map<number, number>();

  constructor(readonly state: EditorState, readonly focused: boolean) {}

  layer(): Layer {
    const tree = ensureSyntaxTree(this.state, this.state.doc.length, BUDGET) ?? syntaxTree(this.state);
    tree.iterate({ enter: ({ node }) => this.#node(node) });
    if (this.focused) this.#begun();
    for (const { line, classes, depth, before } of this.#looks.values()) {
      if (classes.size || depth) {
        const attributes = depth ? { style: `--depth: ${depth}` } : undefined;
        this.#shown.push(Decoration.line({ class: [...classes].join(' '), attributes }).range(line.from));
      }
      if (before) this.#swallow(before.from, before.to, before.mark);
    }
    return { shown: Decoration.set(this.#shown, true), solid: RangeSet.of(this.#solid, true) };
  }

  /** Whether what is inside of the node is to be drawn as well. */
  #node(node: SyntaxNode): boolean {
    const { name, from, to } = node;
    const words = WORDS[name];
    if (words) this.#words(node, words.style, words.mark);
    else if (name.startsWith('ATXHeading')) this.#heading(node, Number(name.at(-1)));
    else if (name.startsWith('SetextHeading')) this.#underlined(node, Number(name.at(-1)));
    else if (name === 'Link' || name === 'Image') return !this.#link(node);
    else if (name === 'URL') { if (!['Link', 'Image', 'LinkReference'].includes(node.parent!.name)) this.#shown.push(LINK.range(from, to)); }
    else if (name === 'Escape') { if (!this.#touched(from, to)) this.#hide(from, from + 1); }
    else if (name === 'OrderedList') this.#count(node);
    else if (name === 'ListItem') { if (isPart(this.state, node.from)) return false; this.#item(node); }
    else if (name === 'Blockquote') for (const look of this.#looksIn(from, to)) look.classes.add('md-quote');
    else if (name === 'QuoteMark') this.#swallow(from, to + (this.#text(to, to + 1) === ' ' ? 1 : 0));
    else if (name === 'HorizontalRule') { if (!this.#touched(from, to)) this.#shown.push(Decoration.replace({ widget: new Rule() }).range(from, to)); }
    else if (name === 'Table') return !this.#drawn(node);
    else if (name === 'FencedCode') return !this.#block(node);
    else if (name === 'CodeBlock') for (const look of this.#looksIn(from, to)) look.classes.add('md-block');
    return true;
  }

  #text(from: number, to: number) { return this.state.doc.sliceString(from, to); }
  #touched(from: number, to: number) { return this.focused && this.state.selection.ranges.some((r) => r.from <= to && r.to >= from); }
  #hide(from: number, to: number) { if (to > from) this.#shown.push(HIDDEN.range(from, to)); }
  #swallow(from: number, to: number, widget?: WidgetType) {
    if (to <= from) return;
    const range = Decoration.replace({ widget }).range(from, to);
    this.#shown.push(range);
    this.#solid.push(range);
  }

  #look(line: Line): Look {
    const look = this.#looks.get(line.from) ?? { line, classes: new Set(), depth: 0 };
    this.#looks.set(line.from, look);
    return look;
  }
  #looksIn(from: number, to: number): Look[] {
    const { doc } = this.state;
    const [first, last] = [doc.lineAt(from).number, doc.lineAt(to).number];
    return Array.from({ length: last - first + 1 }, (_, i) => this.#look(doc.line(first + i)));
  }

  #words(node: SyntaxNode, style: Decoration, mark: string) {
    this.#shown.push(style.range(node.from, node.to));
    if (!this.#touched(node.from, node.to)) for (const { from, to } of node.getChildren(mark)) this.#hide(from, to);
  }

  #heading(node: SyntaxNode, level: number) {
    const { line, classes } = this.#look(this.state.doc.lineAt(node.from));
    classes.add(`md-h${level}`);
    if (this.#touched(line.from, line.to)) return;
    for (const { from, to } of node.getChildren('HeaderMark')) {
      // The marks at the end of a heading have their space in front.
      const before = from > node.from ? /[ \t]*$/.exec(this.#text(node.from, from))![0].length : 0;
      this.#hide(from - before, to + (before ? 0 : spacesAt(line.text, to - line.from)));
    }
  }

  /** A heading by the line below it. With one dash there it is a list that begins. */
  #underlined(node: SyntaxNode, level: number) {
    const mark = node.getChild('HeaderMark')!;
    if (mark.to - mark.from < 3) return;
    for (const { line, classes } of this.#looksIn(node.from, node.to)) if (line.from < mark.from) classes.add(`md-h${level}`);
  }

  /** Whether it is shown as the chip of what it names. */
  #link(node: SyntaxNode): boolean {
    const marks = node.getChildren('LinkMark');
    const url = node.getChild('URL');
    if (!url || marks.length < 2 || marks[1].from === marks[0].to) return false;
    const chip = node.name === 'Link' ? chipFor(this.state, this.#text(marks[0].to, marks[1].from), this.#text(url.from, url.to)) : null;
    if (chip) {
      this.#swallow(node.from, node.to, chip);
      return true;
    }
    this.#shown.push(LINK.range(marks[0].to, marks[1].from));
    if (this.#touched(node.from, node.to)) return false;
    this.#hide(marks[0].from, marks[0].to);
    this.#hide(marks[1].from, node.to);
    return false;
  }

  #count(list: SyntaxNode) {
    const items = list.getChildren('ListItem');
    const start = Number.parseInt(this.#text(list.from, list.to), 10);
    items.forEach((item, i) => this.#numbers.set(item.from, start + i));
  }

  #item(node: SyntaxNode) {
    const mark = node.getChild('ListMark')!;
    const first = this.state.doc.lineAt(mark.from);
    // While only the mark is there, it can still become something else.
    if (!spacesAt(first.text, mark.to - first.from)) return;
    const task = node.getChild('Task')?.getChild('TaskMarker');
    const lead = first.text.slice(0, mark.from - first.from);
    const quoted = lead.includes('>');
    const words = mark.to + 1 - first.from - (quoted ? QUOTES.exec(lead)![0].length : 0);
    let depth = 0;
    for (let up: SyntaxNode | null = node; up; up = up.parent) if (up.name === 'ListItem') depth++;
    for (const look of this.#looksIn(node.from, node.to)) {
      const { line } = look;
      look.depth = depth;
      if (line.from === first.from) {
        const spaces = /[ \t]*$/.exec(lead)![0].length;
        const own = spaces && lead.at(-spaces - 1) === '>' ? spaces - 1 : spaces;
        const number = this.#numbers.get(node.from);
        look.before = {
          from: mark.from - own,
          to: Math.min((task?.to ?? mark.to) + 1, first.to),
          mark: task ? new Tick(/x/i.test(this.#text(task.from, task.to))) : new ListMark(number === undefined ? '•' : `${number}${this.#text(mark.to - 1, mark.to)}`),
        };
      } else {
        const at = quoted ? QUOTES.exec(line.text)?.[0].length ?? 0 : 0;
        look.before = { from: line.from + at, to: line.from + at + Math.min(spacesAt(line.text, at), words) };
      }
    }
  }

  #begun() {
    const { main } = this.state.selection;
    const line = this.state.doc.lineAt(main.head);
    const begun = BEGUN.exec(line.text);
    if (!begun || !main.empty || this.#looks.has(line.from) || syntaxTree(this.state).resolveInner(line.from, 1).name === 'CodeText') return;
    const [all, , own, task] = begun;
    const mark = task ? new Tick(/x/i.test(task)) : new ListMark(/\d/.test(own) ? own : '•');
    this.#looks.set(line.from, { line, classes: new Set(), depth: 1, before: { from: line.from, to: line.from + all.length, mark } });
  }

  /** Draws the lines of a node as one thing, unless the cursor is in them. */
  #drawn(node: SyntaxNode): boolean {
    const { doc } = this.state;
    const [from, to] = [doc.lineAt(node.from).from, doc.lineAt(node.to).to];
    if (from !== node.from || this.#touched(from, to)) return false;
    this.#shown.push(Decoration.replace({ widget: new Drawn(this.#text(from, to)), block: true }).range(from, to));
    return true;
  }

  #block(node: SyntaxNode): boolean {
    const marks = node.getChildren('CodeMark');
    const info = node.getChild('CodeInfo');
    const closed = marks.length > 1;
    if (closed && info && this.#text(info.from, info.to) === 'mermaid' && this.#drawn(node)) return true;
    const looks = this.#looksIn(node.from, node.to);
    for (const { classes } of looks) classes.add('md-block');
    looks[0].classes.add('md-block--first');
    looks.at(-1)!.classes.add('md-block--last');
    if (closed && !this.#touched(node.from, node.to)) for (const mark of marks) this.#hide(mark.from, this.state.doc.lineAt(mark.from).to);
    return false;
  }
}

const setFocused = StateEffect.define<boolean>();
const focusField = StateField.define<boolean>({
  create: () => false,
  update: (now, tr) => tr.effects.find((e) => e.is(setFocused))?.value ?? now,
});

const layerField = StateField.define<Layer>({
  create: (state) => new Drawing(state, state.field(focusField)).layer(),
  update(layer, tr) {
    const same = !tr.docChanged && !tr.selection && !tr.effects.some((e) => e.is(setFocused) || e.is(setParts)) && syntaxTree(tr.startState) === syntaxTree(tr.state);
    return same ? layer : new Drawing(tr.state, tr.state.field(focusField)).layer();
  },
  provide: (field) => [
    EditorView.decorations.from(field, (layer) => layer.shown),
    EditorView.atomicRanges.of((view) => view.state.field(field).solid),
  ],
});

/** Where the words of a line begin, when the line begins with something solid. */
function wordsAt(state: EditorState, at: number): number {
  const line = state.doc.lineAt(at);
  let start = line.from;
  state.field(layerField).solid.between(line.from, line.to, (from, to) => { if (from === start) start = to; });
  return start;
}

/** Before a bullet there is nothing to write: the cursor goes behind it. */
const behindBullet = EditorState.transactionFilter.of((tr) => {
  if (!tr.selection || tr.docChanged || !tr.newSelection.main.empty || !tr.startState.field(layerField, false)) return tr;
  const at = tr.newSelection.main.head;
  const start = wordsAt(tr.startState, at);
  return at < start ? [tr, { selection: EditorSelection.cursor(start), sequential: true }] : tr;
});

/** From there to the left is the line above. By itself the cursor would come back. */
const arrows = Prec.high(keymap.of([{
  key: 'ArrowLeft',
  run(view) {
    const { main } = view.state.selection;
    const { from } = view.state.doc.lineAt(main.head);
    if (!main.empty || main.head === from || main.head > wordsAt(view.state, main.head) || from === 0) return false;
    view.dispatch({ selection: { anchor: from - 1 }, scrollIntoView: true, userEvent: 'select' });
    return true;
  },
}]));

/** All of it, for an editor that has the focus already or not. */
export const live = (focused: boolean): Extension => [
  focusField.init(() => focused), layerField, behindBullet, arrows,
  EditorView.focusChangeEffect.of((_, focusing) => setFocused.of(focusing)),
];
