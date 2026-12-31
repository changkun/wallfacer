// The board of an organization: what its members show of their work, live.
import { afterEach, expect, it, vi } from 'vitest';
import type { SharedRemark, SharedTask, TeamPerson, TeamWorkspace } from '../api/types';
import { alerts, connection, control, FakeSocket, FakeStream, field, fill, press, Refusal, settle, textIn, windowIs, wordsOf, type Said } from '../../tests/page';
import { ADA, nobody, open, words } from '../../tests/server';

afterEach(() => { vi.useRealTimers(); localStorage.clear(); });

const HOUR = 3_600_000;
const NOW = Date.now();
const task = (id: string, status: SharedTask['status'], hours: number, more: Partial<SharedTask> = {}): SharedTask => ({
  id, title: id, status, needs_person: false, since: new Date(NOW - hours * HOUR).toISOString(), pulls: [], remarks: [], ...more,
});
const workspace = (id: string, person: string, tasks: SharedTask[], name = id): TeamWorkspace => ({ id, name, person, tasks });
const person = (id: string, connected = true): TeamPerson => ({ id, name: id[0].toUpperCase() + id.slice(1), connected });

const board = () => FakeStream.of('/api/o/acme/board');
/** The server begins, and says all that is there. */
async function begins(workspaces: TeamWorkspace[], people: TeamPerson[]) {
  board().begin();
  for (const w of workspaces) board().send('workspace', w);
  board().send('people', people);
  await settle();
}
async function says(name: string, data: unknown) {
  board().send(name, data);
  await settle();
}

const column = (name: string) => document.querySelector(`section[aria-label="${name}"]`)!;
/** The titles in a column, from the top. */
const titles = (name: string) => [...column(name).querySelectorAll('[data-card-link]')].map((h) => h.textContent);
const card = (title: string) => [...document.querySelectorAll('article')].find((a) => a.querySelector('h3')!.textContent === title)!;
/** What a card says beside its title: whose it is, the notes, and what stands at its foot. */
const facts = (title: string) => [...card(title).querySelectorAll('.team-card__person, li, .task-card__facts > *, .task-card__waited')].map((el) => el.getAttribute('aria-label') ?? wordsOf(el));
const choice = (name: string) => document.querySelector<HTMLElement>(`[role="combobox"][aria-label="${name}"]`)!;
async function choose(name: string, option: RegExp) {
  choice(name).click();
  await settle();
  await press(option, document.querySelector('[role="listbox"]')!);
}

it('shows what everybody works on, whose it is, and what waits for whom', async () => {
  await open('/o/acme');
  expect(document.querySelector('[role="status"][aria-label="Loading"]')).toBeTruthy();
  await begins([
    workspace('w1', 'ada', [
      task('sign out', 'in_progress', 1), task('totals', 'waiting', 2, { needs_person: true }), task('rounding', 'done', 3, { pulls: ['https://github.com/acme/app/pull/12', 'https://github.com/acme/lib/pull/7'] }),
    ], 'App'),
    workspace('w2', 'bo', [
      task('parser', 'committing', 3), task('retry', 'failed', 5, { needs_person: true }), task('second', 'backlog', 1), task('first', 'backlog', 9), task('', 'cancelled', 1),
    ], 'Bank'),
  ], [person('bo'), person('ada')]);

  // The backlog has the order of its owner, the work the latest first, and what waits the longest first.
  expect(titles('Backlog')).toEqual(['second', 'first']);
  expect(titles('In progress')).toEqual(['sign out', 'parser']);
  expect(titles('Waiting')).toEqual(['retry', 'totals']);
  expect(titles('Done')).toEqual(['Untitled task', 'rounding']);

  expect(facts('sign out')).toEqual(['Ada', 'App']);
  expect(facts('parser')).toEqual(['Bo', 'Merging', 'Bank']);
  expect(facts('retry')).toEqual(['Bo', 'Failed', 'Waiting for Bo', 'Bank', '5h']);
  expect(facts('totals')).toEqual(['Ada', 'Waiting for you', 'App', '2h']);
  expect(facts('Untitled task')).toContain('Cancelled');
  expect([...card('rounding').querySelectorAll<HTMLAnchorElement>('li a')].map((a) => [a.textContent, a.href])).toEqual([
    ['#12', 'https://github.com/acme/app/pull/12'], ['#7', 'https://github.com/acme/lib/pull/7'],
  ]);
});

