// A board that the team shares, in a workspace on this computer.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { BoardTask, SharedBoardView, Task, TeamBoardState } from '../api/types';
import { aBoardTask, aDetail, aView, hoursAgo } from '../../tests/board';
import { settingsWith } from '../../tests/models';
import { anOrganization, atLatere, chess, joined } from '../../tests/organizations';
import { aFile, aKept, drop as dropFiles, keeping, listed } from '../../tests/files';
import { alerts, aWorkspace, control, FakeStream, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, together, wordsOf, type Answers, type Said } from '../../tests/page';
import { SEARCH, withProjects } from '../../tests/projects';
import { openPage, pagesOf, Settings } from '../../tests/settings';
import { aTask, historyOf } from '../../tests/task';
import BoardPage from '../board/BoardPage.vue';
import { useBoardStore } from '../board/board';
import WorkspaceMenu from '../shell/WorkspaceMenu.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import { useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import TaskDialogs from '../task/TaskDialogs.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import { keepFocus } from '../ui/keptFocus';
import Toaster from '../ui/Toaster.vue';
import OpenBoardDialog from './OpenBoardDialog.vue';

const Page = {
  components: { BoardPage, TaskDialogs, ConfirmDialog, Toaster, WorkspaceMenu, OpenBoardDialog },
  setup() { useLiveTasks(); },
  template: '<WorkspaceMenu :collapsed="false" /><BoardPage /><TaskDialogs /><OpenBoardDialog /><ConfirmDialog /><Toaster />',
};

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  sessionStorage.clear();
  openWorkspace('one', ['/srv/app']);
  useWorkspacesStore().workspaces = [aWorkspace('one', ['/srv/app']).workspace];
  useConfigStore().server = settingsWith();
});

/** A task of the workspace that is on the board of the team, under its own ID there. */
const linked = (id: string, more: Partial<Task> = {}, shared: Partial<NonNullable<Task['shared']>> = {}): Task =>
  aTask({ id, title: id, ...more, shared: { board: 'app', id: `t-${id}`, version: 1, sum: '', ...shared } });
const stream = () => FakeStream.all.filter((s) => s.url.startsWith('/tasks/stream')).at(-1)!;
async function says(view: SharedBoardView | null, state: TeamBoardState = 'here') {
  stream().send('team', view && { state, view });
  await settle();
}
/** What an open task asks for. */
const about = together({
  'GET /tasks/{id}/events': historyOf([]), 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/commits': [], 'GET /tasks/{id}/diff': { diff: '', behind_counts: {} },
  'GET /tasks/{id}/oversight': { status: 'pending' }, 'GET /tasks/{id}/pr': { repositories: [], offered: false },
  'GET /tasks/{id}/shipping': { ways: [] },
});
async function open<Call extends string>(tasks: Task[], view: SharedBoardView | null, answers?: Answers<Call>, at = '/board', shown: object = Page) {
  const server = serve({ 'GET /api/team/boards': { boards: [] }, 'GET /api/organizations': joined() }, answers);
  useTaskStore().replace(tasks);
  const page = await show(shown, { pinia, at });
  stream().begin();
  stream().send('snapshot', tasks);
  await says(view);
  return { server, ...page };
}

const column = (name: string) => document.querySelector(`section[aria-label="${name}"]`)!;
const titles = (name: string) => [...column(name).querySelectorAll('[data-card-link]')].map(wordsOf);
const card = (title: string) => [...document.querySelectorAll('article')].find((a) => wordsOf(a.querySelector('[data-card-link]')!) === title)!;
const says_ = () => document.body.textContent!.replace(/\s+/g, ' ');
/** The page of a task on this computer. */
const page = () => document.querySelector('.open-task')!;
const dialog = () => document.querySelector('[role="alertdialog"]') ?? [...document.querySelectorAll('[role="dialog"]')].at(-1)!;
const pick = (name: string | RegExp) => press(name, document.querySelector('[role="listbox"], [role="menu"]')!);
async function more(name: string) {
  await press('More actions');
  await pick(name);
}
async function choose(name: string, option: string | RegExp) {
  [...document.querySelectorAll<HTMLElement>(`[role="combobox"][aria-label="${name}"]`)].at(-1)!.click();
  await settle();
  await pick(option);
}
/** Lets go of a card in a column, as the drag of the page does, at a place among those that are shown there. */
async function drop(title: string, into: string, at = 0) {
  const from = useBoardStore().columns;
  const all = Object.values(from).flatMap((c) => c.shown);
  const element = all.find((c) => (c.task ?? c.team)?.title === title)!;
  const list = column(into).querySelector('.board-cards') as unknown as { __vueParentComponent: { emit: (name: string, value: unknown) => void } };
  list.__vueParentComponent.emit('change', into === 'Backlog' ? { moved: { element, oldIndex: from.backlog.shown.indexOf(element), newIndex: at } } : { added: { element, newIndex: at } });
  await settle();
}

