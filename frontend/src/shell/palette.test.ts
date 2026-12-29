import { describe, expect, it } from 'vitest';
import { nameScore } from '../lib/nameScore';
import { excerpt, find } from './palette';

const name = (n: string) => ({ name: n });

describe('the search', () => {
  it('puts a name that starts with the text first, then the start of a word', () => {
    const items = ['Rework the board', 'Dashboard', 'Board'];
    expect(find(items, 'board', 9, name)).toEqual(['Board', 'Rework the board', 'Dashboard']);
  });

  it('accepts the letters of a name in order when they lie close together', () => {
    expect(nameScore('Production errors', 'prderr')).toBeGreaterThan(0);
    expect(nameScore('Make the inputs scroll in tall dialogs', 'prderr')).toBe(0);
  });

  it('finds text inside a thing after every name', () => {
    const items = [{ n: 'Alpha', t: 'about routines' }, { n: 'Routines', t: '' }];
    expect(find(items, 'routines', 9, (i) => ({ name: i.n, text: [i.t] })).map((i) => i.n)).toEqual(['Routines', 'Alpha']);
  });

  it('keeps the order while nothing is typed', () => {
    expect(find(['b', 'a', 'c'], ' ', 2, name)).toEqual(['b', 'a']);
  });

  it('cuts a text at a whole word before the match, and leaves a short one whole', () => {
    expect(excerpt(['nothing', 'Fix the\n  rail'], 'RAIL')).toBe('Fix the rail');
    expect(excerpt([`${'word '.repeat(20)}rail`], 'rail')).toBe(`…${'word '.repeat(4)}rail`);
    expect(excerpt(['nothing'], 'rail')).toBeUndefined();
  });

  it('never shows half of a character', () => {
    expect(excerpt([`x${'😀'.repeat(60)}rail${'😀'.repeat(120)}`], 'rail')).not.toMatch(/[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/);
    expect(excerpt([`${'😀'.repeat(60)}xrail${'😀'.repeat(120)}`], 'rail')).not.toMatch(/[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/);
  });
});
