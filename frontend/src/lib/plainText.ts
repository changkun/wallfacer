// The words of a Markdown text, for a place that has room for a few lines only.

const RULES: [RegExp, string][] = [
  // The source of a diagram says nothing to a reader.
  [/```mermaid\b[\s\S]*?(?:```|$)/g, ''],
  [/```[^\n]*\n([\s\S]*?)(?:```|$)/g, '$1'],
  [/^\s*(?:[-*_]\s*){3,}$/gm, ''],
  [/^\s*\|?[\s:|-]+\|[\s:|-]*$/gm, ''],
  [/^\s{0,3}(?:#{1,6}|>)\s*/gm, ''],
  [/^\s*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?/gm, ''],
  [/!?\[([^\]]*)\]\([^)]*\)/g, '$1'],
  [/(\*\*|__|~~)(?=\S)([\s\S]*?\S)\1/g, '$2'],
  [/(^|[\s(])([*_])(?=\S)([^*_\n]*?\S)\2(?=[\s).,;:!?]|$)/gm, '$1$3'],
  [/`([^`\n]+)`/g, '$1'],
];

export function plainText(markdown: string | null | undefined): string {
  let text = markdown ?? '';
  for (const [mark, words] of RULES) text = text.replace(mark, words);
  return text.replace(/\s*\|\s*/g, ' ').replace(/\s+/g, ' ').trim();
}

/** What names a text without a title: the words of its first line. */
export const firstLine = (text: string) => plainText(text.trim().split('\n', 1)[0]);
