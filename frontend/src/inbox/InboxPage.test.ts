// The Inbox, as a person reads it and uses it.
import { beforeEach, describe, expect, test } from 'vitest';
import { defineComponent, h, nextTick } from 'vue';
import { RouterView } from 'vue-router';
import type { Inbox, InboxItem, InboxKind, Notice } from '../api/types.gen';
import type { Task, Workspace } from '../api/types';
import Topbar from '../shell/Topbar.vue';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import { anItem, inboxOf } from '../../tests/inbox';
import { alerts, aWorkspace, control, later, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers, type Said } from '../../tests/page';
import { withProjects } from '../../tests/projects';
import { aPull, commit, minutesAgo, work } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import InboxPage from './InboxPage.vue';
import { useToldStore } from './told';

const Console = defineComponent(() => () => [h(Topbar), h(RouterView), h(ConfirmDialog), h(Toaster)]);
const routes = [
  { path: '/inbox', component: InboxPage },
  { path: '/:rest(.*)*', component: { template: '<main>Elsewhere</main>' } },
];
const DONE = { status: 'ok' };
const TALLY = { folder: '/srv/app', name: 'tally', branch: 'main' };

/** A task that waits, whose ID is the first word of its title. */
function taskItem(title: string, over: Partial<Task> = {}, rest: Partial<InboxItem> = {}): InboxItem {
  const id = title.split(' ')[0].toLowerCase();
  const task = aTask({ id, title, status: 'waiting', session_id: 's1', worktree_paths: { '/srv/app': '/copies/1' }, ...over });
  return anItem(id, { title, task, why: 'What the server says', ...rest });
}
const other = (kind: InboxKind, title: string, over: Partial<InboxItem> = {}) => anItem(title, { kind, project: null, path: '/shipping', ...over });

let pinia: ReturnType<typeof stores>;
/** What the server answers from now on. */
let says: Inbox | Refusal | Promise<Inbox | Refusal>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string>(items: InboxItem[] | typeof says, answers?: Answers<Call>) {
  says = Array.isArray(items) ? inboxOf(...items) : items;
  const server = serve({
    'GET /api/inbox': () => says, 'GET /api/notices': { notices: [] }, 'GET /shipping': { repositories: [], coming: [], others: [], others_total: 0 }, 'GET /tasks/sizes': { sizes: {} },
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] }, 'GET /tasks/{id}/events': { events: [], next_after: 0, has_more: false, total_filtered: 0 },
  }, answers);
  if (Array.isArray(items)) useTaskStore().replace(items.flatMap((i) => (i.task && i.workspace === 'one' ? [i.task] : [])));
  const { router } = await show(Console, { pinia, at: '/inbox', routes });
  return { ...server, router };
}
const rows = () => [...document.querySelectorAll<HTMLElement>('[aria-label="Inbox"] > li')];
const texts = () => rows().map((li) => [...li.children].slice(1).map(textsIn).filter(Boolean).join(' | '));
const row = (title: string) => rows().find((li) => wordsOf(li.querySelector('.list-row__name')!) === title)!;
const mark = (li: HTMLElement) => li.querySelector('[role="img"]')?.getAttribute('aria-label');
const buttons = (li: HTMLElement) => [...li.querySelectorAll<HTMLElement>('.btn')].map(wordsOf);

/** There is another workspace, "two", which is opened by a press. */
function twoWorkspaces() {
  const [one, two] = [aWorkspace('one', ['/srv/app']), aWorkspace('two', ['/srv/shop'])];
  useWorkspacesStore().workspaces = [one, two].map((w) => ({ ...w.workspace, name: { one: 'App', two: 'Shop' }[w.workspace.id]! })) as Workspace[];
  return { 'POST /api/workspaces/two/open': two, 'GET /tasks': [aTask({ id: 'shelves', title: 'Shelves', status: 'waiting' })] };
}

