import { describe, expect, it } from 'vitest';
import { nameScore } from '../lib/nameScore';
import { excerpt, find } from './palette';

const name = (n: string) => ({ name: n });

describe('the search', () => {
  it('puts a name that starts with the text first, then the start of a word', () => {
    const items = ['Rework the board', 'Dashboard', 'Board'];
    expect(find(items, 'board', 9, name)).toEqual(['Board', 'Rework the board', 'Dashboard']);
  });

  it('accepts the letters of a name in order when they are four or more and lie close together', () => {
    expect(nameScore('Production errors', 'prderr')).toBeGreaterThan(0);
    expect(nameScore('Make the inputs scroll in tall dialogs', 'prderr')).toBe(0);
    for (const short of ['re', 'roe']) expect(nameScore('Production errors', short), short).toBe(0);
  });

  it('puts what has the words first: in its name, in any order, then inside, and last a name with the letters', () => {
    const items = [{ n: 'Error output', t: '' }, { n: 'Alpha', t: 'about routines' }, { n: 'Of all routines', t: '' }, { n: 'Routines', t: '' }];
    const names = (query: string) => find(items, query, 9, (i) => ({ name: i.n, text: [i.t] })).map((i) => i.n);
    expect(names('routines')).toEqual(['Routines', 'Of all routines', 'Alpha']);
    expect(names('rout')).toEqual(['Routines', 'Of all routines', 'Alpha', 'Error output']);
    expect(names('routines all')).toEqual(['Of all routines']);
    expect(names('routines alpha')).toEqual(['Alpha']);
  });

  it('keeps the order while nothing is typed', () => {
    expect(find(['b', 'a', 'c'], ' ', 2, name)).toEqual(['b', 'a']);
  });

  it('cuts a text at a whole word before the match, and leaves a short one whole', () => {
    expect(excerpt(['nothing', 'Fix the\n  rail'], 'RAIL')).toBe('Fix the rail');
    expect(excerpt([`${'word '.repeat(20)}rail`], 'rail')).toBe(`…${'word '.repeat(4)}rail`);
    expect(excerpt(['nothing'], 'rail')).toBeUndefined();
    expect(excerpt([`${'word '.repeat(20)}rail`, 'week'], 'week rail')).toBe(`…${'word '.repeat(4)}rail`);
  });

  it('never shows half of a character', () => {
    expect(excerpt([`x${'😀'.repeat(60)}rail${'😀'.repeat(120)}`], 'rail')).not.toMatch(/[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/);
    expect(excerpt([`${'😀'.repeat(60)}xrail${'😀'.repeat(120)}`], 'rail')).not.toMatch(/[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/);
  });
});
