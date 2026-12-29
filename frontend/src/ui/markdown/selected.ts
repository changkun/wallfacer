// What somebody has selected in a text, for what stands over it.
import type { EditorView } from '@codemirror/view';
import type { Anchor } from '../place';

export type Selected = Anchor;

export function selectedIn(view: EditorView): Selected | null {
  const { from, to, empty } = view.state.selection.main;
  if (empty) return null;
  return {
    getBoundingClientRect() {
      const text = view.dom.getBoundingClientRect();
      const [first, last] = [view.coordsAtPos(from, 1), view.coordsAtPos(to, -1)];
      const [top, bottom] = [Math.max(first?.top ?? text.top, text.top), Math.min(last?.bottom ?? text.bottom, text.bottom)];
      // Over several lines it begins wherever the lines do.
      const left = first && last && first.top === last.top ? first.left : text.left;
      return new DOMRect(left, top, Math.max(0, (last?.right ?? text.right) - left), Math.max(0, bottom - top));
    },
  };
}