describe('the list', () => {
  test('has what waits in the order of the server, each with why and since when', async () => {
    await open([taskItem('Dark mode', {}, { at: minutesAgo(5) }), other('branch', 'main fails in tally', { why: 'Since “Round the total”', at: minutesAgo(130), repository: TALLY })]);
    expect(texts()).toEqual([
      'Dark mode Ready to review | 5m ago | Merge', 'main fails in tally Since “Round the total” | 2h ago | Fix',
    ]);
    expect(rows().map(mark)).toEqual(['Waiting', 'Failed']);
  });

  test('says of a task what its card says, and of one that is done what came after its merge', async () => {
    await open([
      taskItem('Dark mode', { result: 'Should it follow the system?', stop_reason: 'end_turn' }),
      taskItem('Export', { status: 'failed', failure_category: 'timeout' }),
      taskItem('Deploy', { status: 'done' }, { why: 'deploy.sh failed' }),
    ]);
    expect(texts()[0]).toContain('Should it follow the system?');
    expect(texts()[1]).not.toContain('What the server says');
    expect(mark(row('Export'))).toBe('Failed');
    expect(texts()[2]).toContain('deploy.sh failed');
  });

  test('has the tone of the card in the reason of a task', async () => {
    await open([
      taskItem('Export', { evidence: { shown: 1, not_checked: 2 } as Task['evidence'] }), taskItem('Import', { landing: { accepted_at: minutesAgo(9), stop: { problem: 'conflict', text: 'a.go' } } as Task['landing'] }), taskItem('Dark mode'),
    ]);
    const tones = rows().map((li) => /inbox-row__why--(\w+)/.exec(li.innerHTML)?.[1]);
    expect(texts().map((t) => t.split(' | ')[0])).toEqual(['Export 2 not checked', expect.stringMatching(/^Import .*[Cc]onflict/), 'Dark mode Ready to review']);
    expect(tones).toEqual(['warn', 'err', 'neutral']);
  });

  test('has a task of the open workspace as it is now, before the Inbox has heard of it', async () => {
    await open([taskItem('Dark mode')]);
    useTaskStore().put(aTask({ id: 'dark', title: 'Dark mode', status: 'failed', session_id: 's1' }));
    await nextTick();
    expect(mark(row('Dark mode'))).toBe('Failed');
    expect(buttons(row('Dark mode'))).toEqual(['Resume']);
  });

  test('names the project where there are several, and the workspace where there are several', async () => {
    const items = [taskItem('Dark mode'), taskItem('Export', {}, { project: { id: 'p1', name: 'Reports' } }), taskItem('Shelves', {}, { workspace: 'two' })];
    await open(items);
    useWorkspacesStore().workspaces = [{ ...aWorkspace('one', ['/srv/app']).workspace, name: 'App' }];
    await settle();
    expect(texts()[0]).toMatch(/^Dark mode Ready to review \| 5m ago/);
    await withProjects();
    twoWorkspaces();
    await settle();
    expect(texts()[0]).toMatch(/General.*App/);
    expect(texts()[1]).toMatch(/Reports.*App/);
    // How many projects another workspace has is not known here.
    expect(texts()[2]).not.toContain('General');
    expect(texts()[2]).toContain('Shop');
  });

  test('tells what somebody has written from what has a state', async () => {
    await open([other('message', 'Dark mode'), other('note', 'Weekly'), other('team', 'Export'), other('paused', 'Merging is paused in tally')]);
    expect(rows().map(mark)).toEqual(['Message', 'Note', 'Team', 'Waiting']);
  });
});

describe('a press on a row', () => {
  test.each([['over the Inbox, which stays below it', 1000, true], ['beside the Inbox, where the row is marked', 1400, false]])('opens a task %s', async (_, width, below) => {
    windowIs(width);
    const { router } = await open([taskItem('Dark mode'), taskItem('Light mode')]);
    await press('Dark mode');
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=dark');
    expect(document.querySelector('.inbox')!.hasAttribute('inert')).toBe(below);
    expect(rows()).toHaveLength(2);
    expect([...document.querySelectorAll('.inbox [aria-current="true"]')].map((el) => el.textContent)).toEqual(['Dark mode']);
    expect(document.querySelector('.open-task, .opening')!.getAttribute('role')).toBe(below ? 'main' : null);
  });

  test('opens the page of anything else', async () => {
    const { router } = await open([other('note', 'Weekly', { path: '/notes/n1' })]);
    await press('Weekly');
    expect(router.currentRoute.value.path).toBe('/notes/n1');
  });

  test('opens the workspace that the thing is in', async () => {
    const answers = twoWorkspaces();
    const { router, sent } = await open([taskItem('Shelves', {}, { workspace: 'two' })], answers);
    await press('Shelves');
    expect(sent('POST /api/workspaces/two/open')).toHaveLength(1);
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=shelves');
  });

  test('says when that workspace cannot be opened', async () => {
    const { router } = await open([taskItem('Shelves', {}, { workspace: 'two' })], { ...twoWorkspaces(), 'POST /api/workspaces/two/open': new Refusal(500, 'The folder is gone.') });
    await press('Shelves');
    expect(alerts()).toEqual([expect.stringContaining('The page was not opened. The folder is gone.')]);
    expect(router.currentRoute.value.fullPath).toBe('/inbox');
  });
});

