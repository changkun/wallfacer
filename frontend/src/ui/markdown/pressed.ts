// A press on the box of a text that is on no line of it: beside the lines, below the last one, or
// on the line of the buttons. Whoever presses there wants to write.
import type { EditorView } from '@codemirror/view';

/** What lies around the lines. A button and what the screen draws in the text have a meaning of their own. */
const AROUND = '.md-field, .md-field__top, .format-bar, .md-field__text, .cm-editor, .cm-scroller, .prompt-box__bar, .prompt-box__room';

export function writeAt(view: EditorView, e: MouseEvent) {
  if (e.button !== 0 || !(e.target as Element).matches(AROUND)) return;
  e.preventDefault(); // It would take the focus from the text again.
  const text = view.contentDOM.getBoundingClientRect();
  if (e.clientY >= text.bottom) view.dispatch({ selection: { anchor: view.state.doc.length } });
  else if (e.clientY >= text.top) view.dispatch({ selection: { anchor: view.posAtCoords({ x: e.clientX, y: e.clientY }, false) } });
  view.focus();
}
