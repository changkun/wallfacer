// The colors of code in an editor, read from the tokens of the console, so that they
// follow the palette and the theme. They mirror styles/syntax.css: a keyword reads the
// same in a text, in changes and in an editor.
import { tags } from '@lezer/highlight';
import type { TagStyle } from '@codemirror/language';

export const CODE_COLORS: TagStyle[] = [
  { tag: [tags.keyword, tags.modifier, tags.typeName, tags.self], color: 'var(--err-ink)' },
  { tag: [tags.function(tags.variableName), tags.className, tags.definition(tags.variableName)], color: 'var(--purple-ink)' },
  { tag: [tags.attributeName, tags.number, tags.bool, tags.null, tags.operator, tags.meta, tags.propertyName], color: 'var(--run-ink)' },
  { tag: [tags.string, tags.regexp, tags.special(tags.string)], color: 'color-mix(in srgb, var(--run) 60%, var(--ink))' },
  { tag: [tags.standard(tags.variableName), tags.atom], color: 'var(--warn-ink)' },
  { tag: [tags.comment, tags.lineComment, tags.blockComment], color: 'var(--ink-3)', fontStyle: 'italic' },
  { tag: tags.tagName, color: 'var(--ok-ink)' },
];