describe('the usual step', () => {
  test('of a task is that of its card, and takes it out of the list', async () => {
    const { sent } = await open([taskItem('Dark mode')], { 'POST /tasks/dark/done': () => { says = inboxOf(); return DONE; } });
    await press('Merge “Dark mode”');
    expect(sent('POST /tasks/dark/done')).toHaveLength(1);
    expect(wordsOf(document.body)).toContain('Nothing waits for you');
  });

  test('of a task that asks leads to the answer', async () => {
    const { router } = await open([taskItem('Dark mode', { result: 'Should it follow the system?', stop_reason: 'end_turn' })]);
    expect(buttons(row('Dark mode'))).toEqual(['Answer']);
    await press('Answer “Dark mode”');
    expect(router.currentRoute.value.query.task).toBe('dark');
  });

  test('of a task with something open is a look at its changes, over the list', async () => {
    const { router } = await open([taskItem('Export', { evidence: { shown: 1, not_checked: 2 } as Task['evidence'] })]);
    expect(buttons(row('Export'))).toEqual(['Changes']);
    await press('Changes of “Export”');
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=export&tab=changes');
  });

  test('of a failed task is to go on', async () => {
    await open([taskItem('Export', { status: 'failed' }), taskItem('Import', { status: 'failed', session_id: null })]);
    expect([buttons(row('Export')), buttons(row('Import'))]).toEqual([['Resume'], ['Retry']]);
  });

  test('of a message and of hooks is on the page that they open', async () => {
    const { router } = await open([other('message', 'Dark mode', { path: '/board?task=x&tab=overview' }), other('hooks', 'Hooks to allow in tally', { path: '/settings?tab=hooks&repository=/srv/app' })]);
    await press('Allow “Hooks to allow in tally”');
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=hooks&repository=/srv/app');
    await router.push('/inbox');
    await settle();
    expect(buttons(row('Dark mode'))).toEqual(['Reply']);
  });

  test('of a pull request is what it needs', async () => {
    const pull = (title: string, over: Parameters<typeof aPull>[0]) => other('change', title, { repository: TALLY, change: work(title, { task: null, pull: aPull({ title, ...over }), waits: true }), path: `/shipping/review?folder=/srv/app&number=8` });
    const { sent, router } = await open([pull('Quote', { ready: true, merge: 'now' }), pull('Colors', { waits_for_me: true })], { 'POST /shipping/merge': DONE });
    await press('Merge', row('Quote'));
    await press('Merge', document.querySelector('[role="alertdialog"], [role="dialog"]')!);
    expect(sent('POST /shipping/merge')).toEqual([{ folder: '/srv/app', number: 8, head: commit(9), way: 'now' }]);
    await press('Review', row('Colors'));
    expect(router.currentRoute.value.path).toBe('/shipping/review');
  });

  test('of a branch that fails is to have it repaired', async () => {
    const { sent } = await open([other('branch', 'main fails in tally', { repository: TALLY })], { 'POST /shipping/repair': { task: { id: 't9', title: 'Repair main' }, works: true } });
    await press('Fix “main fails in tally”');
    expect(sent('POST /shipping/repair')).toEqual([{ folder: '/srv/app' }]);
  });

  test('of a deployment is its approval at the host', async () => {
    await open([other('deployment', 'Deployment to production', { repository: TALLY, deployment: { environment: 'production', commit: commit(1), at: minutesAgo(3), url: 'https://github.example/runs/1', state: 'running', waits: true } })]);
    expect(control('Approve “Deployment to production”').getAttribute('href')).toBe('https://github.example/runs/1');
  });

  test('of a hook that failed after a release is to run it again', async () => {
    const run = { id: 'h1', name: 'deploy.sh', kind: 'command', moment: 'released', of: 'x', folder: '/srv/app', trees: {}, started: minutesAgo(9), outcome: 'failed' } as const;
    const { sent } = await open([other('hook', 'v0.8.0 of tally', { hook: run, repository: TALLY })], { 'POST /shipping/hooks/{run}/again': () => { says = inboxOf(); return DONE; } });
    await press('Retry “v0.8.0 of tally”');
    expect(sent('POST /shipping/hooks/h1/again')).toHaveLength(1);
    expect(rows()).toHaveLength(0);
  });

  test('of an error is a task for it, which the person reads first', async () => {
    const error = {
      source: 's1', since: null, tasks: [], likely: false, repair: null, aside: false, waits: true,
      fault: { id: '71', title: 'TypeError: total is undefined', at: [], count: 12, people: 5, first: minutesAgo(180), last: minutesAgo(4), release: '', url: '' },
    };
    await open([other('error', 'TypeError: total is undefined', { error })], { 'GET /production/sources/{source}/errors/{error}': () => later<Said<'GET /production/sources/{source}/errors/{error}'>>().answer });
    await press('Fix “TypeError: total is undefined”');
    expect(wordsOf(document.querySelector('[role="dialog"]')!)).toContain('Fix error');
  });

  describe('of an issue or an error that is no task yet', () => {
    const proposal = { title: 'Open the page without entries', text: 'The page reads `week` before it is there.', done: ['The page opens', 'A test covers it'], like: null, same: false };
    const issue = (over: Partial<InboxItem['event'] & object> = {}, rest: Partial<InboxItem> = {}) => other('issue', 'Empty week', {
      why: 'GitHub issue #52', path: '/inbox', event: { id: 'issue github acme/app 52', source: 'github', url: 'https://github.example/acme/app/issues/52', proposal, ...over }, ...rest,
    });

    test('is to create the task that an agent has written, which stands below it', async () => {
      const { sent, router } = await open([issue()], { 'POST /inbox-events/task': () => { says = inboxOf(); return aTask({ id: 't9' }); } });
      const li = row('Empty week');
      expect(li.querySelector('.list-row__name')!.getAttribute('href')).toBe('https://github.example/acme/app/issues/52');
      expect(textsIn(li.querySelector('[aria-label="Proposed task"]')!)).toBe('Open the page without entries The page reads week before it is there. The page opens A test covers it');
      expect(buttons(li)).toEqual(['Create task', 'Ignore']);
      await press('Create task for “Empty week”');
      expect(sent('POST /inbox-events/task')).toEqual([{ id: 'issue github acme/app 52' }]);
      expect(rows()).toHaveLength(0);
      useTaskStore().put(aTask({ id: 't9' }));
      await press('Open');
      expect(router.currentRoute.value.fullPath).toBe('/inbox?task=t9'); // over the list
    });

    test('is to ignore it otherwise', async () => {
      const { sent } = await open([issue()], { 'POST /inbox-events/ignore': () => { says = inboxOf(); return null; } });
      await press('Ignore “Empty week”');
      expect(sent('POST /inbox-events/ignore')).toEqual([{ id: 'issue github acme/app 52' }]);
      expect(rows()).toHaveLength(0);
    });

    test('is there without a task from an agent too, and for an error in place of the form', async () => {
      await open([issue({ proposal: null }), other('error', 'TypeError', { event: { id: 'error  s1 71', source: 'errors', url: '', proposal } })]);
      expect(document.querySelectorAll('[aria-label="Proposed task"]')).toHaveLength(1);
      expect(rows().map(buttons)).toEqual([['Create task', 'Ignore'], ['Create task', 'Ignore']]);
      expect(row('TypeError').querySelector('.list-row__name')!.getAttribute('href')).toBe('/shipping');
    });

    test('is for the workspace that it is in, which need not be open', async () => {
      const { calls } = await open([issue({}, { workspace: 'two' })], { ...twoWorkspaces(), 'POST /api/o/local/w/two/inbox-events/task': () => aTask({ id: 't9' }) });
      await press('Create task for “Empty week”');
      expect(calls.map((c) => c.call)).toContain('POST /api/o/local/w/two/inbox-events/task');
      expect(useWorkspacesStore().activeId).toBe('one');
    });

    test('names a task with the same subject, and leads to it', async () => {
      const like = { id: 'dark', title: 'Dark mode', project: '' };
      const { router } = await open([issue({ proposal: { ...proposal, like, same: true } }), issue({ id: 'x', proposal: { ...proposal, like } }, { title: 'Other' })]);
      const said = rows().map((li) => textsIn(li.querySelector('.inbox-task__like')!));
      expect(said).toEqual(['Same as an existing task: Dark mode', 'Related task: Dark mode']);
      useTaskStore().put(aTask({ id: 'dark' }));
      await press('Dark mode', row('Empty week'));
      expect(router.currentRoute.value.fullPath).toMatch(/task=dark/);
    });

    test('stays when it is no longer there, and says so', async () => {
      await open([issue()], { 'POST /inbox-events/task': new Refusal(404, 'This is no longer in the Inbox.') });
      await press('Create task for “Empty week”');
      expect(alerts()).toEqual([expect.stringContaining('The task was not created. This is no longer in the Inbox.')]);
      expect(rows()).toHaveLength(1);
    });

    test('has all of it on a phone', async () => {
      windowIs(390);
      await open([issue()]);
      expect(wordsOf(rows()[0])).toMatch(/Empty week.*GitHub issue #52.*Open the page without entries.*Create task.*Ignore/);
    });
  });

  test('is not there where the page of the thing has none', async () => {
    await open([other('release', 'v0.8.0 of tally was not released', { repository: TALLY }), other('note', 'Weekly'), other('paused', 'Merging is paused in tally', { repository: TALLY })]);
    expect(document.querySelectorAll('[aria-label="Inbox"] .btn')).toHaveLength(0);
  });

  test('of another workspace is there when it does not depend on how that is set up', async () => {
    const answers = twoWorkspaces();
    await open([
      taskItem('Shelves', {}, { workspace: 'two' }), taskItem('Colors', { result: 'Which red?', stop_reason: 'end_turn' }, { workspace: 'two' }), other('branch', 'main fails in shop', { workspace: 'two', repository: TALLY }),
    ], answers);
    expect(rows().map(buttons)).toEqual([[], ['Answer'], []]);
  });
});

describe('on a phone', () => {
  beforeEach(() => windowIs(390));

  test('an entry is a card: where and since when, its name, why, and all that can be done at once', async () => {
    await withProjects();
    await open([
      taskItem('Dark mode', {}, { at: minutesAgo(5) }), taskItem('Export', { result: 'Which weeks?', stop_reason: 'end_turn' }, { at: minutesAgo(130), project: { id: 'p1', name: 'Reports' } }),
      other('branch', 'main fails in tally', { why: 'Since “Round the total”', at: minutesAgo(190), repository: TALLY }),
    ]);
    expect(rows().map(textsIn)).toEqual([
      'G General 5m Waiting Dark mode Ready to review Merge Changes', 'R Reports 2h Waiting Export Which weeks? Answer', 'Failed main fails in tally 3h Since “Round the total” Fix',
    ]);
  });

  test('of a task that asks and has changed nothing is the answer or its end', async () => {
    const { sent } = await open([taskItem('Greeting', { result: 'Hello!\n\nWhat would you like to work on?', stop_reason: 'end_turn', unchanged: true })], { 'POST /tasks/greeting/done': () => { says = inboxOf(); return DONE; } });
    expect(buttons(rows()[0])).toEqual(['Answer', 'Done']);
    await press('Done “Greeting”');
    expect(sent('POST /tasks/greeting/done')).toHaveLength(1);
  });

  test('a press on the card opens the task over the Inbox', async () => {
    const { router } = await open([taskItem('Dark mode')]);
    await press('Dark mode');
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=dark');
    expect(rows()).toHaveLength(1);
  });

  test('a press on the card of another workspace opens that first', async () => {
    const answers = twoWorkspaces();
    const { router, sent } = await open([taskItem('Shelves', {}, { workspace: 'two' })], answers);
    expect(textsIn(rows()[0])).toMatch(/^Shop .* Shelves/);
    await press('Shelves');
    expect(sent('POST /api/workspaces/two/open')).toHaveLength(1);
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=shelves');
  });

  test('its buttons do what they are called', async () => {
    const { router, sent } = await open([taskItem('Dark mode'), taskItem('Export')], { 'POST /tasks/dark/done': () => { says = inboxOf(taskItem('Export')); return DONE; } });
    await press('Merge “Dark mode”');
    expect(sent('POST /tasks/dark/done')).toHaveLength(1);
    expect(rows()).toHaveLength(1);
    await press('Changes of “Export”');
    expect(router.currentRoute.value.fullPath).toBe('/inbox?task=export&tab=changes');
  });
});

describe('what the person was told', () => {
  const told = () => [...document.querySelectorAll<HTMLElement>('[aria-label="Notifications"] li')].map(textsIn);
  const notice = (id: string, over: Partial<Notice> = {}): Notice => ({ id, title: id, at: minutesAgo(5), ...over });

  test('is below what waits, without what still does, and opens its page in its workspace', async () => {
    const answers = twoWorkspaces();
    let notices = [
      notice('Dark mode', { path: '/board?task=dark', workspace: 'one' }),
      notice('Review for shop', { text: 'Brief failed', path: '/schedule?event=e1', workspace: 'two', at: minutesAgo(90) }),
      notice('Good morning'),
    ];
    const { router, sent } = await open([taskItem('Dark mode')], { ...answers, 'GET /api/notices': () => ({ notices }) });
    expect(told()).toEqual(['Review for shop Brief failed Shop 1h ago', 'Good morning 5m ago']);
    notices = [notice('Backup failed'), ...notices];
    useToldStore().tell();
    await settle();
    expect(told()).toHaveLength(3);
    await press(/^Review for shop/);
    expect(sent('POST /api/workspaces/two/open')).toHaveLength(1);
    expect(router.currentRoute.value.fullPath).toBe('/schedule?event=e1');
  });

  test('says when it cannot be loaded', async () => {
    await open([], { 'GET /api/notices': new Refusal(500, 'See the server log.') });
    expect(alerts()).toEqual([expect.stringContaining('The notifications could not be loaded. See the server log.')]);
  });
});

describe('what is loaded', () => {
  test('says when nothing waits, and nothing else', async () => {
    await open([]);
    expect(wordsOf(document.querySelector('.inbox')!)).toBe('Nothing waits for you');
  });

  test('is not called empty before it is here, or when it cannot be loaded', async () => {
    const { answer, give } = later<Inbox | Refusal>();
    await open(answer);
    expect(wordsOf(document.body)).not.toContain('Nothing waits');
    give(new Refusal(500, 'The disk is full.'));
    await settle();
    expect(alerts()).toEqual([expect.stringContaining('The Inbox could not be loaded. The disk is full.')]);
    expect(wordsOf(document.body)).not.toContain('Nothing waits');
    says = inboxOf(other('note', 'Weekly'));
    await press('Retry');
    expect(texts()).toHaveLength(1);
  });

  test('is asked for again when the page is opened later', async () => {
    const { router, calls } = await open([anItem('a')]);
    const asked = () => calls.filter((c) => c.call === 'GET /api/inbox').length;
    await router.push('/notes');
    await settle();
    const before = asked();
    says = inboxOf();
    await router.push('/inbox');
    await settle();
    expect(asked()).toBe(before + 1);
    expect(wordsOf(document.querySelector('.inbox')!)).toBe('Nothing waits for you');
  });

  test('stays while it cannot be loaded again', async () => {
    await open([taskItem('Dark mode')], { 'POST /tasks/dark/done': () => { says = new Refusal(500, 'The disk is full.'); return DONE; } });
    await press('Merge “Dark mode”');
    expect(alerts()).toEqual([expect.stringContaining('The disk is full.')]);
    expect(rows()).toHaveLength(1);
  });

  test('names a workspace that could not be read, also when nothing else waits', async () => {
    twoWorkspaces();
    await open({ items: [], unread: ['two'] });
    expect(wordsOf(document.querySelector('.inbox')!)).toBe('Items from Shop could not be loaded.');
  });
});
