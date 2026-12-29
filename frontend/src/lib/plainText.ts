// The words of a Markdown text, for a place that has room for a few lines only.

import { CODE_NAME } from './codeNames';

type Rule = [RegExp, string];

const BLOCKS: Rule[] = [
  // The source of a diagram says nothing to a reader.
  [/```mermaid\b[\s\S]*?(?:```|$)/g, ''],
  [/```[^\n]*\n([\s\S]*?)(?:```|$)/g, '$1'],
];
const MARKS: Rule[] = [
  [/^\s*(?:[-*_]\s*){3,}$/gm, ''],
  [/^\s*\|?[\s:|-]+\|[\s:|-]*$/gm, ''],
  [/^\s{0,3}(?:#{1,6}|>)\s*/gm, ''],
  [/^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?/gm, ''],
  [/!?\[([^\]]*)\]\([^)]*\)/g, '$1'],
  [/(\*\*|__|~~)(?=\S)([\s\S]*?\S)\1/g, '$2'],
  [/(^|[\s(])([*_])(?=\S)([^*_\n]*?\S)\2(?=[\s).,;:!?]|$)/gm, '$1$3'],
];
const CODES = new RegExp(`\`([^\`\\n]+)\`|${CODE_NAME.source}`, 'g');
/** Stands for a piece of code meanwhile, whose signs mean themselves: `__init__.py`. Callers hide other things as characters from U+E000 on. */
const CODE = '\uF8FF';

export function plainText(markdown: string | null | undefined): string {
  let text = markdown ?? '';
  for (const [mark, words] of BLOCKS) text = text.replace(mark, words);
  const codes: string[] = [];
  text = text.replace(CODES, (whole, code?: string) => { codes.push(code ?? whole); return CODE; });
  for (const [mark, words] of MARKS) text = text.replace(mark, words);
  text = text.replaceAll(CODE, () => codes.shift() ?? '');
  return text.replace(/\s*\|\s*/g, ' ').replace(/\s+/g, ' ').trim();
}

/** What names a text without a title: the words of its first line. */
export const firstLine = (text: string) => plainText(text.trim().split('\n', 1)[0]);
