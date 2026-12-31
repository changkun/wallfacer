import { expect, it } from 'vitest';
import { aTask } from '../../tests/task';
import { stateOf } from './state';

it('says of a finished task whether its work was merged', () => {
  const said = (over: Parameters<typeof aTask>[0]) => { const { label, tone, glyph } = stateOf(aTask(over)); return `${label} ${tone} ${glyph}`; };
  const commits = { '/srv/app': 'c1' };
  expect(said({ status: 'done' })).toBe('Done ok done');
  expect(said({ status: 'done', commit_hashes: commits })).toBe('Merged merged merged');
  expect(said({ status: 'done', merges: [{ at: '2026-12-25T10:00:00Z', commits }] })).toBe('Merged merged merged');
  // One that goes on after a merge is in the state it is in now.
  expect(said({ status: 'waiting', merges: [{ at: '2026-12-25T10:00:00Z', commits }] })).toBe('Waiting warn wait');
});
