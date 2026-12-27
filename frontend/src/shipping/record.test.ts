import { expect, test } from 'vitest';
import { control, press, settle, wordsOf } from '../../tests/page';
import { aPage, aRepository, commit, minutesAgo, openShipping } from '../../tests/shipping';
import { useToastStore } from '../ui/toast';
import type { Change, Entry } from './record';

const entry = (over: Partial<Entry> = {}): Entry => ({ task: '5b1c9a52', title: 'Months', by: 'Anna Berg', tested: '', reviewed: '', looked_at: '', except: [], ...over });
const change = (title: string, over: Partial<Change> = {}): Change => ({
  commit: commit(title.length % 10), title, author: 'Kim Lee', at: minutesAgo(60 * 24 * 3), commits: 1, pull: 0, release: 'v0.7.0', entries: [entry()], ...over,
});
const answer = (changes: Change[], next = '') => ({ changes, next, tasks: [{ id: '5b1c9a52-0000-4000-8000-000000000000', title: 'Months' }] });
const RECORD = 'GET /shipping/record';
/** What is asked: which repository, which of its changes, and from which on. */
const asks = (folder = '/code/tally', only = '', from = '') => [folder, only, from].join(' ');
const rows = () => [...document.querySelectorAll('li')].map((li) => [...li.children].map(wordsOf).filter(Boolean).join(' | '));

async function open(record: Record<string, unknown>, page = aPage(), others = {}) {
  const server = await openShipping(page, { [RECORD]: (_: unknown, { searchParams: q }: URL) => record[asks(q.get('folder')!, q.get('only')!, q.get('from')!)], ...others });
  await press('Record');
  return server;
}

test('each change says who accepted it, what had looked at it and since when users have it', async () => {
  await open({
    [asks()]: answer([
      change('by hand', { entries: [], release: '' }),
      change('two at once', { pull: 9, entries: [entry({ by: 'automation', tested: 'by an agent' }), entry({ task: '22222222', by: 'automation', tested: '`make check`', reviewed: 'by agents, no findings' })] }),
      change('months', { commits: 2, entries: [entry({ tested: 'by an agent, `make check`', reviewed: 'by agents, 2 findings', looked_at: 'a.sql', except: ['landed by a push (the site was down)'] })] }),
    ]),
  });
  expect(rows()).toEqual([
    'by hand | 77777777 | Not said · committed by Kim Lee | Not released · 3d ago',
    'two at once | #9 | Accepted by no person · tested | v0.7.0 · 3d ago',
    'months | 66666666 | Accepted by Anna Berg · tested · reviewed · with an exception | v0.7.0 · 3d ago',
  ]);
  expect(control('#9 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/9');
  expect(control('months').getAttribute('href')).toContain('task=5b1c9a52-0000');
  expect(control('two at once').getAttribute('href')).toBe(`https://github.example/octo/tally/commit/${commit(1)}`);
  await press('Record of months: Accepted by Anna Berg · tested · reviewed · with an exception');
  expect([...document.querySelectorAll('dl > *')].map(wordsOf)).toEqual([
    'Task', 'Months', 'Accepted', 'by Anna Berg', 'Tested', 'by an agent, make check', 'Reviewed', 'by agents, 2 findings',
    'Looked at', 'a.sql', 'Exception', 'landed by a push (the site was down)',
  ]);
  expect(document.body.textContent).toContain('2 commits by Kim Lee');
});

test('a person looks for what nobody has accepted, in one of the repositories, and further back', async () => {
  const server = await open({
    [asks()]: answer([change('months')]),
    [asks('/code/web')]: answer([change('a page')]),
    [asks('/code/web', 'automation')]: answer([change('by itself', { entries: [entry({ by: 'automation' })] })], commit(4)),
    [asks('/code/web', 'automation', commit(4))]: answer([change('long ago', { entries: [entry({ by: 'automation' })] })]),
    [asks('/code/web', 'unsaid')]: answer([]),
  }, aPage({ repositories: [aRepository(), aRepository({ folder: '/code/web', name: 'web' })] }));
  expect(rows()[0]).toContain('months');
  await press('Repository');
  await press('web');
  expect(rows()[0]).toContain('a page');
  await press('Changes');
  await press('Accepted without a person');
  expect(rows()).toHaveLength(1);
  await press('Show older ones');
  expect(rows().map((r) => r.split(' | ')[0])).toEqual(['by itself', 'long ago']);
  expect(() => control('Show older ones')).toThrow();
  await press('Changes');
  await press('Without a record');
  expect(document.body.textContent).toContain('Every change has a record.');
  expect(server.calls.filter((c) => c.call === RECORD)).toHaveLength(5);
});

test('commits say who accepted the work from the press of a button on', async () => {
  const server = await open({ [asks()]: answer([]) }, aPage(), { 'PUT /api/workspaces/one': {}, 'GET /': {} });
  expect(document.body.textContent).toContain('Nothing is on the branch yet.');
  await press('Have them say it');
  await settle();
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ recorded: true }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['From now on, commits say who accepted the work']);
});
