import { describe, expect, it } from 'vitest';
import { compare } from './compare';

const lines = (n: number) => Array.from({ length: n }, (_, i) => `line ${i + 1}`);
const drawn = (before: string[], after: string[]) => compare('f', before.join('\n'), after.join('\n')).lines
  .map((l) => ({ add: '+', del: '-', ctx: ' ', cut: '@', note: '' })[l.kind] + l.text);

describe('the differences between two texts', () => {
  it('names the lines that differ, with a few around them', () => {
    const after = lines(20);
    after[9] = 'changed';
    expect(drawn(lines(20), after)).toEqual(['@', ' line 7', ' line 8', ' line 9', '-line 10', '+changed', ' line 11', ' line 12', ' line 13']);
  });
  it('names the function in which a change is', () => {
    const before = ['function first() {', ...lines(8), '}', 'function second() {', ...lines(8), '}'];
    const after = before.with(17, '  changed');
    expect(compare('a.ts', before.join('\n'), after.join('\n')).lines[0]).toMatchObject({ kind: 'cut', text: 'second' });
  });
  it('finds two changes that lie apart', () => {
    const file = compare('f', 'a\nb\nc\nd\ne', 'a\nB\nc\nd\ne\nf');
    expect([file.adds, file.dels]).toEqual([2, 1]);
    expect(file.lines.at(-1)).toEqual({ kind: 'add', text: 'f', oldLine: null, newLine: 6 });
  });
  it('has nothing for the same text', () => expect(drawn(['a'], ['a'])).toEqual([]));
  it('shows a very large change as a whole', () => {
    const file = compare('f', lines(2100).map((l) => `x${l}`).join('\n'), lines(2100).join('\n'));
    expect([file.adds, file.dels]).toEqual([2100, 2100]);
  });
});