it('names the workspace of a task only where there are several', async () => {
  await open('/o/acme');
  await begins([workspace('w1', 'ada', [task('totals', 'done', 2)], 'App')], [person('ada')]);
  expect(facts('totals')).toEqual(['Ada']);
  expect(control('totals').title).toMatch(/^totals\nUpdated /);
});

it('has its columns while nobody has a task', async () => {
  await open('/o/acme');
  await begins([workspace('w1', 'ada', [])], [person('ada')]);
  expect(['Backlog', 'In progress', 'Waiting', 'Done'].map(titles)).toEqual([[], [], [], []]);
});

it('is one page on a phone, which begins with what waits', async () => {
  windowIs(390);
  await open('/o/acme');
  await begins([workspace('w1', 'ada', [task('a', 'done', 1), task('b', 'backlog', 1), task('c', 'failed', 1)])], [person('ada')]);
  const parts = () => [...document.querySelectorAll('section[data-board-column]')].map((s) => s.getAttribute('aria-label'));
  expect(parts()).toEqual(['Waiting', 'Done', 'Backlog']);
  expect(titles('Done')).toEqual([]);
  await press(/^Done/, column('Done'));
  expect(titles('Done')).toEqual(['a']);
  await says('workspace', workspace('w1', 'ada', []));
  expect(parts()).toEqual([]);
  expect(words()).toContain('No tasks yet');
});

it('follows each change', async () => {
  await open('/o/acme');
  await begins([workspace('w1', 'ada', [task('a', 'in_progress', 1)]), workspace('w2', 'bo', [task('b', 'in_progress', 2)])], [person('ada'), person('bo')]);

  await says('workspace', workspace('w1', 'ada', [task('a', 'waiting', 0)]));
  expect(titles('In progress')).toEqual(['b']);
  expect(titles('Waiting')).toEqual(['a']);
  await says('gone', { id: 'w2' });
  expect(titles('In progress')).toEqual([]);
  expect(words()).not.toContain('Not connected');
  await says('people', [person('ada'), person('bo', false)]);
  expect(words()).toContain('Not connected: Bo');
  expect(titles('Waiting')).toEqual(['a']);
});

it('names a few of those whose computers are away', async () => {
  await open('/o/acme');
  const away = ['bo', 'chen', 'dia', 'eli'].map((id) => person(id, false));
  await begins([workspace('w1', 'ada', [])], [person('ada'), ...away]);
  expect(words()).toContain('Not connected: Bo, Chen, Dia, Eli');
  await says('people', [person('ada'), ...away, person('finn', false)]);
  expect(words()).toContain('Not connected: Bo, Chen, Dia and 2 others');
});

it('narrows it to one person and one workspace', async () => {
  await open('/o/acme');
  const mine = [workspace('w1', 'ada', [task('a', 'in_progress', 1)], 'App'), workspace('w3', 'ada', [task('c', 'in_progress', 3)], 'Site')];
  await begins([...mine, workspace('w2', 'bo', [task('b', 'in_progress', 2)], 'Bank')], [person('ada'), person('bo'), person('chen', false)]);

  await choose('Assignee', /^Ada/);
  expect(titles('In progress')).toEqual(['a', 'c']);
  expect(wordsOf(column('In progress'))).toContain('2 of 3');
  // The workspaces of others are no choice then.
  choice('Workspace').click();
  await settle();
  expect([...document.querySelectorAll('[role="option"]')].map((o) => wordsOf(o))).toEqual(['All workspaces', 'App', 'Site']);
  await press('Site');
  expect(titles('In progress')).toEqual(['c']);

  // When it is no longer shown, all of the person is, until it is back.
  await says('gone', { id: 'w3' });
  expect(titles('In progress')).toEqual(['a']);
  await says('workspace', mine[1]);
  expect(titles('In progress')).toEqual(['c']);

  await choose('Assignee', /^Chen Not connected/);
  expect(titles('In progress')).toEqual([]);
  expect(wordsOf(column('In progress'))).toContain('0 of 3');
});

it('is there only as long as somebody shows something', async () => {
  await open('/o/acme');
  await begins([], [person('ada'), person('bo', false)]);
  expect(words()).toContain('No boards yet');
  expect(words()).toContain(`open Settings › Organizations in Wallfacer on it, and enter ${location.origin}.`);
  await says('workspace', workspace('w1', 'ada', [task('a', 'in_progress', 1)]));
  expect(titles('In progress')).toEqual(['a']);
  await says('gone', { id: 'w1' });
  expect(words()).toContain('No boards yet');
});

