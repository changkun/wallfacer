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

it('says of a part what its lead or Wallfacer does with it next, and that it is done once its lead has its work', () => {
  const said = (over: Parameters<typeof aTask>[0]) => stateOf(aTask({ kind: 'part', ...over })).label;
  expect(said({ status: 'backlog' })).toBe('Queued');
  expect(said({ status: 'waiting' })).toBe('Blocked');
  expect(said({ status: 'waiting', failure_category: 'stopped' })).toBe('Stopped');
  expect(said({ status: 'backlog', failure_category: 'stopped' })).toBe('Stopped');
  expect(said({ status: 'in_progress' })).toBe('Running');
  expect(said({ status: 'done', commit_hashes: { '/srv/app': 'c1' } })).toBe('Done');
});