describe('the board', () => {
  it('has the tasks of the workspace and those of the others, each once', async () => {
    await open([linked('mine', { status: 'in_progress' }), linked('ours', { position: 0 }), aTask({ id: 'alone', title: 'alone', position: 0, created_at: hoursAgo(1) })], aView([
      aBoardTask('mine', { id: 't-mine', owner: 'ada', carried: 'here', status: 'in_progress' }), aBoardTask('ours', { id: 't-ours', owner: 'ada', carried: 'here', position: 3 }),
      aBoardTask('free', { position: 2 }), aBoardTask('hers', { owner: 'chen', status: 'in_progress' }), aBoardTask('put away', { owner: 'ada', carried: 'here', status: 'done' }),
    ]));
    // The place of a task is that on the board of the team.
    expect(titles('Backlog')).toEqual(['free', 'ours', 'alone']);
    expect(titles('In progress')).toEqual(['mine', 'hers']);
    expect(titles('Done')).toEqual([]);
    expect(wordsOf(card('ours'))).toContain('from Bo');
    expect(wordsOf(card('ours'))).not.toContain('Only on this computer');
    expect(wordsOf(card('alone'))).toContain('Only on this computer');
    await choose('Assignee', 'You');
    expect(titles('In progress')).toEqual(['mine']);
    await choose('Assignee', 'Chen');
    expect([titles('Backlog'), titles('In progress')]).toEqual([[], ['hers']]);
  });

  it('has the tasks of the others in their projects', async () => {
    await open([linked('mine', { project: 'p1' }), aTask({ id: 'left over', title: 'left over', project: 'p2' })], aView([
      aBoardTask('mine', { id: 't-mine', owner: 'ada', carried: 'here', project: 'p1' }), aBoardTask('report', { project: 'p1' }), aBoardTask('free'),
      aBoardTask('begun', { project: 'p2', owner: 'bo', status: 'in_progress' }), aBoardTask('over', { project: 'p2', owner: 'bo', status: 'done' }),
    ]));
    // Somebody has closed one while others still worked on it.
    await withProjects({ ...SEARCH, closed: hoursAgo(1) });
    expect(titles('Backlog').toSorted()).toEqual(['free', 'left over', 'mine', 'report']);
    expect([titles('In progress'), titles('Done')]).toEqual([['begun'], []]);
    expect(wordsOf(card('report'))).toContain('Reports');
    useProjectsStore().show('p1');
    await settle();
    expect(titles('Backlog').toSorted()).toEqual(['mine', 'report']);
    expect([titles('In progress'), wordsOf(card('report'))]).toEqual([[], expect.not.stringContaining('Reports')]);
  });

  it('is that of the workspace alone when nobody shares it', async () => {
    await open([aTask({ id: 'a', title: 'a', created_at: hoursAgo(1) })], null);
    expect(titles('Backlog')).toEqual(['a']);
    expect(document.querySelector('[aria-label="Assignee"]')).toBeNull();
    expect(wordsOf(card('a'))).not.toContain('Only on this computer');
  });

  it('changes the order for everybody, and has what is only here behind it', async () => {
    const moved = vi.fn(() => null);
    const { server } = await open([
      linked('ours', { position: 1 }), aTask({ id: 'alone', title: 'alone', position: 0 }), aTask({ id: 'also', title: 'also', position: 1, created_at: hoursAgo(-1) }),
    ], aView([
      aBoardTask('ours', { id: 't-ours', owner: 'ada', carried: 'here', position: 1 }), aBoardTask('free', { position: 2 }), aBoardTask('last', { position: 4 }),
    ]), { 'POST /team/tasks/last/move': moved, 'POST /team/tasks/t-ours/move': moved, 'POST /tasks/also/move': aTask({ id: 'also', title: 'also', position: 0 }) });
    expect(titles('Backlog')).toEqual(['ours', 'free', 'last', 'alone', 'also']);
    await drop('last', 'Backlog', 1);
    expect(moved).toHaveBeenLastCalledWith({ after: 't-ours' }, expect.anything());
    expect(titles('Backlog')).toEqual(['ours', 'last', 'free', 'alone', 'also']);
    await drop('ours', 'Backlog', 3);
    // The one before it is only here, and the server of the team does not know it.
    expect(moved).toHaveBeenLastCalledWith({ after: 'free' }, expect.anything());
    await drop('last', 'Backlog', 0);
    expect(moved).toHaveBeenLastCalledWith({ after: '' }, expect.anything());
    // Those that are only here have an order of their own.
    await drop('also', 'Backlog', 1);
    expect(server.sent('POST /tasks/also/move')).toEqual([{ after: null }]);
    expect(moved).toHaveBeenCalledTimes(3);
  });

  it('takes the keys for the order too, for what is only here among itself', async () => {
    const moved = vi.fn(() => null);
    const { server } = await open([aTask({ id: 'alone', title: 'alone', position: 0 })], aView([aBoardTask('a', { position: 1 }), aBoardTask('b', { position: 2 })]), { 'POST /team/tasks/b/move': moved });
    const up = async (title: string) => {
      const link = card(title).querySelector<HTMLElement>('[data-card-link]')!;
      link.focus();
      await key(link, 'ArrowUp', { altKey: true });
    };
    await up('b');
    await up('alone');
    expect(titles('Backlog')).toEqual(['b', 'a', 'alone']);
    expect(moved.mock.calls).toEqual([[{ after: '' }, expect.anything()]]);
    expect(server.calls.filter((c) => c.call === 'POST /tasks/alone/move')).toEqual([]);
  });

  it('puts a card back that the server of the team did not move', async () => {
    await open([], aView([aBoardTask('a', { position: 1 }), aBoardTask('b', { position: 2 })]), { 'POST /team/tasks/b/move': new Refusal(503, 'The team server is not responding.') });
    await drop('b', 'Backlog', 0);
    expect(titles('Backlog')).toEqual(['a', 'b']);
    expect(says_()).toContain('The team server is not responding.');
  });

  it('takes a task that nobody has when it is dropped into In progress, and no other', async () => {
    const { server } = await open([], aView([aBoardTask('free'), aBoardTask('his', { owner: 'bo' })]), { 'POST /team/tasks/free/owner': {}, 'POST /team/tasks/his/owner': {} });
    await drop('free', 'In progress');
    await drop('his', 'In progress');
    expect(server.calls.filter((c) => c.call.endsWith('/owner')).map((c) => [c.call, c.body])).toEqual([['POST /team/tasks/free/owner', { do: 'take' }]]);
  });

  it('says why the board of the team is not up to date, or not there', async () => {
    const { server } = await open([aTask({ id: 'a', title: 'a' })], aView([aBoardTask('free')]), { 'POST /team/leave': aWorkspace('one', ['/srv/app']).workspace, 'GET /': aWorkspace('one', ['/srv/app']) });
    await says(aView([], { whole: false }), 'away');
    expect(says_()).toContain('The team server is not responding.');
    expect(titles('Backlog')).toContain('free');
    await says(aView([]), 'gone');
    expect(says_()).toContain('The board App is no longer available.');
    expect(titles('Backlog')).toEqual(['a']);
    await press('Leave board');
    expect(server.sent('POST /team/leave')).toHaveLength(1);
  });
});

