import { describe, expect, it } from 'vitest';
import { aThread } from '../../tests/comments';
import { besideText, stacked } from './threads';

const on = (id: string, from: number, over: Parameters<typeof aThread>[2] = {}) => aThread(id, 'open', { path: 'specs/a.md', from, to: from, ...over }) as never;

describe('which comments are beside the text', () => {
  const shown = { path: 'specs/a.md', folder: '/w/shop', above: 4 };
  const beside = (threads: never[], resolvedToo = false) => besideText(threads, shown, resolvedToo).map(({ id, from, to }) => [id, from, to]);

  it('those of the spec that have a line, from the top down', () => {
    const all = [on('low', 14, { to: 16 }), on('up', 6), on('done', 9, { state: 'resolved' }), on('lost', 0), on('other', 7, { path: 'specs/b.md' }), on('elsewhere', 7, { folder: '/w/lib' }), on('named', 20, { folder: '/w/shop' })];
    expect(beside(all)).toEqual([['up', 2, 2], ['low', 10, 12], ['named', 16, 16]]);
    expect(beside(all, true)).toEqual([['up', 2, 2], ['done', 5, 5], ['low', 10, 12], ['named', 16, 16]]);
  });
  it('one on the header is at the first line', () => {
    expect(beside([on('header', 2)])).toEqual([['header', 1, 1]]);
  });
});

describe('cards beside the text', () => {
  const tops = (cards: Parameters<typeof stacked>[0], from?: number) => Object.fromEntries(stacked(cards, from));

  it('stay at their lines when there is room', () => {
    expect(tops([{ id: 'a', top: 0, height: 40 }, { id: 'b', top: 100, height: 40 }])).toEqual({ a: 0, b: 100 });
  });
  it('move under the one above, whatever order they come in', () => {
    expect(tops([{ id: 'c', top: 20, height: 40 }, { id: 'a', top: 0, height: 40 }, { id: 'b', top: 10, height: 40 }])).toEqual({ a: 0, b: 48, c: 96 });
  });
  it('leave the room above free', () => {
    expect(tops([{ id: 'a', top: 0, height: 40 }], 30)).toEqual({ a: 30 });
  });
});
