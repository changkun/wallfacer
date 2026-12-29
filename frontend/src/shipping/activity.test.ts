import { expect, test } from 'vitest';
import { getActivePinia, type Pinia } from 'pinia';
import { control, press, Refusal, settle, show, together, wordsOf, type Answers } from '../../tests/page';
import { aPage, aRepository, commit, minutesAgo, openShipping } from '../../tests/shipping';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import type { Change, Entry } from './record';
import type { RecordPage } from '../api/types.gen';

const entry = (over: Partial<Entry> = {}): Entry => ({ task: '5b1c9a52', title: 'Months', by: 'Anna Berg', tested: '', reviewed: '', looked_at: '', except: [], ...over });
const change = (title: string, over: Partial<Change> = {}): Change => ({
  commit: commit(title.length % 10), title, author: 'Kim Lee', at: minutesAgo(60 * 24 * 3), commits: 1, pull: 0, release: 'v0.7.0', entries: [entry()], ...over,
});
const answer = (changes: Change[], next = '') => ({ changes, next });
const RECORD = 'GET /shipping/record';
/** What is asked: which repository, which of its changes, and from which on. */
const asks = (folder = '/code/tally', only = '', from = '') => [folder, only, from].join(' ');
const groups = () => [...document.querySelectorAll('.activity__group')].map((g) => [
  g.querySelector('h2')?.textContent, ...[...g.querySelectorAll('li')].map((li) => [
    ...[...li.querySelectorAll('.ship-row__text > *')].map(wordsOf), ...[...li.querySelectorAll('[role="img"]')].map((s) => s.getAttribute('aria-label')), ...[...li.querySelectorAll('.activity-row')].map(wordsOf), li.querySelector('.ship-row__end [title]')!.getAttribute('title'),
  ].filter(Boolean).join(' | ')),
]);
const titles = () => [...document.querySelectorAll('.activity__group .ship-row__name')].map(wordsOf);

const open = <Call extends string>(record: Record<string, RecordPage | Refusal>, page = aPage(), answers?: Answers<Call>) =>
  openShipping(page, together({ [RECORD]: (_: unknown, { searchParams: q }: URL) => record[asks(q.get('folder')!, q.get('only')!, q.get('from')!)] }, answers), '/shipping?tab=activity');

test('each change has who accepted it and what had looked at it, under the release that has it', async () => {
  await open({
    [asks()]: answer([
      change('by hand', { entries: [], release: '' }),
      change('two at once', { pull: 9, entries: [entry({ by: 'automation', tested: 'by an agent' }), entry({ task: '22222222', by: 'automation', tested: '`make check`', reviewed: 'by agents, no findings' })] }),
      change('months', { commits: 2, entries: [entry({ tested: 'by an agent, `make check`', reviewed: 'by agents, 2 findings', looked_at: 'a.sql', except: ['not by a pull request (the site was down)'] })] }),
    ]),
  });
  expect(groups()).toEqual([
    ['Not released', 'by hand | Kim Lee'],
    [expect.stringMatching(/^v0\.7\.0Oct 2/), 'two at once | Approved by automation | Tested | #9 | Kim Lee', 'months | Approved by Anna Berg | Tested | Reviewed | With an exception | Anna Berg'],
  ]);
  expect(control('#9 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/9');
  expect(control('months').getAttribute('href')).toBe(`/shipping/commit?folder=/code/tally&commit=${commit(6)}`);
});

test('a person looks for what nobody has accepted, in one of the repositories, and further back', async () => {
  const server = await open({
    [asks()]: answer([change('months')]),
    [asks('/code/web')]: answer([change('a page')]),
    [asks('/code/web', 'automation')]: answer([change('by itself', { entries: [entry({ by: 'automation' })] })], commit(4)),
    [asks('/code/web', 'automation', commit(4))]: answer([change('long ago', { entries: [entry({ by: 'automation' })] })]),
    [asks('/code/web', 'unsaid')]: answer([]),
  }, aPage({ repositories: [aRepository(), aRepository({ folder: '/code/web', name: 'web' })] }));
  expect(titles()).toEqual(['months']);
  await press(/^web/);
  expect(titles()).toEqual(['a page']);
  await press('Changes');
  await press('Not approved by a person');
  expect(titles()).toEqual(['by itself']);
  await press('Show more');
  expect(titles()).toEqual(['by itself', 'long ago']);
  expect(() => control('Show more')).toThrow();
  await press('Changes');
  await press('Not recorded');
  expect(document.body.textContent).toContain('Every change has a record.');
  expect(server.calls.filter((c) => c.call === RECORD)).toHaveLength(5);
});

test('the switch that has commits name who accepted them is one press away', async () => {
  await open({ [asks()]: answer([]) }, aPage());
  useWorkspacesStore().workspaces = [useOpenWorkspaceStore().state!.workspace];
  expect(document.body.textContent).toContain('Nothing is on the branch yet.');
  await show(WorkspaceDialog, { pinia: getActivePinia() as Pinia });
  await press('Record approval in commits');
  await settle();
  const wanted = document.querySelector('[role="dialog"] [role="switch"][aria-label="Record approval in commits"]');
  expect(wanted?.getAttribute('aria-checked')).toBe('false');
  expect(document.activeElement).toBe(wanted);
});
