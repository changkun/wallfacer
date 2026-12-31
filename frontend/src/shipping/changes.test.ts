import { expect, test } from 'vitest';
import type { RecordEntry, ShippingChange, ShippingChanges } from '../api/types.gen';
import { control, press, textsIn, wordsOf } from '../../tests/page';
import { aChange, aPage, aRepository, commit, openShipping } from '../../tests/shipping';
import type { Repository } from './facts';

const entry = (over: Partial<RecordEntry> = {}): RecordEntry => ({ task: '5b1c9a52', title: 'Months', by: 'Anna Berg', tested: 'by an agent', reviewed: '', looked_at: '', except: [], ...over });
const change = (title: string, n: number, over: Partial<ShippingChange> = {}) => aChange(title, n, { author: 'Kim Lee', entries: [entry()], ...over });
const CHANGES = 'GET /shipping/changes';
/** Each row: its words, its marks, and who stands behind it. A fact in gold has a "!". */
const rows = () => [...document.querySelectorAll('.changes li')].map((li) => [
  wordsOf(li.querySelector('.ship-row__name')!),
  li.querySelector('.ship-row__fact') && `${wordsOf(li.querySelector('.ship-row__fact')!)}${li.querySelector('.ship-row__fact--lacks') ? '!' : ''}`,
  li.querySelector(':scope > [role="img"]')?.getAttribute('aria-label'),
  li.querySelector('.ship-row__beside a') && wordsOf(li.querySelector('.ship-row__beside a')!),
  li.querySelector('.ship-row__end [title]')!.getAttribute('title'),
].filter(Boolean).join(' | '));
const titles = () => [...document.querySelectorAll('.changes .ship-row__name')].map(wordsOf);
const waiting = (changes: ShippingChange[], over: Partial<Repository> = {}) => aPage({ repositories: [aRepository({ waiting: changes, releasable: '', ...over })] });

test('a change has a word for what it lacks, and a mark for checks that have not passed', async () => {
  await openShipping(waiting([
    change('Two at once', 1, { pull: 9, checks: 'failed', entries: [entry(), entry({ task: '22222222', tested: '' })] }),
    change('Count the empty lines', 2, { checks: 'running', entries: [], author: 'Bob' }),
    change('Sessions end', 3, { checks: 'passed', commits: 7, breaking: true, entries: [entry({ by: 'automation' })] }),
    change('ops: move the disk', 4, { entries: [entry({ except: ['not by a pull request'] })] }),
    change('Months', 5),
  ]));
  expect(rows()).toEqual([
    'Two at once | Not tested! | Checks: failed | #9 | Approved by Anna Berg',
    'Count the empty lines | Checks: running | Bob',
    'Sessions end | Not approved, Breaking! | Approved by automation',
    'ops: move the disk | Exception! | Approved by Anna Berg',
    'Months | Approved by Anna Berg',
  ]);
  expect(control('Pull request #9 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/9');
  expect(control('Months').getAttribute('href')).toBe(`/shipping/commit?folder=/code/tally&commit=${commit(5)}`);
});

test('what every change lacks sets none apart, and one person is not named on each', async () => {
  await openShipping(waiting([change('One', 1, { entries: [entry({ tested: '' })] }), change('Two', 2, { entries: [entry({ tested: '' })] })]));
  expect(document.querySelector('.ship-row__fact--lacks')).toBeNull();
  expect([...document.querySelectorAll('.changes .ship-row__fact')].map(wordsOf)).toEqual(['Not tested', 'Not tested']);
  expect(document.querySelector('.changes .person-mark, .changes [title="Approved by Anna Berg"]')).toBeNull();
});

test('a person looks for what nobody has approved, and further back', async () => {
  const parts: Record<string, ShippingChanges> = {
    'automation ': { changes: [change('By itself', 6)], next: commit(7) },
    [`automation ${commit(7)}`]: { changes: [change('Long ago', 7)], next: '' },
    'unsaid ': { changes: [], next: '' },
  };
  const server = await openShipping(waiting([change('Months', 5)]), { [CHANGES]: (_: unknown, { searchParams: q }: URL) => parts[`${q.get('only')} ${q.get('from')}`]! });
  expect(titles()).toEqual(['Months']);
  expect(server.calls.filter((c) => c.call === CHANGES)).toEqual([]); // the page has them
  await press('Commits');
  await press('Automatic');
  expect(titles()).toEqual(['By itself']);
  await press('More');
  expect(titles()).toEqual(['By itself', 'Long ago']);
  expect(() => control('More')).toThrow();
  await press('Commits');
  await press('Unrecorded');
  expect(textsIn(document.querySelector('.changes__none')!)).toBe('None');
  await press('Commits');
  await press('All');
  expect(titles()).toEqual(['Months']);
});

test('where no commit has a record, there is nothing to look for', async () => {
  await openShipping(waiting([change('Months', 5, { entries: [] })]));
  expect(() => control('Commits', document.querySelector('section[aria-label="Commits"]')!)).toThrow();
});

const release = (tag: string, over: Partial<Repository['releases'][number]> = {}) => ({ tag, at: '2026-10-02T10:00:00Z', tasks: 2, url: '', commits: 4, kinds: [], ...over });

test('what is looked for opens the releases, each with the same rows', async () => {
  await openShipping(waiting([], { releases: [release('v0.8.0'), release('v0.7.0')], releases_total: 2 }), {
    [CHANGES]: (_: unknown, { searchParams: q }: URL) => ({ changes: q.get('release') === 'v0.7.0' ? [change('Months', 5)] : [], next: '' }),
  });
  expect(document.querySelector('.changes')).toBeNull();
  await press('Commits');
  await press('Untested');
  expect([...document.querySelectorAll('.release > .ship-row__below')].map(textsIn)).toEqual(['None', expect.stringMatching(/^Months/)]);
  await press('Commits');
  await press('All');
  expect(document.querySelector('.release > .ship-row__below')).toBeNull();
});

test('the releases go on where the page ends', async () => {
  const server = await openShipping(waiting([], { releases: [release('v0.3.0')], releases_total: 3 }), {
    'GET /shipping/releases': (_: unknown, { searchParams: q }: URL) => ({ releases: [release(q.get('before') === 'v0.3.0' ? 'v0.2.0' : 'v0.1.0')] }),
  });
  const tags = () => [...document.querySelectorAll('.release > .ship-row__text > .ship-row__name')].map(wordsOf);
  await press('More');
  await press('More');
  expect(tags()).toEqual(['v0.3.0', 'v0.2.0', 'v0.1.0']);
  expect(server.calls.filter((c) => c.call === 'GET /shipping/releases').map((c) => c.query)).toEqual([{ folder: '/code/tally', before: 'v0.3.0' }, { folder: '/code/tally', before: 'v0.2.0' }]);
  expect(() => control('More')).toThrow();
});