describe('a task of the others', () => {
  it('opens over the board, and is the one of this computer as soon as it is here', async () => {
    const free = aBoardTask('free');
    const { server, router } = await open([], aView([free]), { 'GET /team/tasks/free': aDetail(free), 'POST /team/tasks/free/owner': {}, ...about });
    await press('free');
    expect(router.currentRoute.value.query).toEqual({ team: 'free' });
    expect(wordsOf(dialog())).toContain('Do free');
    await press('Take', dialog());
    expect(server.sent('POST /team/tasks/free/owner')).toEqual([{ do: 'take' }]);
    await says(aView([{ ...free, owner: 'ada', version: 2 }], { whole: false, revision: 2 }));
    expect(wordsOf(card('free'))).toContain('Syncing to this computer');
    stream().send('task-updated', linked('new', { title: 'free' }, { id: 'free' }));
    await settle();
    expect(router.currentRoute.value.query).toEqual({ task: 'new' });
  });

  it('holds back one that waits for it, by its name', async () => {
    const { router } = await open([linked('next', {}, { needs: ['parser', 'unknown'] })], aView([
      aBoardTask('next', { id: 't-next', owner: 'ada', carried: 'here', needs: ['parser', 'unknown'] }), aBoardTask('parser', { owner: 'bo', status: 'in_progress' }),
    ]), { ...about, 'GET /team/tasks/parser': aDetail(aBoardTask('parser')) });
    expect(wordsOf(card('next'))).toContain('Blocked');
    await press('next');
    await press(/^parser/, dialog());
    expect(router.currentRoute.value.query).toEqual({ team: 'parser' });
  });
});

