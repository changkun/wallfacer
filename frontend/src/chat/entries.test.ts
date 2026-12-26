import { describe, expect, it } from 'vitest';
import { message, said, used } from '../../tests/chat';
import { entriesOf, lastChange } from './entries';

describe('the messages of a chat', () => {
  it('name their spec where it changes', () => {
    const specs = entriesOf([
      message('user', 'a', { focused_spec: 'x.md' }), message('assistant', 'b'), message('user', 'c', { focused_spec: 'x.md' }), message('user', 'd', { focused_spec: 'y.md' }),
    ], []).map((e) => e.spec);
    expect(specs).toEqual(['x.md', '', '', 'y.md']);
  });

  it('show the stored text of an answer whose events have none', () => {
    const [entry] = entriesOf([message('assistant', 'Stored.', { events: '{"kind":"system_init"}' })], []);
    expect(entry.turn?.answer).toBe('Stored.');
  });

  it('say what a stopped answer had said once, among its steps', () => {
    const events = [said('I will look.'), used('Read')].map((f) => JSON.stringify(f)).join('\n');
    const [entry] = entriesOf([message('assistant', 'I will look.', { events })], []);
    expect(entry.turn?.steps[0]).toMatchObject({ kind: 'text' });
    expect(entry.turn?.answer).toBe('');
  });

  it('are a note when the server wrote them', () => {
    expect(entriesOf([message('system', 'The reply was stopped.')], [])[0]).toMatchObject({ who: 'note', turn: null });
  });

  it('offer to undo the last change that still stands', () => {
    const all = [message('assistant', 'a', { plan_round: 1 }), message('assistant', 'b', { plan_round: 2 }), message('assistant', 'c')];
    expect(lastChange(entriesOf(all, []))).toBe(2);
    expect(lastChange(entriesOf(all, [2]))).toBe(1);
    expect(lastChange(entriesOf(all, [1, 2]))).toBe(0);
  });
});