it('keeps what it has while the connection is lost, and then shows what is there', async () => {
  await open('/o/acme');
  await begins([workspace('w1', 'ada', [task('a', 'in_progress', 1)]), workspace('w2', 'ada', [task('b', 'in_progress', 2)])], [person('ada')]);
  FakeSocket.there = false;
  FakeSocket.held()[0].close();
  await settle();
  await connection('away');
  expect(words()).toContain('No connection to Wallfacer. Reconnecting…');
  expect(titles('In progress')).toEqual(['a', 'b']);

  FakeSocket.there = true;
  await expect.poll(() => FakeStream.held().length, { timeout: 5000 }).toBe(1);
  board().begin();
  board().send('workspace', workspace('w2', 'ada', [task('b', 'waiting', 2)]));
  await settle();
  expect(words()).not.toContain('No connection');
  // Not all of it has come.
  expect(titles('In progress')).toEqual(['a', 'b']);
  await says('people', [person('ada')]);
  expect(titles('In progress')).toEqual([]);
  expect(titles('Waiting')).toEqual(['b']);
});

it('says when the board cannot be had, and asks again', async () => {
  let refuses = true;
  await open('/o/acme', {
    'GET /api/o/acme/board': () => (refuses ? new Refusal(500, 'Something went wrong.')
      : new Response(`event: workspace\ndata: ${JSON.stringify(workspace('w1', 'ada', [task('a', 'in_progress', 1)]))}\n\nevent: people\ndata: ${JSON.stringify([person('ada')])}\n\n`)),
  });
  expect(alerts().join()).toContain('The member boards could not be loaded.');
  refuses = false;
  await press('Retry');
  expect(alerts()).toEqual([]);
  expect(titles('In progress')).toEqual(['a']);
});

it('leaves when the person has signed out elsewhere or is no longer a member', async () => {
  let me: Said<'GET /api/me/profile'> = ADA;
  const { at } = await open('/o/acme', { 'GET /api/me/profile': () => me });
  await begins([], [person('ada')]);
  me = { ...ADA, organizations: [ADA.organizations![1]], open: 'chess' };
  board().begin(404);
  await settle();
  expect(words()).toContain('This organization does not exist, or you have no access to it.');

  me = ADA;
  const again = await open('/o/acme', { 'GET /api/me/profile': () => me });
  await begins([], [person('ada')]);
  me = nobody;
  board().begin(401);
  await settle();
  expect(again.at()).toBe('/signin?return=/o/acme');
  expect(at()).toBe('/o/acme');
});

const remark = (minutes: number, text: string, by = ''): SharedRemark => ({
  ...(by && { person: by, name: by[0].toUpperCase() + by.slice(1) }), text, sent: new Date(NOW - minutes * 60_000).toISOString(),
});
const dialog = () => document.querySelector('[role="dialog"]')!;
/** Who said something, whether it is new, and what it is. */
const said = () => [...dialog().querySelectorAll('.thread li')].map((li) => [
  li.querySelector('strong')!.textContent, ...(li.querySelector('.thread__new') ? ['New'] : []), wordsOf(li.querySelector('.markdown-text')!),
].join(' '));
const state = () => [...dialog().querySelectorAll('.team-task__state > *')].map(wordsOf);
const fact = (name: string) => wordsOf([...dialog().querySelectorAll('dt')].find((d) => d.textContent === name)!.nextElementSibling!);

