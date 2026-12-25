// What Enter, Tab and Backspace do in a list, a quote and a block of code.
import { deleteMarkupBackward, insertNewlineContinueMarkupCommand } from '@codemirror/lang-markdown';
import { syntaxTree } from '@codemirror/language';
import type { ChangeSpec, EditorState, StateCommand } from '@codemirror/state';
import type { KeyBinding } from '@codemirror/view';
import { BEGUN, formatsAt, gapAbove } from './formats';

type SyntaxNode = ReturnType<ReturnType<typeof syntaxTree>['resolveInner']>;

const QUOTE = /^(?:\s*> ?)*/;

/** The item whose words begin at the cursor. */
function itemAt(state: EditorState): SyntaxNode | null {
  const { empty, head } = state.selection.main;
  if (!empty) return null;
  const line = state.doc.lineAt(head);
  let node: SyntaxNode | null = syntaxTree(state).resolveInner(head, -1);
  while (node && node.name !== 'ListItem') node = node.parent;
  const mark = node?.getChild('ListMark');
  if (!mark || mark.from < line.from) return null;
  return /^\s*(?:\[[ xX]\]\s*)?$/.test(state.sliceDoc(mark.to, head)) ? node : null;
}

/** How far a node is from the start of its line. */
const column = (state: EditorState, node: SyntaxNode) => node.from - state.doc.lineAt(node.from).from;

/** Moves an item by some columns, with what is in it, and gives it a number if it has one. */
function move(state: EditorState, item: SyntaxNode, by: number, number: number): ChangeSpec[] {
  const changes: ChangeSpec[] = [];
  const mark = item.getChild('ListMark')!;
  const own = state.sliceDoc(mark.from, mark.to);
  if (/\d/.test(own)) changes.push({ from: mark.from, to: mark.to - 1, insert: String(number) });
  for (let n = state.doc.lineAt(item.from).number; n <= state.doc.lineAt(item.to).number; n++) {
    const line = state.doc.line(n);
    const at = line.from + QUOTE.exec(line.text)![0].length;
    if (at === line.to) continue;
    if (by > 0) changes.push({ from: at, insert: ' '.repeat(by) });
    else changes.push({ from: at, to: at + Math.min(-by, /^ */.exec(state.sliceDoc(at, line.to))![0].length) });
  }
  return changes;
}

const countOf = (list: SyntaxNode | undefined) => list?.getChildren('ListItem').length ?? 0;

/** Puts an item below the one before it. The first item has none, and Tab leaves the field. */
export const nest: StateCommand = ({ state, dispatch }) => {
  const item = itemAt(state);
  const before = item?.prevSibling;
  if (!item || before?.name !== 'ListItem') return false;
  const words = column(state, before) + before.getChild('ListMark')!.to - before.from + 1;
  const changes = move(state, item, words - column(state, item), countOf(before.getChildren(item.parent!.name).at(-1)) + 1);
  dispatch(state.update({ changes, scrollIntoView: true, userEvent: 'input.indent' }));
  return true;
};

export const unnest: StateCommand = ({ state, dispatch }) => {
  const item = itemAt(state);
  const above = item?.parent?.parent;
  if (!item || above?.name !== 'ListItem') return false;
  const number = Number.parseInt(state.sliceDoc(above.from, above.to), 10) + 1 || 1;
  const changes = move(state, item, column(state, above) - column(state, item), number);
  dispatch(state.update({ changes, scrollIntoView: true, userEvent: 'delete.dedent' }));
  return true;
};

/** Ends a block of code that was just begun, or the text below it would become code. */
const closeBlock: StateCommand = ({ state, dispatch }) => {
  const { empty, head } = state.selection.main;
  const line = state.doc.lineAt(head);
  const fence = /^\s*(`{3,}|~{3,})[^`]*$/.exec(line.text)?.[1];
  if (!empty || !fence || head !== line.to) return false;
  const block = syntaxTree(state).resolveInner(line.from + line.text.indexOf(fence), 1).parent;
  if (block?.name !== 'FencedCode' || block.from < line.from || block.getChildren('CodeMark').length > 1) return false;
  dispatch(state.update({ changes: { from: head, insert: `\n\n${fence}` }, selection: { anchor: head + 1 }, scrollIntoView: true, userEvent: 'input' }));
  return true;
};

/** An item without words ends the list. One in another list or in a quote goes up a level first. */
const endList: StateCommand = ({ state, dispatch }) => {
  const { empty, head } = state.selection.main;
  const line = state.doc.lineAt(head);
  if (!empty || head !== line.to || !BEGUN.test(line.text) || formatsAt(state).includes('block')) return false;
  const list = itemAt(state)?.parent;
  if (list && list.parent!.name !== 'Document') return false;
  const insert = gapAbove(state, line);
  dispatch(state.update({ changes: { from: line.from, to: line.to, insert }, selection: { anchor: line.from + insert.length }, scrollIntoView: true, userEvent: 'delete' }));
  return true;
};

/** A line of a quote without words ends the quote. */
const endQuote: StateCommand = ({ state, dispatch }) => {
  const { empty, head } = state.selection.main;
  const line = state.doc.lineAt(head);
  const mark = /^(?:\s*> ?)*?(\s*> ?)$/.exec(line.text)?.[1];
  if (!empty || head !== line.to || !mark) return false;
  const from = line.to - mark.length;
  const insert = from === line.from ? gapAbove(state, line) : '';
  dispatch(state.update({ changes: { from, to: line.to, insert }, selection: { anchor: from + insert.length }, scrollIntoView: true, userEvent: 'delete' }));
  return true;
};

// A second item without words ends the list, also right after the first one.
const goOn = insertNewlineContinueMarkupCommand({ nonTightLists: false });
const enter: StateCommand = (target) => closeBlock(target) || endList(target) || endQuote(target) || goOn(target);

export const markdownKeys: KeyBinding[] = [
  { key: 'Enter', run: enter, shift: enter },
  { key: 'Backspace', run: deleteMarkupBackward },
  { key: 'Tab', run: nest, shift: unnest },
];