describe('a task on this computer', () => {
  const both = (over: Partial<Task> = {}, shared: Partial<NonNullable<Task['shared']>> = {}, there: Partial<BoardTask> = {}): [Task[], SharedBoardView] => [
    [linked('mine', over, shared)], aView([aBoardTask('mine', { id: 't-mine', owner: 'ada', carried: 'here', status: over.status, ...there })]),
  ];

  it('says who has changed its text, until the person has read it', async () => {
    const { server } = await open(...both({}, { changed_by: 'bo' }), { ...about, 'POST /tasks/mine/seen': null }, '/board?task=mine');
    expect(wordsOf(card('mine'))).toContain('Edited by Bo');
    expect(wordsOf(page())).toContain('Bo edited this task. Automation is paused until you mark it as read.');
    await press('Mark as read');
    expect(server.sent('POST /tasks/mine/seen')).toHaveLength(1);
  });

  it('is handed to somebody else with its work', async () => {
    const { server } = await open(...both({ status: 'waiting', session_id: 's', worktree_paths: { '/srv/app': '/tmp/w' } }), { ...about, 'POST /team/tasks/t-mine/owner': {} }, '/board?task=mine');
    await more('Assign…');
    expect(wordsOf(dialog())).toContain('its work so far is shared as a branch');
    await choose('Assignee', /^Chen/);
    await press('Assign', dialog());
    expect(server.sent('POST /team/tasks/t-mine/owner')).toEqual([{ do: 'give_back', to: 'chen' }]);
    expect(useUiStore().handOverTaskId).toBeNull();
  });

  it('stays with the person when it could not be handed over', async () => {
    await open(...both(), { ...about, 'POST /team/tasks/t-mine/owner': new Refusal(502, 'The work could not be pushed.') }, '/board?task=mine');
    await more('Assign…');
    expect(wordsOf(dialog())).not.toContain('is shared as a branch');
    await press('Assign', dialog());
    expect(alerts()).toEqual(['The task was not assigned. The work could not be pushed.']);
    expect(useUiStore().handOverTaskId).toBe('mine');
  });

  it('offers nothing but to delete it when somebody else has it now', async () => {
    const { router } = await open(...both({ status: 'waiting', session_id: 's' }, { left: true }, { owner: 'bo', carried: '' }), { ...about, 'GET /team/tasks/t-mine': aDetail(aBoardTask('mine', { id: 't-mine', owner: 'bo' })) }, '/board?task=mine');
    expect(titles('Waiting')).toEqual(['mine', 'mine']);
    expect(wordsOf(card('mine'))).toContain('Taken over by Bo');
    expect([...document.querySelectorAll('[aria-label="Actions"] button')].map(wordsOf)).toEqual(['Delete']);
    expect(wordsOf(page())).toContain('Bo took over this task. Your work stays here until you delete it.');
    await press('Open on the team board');
    expect(router.currentRoute.value.query).toEqual({ team: 't-mine' });
  });

  it('is cancelled for the team when it is deleted, and says so before', async () => {
    const { server } = await open(...both(), { ...about, 'DELETE /tasks/mine': null }, '/board?task=mine');
    await more('Delete');
    expect(wordsOf(dialog())).toContain('Your team sees it as cancelled. Assign it to a teammate instead.');
    expect(server.sent('DELETE /tasks/mine')).toEqual([]);
  });

  it('says which of its files the others do not have, and which it lacks', async () => {
    const files = [aKept('f1', 'plan.txt'), aKept('f2', 'film.mov')];
    await open([linked('mine', { files }, { files: { f1: true, f2: false }, absent: [aKept('f3', 'lost.png', 'image/png')] })], aView([aBoardTask('mine', { id: 't-mine', owner: 'ada', carried: 'here' })]), about, '/board?task=mine');
    const shown = [...document.querySelectorAll('[aria-label="Attachments"] li')];
    expect(shown.map(wordsOf)).toEqual(['plan.txt1 B', 'film.movOnly on this computer', 'lost.pngNot available']);
    expect(shown.map((li) => li.querySelector('a') !== null)).toEqual([true, true, false]);
  });

  it('takes messages to the team, and shows theirs', async () => {
    const remarks = [{ id: 'r1', person: 'bo', name: 'Bo', sent: hoursAgo(1), text: 'Round to cents.' }];
    const { server } = await open(...both({ remarks }), { ...about, 'POST /tasks/mine/remarks': null }, '/board?task=mine');
    expect(wordsOf(page())).toContain('Round to cents.');
    await press('Message the team', page());
    await fill(field('Message to the team', page()), 'I will.');
    await press('Send', page());
    expect(server.sent('POST /tasks/mine/remarks')).toEqual([{ text: 'I will.' }]);
  });
});

