// The CodeMirror theme for the file editor, read from the console tokens so
// the pane follows the palette and the theme without a rebuild. Colors are
// CSS variables: the ramp swaps per theme, so one highlight style serves both.
import { EditorView } from '@codemirror/view';
import type { Extension } from '@codemirror/state';
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
import { tags } from '@lezer/highlight';
import { CODE_COLORS } from '../ui/codeColors';

export const consoleHighlight = HighlightStyle.define([
  ...CODE_COLORS,
  { tag: tags.quote, color: 'var(--ok-ink)' },
  { tag: tags.heading, color: 'var(--run-ink)', fontWeight: 'var(--fw-strong)' },
  { tag: tags.list, color: 'var(--warn-ink)' },
  { tag: tags.link, color: 'var(--accent-ink)', textDecoration: 'underline' },
  { tag: tags.invalid, color: 'var(--err-ink)', textDecoration: 'underline' },
]);

// The chrome: page surface, sunk gutters, the accent caret and ring.
function chrome(dark: boolean): Extension {
  return EditorView.theme({
    '&': { backgroundColor: 'var(--bg)', color: 'var(--ink)', height: '100%' },
    '.cm-scroller': { fontFamily: 'var(--font-mono)', fontSize: 'var(--fs-sm)', lineHeight: '1.55', letterSpacing: '0' },
    '.cm-content': { caretColor: 'var(--accent)', padding: '8px 0' },
    '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--accent)' },
    '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, ::selection':
      { backgroundColor: 'var(--accent-ring)' },
    '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--ink) 4%, transparent)' },
    '.cm-gutters': {
      backgroundColor: 'var(--bg-sunk)',
      color: 'var(--ink-3)',
      borderRight: '1px solid var(--rule)',
    },
    '.cm-activeLineGutter': { backgroundColor: 'color-mix(in srgb, var(--ink) 6%, transparent)', color: 'var(--ink-2)' },
    '.cm-lineNumbers .cm-gutterElement': { padding: '0 10px 0 14px' },
    '.cm-foldPlaceholder': { backgroundColor: 'var(--bg-sunk)', border: '1px solid var(--rule)', color: 'var(--ink-3)' },
    '.cm-matchingBracket, &.cm-focused .cm-matchingBracket': {
      backgroundColor: 'var(--accent-soft)',
      outline: '1px solid var(--accent-line)',
    },
    '.cm-searchMatch': { backgroundColor: 'var(--tint-amber)' },
    '.cm-searchMatch.cm-searchMatch-selected': { backgroundColor: 'color-mix(in srgb, var(--warn) 34%, transparent)' },
    '.cm-tooltip': {
      backgroundColor: 'var(--bg-card)',
      border: '1px solid var(--rule)',
      borderRadius: 'var(--r-sm)',
      boxShadow: 'var(--sh-pop)',
      color: 'var(--ink)',
    },
    '.cm-tooltip-autocomplete ul li[aria-selected]': { backgroundColor: 'var(--bg-sunk)', color: 'var(--ink)' },
    '.cm-panels': { backgroundColor: 'var(--bg-sunk)', color: 'var(--ink)' },
    '.cm-panels.cm-panels-bottom': { borderTop: '1px solid var(--rule)' },
  }, { dark });
}

export function consoleTheme(dark: boolean): Extension {
  return [chrome(dark), syntaxHighlighting(consoleHighlight)];
}
