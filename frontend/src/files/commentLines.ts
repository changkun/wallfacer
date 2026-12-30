// Comments in the text of a file: a button beside the number of each line, and below a line
// whatever the page puts there.
import { h, render } from 'vue';
import { StateEffect, StateField, type EditorState, type Extension } from '@codemirror/state';
import { Decoration, EditorView, gutter, GutterMarker, WidgetType, type DecorationSet } from '@codemirror/view';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';

/** What is on a line already. */
export interface Sign {
  label: string;
  /** Nobody has to look at it any more. */
  done: boolean;
}

interface Shown {
  /** Those by the line. Without a list, nobody can comment now. */
  signs?: Map<number, Sign>;
  boxes: DecorationSet;
}

const show = StateEffect.define<Shown>();
const shown = StateField.define<Shown>({
  create: () => ({ boxes: Decoration.none }),
  update(now, tr) {
    for (const e of tr.effects) if (e.is(show)) return e.value;
    return tr.docChanged ? { ...now, boxes: now.boxes.map(tr.changes) } : now;
  },
  provide: (field) => EditorView.decorations.from(field, (now) => now.boxes),
});

class Box extends WidgetType {
  constructor(readonly el: HTMLElement) { super(); }
  override eq(other: Box) { return other.el === this.el; }
  override toDOM() { return this.el; }
  /** What is typed in it is not for the text of the file. */
  override ignoreEvent() { return true; }
}

/** Shows signs beside lines, and elements below them. */
export function showLines(view: EditorView, signs: Map<number, Sign> | undefined, below: Map<number, HTMLElement>) {
  const { doc } = view.state;
  const boxes = [...below].filter(([line]) => line <= doc.lines).sort(([a], [b]) => a - b)
    .map(([line, el]) => Decoration.widget({ widget: new Box(el), block: true, side: 1 }).range(doc.line(line).to));
  view.dispatch({ effects: show.of({ signs, boxes: Decoration.set(boxes) }) });
  // The editor hides the whole bar beside the text from screen readers, for it knows only numbers in it.
  const bar = view.dom.querySelector('.cm-gutters');
  if (!bar) return;
  bar.removeAttribute('aria-hidden');
  for (const other of bar.querySelectorAll('.cm-gutter:not(.cm-comments)')) other.setAttribute('aria-hidden', 'true');
}

/** Drawn in advance: render also runs what waits for the next moment, and that may be a change of the editor. */
function drawn(name: 'chat' | 'add') {
  const host = document.createElement('span');
  render(h(AppIcon, { name, size: 12 }), host);
  return host.firstElementChild!;
}
const icons = { chat: drawn('chat'), add: drawn('add') };

class SignButton extends GutterMarker {
  constructor(readonly line: number, readonly sign: Sign | undefined, readonly current: boolean, readonly press: (line: number) => void) { super(); }
  override eq(other: SignButton) {
    return other.line === this.line && other.current === this.current && other.sign?.label === this.sign?.label && other.sign?.done === this.sign?.done;
  }
  override toDOM() {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = this.sign ? `is-sign${this.sign.done ? ' is-done' : ''}` : this.current ? 'is-current' : '';
    button.title = this.sign?.label ?? t('Comment on this line');
    button.setAttribute('aria-label', this.sign?.label ?? t('Comment on line {0}', this.line));
    // Tab leads to the line of the cursor and to what is there, not to every line.
    button.tabIndex = this.sign || this.current ? 0 : -1;
    button.onclick = () => this.press(this.line);
    button.append(icons[this.sign ? 'chat' : 'add'].cloneNode(true));
    return button;
  }
}

/** The lines that a person means who presses the button of one: all that are selected with it. */
export function linesAt(state: EditorState, line: number): { from: number; to: number; lines: string } {
  const { main } = state.selection;
  const first = state.doc.lineAt(main.from).number;
  const end = state.doc.lineAt(main.to);
  const last = main.empty || end.from < main.to ? end.number : end.number - 1;
  const [from, to] = first <= line && line <= last ? [first, last] : [line, line];
  return { from, to, lines: state.sliceDoc(state.doc.line(from).from, state.doc.line(to).to) };
}

/** What showLines() puts below lines, in a text without the buttons beside it. */
export const belowLines: Extension = shown;

export function commentLines(press: (line: number) => void): Extension {
  return [
    belowLines,
    gutter({
      class: 'cm-comments',
      lineMarker(view, block) {
        const { signs } = view.state.field(shown);
        if (!signs) return null;
        const { doc, selection } = view.state;
        const { number } = doc.lineAt(block.from);
        return new SignButton(number, signs.get(number), doc.lineAt(selection.main.head).number === number, press);
      },
      lineMarkerChange: (u) => u.selectionSet || u.startState.field(shown) !== u.state.field(shown),
    }),
    EditorView.theme({
      '.cm-comments': { width: '20px' },
      '.cm-comments button': {
        display: 'grid', placeItems: 'center', width: '18px', height: '20px', margin: '0 0 0 2px', padding: '0',
        border: 'none', borderRadius: 'var(--r-xs)', background: 'none', color: 'var(--ink-3)', opacity: '0', cursor: 'pointer',
      },
      '.cm-comments button:hover, .cm-comments button:focus-visible, .cm-comments button.is-current, .cm-comments button.is-sign': { opacity: '1' },
      '.cm-comments button:hover': { background: 'var(--bg-hover)', color: 'var(--ink)' },
      '.cm-comments button.is-sign': { color: 'var(--accent-ink)' },
      '.cm-comments button.is-done': { color: 'var(--ink-3)' },
    }),
  ];
}