describe('a new task', () => {
  it('for somebody else belongs to the project that is shown, or to another one', async () => {
    const { server } = await open([], aView([]), { 'POST /team/tasks': aBoardTask('x') });
    await withProjects(SEARCH);
    useProjectsStore().show('p1');
    useUiStore().newTask = true;
    await settle();
    await choose('Assignee', /^Bo/);
    await fill(field('Description', dialog()), 'Round the totals');
    expect(control('Project', dialog()).textContent).toContain('Reports');
    await choose('Project', 'Search');
    await press('Add', dialog());
    expect(server.sent('POST /team/tasks')).toEqual([expect.objectContaining({ project: 'p2', ask: 'bo' })]);
  });

  it('is for the person, or is written for somebody else', async () => {
    const { server } = await open([], aView([aBoardTask('parser')]), { 'POST /team/tasks': aBoardTask('x'), ...keeping() });
    useUiStore().newTask = true;
    await settle();
    expect(control(/^Add/, dialog())).toBeTruthy();
    await fill(field('Task', dialog()), 'Round the totals');
    await dropFiles(field('Task', dialog()), { files: [aFile('totals.txt')] });
    await choose('Assignee', /^Bo/);
    expect(listed('Files to attach')).toEqual(['totals.txt']);
    expect(textIn(field('Description', dialog()))).toBe('Round the totals');
    // The title does not repeat the text while it is empty.
    expect((field('Title', dialog()) as HTMLInputElement).placeholder).toBe('Title');
    await fill(field('Title', dialog()), 'Rounding');
    await press('Add', dialog());
    expect(server.sent('POST /team/tasks')).toEqual([{
      title: 'Rounding', text: 'Round the totals', criteria: '', project: '', tags: [], needs: [], files: [{ ...aKept('f1', 'totals.txt') }], ask: 'bo',
    }]);
    // The next one begins from nothing.
    useUiStore().newTask = true;
    await settle();
    expect(textIn(field('Task', dialog()))).toBe('');
  });

  it('keeps the focus on Assignee, which stands in another form for somebody else', async () => {
    keepFocus();
    await open([], aView([]));
    useUiStore().newTask = true;
    await settle();
    const assignee = control('Assignee', dialog());
    // The DOM of the tests does not know how a control got the focus.
    vi.spyOn(assignee, 'matches').mockImplementation((what) => what === ':focus-visible' || Element.prototype.matches.call(assignee, what));
    assignee.focus();
    await key(assignee, 'ArrowDown');
    await key(document.activeElement!, 'End');
    await key(document.activeElement!, 'Enter');
    await vi.waitFor(() => expect(document.activeElement).toBe(control('Assignee', dialog())));
    expect(field('Description', dialog())).toBeTruthy();
    expect(assignee.isConnected).toBe(false);
  });
});

