// The editor of a text field: Markdown that looks as it reads, with the keys of the
// console and none of a code editor.
import { defaultKeymap, history, historyKeymap, standardKeymap } from '@codemirror/commands';
import { markdown, markdownLanguage } from '@codemirror/lang-markdown';
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
import { languages } from '@codemirror/language-data';
import { EditorState, Prec, type Extension } from '@codemirror/state';
import { EditorView, keymap, placeholder, type ViewUpdate } from '@codemirror/view';
import { tags } from '@lezer/highlight';
import { CODE_NAME } from '../../lib/codeNames';
import { CODE_COLORS } from '../codeColors';
import { isComposing } from '../composing';
import { SHORTCUTS } from '../shortcuts';
import { toggle, type Format } from './formats';
import { markdownKeys } from './keys';
import { live } from './live';
import { parts, type Parts } from './parts';

/** The end of the name that begins at a place of a text, or -1. */
function endOfCodeName(text: string, at: number): number {
  const name = new RegExp(CODE_NAME, 'y');
  name.lastIndex = at;
  return name.test(text) ? name.lastIndex : -1;
}

// What the console reads as Markdown; see renderMarkdown. A tag is text there.
const language = markdown({
  base: markdownLanguage,
  codeLanguages: languages,
  extensions: [{
    remove: ['HTMLBlock', 'HTMLTag', 'Subscript', 'Superscript', 'Emoji'],
    parseInline: [{
      name: 'CodeName',
      before: 'Emphasis',
      parse({ text, offset }, _next, at) {
        const end = endOfCodeName(text, at - offset);
        return end < 0 ? -1 : end + offset;
      },
    }],
  }],
  addKeymap: false,
  completeHTMLTags: false,
});

const colors = syntaxHighlighting(HighlightStyle.define([...CODE_COLORS, { tag: tags.processingInstruction, color: 'var(--ink-3)' }]));

const FORMAT_KEYS = ['strong', 'em', 'strike', 'code', 'link', 'numbers', 'bullets', 'quote'] as const satisfies Format[];
const formatKeys = FORMAT_KEYS.map((id) => ({
  key: SHORTCUTS[id].keys.replace('mod', 'Mod').replace('shift', 'Shift').replaceAll('+', '-'),
  run: toggle(id),
}));

// Tab, Escape and ⌘Enter belong to what is around the field.
const lineKeys = defaultKeymap.filter((k) => k.key === 'Alt-ArrowUp' || k.key === 'Alt-ArrowDown');

export interface FieldOptions {
  label: string;
  placeholder?: string;
  parts?: Parts;
  /** Sees a key before the text does; true when it was used. */
  onKeydown: (e: KeyboardEvent) => boolean;
  onUpdate: (update: ViewUpdate) => void;
  onBlur: () => void;
}

export function stateOf(text: string, focused: boolean, options: FieldOptions): EditorState {
  const extensions: Extension = [
    Prec.highest(EditorView.domEventHandlers({
      keydown: (e) => !isComposing(e) && options.onKeydown(e),
      blur: () => { options.onBlur(); },
    })),
    history(),
    keymap.of([...markdownKeys, ...formatKeys, ...historyKeymap, ...lineKeys, ...standardKeymap]),
    language, colors, parts(options.parts), live(focused),
    EditorView.lineWrapping,
    EditorView.contentAttributes.of({ 'aria-label': options.label, spellcheck: 'true', autocorrect: 'on', autocapitalize: 'sentences' }),
    options.placeholder ? placeholder(options.placeholder) : [],
    EditorView.updateListener.of(options.onUpdate),
  ];
  return EditorState.create({ doc: text, selection: { anchor: EditorState.create({ doc: text }).doc.length }, extensions });
}
