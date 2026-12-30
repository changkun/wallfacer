import { describe, expect, it } from 'vitest';
import type { Task } from '../api/types';
import { aTask, onGitHub } from '../../tests/task';
import { needsPerson, reasonOf } from './now';

const parts = (all: number, done: number, going: number) => ({ parts: { all, done, going } }) as Partial<Task>;

describe('a task that waits', () => {
  it('needs the person, unless its parts, another task or GitHub go on', () => {
    const needs = (over: Partial<Task>) => needsPerson(aTask({ status: 'waiting', ...over }));
    expect(needs({})).toBe(true);
    expect(needs(parts(3, 2, 1))).toBe(false);
    expect(needs({ ...parts(3, 2, 1), failure_category: 'stopped' })).toBe(true);
    expect(needs(parts(3, 3, 0))).toBe(true);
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