describe('the settings of a workspace', () => {
  const Following = { components: { Settings }, setup() { useLiveTasks(); }, template: '<Settings />' };
  const ofAcme = { ...aWorkspace('one', ['/srv/app']).workspace, organization: anOrganization().id };
  const settings = async <Call extends string>(more: Partial<ReturnType<typeof aWorkspace>['workspace']>, view: SharedBoardView | null, answers?: Answers<Call>) => {
    const list = useWorkspacesStore();
    list.workspaces = [{ ...ofAcme, ...more }];
    // The server goes on with what it has answered to the last change, which the list has taken.
    const { server } = await open([], view, together({ 'GET /hooks': { files: [] }, 'GET /': () => ({ ...aWorkspace('one', ['/srv/app']), workspace: list.workspaces[0] }) }, answers), '/settings?tab=team', Following);
    return server;
  };
  const team = () => document.querySelector('section[aria-label="Team"]');
  const board = () => document.querySelector('section[aria-label="Board"]');

  it('share its board with the team, after they have said what that stores', async () => {
    const server = await settings({}, null, { 'POST /team': { ...ofAcme, team_board: 'app' } });
    await press('Share…', team()!);
    expect(wordsOf(dialog())).toContain('are stored on https://team.example.com');
    await press('Share', dialog());
    expect(server.sent('POST /team')).toEqual([{}]);
    expect(control('Leave', board()!)).toBeTruthy();
  });

  it('say to whom it belongs, and give it to somebody else', async () => {
    const two = joined([anOrganization(), chess()]);
    const server = await settings({}, null, { 'GET /api/organizations': two, 'PUT /api/workspaces/one': (body: object) => ({ ...ofAcme, ...body }) });
    await press(/^Owner/, team()!);
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Acme Its rules apply, and its members see comments on specs', 'Chess club Its rules apply, and its members see comments on specs', 'Only you']);
    await pick(/^Chess club/);
    expect(wordsOf(team()!)).toMatch(/Board ?Share…/);
    await press(/^Owner/, team()!);
    await pick('Only you');
    expect(server.sent('PUT /api/workspaces/one')).toEqual([{ organization: chess().id }, { organization: '' }]);
    expect(wordsOf(team()!)).toMatch(/Owner ?Only you/);
    expect(wordsOf(team()!)).not.toContain('Board');
  });

  it('give it to an organization at latere.ai, which shares no board', async () => {
    const [studio, left] = [atLatere(), atLatere({ id: 'latere:o-2', name: 'Old club', member: false })];
    const server = await settings({ organization: '' }, null, {
      'GET /api/organizations': joined([], { latere: [studio, left] }), 'PUT /api/workspaces/one': (body: object) => ({ ...ofAcme, ...body }),
    });
    await press(/^Owner/, team()!);
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Design Studio Organization at latere.ai', 'Only you']);
    await pick(/^Design Studio/);
    expect(server.sent('PUT /api/workspaces/one')).toEqual([{ organization: studio.id }]);
    expect(wordsOf(team()!)).toMatch(/Owner ?Design Studio/);
    expect(wordsOf(team()!)).not.toContain('Board');
  });

  it('keep whose it is while it shows a board of the team', async () => {
    await settings({ team_board: 'app' }, aView([]));
    expect((control(/^Owner/, team()!) as HTMLButtonElement).disabled).toBe(true);
    expect(control(/^Owner/, team()!).closest('[title]')!.getAttribute('title')).toBe('Leave the team board first');
  });

  it('say why it is not shared', async () => {
    await settings({}, null, { 'POST /team': new Refusal(409, 'A folder of this workspace has no address at a host.') });
    await press('Share…', team()!);
    await press('Share', dialog());
    expect(alerts()).toEqual(['The board is not shared. A folder of this workspace has no address at a host.']);
  });

  it('offer nothing of a team without its server, and say when that is not known', async () => {
    await settings({}, null, { 'GET /api/organizations': joined([]) });
    expect(team()).toBeNull();
    expect(pagesOf('app')).not.toContain('Team');
    expect(openPage()).toEqual(['app', 'General']);
    pinia = stores();
    await settings({}, null, { 'GET /api/organizations': new Refusal(500, 'broken') });
    expect(alerts().join()).toContain('The team settings could not be loaded.');
  });

  it('only stop showing it to those who look', async () => {
    const server = await settings({ shown: true }, null, { 'PUT /api/workspaces/one': ofAcme });
    await press('Hide', team()!);
    expect(server.sent('PUT /api/workspaces/one')).toEqual([{ shown: false }]);
    expect(() => control('Hide')).toThrow();
  });

  it('leave the board, or take down one of the person', async () => {
    const alone = ofAcme;
    const server = await settings({ team_board: 'app' }, aView([], { board: { owner: 'ada' } }), { 'POST /team/leave': alone, 'DELETE /team': alone });
    await press('Leave…', board()!);
    expect(wordsOf(dialog())).toContain('Your open tasks stay in this workspace');
    await press('Cancel', dialog());
    expect(server.sent('POST /team/leave')).toEqual([]);
    await press(/^Delete…/, board()!);
    await press('Delete', dialog());
    expect(server.sent('DELETE /team')).toHaveLength(1);
    expect(control('Share…', team()!)).toBeTruthy();
  });
});

