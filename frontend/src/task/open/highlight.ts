import hljs from 'highlight.js/lib/common';
import type { DiffFile } from './diff';

// The languages that highlight.js knows, by the ending of a file's name.
const LANG_BY_EXT: Record<string, string> = {
  js: 'javascript', mjs: 'javascript', cjs: 'javascript', jsx: 'javascript',
  ts: 'typescript', tsx: 'typescript', py: 'python', pyi: 'python', go: 'go',
  rs: 'rust', java: 'java', kt: 'kotlin', kts: 'kotlin', swift: 'swift',
  c: 'c', h: 'c', cpp: 'cpp', cc: 'cpp', cxx: 'cpp', hpp: 'cpp', cs: 'csharp',
  rb: 'ruby', php: 'php', css: 'css', scss: 'scss', sass: 'scss',
  html: 'xml', htm: 'xml', svg: 'xml', xml: 'xml', json: 'json',
  yaml: 'yaml', yml: 'yaml', toml: 'ini', sh: 'bash', bash: 'bash', zsh: 'bash',
  md: 'markdown', mdx: 'markdown', sql: 'sql', r: 'r', lua: 'lua', pl: 'perl',
  proto: 'protobuf',
};

export function extToLang(filename: string): string | null {
  const basename = (filename.split('/').pop() || '').toLowerCase();
  if (basename === 'dockerfile') return 'dockerfile';
  if (basename === 'makefile') return 'makefile';
  const ext = basename.includes('.') ? basename.split('.').pop()! : '';
  return LANG_BY_EXT[ext] || null;
}

// Cuts the output of highlight.js into lines. A span that goes over a line break
// is closed and opened again, so that each line stands on its own.
export function splitHighlightedLines(html: string): string[] {
  const lines: string[] = [];
  let current = '';
  const openSpans: string[] = [];
  let i = 0;
  while (i < html.length) {
    if (html[i] === '<') {
      const end = html.indexOf('>', i);
      if (end === -1) { current += html.slice(i); break; }
      const tag = html.slice(i, end + 1);
      if (tag.startsWith('<span')) { openSpans.push(tag); current += tag; }
      else if (tag === '</span>') { openSpans.pop(); current += tag; }
      else { current += tag; }
      i = end + 1;
    } else if (html[i] === '\n') {
      current += openSpans.map(() => '</span>').join('');
      lines.push(current);
      current = openSpans.join('');
      i++;
    } else {
      current += html[i];
      i++;
    }
  }
  if (current) lines.push(current);
  return lines;
}

/**
 * The code of a file line by line as HTML in the colours of its language, or
 * null when the language is not known. The HTML is made by highlight.js, which
 * escapes the code.
 */
export function highlight(file: DiffFile): string[] | null {
  const language = extToLang(file.path);
  if (!language || !hljs.getLanguage(language)) return null;
  const code = file.lines.map((l) => (l.kind === 'hunk' || l.kind === 'note' ? '' : l.text)).join('\n');
  const lines = splitHighlightedLines(hljs.highlight(code, { language, ignoreIllegals: true }).value);
  return file.lines.map((_, n) => lines[n] ?? '');
}
