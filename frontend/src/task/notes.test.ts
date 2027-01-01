import { describe, expect, it } from 'vitest';
import type { Task } from '../api/types';
import type { HookRun } from '../api/types.gen';
import type { Dependency } from './dependencies';
import { aPull } from '../../tests/shipping';
import { aTask, onGitHub, toTask } from '../../tests/task';
import { besideState, notesOf, type Around } from './notes';

const now = Date.parse('2026-12-25T12:00:00Z');
const notes = (over: Partial<Task>, around: Partial<Around> = {}) =>
  notesOf(aTask(over), { now, dependencies: [], ...around }).map((n) => `${n.tone}: ${n.text}`);
const on = (...states: Dependency['state'][]): Partial<Around> =>
  ({ dependencies: states.map((state, i) => ({ id: `${i}`, name: `T${i}`, state })) });

describe('the notes on a card', () => {
  it('are none when the column says it all', () => {
    expect(notes({})).toEqual([]);
    expect(notes({ status: 'in_progress' })).toEqual([]);
    expect(notes({ status: 'waiting', stop_reason: 'end_turn' })).toEqual([]);
    expect(notes({ status: 'done' })).toEqual([]);
  });

  it('say that work which has landed is taken back', () => {
    expect(notes({ status: 'done' }, { takenBack: { status: 'committing' } })).toEqual(['run: Reverting']);
    expect(notes({ status: 'done' }, { takenBack: { status: 'done' } })).toEqual(['neutral: Reverted']);
  });

  it('say that the hooks of a repository are to be allowed, and not twice', () => {
    const held_hooks = { moment: 'landing', folder: '/srv/app' } as const;
    expect(notes({ status: 'waiting', held_hooks })).toEqual(['warn: Hooks to allow']);
    expect(notes({ status: 'waiting', held_hooks, landing: { accepted_at: '', stop: { problem: 'hooks', text: '' } } })).toEqual(['warn: Hooks to allow']);
  });

  it('say what has not worked once the work was merged', () => {
    const after = (outcome: HookRun['outcome'], name = 'make deploy'): HookRun => ({ id: name, name, kind: 'command', moment: 'landed', of: name, folder: '/srv/app', trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome });
    const done = (...hooks: HookRun[]) => notes({ status: 'done', hooks });
    expect(done(after('passed'))).toEqual([]);
    expect(done(after('passed'), after('failed', 'make announce'))).toEqual(['err: “make announce” failed']);
    expect(done(after('failed'), after('failed', 'make announce'))).toEqual(['err: 2 hooks failed']);
    expect(done(after('impossible'))).toEqual(['warn: “make deploy” could not run']);
    expect(done(after('stopped'))).toEqual(['warn: “make deploy” was interrupted']);
    expect(notes({ status: 'done', held_hooks: { moment: 'landed', folder: '/srv/app' } })).toEqual(['warn: Hooks to allow']);
  });

  it('say what a task in the backlog waits for', () => {
    expect(notes({}, on('open'))).toEqual(['neutral: Blocked']);
    expect(notes({}, on('open', 'done', 'open'))).toEqual(['neutral: Blocked']);
    expect(notes({}, on('done'))).toEqual(['ok: Unblocked']);
    expect(notes({}, on('never', 'open'))).toEqual(['err: Blocker cancelled']);
    expect(notes({}, on('unknown', 'open'))).toEqual([]);
    expect(notesOf(aTask(), { now, ...on('open', 'done', 'open') } as Around)[0].title).toBe('T0, T2');
    expect(notes({ status: 'done' }, on('open'))).toEqual([]);
  });

  it('say that a task starts next, whatever its date and what it is blocked by', () => {
    expect(notes({ queued_at: '2026-12-25T11:00:00Z', scheduled_at: '2026-12-25T15:20:00Z' }, on('open'))).toEqual(['neutral: Starts next']);
  });

  it('say when a task may start', () => {
    expect(notes({ scheduled_at: '2026-12-25T15:20:00Z' })).toEqual(['neutral: Starts in 3h 20m']);
    expect(notes({ scheduled_at: '2026-12-25T11:00:00Z' })).toEqual(['neutral: Queued']);
    expect(notes({ scheduled_at: '2026-12-24T11:00:00Z' })).toEqual(['warn: Missed start']);
    expect(notes({ scheduled_at: '2026-12-24T11:00:00Z' }, { implement: true })).toEqual(['neutral: Queued']);
    expect(notes({ scheduled_at: '0001-01-01T00:00:00Z' })).toEqual([]);
  });

  it('say what an agent does apart from the work itself', () => {
    const lands = (around = {}) => notes({ status: 'in_progress', landing: { accepted_at: '' } }, around);
    expect(lands()).toEqual(['run: Merges next']);
    expect(lands({ way: 'pull' })).toEqual(['run: Pull request next']);
  });

  it('say that a conflict is resolved, and with which branch', () => {
    const inbox = [toTask('m1', 'it does not fit', { from: { kind: 'wallfacer' }, about: 'conflict', turn: 4 })];
    const resolves = (over: Partial<Task>) => notesOf(aTask({ status: 'in_progress', inbox, ...over }), { now, dependencies: [] }).map((n) => [n.text, n.title]);
    expect(resolves({ targets: { '/srv/app': 'trunk' }, landing: { accepted_at: '' } })).toEqual([['Resolving conflict', 'With trunk']]);
    // As after a sync, when nothing is merged afterwards.
    expect(resolves({ targets: { '/srv/app': 'main', '/srv/web': 'trunk' } })).toEqual([['Resolving conflict', 'With main and trunk']]);
    expect(resolves({ inbox: [{ ...inbox[0]!, about: 'check' }] })).toEqual([]);
  });

  it('tell what the person has written from what other tasks have, while the agent has not got it', () => {
    const inbox = [toTask('m1', 'a'), toTask('m2', 'b', { turn: 3 }), toTask('m3', 'c', { from: { kind: 'wallfacer' } }), toTask('m4', 'd')];
    const other = toTask('m5', 'e', { from: { kind: 'task', task: 't2' } });
    expect(notes({ status: 'in_progress', inbox })).toEqual(['neutral: 2 messages queued']);
    expect(notes({ status: 'in_progress', inbox: [...inbox.slice(0, 1), other] })).toEqual(['neutral: Message queued', 'neutral: 1 unread message']);
    expect(notes({ status: 'cancelled', inbox })).toEqual(['neutral: Cancelled']);
  });

  it('name the check that has not passed, and nothing of one that has', () => {
    const run = (name: string, outcome?: HookRun['outcome'], moment: HookRun['moment'] = 'done') => ({ id: name, name, moment, outcome, ended: '2026-12-25T10:00:00Z' }) as HookRun;
    const waits = (...hooks: HookRun[]) => notes({ status: 'waiting', hooks });
    expect(waits(run('make lint', 'passed'), run('make test', 'failed'))).toEqual(['err: “make test” failed']);
    expect(waits(run('make lint', 'failed'), run('make test', 'failed'), run('mypy', 'impossible'))).toEqual(['err: 2 checks failed']);
    expect(waits(run('make lint', 'passed'), run('mypy', 'impossible'))).toEqual(['warn: “mypy” could not run']);
    expect(waits(run('make lint', 'passed'), run('make test', 'stopped'), run('make check', 'failed', 'landing'))).toEqual([]);
    // What the agent has done since may have put it right.
    const steps = [{ agent: 'impl', turn: 2, started: '2026-12-25T11:00:00Z' }];
    expect(notes({ status: 'waiting', failure_category: 'stopped', steps, hooks: [run('make test', 'failed')] })).toEqual(['warn: Stopped']);
  });

  it('say how many problems a review has found, until the agent goes on, and nothing of one that passed', () => {
    const review = (over: Partial<HookRun>) => ({ id: 'r1', name: 'Review', kind: 'review', moment: 'landing', ended: '2026-12-25T10:00:00Z', ...over }) as HookRun;
    const waits = (...hooks: HookRun[]) => notes({ status: 'waiting', hooks });
    expect(waits(review({ outcome: 'failed', problems: 2 }))).toEqual(['err: Review found 2 problems']);
    expect(waits(review({ outcome: 'failed' }))).toEqual(['err: Review failed']);
    expect(waits(review({ outcome: 'impossible' }))).toEqual(['warn: Review could not run']);
    expect(waits(review({ outcome: 'passed' }))).toEqual([]);
    const steps = [{ agent: 'impl', turn: 3, started: '2026-12-25T11:00:00Z', outcome: 'done' as const }];
    expect(notes({ status: 'waiting', steps, hooks: [review({ outcome: 'failed', problems: 2 })] })).toEqual([]);
  });

  it('say that the agent waits for an answer', () => {
    const asked = [{ id: 'm1', task: 't2', name: 'Rename the store', asked: '' }, { id: 'm2', task: '12345678-9', asked: '' }];
    expect(notes({ status: 'waiting', asked: asked.slice(0, 1) })).toEqual(['neutral: Waiting for “Rename the store”']);
    expect(notes({ status: 'waiting', asked: asked.slice(1) })).toEqual(['neutral: Waiting for “Task 12345678”']);
    expect(notes({ status: 'waiting', asked })).toEqual(['neutral: Waiting for 2 answers']);
    expect(notes({ status: 'in_progress', asked })).toEqual([]);
  });

  it('say that tasks have talked long enough without a person', () => {
    const inbox = [toTask('m1', 'and you?', { from: { kind: 'task', task: 't2' }, asks: true })];
    expect(notes({ status: 'waiting', inbox, alone: 3 }, { turnsAlone: 3 })).toEqual(['warn: Paused after 3 turns', 'neutral: 1 unread message']);
    for (const turnsAlone of [0, 4]) expect(notes({ status: 'waiting', inbox, alone: 3 }, { turnsAlone })).toEqual(['neutral: 1 unread message']);
    expect(notes({ status: 'waiting', inbox: [], alone: 3 }, { turnsAlone: 3 })).toEqual([]);
  });

  it('say why accepted work did not land', () => {
    const [note] = notesOf(aTask({ status: 'waiting', landing: { accepted_at: '', stop: { problem: 'in_the_way', text: 'main of app cannot move, because of `__init__.py`.' } } }), { now, dependencies: [] });
    expect(note).toEqual({ text: 'Uncommitted changes', tone: 'err', title: 'main of app cannot move, because of __init__.py.' });
  });

  it('say how it ended', () => {
    expect(notes({ status: 'failed', failure_category: 'timeout' })).toEqual(['err: Timed out']);
    expect(notes({ status: 'failed' })).toEqual(['err: Failed']);
    expect(notes({ status: 'cancelled' })).toEqual(['neutral: Cancelled']);
    expect(notes({ status: 'waiting', failure_category: 'silent' })).toEqual(['warn: No response']);
    expect(notes({ status: 'waiting', failure_category: 'interrupted', evidence: { nothing: true } })).toContain('warn: Interrupted');
    expect(notes({ status: 'waiting', failure_category: 'budget_exceeded' })).toEqual(['warn: Over budget']);
  });

  it('say what its agent has not checked, until a person has decided', () => {
    const evidence = { shown: 3, not_checked: 2 };
    expect(notes({ status: 'waiting', evidence })).toEqual(['warn: 2 not checked']);
    expect(notes({ status: 'waiting', evidence: { nothing: true } })).toEqual(['warn: Not checked']);
    expect(notes({ status: 'waiting', evidence: { shown: 3 } })).toEqual([]);
    expect(notes({ status: 'in_progress', evidence })).toEqual([]);
    expect(notes({ status: 'done', evidence })).toEqual([]);
  });

  it('say what holds up its pull request', () => {
    expect(notes(onGitHub(7))).toEqual(['neutral: Waiting for #7']);
    expect(notes(onGitHub(7, 9))).toEqual(['neutral: Waiting for #7 and #9']);
    const [merged, open] = Object.values(onGitHub(7, 9).pulls!);
    expect(notes({ ...onGitHub(), pulls: { '/a': { ...merged, merged: 'c1' }, '/b': open } })).toEqual(['neutral: Waiting for #9']);
    expect(notes(onGitHub(7), { pull: { pull: aPull({ number: 7 }), fact: { dot: 'run', text: '2 of 5 checks passed' } } })).toEqual(['run: #7 · 2 of 5 checks passed']);
    const pull = aPull({ number: 7 });
    expect(notes({ status: 'waiting' }, { pull: { pull, fact: { dot: 'err', text: 'Conflicts with main' } } })).toEqual(['err: #7 · Conflicts with main']);
    expect(notes({ status: 'waiting' }, { pull: { pull, fact: { dot: 'none', text: 'Draft' } } })).toEqual(['neutral: #7 · Draft']);
  });
});

describe('beside the state of the open task', () => {
  const beside = (over: Partial<Task>, around: Partial<Around> = {}) => besideState(notesOf(aTask(over), { now, dependencies: [], ...around }), aTask(over).status).map((n) => n.text);

  it('stands when it begins, what goes on, and what needs the person', () => {
    expect(beside({ scheduled_at: '2026-12-25T15:20:00Z' }, on('open'))).toEqual(['Blocked', 'Starts in 3h 20m']);
    expect(beside({ scheduled_at: '2026-12-25T11:00:00Z' })).toEqual(['Queued']);
    expect(beside({ status: 'in_progress', failure_category: 'stopped' })).toEqual(['Stopping']);
  });

  it('stands nothing that has its place below', () => {
    expect(beside({}, on('done'))).toEqual([]);
    expect(beside({ status: 'waiting', hooks: [{ id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '', outcome: 'failed', problems: 2 }], evidence: { shown: 0, not_checked: 1 }, inbox: [toTask('m1', 'More')] })).toEqual([]);
    expect(beside({ status: 'cancelled' })).toEqual([]);
  });
});