describe('the boards of the team', () => {
  const board = (more = {}) => ({ id: 'site', name: 'Site', owner: 'bo', organization: anOrganization().id, repositories: ['git.example.com/acme/site', 'git.example.com/acme/api'], workspace: '', missing: [], ...more });
  const two = aWorkspace('two', ['/srv/site', '/srv/api'], {});
  const answers = { 'POST /api/team/boards/site/open': { ...two.workspace, team_board: 'site' }, 'POST /api/workspaces/two/open': two, 'GET /api/workspaces': { workspaces: [], folder_window: false } };

  it('are opened from the menu of workspaces', async () => {
    const { server } = await open([], null, { ...answers, 'GET /api/team/boards': { boards: [board(), board({ id: 'open', name: 'Open here', workspace: 'one' })] } });
    await press(/^Workspace:/);
    expect(() => control(/^Open here/)).toThrow();
    expect(wordsOf(control(/^Site/))).not.toContain('Acme');
    await press(/^Site/);
    expect(server.sent('POST /api/team/boards/site/open')).toEqual([{ folders: [] }]);
    expect(server.sent('POST /api/workspaces/two/open')).toHaveLength(1);
  });

  it('say of which organization they are, when there are several', async () => {
    const boards = [board(), board({ id: 'club', name: 'Openings', organization: chess().id })];
    await open([], null, { 'GET /api/team/boards': { boards }, 'GET /api/organizations': joined([anOrganization(), chess()]) });
    await press(/^Workspace:/);
    expect(wordsOf(control(/^Site/))).toContain('Acme · acme/site, acme/api');
    expect(wordsOf(control(/^Openings/))).toContain('Chess club · acme/site');
  });

  it('are offered where the person has no task of their own', async () => {
    const complete = board({ repositories: ['git.example.com/acme/app'] });
    const { server } = await open([], null, { ...answers, 'GET /api/team/boards': { boards: [complete, board({ id: 'other', name: 'Other', missing: ['git.example.com/acme/other'] })] } });
    expect(says_()).toContain('Acme shares the board Site for acme/app.');
    expect(says_()).not.toContain('Other');
    await press('Open Site');
    expect(server.sent('POST /api/workspaces/two/open')).toHaveLength(1);
  });

  it('ask for the folders that are missing, one after the other', async () => {
    const refused = new Refusal(422, 'This folder is of another repository.');
    let answer: Said<'POST /api/team/boards/{board}/open'> = refused;
    const { server } = await open([], null, { ...answers, 'GET /api/team/boards': { boards: [board({ missing: ['git.example.com/acme/site', 'git.example.com/acme/api'] })] }, 'POST /api/team/boards/site/open': () => answer });
    await press(/^Workspace:/);
    expect(wordsOf(control(/^Site/))).toContain('No folders');
    await press(/^Site/);
    expect(wordsOf(dialog())).toContain('acme/site acme/api');
    const path = () => dialog().querySelector<HTMLInputElement>('input')!;
    await fill(path(), '/srv/site');
    await press('Use', dialog());
    expect(server.sent('POST /api/team/boards/site/open')).toEqual([]);
    await fill(path(), '/srv/wrong');
    await press('Use', dialog());
    expect(alerts()).toEqual(['The board was not opened. This folder is of another repository.']);
    answer = two.workspace;
    await fill(path(), '/srv/api');
    await press('Use', dialog());
    expect(server.sent('POST /api/team/boards/site/open').at(-1)).toEqual({ folders: ['/srv/site', '/srv/api'] });
    expect(useUiStore().openBoard).toBeNull();
  });
});
