import { describe, expect, it } from 'vitest';
import type { Task } from '../api/types';
import { aTask, onGitHub } from '../../tests/task';
import { doingNow, needsPerson, reasonOf } from './now';
import { asSeen } from './parts';

const parts = (all: number, done: number, going: number) => ({ parts: { all, done, going } }) as Partial<Task>;

describe('a task at work', () => {
  const since = '2026-12-31T09:58:00Z';
  const at = '2026-12-31T10:00:00Z';
  const works = (over: Partial<Task> = {}) => aTask({ status: 'in_progress', started_at: since, ...over });
  const step = (agent: string, name: string) => ({ steps: [{ agent, name, turn: 1, started: since }] }) as Partial<Task>;
  const reads = { tool: 'Read', on: 'internal/report/week.go', since: at };

  it('says what its agent does at this moment, for as long as the agent works', () => {
    expect(doingNow(works(), reads)).toMatchObject({ text: 'Reading week.go', whole: 'Reading internal/report/week.go', since });
    const says = (tool: string, on?: string) => doingNow(works(), { tool, on, since: at });
    expect([says('Edit', 'tags.go'), says('Bash', 'go test ./...'), says('Grep', 'a/expired'), says('mcp__tracker__create')].map((d) => d.text)).toEqual([
      'Editing tags.go', 'Running go test ./...', 'Searching for a/expired', 'Using mcp__tracker__create',
    ]);
    expect(doingNow(works(), { since: at }).text).toBe('Thinking');
    expect(doingNow(works(), undefined).text).toBe('Running');
  });

  it('has the step of its agent in the tooltip, and as its text while nothing more is known', () => {
    expect(doingNow(works(step('scout', 'Look for leaks')), reads).title).toMatch(/^Look for leaks\nSince /);
    expect(doingNow(works(step('scout', 'Look for leaks')), undefined).text).toBe('Look for leaks');
  });

  it('names a hook that runs and a conflict that is resolved before that', () => {
    const run = (over: object) => works({ hooks: [{ id: 'h', name: 'make test', kind: 'command', started: at, ...over }] as Task['hooks'] });
    expect(doingNow(run({}), reads)).toEqual({ text: 'make test', since: at });
    expect(doingNow(run({ kind: 'review' }), reads).text).toBe('Reviewing');
    expect(doingNow(works({ inbox: [{ id: 'm', from: { kind: 'wallfacer' }, text: '', about: 'conflict', sent: at }] }), reads).text).toBe('Resolving conflict');
    expect(doingNow(works({ status: 'committing' }), reads).text).toBe('Merging');
  });

  it('says how many of its parts are done while some are open, also while its own agent works, and for how long it has gone on', () => {
    expect(doingNow(works({ ...parts(7, 4, 0), ...step('impl', 'Implementation') }), reads)).toEqual({ text: '4 of 7 parts', since });
    expect(doingNow(works({ ...parts(7, 7, 0), ...step('impl', 'Implementation') }), reads).text).toBe('Reading week.go');
  });
});

describe('a task that waits', () => {
  it('needs the person, unless its parts, another task or GitHub go on', () => {
    const needs = (over: Partial<Task>) => needsPerson(asSeen(aTask({ status: 'waiting', ...over }), 0));
    expect(needs({})).toBe(true);
    expect(needs(parts(3, 2, 1))).toBe(false);
    expect(needs({ ...parts(3, 2, 1), failure_category: 'stopped' })).toBe(true);
    expect(needs(parts(3, 3, 0))).toBe(true);
    const news = { inbox: [{ id: 'm', from: { kind: 'wallfacer' }, text: '', about: 'parts', sent: '' }], alone: 5 } as Partial<Task>;
    expect(needs({ ...parts(3, 3, 0), ...news })).toBe(false);
    expect(needsPerson(asSeen(aTask({ status: 'waiting', ...news }), 5))).toBe(true); // it has had its turns alone
    expect(needs({ asked: [{ kind: 'task', id: 'r' }] as never })).toBe(false);
    expect(needs(onGitHub(4))).toBe(false);
  });

  it('has as its reason what is asked, what speaks against it, or else what is known of the result', () => {
    const why = (over: Partial<Task>, size?: { files: number; added: number; removed: number }) => reasonOf(aTask({ status: 'waiting', ...over }), Date.now(), 0, size).text;
    const evidence = { shown: 3 } as Task['evidence'];
    const size = { files: 4, added: 1084, removed: 12 };
    expect(why({})).toBe('Ready to review');
    expect(why({ evidence }, size)).toBe('3 of 3 requirements · +1,084 −12');
    expect(why({}, { files: 1, added: 5, removed: 0 })).toBe('+5');
    expect(why({ evidence, result: 'Which one do you mean?' }, size)).toBe('Which one do you mean?');
    expect(why({ status: 'failed', failure_category: 'agent_error', evidence }, size)).toBe('Agent error');
  });
});