it('opens a task to write to its person', async () => {
  const { at, sent } = await open('/o/acme', { 'POST /api/o/acme/board/remarks': null });
  const shows = (...remarks: SharedRemark[]) => workspace('w2', 'bo', [task('parser', 'waiting', 2, { needs_person: true, remarks, pulls: ['https://github.com/acme/app/pull/12'] })], 'Bank');
  await begins([shows()], [person('ada'), person('bo'), person('chen')]);
  await press('parser');
  expect(at()).toBe('/o/acme?board=shown&task=parser');
  expect(state()).toEqual(['Waiting', 'Waiting for Bo', 'Updated 2h ago']);
  expect([fact('Assignee'), fact('Workspace'), fact('Pull request')]).toEqual(['Bo', 'Bank', '#12']);
  expect(wordsOf(dialog())).toContain('Visible to everyone in Acme. The agent sees it only if Bo forwards it.');

  await fill(field('Message to Bo'), 'Does it read **tabs**?');
  await press('Send', dialog());
  expect(sent('POST /api/o/acme/board/remarks')).toEqual([{ workspace: 'w2', task: 'parser', text: 'Does it read **tabs**?' }]);
  expect(textIn(field('Message to Bo'))).toBe('');

  // It is there once the computer of Bo shows it, and so is the answer.
  await says('workspace', shows(remark(3, 'Does it read **tabs**?', 'ada'), remark(2, 'Yes.'), remark(1, 'Good.', 'chen')));
  expect(said()).toEqual(['You Does it read tabs?', 'Bo New Yes.', 'Chen New Good.']);
  expect([...dialog().querySelectorAll('.thread .person')].map(wordsOf)).toEqual(['A', 'B', 'C']);
  await press('Close');
  expect(at()).toBe('/o/acme?board=shown');
  expect(facts('parser')).toContain('3 messages');
});

it('keeps what was written while it does not arrive', async () => {
  await open('/o/acme?task=parser', { 'POST /api/o/acme/board/remarks': new Refusal(504, 'The computer that has the task does not answer.') });
  await begins([workspace('w2', 'bo', [task('parser', 'waiting', 2)])], [person('ada'), person('bo')]);
  await fill(field('Message to Bo'), 'Hello');
  await press('Send', dialog());
  expect(alerts()).toEqual(['The message was not sent. The computer that has the task does not answer.']);
  // The computer goes away, and comes back.
  await says('gone', { id: 'w2' });
  expect(wordsOf(dialog())).toContain('This task is not available while its computer is offline.');
  await says('workspace', workspace('w2', 'bo', [task('parser', 'waiting', 2)]));
  expect(textIn(field('Message to Bo'))).toBe('Hello');
});

it('answers for a task of the one who looks', async () => {
  await open('/o/acme?task=totals');
  await begins([workspace('w1', 'ada', [task('totals', 'waiting', 2, { needs_person: true, remarks: [remark(9, 'Why?', 'bo'), remark(8, 'Because.')] })])], [person('ada'), person('bo')]);
  expect(state()).toContain('Waiting for you');
  expect(fact('Assignee')).toBe('You');
  expect(said()).toEqual(['Bo New Why?', 'You Because.']);
  expect(field('Reply to the team')).toBeTruthy();
  expect(wordsOf(dialog())).toContain('Visible to everyone in Acme, not to your agent.');
});

it('says on the card what this browser has not shown yet', async () => {
  const shows = (...remarks: SharedRemark[]) => workspace('w2', 'bo', [task('parser', 'waiting', 2, { remarks })]);
  const people = [person('ada'), person('bo')];
  await open('/o/acme');
  await begins([shows(remark(9, 'Mine', 'ada'))], people);
  expect(facts('parser')).toContain('1 message');
  await says('workspace', shows(remark(9, 'Mine', 'ada'), remark(8, 'Theirs')));
  expect(facts('parser')).toContain('New message from Bo');
  await press('parser');
  await press('Close');
  expect(facts('parser')).toContain('2 messages');

  // It knows it after a reload, too.
  document.body.replaceChildren();
  await open('/o/acme');
  await begins([shows(remark(9, 'Mine', 'ada'), remark(8, 'Theirs'))], people);
  expect(facts('parser')).toContain('2 messages');
  await says('workspace', shows(remark(8, 'Theirs'), remark(1, 'Of somebody who has left', 'eli')));
  expect(facts('parser')).toContain('New message from Eli');
});

it('has the members under a tab of their own', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'], shouldAdvanceTime: true });
  const { at } = await open('/o/acme', { 'GET /api/o/acme/members': [{ id: 'ada', name: 'Ada', role: 'owner', since: '2026-12-01T10:00:00Z' }] });
  expect(words()).not.toContain('Owner');
  await press('Members');
  expect(at()).toBe('/o/acme?tab=members');
  expect(words()).toContain('Owner');
  // Nobody looks at the board any more.
  expect(FakeStream.held()).toEqual([]);
  await vi.advanceTimersByTimeAsync(60_000);
  expect(words()).not.toContain('No connection');
  expect(control('Board').getAttribute('aria-selected')).toBe('false');
});
