import { describe, expect, it } from 'vitest';
import type { SpecCommentThread } from '../api/types';
import { aThread } from '../../tests/specs';
import { besideText, conversation, initials, outOfStep, stacked, withoutPlace } from './threads';

const ids = (threads: SpecCommentThread[]) => threads.map((t) => t.id);

describe('which threads are where', () => {
  const here = aThread({ id: 'here', line: 9 });
  const above = aThread({ id: 'above', line: 2 });
  const resolved = aThread({ id: 'resolved', line: 4, resolved: true, status: 'resolved' });
  const lost = aThread({ id: 'lost', line: 0, orphaned: true });
  const dropped = aThread({ id: 'dropped', line: 0, orphaned: true, status: 'outdated' });
  const elsewhere = aThread({ id: 'elsewhere', spec_path: 'specs/b.md' });
  const moved = aThread({ id: 'moved', line: 12, outdated: true });
  const all = [here, above, resolved, lost, dropped, elsewhere, moved];

  it('beside the text are those of the spec that have a line, from the top down', () => {
    expect(ids(besideText(all, 'specs/a.md', false))).toEqual(['above', 'here', 'moved']);
    expect(ids(besideText(all, 'specs/a.md', true))).toEqual(['above', 'resolved', 'here', 'moved']);
  });
  it('those without a line wait for somebody to file them away', () => {
    expect(ids(withoutPlace(all))).toEqual(['lost']);
  });
  it('those of another version are counted while they are open', () => {
    expect(outOfStep(all)).toBe(2);
    expect(outOfStep([here, resolved, dropped])).toBe(0);
  });
});

describe('a conversation', () => {
  it('starts with the first comment, and goes on in the order of the answers', () => {
    const say = (id: string, at: string, parent?: string) => ({ id, author_sub: 'p', body: id, created_at: at, parent_id: parent }) as never;
    const thread = aThread({ comments: [say('late', '2026-12-03T00:00:00Z', 'first'), say('early', '2026-12-02T00:00:00Z', 'first'), say('first', '2026-12-04T00:00:00Z')] });
    expect(conversation(thread).map((c) => c.id)).toEqual(['first', 'early', 'late']);
  });
  it.each([['Ada Lovelace', 'AL'], ['ada', 'AD'], ['ada.l@example.com', 'AL'], ['', '?']])('%j is %s', (name, letters) => {
    expect(initials(name)).toBe(letters);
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
