import { describe, it, expect } from 'vitest';
import { parseDiff } from './diff';
import { extToLang, highlight, splitHighlightedLines } from './highlight';

describe('extToLang', () => {
  it('maps common extensions', () => {
    expect(extToLang('src/app.ts')).toBe('typescript');
    expect(extToLang('main.go')).toBe('go');
    expect(extToLang('style.scss')).toBe('scss');
  });
  it('maps special filenames', () => {
    expect(extToLang('Dockerfile')).toBe('dockerfile');
    expect(extToLang('path/Makefile')).toBe('makefile');
  });
  it('returns null for unknown extensions', () => {
    expect(extToLang('mystery.xyz')).toBeNull();
    expect(extToLang('noext')).toBeNull();
  });
});

describe('splitHighlightedLines', () => {
  it('splits plain newlines into separate lines', () => {
    expect(splitHighlightedLines('a\nb\nc')).toEqual(['a', 'b', 'c']);
  });
  it('closes and reopens spans across line boundaries', () => {
    const out = splitHighlightedLines('<span class="x">a\nb</span>');
    expect(out).toEqual(['<span class="x">a</span>', '<span class="x">b</span>']);
  });
  it('preserves non-span tags within a line', () => {
    expect(splitHighlightedLines('x<br>y')).toEqual(['x<br>y']);
  });
});

describe('highlight', () => {
  const [ts] = parseDiff('diff --git a/a.ts b/a.ts\n@@ -1 +1,2 @@\n-const a = 1;\n+const a = "<b>";\n+}\n');
  it('colours each line and escapes the code', () => {
    const lines = highlight(ts)!;
    expect(lines).toHaveLength(4);
    expect(lines[0]).toBe('');
    expect(lines[1]).toContain('hljs-keyword');
    expect(lines[2]).toContain('&lt;b&gt;');
    expect(lines[3]).toBe('}');
  });
  it('leaves a file alone whose language it does not know', () => {
    expect(highlight({ ...ts, path: 'a.xyz' })).toBeNull();
  });
});
