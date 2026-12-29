import { describe, expect, it } from 'vitest';
import type { Landing } from '../api/types.gen';
import { aTask } from '../../tests/task';
import { canLeave, heldFolders, lineIn, standing } from './line';

const landing = (over: Partial<Landing>, id = 't1') => aTask({
  id, status: 'committing', targets: { '/srv/app': 'main', '/srv/web': 'trunk' }, landing: { accepted_at: '2026-12-25T10:00:00Z', ...over },
});

describe('a task that lands', () => {
  it('says its place, and then what is done with its work', () => {
    expect(standing(landing({}))).toEqual({ text: 'Queued', tone: 'run' });
    expect(standing(landing({ in: { '/srv/app': { place: 2 } } }))).toEqual({ text: '2nd for main', tone: 'neutral' });
    expect(standing(landing({ step: 'rebase', in: { '/srv/app': { place: 1 } } }))).toEqual({ text: 'Rebasing', tone: 'run' });
    const checks = landing({ step: 'check', in: { '/srv/app': { place: 1 } } });
    expect(standing(checks).text).toBe('Checking');
    expect(standing({ ...checks, hooks: [{ id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '' }] })).toEqual({ text: 'Reviewing', tone: 'run' });
  });

  it('says of several repositories the one with the longest line', () => {
    expect(standing(landing({ in: { '/srv/app': { place: 1 }, '/srv/web': { place: 3 } } })).text).toBe('3rd for trunk');
  });

  it('says that nothing lands before anything else', () => {
    const task = landing({ step: 'base', in: { '/srv/app': { place: 1 }, '/srv/web': { place: 1, held: true } } });
    expect(standing(task)).toEqual({ text: 'Merging into trunk paused', tone: 'warn' });
    expect(heldFolders(task)).toEqual(['/srv/web']);
    expect(heldFolders({ ...task, status: 'waiting' })).toEqual([]);
  });

  it('does without a branch where none is known', () => {
    const text = (at: object) => standing(aTask({ status: 'committing', landing: { accepted_at: '', in: { '/srv/notes': at } } })).text;
    expect(text({ place: 2 })).toBe('2nd in queue');
    expect(text({ place: 1, held: true })).toBe('Merging paused');
  });

  it('can be taken out until its work is given to others', () => {
    expect(canLeave(landing({}))).toBe(true);
    expect(canLeave(landing({ step: 'check', in: { '/srv/app': { place: 1 } } }))).toBe(true);
    expect(canLeave(landing({ step: 'publish' }))).toBe(false);
    expect(canLeave(landing({ step: 'here' }))).toBe(false);
    expect(canLeave(landing({ step: 'check', in: { '/srv/app': { done: true }, '/srv/web': { place: 1 } } }))).toBe(false);
    expect(canLeave({ ...landing({}), status: 'waiting' })).toBe(false);
  });

  it('stands in the line of each of its folders', () => {
    const tasks = [
      landing({ in: { '/srv/app': { place: 2 } } }, 'second'), landing({ step: 'check', in: { '/srv/app': { place: 1 }, '/srv/web': { place: 1 } } }, 'first'),
      aTask({ id: 'waits', status: 'waiting', landing: { accepted_at: '', in: { '/srv/app': { place: 3 } } } }),
    ];
    expect(lineIn('/srv/app', tasks).map(({ task, text }) => `${task.id}: ${text}`)).toEqual(['first: Checking', 'second: 2nd']);
    expect(lineIn('/srv/web', tasks).map(({ task }) => task.id)).toEqual(['first']);
  });
});
