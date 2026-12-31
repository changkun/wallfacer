import { expect, it } from 'vitest';
import type { PullRef } from '../api/types.gen';
import type { Task } from '../api/types';
import { aTask } from '../../tests/task';
import { currentPulls, openPulls, pullsOf } from './pulls';

const [APP, WEB] = ['/srv/app', '/srv/web'];
const ref = (number: number, over: Partial<PullRef> = {}): PullRef => ({ id: `P${number}`, number, url: `https://github.example/${number}`, ...over });
const merge = (commits: Record<string, string>, pulls?: Record<string, PullRef>) => ({ at: '2026-12-25T10:00:00Z', commits, pulls });
const all = (task: Partial<Task>) => pullsOf(aTask(task)).map((p) => `#${p.number} ${p.state}`);
const now = (task: Partial<Task>) => currentPulls(aTask(task)).map((p) => `#${p.number} ${p.state}`);

it('has none for work that was merged without a pull request', () => {
  const task: Partial<Task> = { status: 'done', commit_hashes: { [APP]: 'c1' }, merges: [merge({ [APP]: 'c1' })] };
  expect([all(task), now(task)]).toEqual([[], []]);
});

it('has those of all repositories in the order of their folders, whatever the server lists first', () => {
  const pulls = { [WEB]: ref(9), [APP]: ref(7) };
  expect([all({ status: 'waiting', pulls }), now({ status: 'waiting', pulls })]).toEqual([['#7 open', '#9 open'], ['#7 open', '#9 open']]);
  expect(openPulls(aTask({ pulls: { ...pulls, [APP]: ref(7, { merged: 'c1' }) } }))).toEqual(['#9']);
});

it('keeps the one through which the work was merged, once', () => {
  const pulls = { [APP]: ref(38, { merged: 'c1' }) };
  const task: Partial<Task> = { status: 'done', commit_hashes: { [APP]: 'c1' }, pulls, merges: [merge({ [APP]: 'c1' }, pulls)] };
  expect([all(task), now(task)]).toEqual([['#38 merged'], ['#38 merged']]);
});

it('has all of a task that was merged and went on, and in brief the last', () => {
  const first = merge({ [APP]: 'c1' }, { [APP]: ref(38, { merged: 'c1' }) });
  expect(all({ status: 'in_progress', merges: [first], pulls: { [APP]: ref(45) } })).toEqual(['#38 merged', '#45 open']);
  expect(now({ status: 'in_progress', merges: [first], pulls: { [APP]: ref(45) } })).toEqual(['#45 open']);
  expect(now({ status: 'in_progress', merges: [first] }), 'what it does now is in none').toEqual([]);
  const second = { status: 'done', commit_hashes: { [APP]: 'c2' } } as const;
  expect(now({ ...second, merges: [first, merge({ [APP]: 'c2' }, { [APP]: ref(45, { merged: 'c2' }) })] })).toEqual(['#45 merged']);
  expect(now({ ...second, merges: [first, merge({ [APP]: 'c2' })] }), 'the last merge had none').toEqual([]);
});

it('knows what became of one after work was merged beside it', () => {
  const merges = [merge({ [APP]: 'c1' }, { [APP]: ref(7) })];
  expect(all({ status: 'done', pulls: { [APP]: ref(7) }, merges })).toEqual(['#7 open']);
  expect(all({ status: 'done', pulls: { [APP]: ref(7, { merged: 'c2' }) }, merges })).toEqual(['#7 merged']);
  expect(all({ status: 'done', pulls: { [APP]: ref(7, { closed: true }) }, merges })).toEqual([]);
});

it('has a closed one until the work is merged without it', () => {
  const pulls = { [APP]: ref(7, { closed: true }) };
  expect([all({ status: 'waiting', pulls }), now({ status: 'waiting', pulls })]).toEqual([['#7 closed'], []]);
  expect(all({ status: 'done', commit_hashes: { [APP]: 'c1' }, pulls, merges: [merge({ [APP]: 'c1' }, pulls)] })).toEqual([]);
});
