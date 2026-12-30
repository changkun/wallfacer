import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, ref } from 'vue';
import { alerts, control, key, openWorkspace, press, Refusal, serve, settle, show, stores, switched, wordsOf } from '../../tests/page';
import { aPage, aPull, aRepository, work } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import type { Task } from '../api/types';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import RunningList from '../shell/RunningList.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import { useBoardStore } from './board';
import BoardPage from './BoardPage.vue';
import RoutineCard from './RoutineCard.vue';
import TaskCard from './TaskCard.vue';

const Page = { components: { BoardPage, ConfirmDialog, Toaster }, template: '<BoardPage /><ConfirmDialog /><Toaster />' };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  sessionStorage.clear();
  openWorkspace('one', ['/repo'], { automation: switched('autoimplement') });
});
const board = (tasks: Partial<Task>[], at?: string) => {
  useTaskStore().replace(tasks.map((t) => aTask({ title: `Task ${t.id}`, ...t })));
  return show(Page, { pinia, at });
};
const column = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
const cards = (name: string) => [...column(name).querySelectorAll('[data-task]')].map((el) => el.getAttribute('data-task'));
const controls = (name: string) => [...document.querySelectorAll('button')].filter((b) => (b.getAttribute('aria-label') ?? wordsOf(b)) === name);
const says = () => document.body.textContent!.replace(/\s+/g, ' ');

describe('the board', () => {
  it('waits for the list, and says when it cannot be loaded', async () => {
    serve({});
    await show(Page, { pinia });
    expect(document.querySelector('[role="status"][aria-label="Loading"]')).toBeTruthy();
    expect(document.querySelector('section[aria-label="Backlog"]')).toBeNull();
    useTaskStore().error = 'No connection.';
    await settle();
    expect(alerts().join()).toContain('The tasks could not be loaded. No connection.');
  });

  it('leads from the limit of parallel tasks to where it is changed', async () => {
    serve({});
    openWorkspace('one', ['/repo'], { parallel_limit: 1 });
    const { router } = await board([{ id: 'a', status: 'in_progress' }, { id: 'b', queued_at: '2026-12-25T10:00:00Z' }]);
    expect(column('Backlog').textContent).toContain('Starts next');
    await press('max 1');
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=workspace');
  });

  it('leaves what is on it out of the list Running', async () => {
    serve({});
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress' })]);
    const { router } = await show({ components: { BoardPage, RunningList }, template: '<BoardPage v-if="$route.path === \'/board\'" /><RunningList />' }, { pinia, at: '/notes' });
    const running = () => document.querySelector('[aria-label="Running"]')?.textContent ?? '';
    expect(running()).toContain('Greet');
    await router.push('/board');
    await settle();
    expect(running()).toBe('');
    await router.push('/notes');
    await settle();
    expect(running()).toContain('Greet');
  });

  it('says which tasks are missing because they cannot be read', async () => {
    serve({});
    const missing = () => document.querySelector('section[aria-label="Tasks that cannot be read"]');
    await board([{ id: 'a' }]);
    expect(missing()).toBeNull();
    openWorkspace('one', ['/repo'], { unread_tasks: ['/data/one/7f3'] });
    await settle();
    expect(missing()!.textContent).toContain('1 task cannot be read. See the server log, or restore it from a backup.');
    expect(missing()!.textContent).toContain('/data/one/7f3');
    expect(cards('Backlog')).toEqual(['a']);
    openWorkspace('one', ['/repo'], { unread_tasks: ['/data/one/7f3', '/data/one/8a1'] });
    await settle();
    expect(missing()!.textContent).toContain('2 tasks cannot be read. See the server log, or restore them from a backup.');
    expect([...missing()!.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['/data/one/7f3', '/data/one/8a1']);
  });

  it('asks for the behind counts and the pull requests of all cards at once', async () => {
    const pull = (number: number, over = {}) => aPull({ number, ...over });
    const server = serve({
      'GET /tasks/behind': { behind: { w: 2 } },
      'GET /shipping': aPage({
        repositories: [aRepository(), aRepository({ name: 'web', branch: 'trunk', folder: '/code/web' })],
        coming: [work('w', { pull: pull(7, { ready: true }) }), work('w', { repository: 'web', pull: pull(9, { conflict: true }) })],
      }),
    });
    useBoardStore().change({ cards: 'large' });
    await board([{ id: 'w', status: 'waiting', branch_name: 'task/w' }, { id: 'v', status: 'waiting', branch_name: 'task/v' }]);
    expect(server.calls.map((c) => c.call).filter((c) => /behind|shipping/.test(c)).sort()).toEqual(['GET /shipping', 'GET /tasks/behind']);
    expect(column('Waiting').textContent).toContain('2 commits behind');
    // The one that is farther from its branch is what the task waits for.
    expect(column('Waiting').textContent).toContain('#9 · Conflicts with trunk');
    expect(column('Waiting').textContent).not.toContain('#7');
  });

  it('asks again how far the others are behind when a task is done', async () => {
    let asked = 0;
    serve({ 'GET /tasks/behind': () => ({ behind: { w: ++asked } }) });
    useBoardStore().change({ cards: 'large' });
    await board([{ id: 'w', status: 'waiting' }, { id: 'd', status: 'committing' }]);
    expect(column('Waiting').textContent).toContain('1 commit behind');
    useTaskStore().put(aTask({ id: 'd', status: 'done' }));
    await settle();
    expect(column('Waiting').textContent).toContain('2 commits behind');
  });

  it('counts what the filter shows and offers to clear it when that is nothing', async () => {
    serve({});
    await board([{ id: 'a', tags: ['ui'] }, { id: 'b' }]);
    useBoardStore().filter = '#ui';
    await settle();
    expect(cards('Backlog')).toEqual(['a']);
    expect(column('Backlog').querySelector('header')!.textContent).toContain('1 of 2');
    useBoardStore().filter = 'nowhere';
    await settle();
    expect(says()).toContain('No tasks match “nowhere”.');
    await press('Clear filter');
    expect(cards('Backlog')).toEqual(['a', 'b']);
  });

  it('has the archive and the trash right below what is finished, and not in the bar', async () => {
    serve({});
    await board([{ id: 'a', status: 'done' }]);
    const follows = (a: Element, b: Element) => !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    expect(follows(column('Done').querySelector('[data-task="a"]')!, control('Archived', column('Done')))).toBe(true);
    await press('Trash', column('Done'));
    expect(useUiStore().showTrash).toBe(true);
    useUiStore().showTrash = false;
    await settle();
    expect(controls('Trash')).toHaveLength(1);
  });

  it('has them below all where no column is that of the finished tasks', async () => {
    serve({});
    await board([{ id: 'a', status: 'done', tags: ['ui'] }, { id: 'b', tags: ['cli'] }]);
    for (const view of [{ group: 'tag' }, { group: 'status', rows: 'tag' }, { group: 'status', rows: 'none', finished: 'none' }, { layout: 'list', finished: 'all' }] as const) {
      useBoardStore().change(view);
      await settle();
      expect([controls('Archived').length, controls('Trash').length], JSON.stringify(view)).toEqual([1, 1]);
    }
  });

  it('archives what is shown of the finished tasks, and can take that back', async () => {
    const server = serve({ 'POST /tasks/archive-done': { archived: ['a'] }, 'POST /tasks/unarchive': { unarchived: ['a'] } });
    await board([{ id: 'a', status: 'done', tags: ['ui'] }, { id: 'b', status: 'done' }]);
    useBoardStore().filter = '#ui';
    await settle();
    await press('Finished tasks');
    await press(/^Archive/, document.querySelector('[role="menu"]')!);
    expect(server.sent('POST /tasks/archive-done')).toEqual([{ ids: ['a'] }]);
    await press('Undo');
    expect(server.sent('POST /tasks/unarchive')).toEqual([{ ids: ['a'] }]);
  });
});

describe('the order of the backlog', () => {
  const link = (id: string) => column('Backlog').querySelector<HTMLElement>(`[data-task="${id}"] [data-card-link]`)!;
  const place = <Id extends string>(id: Id) => `POST /tasks/${id}/move` as const;
  const at = (...ids: string[]) => ids.map((id, position) => ({ id, position, kind: id === 'r' ? 'routine' as const : undefined }));
  const arrow = (name: string) => key(document.activeElement!, name, { altKey: true });

  it('is changed from the menu of a card, for those that are not at the top', async () => {
    const server = serve({ [place('c')]: aTask({ id: 'c', title: 'Task c', position: 0 }), [place('r')]: aTask({ id: 'r', title: 'Task r', kind: 'routine', position: 0 }) });
    await board(at('a', 'b', 'r', 'c'));
    await press('More for “Task a”');
    expect(says()).not.toContain('To top');
    await press('More for “Task a”');
    await press('More for “Task c”');
    await press('To top');
    expect(cards('Backlog')).toEqual(['c', 'a', 'b', 'r']);
    await press('More for “Task r”');
    await press('To top');
    expect(cards('Backlog')).toEqual(['r', 'c', 'a', 'b']);
    expect([server.sent(place('c')), server.sent(place('r'))]).toEqual([[{ after: null }], [{ after: null }]]);
  });

  it('has at its top what was moved there, also before what the filter hides', async () => {
    const server = serve({ [place('c')]: aTask({ id: 'c', title: 'Task c', position: 0 }) });
    await board(at('a', 'b', 'c'));
    useBoardStore().filter = 'Task c';
    await settle();
    expect(cards('Backlog')).toEqual(['c']);
    await press('More for “Task c”');
    await press('To top');
    expect(server.sent(place('c'))).toEqual([{ after: null }]);
    await press('More for “Task c”');
    expect(says()).not.toContain('To top');
    useBoardStore().showAll();
    await settle();
    expect(cards('Backlog')).toEqual(['c', 'a', 'b']);
  });

  it('is changed with Alt and the arrows, and the card keeps the focus', async () => {
    const server = serve({ [place('c')]: () => useTaskStore().find('c')! });
    await board(at('a', 'b', 'c'));
    link('c').focus();
    await arrow('ArrowUp');
    expect(cards('Backlog')).toEqual(['a', 'c', 'b']);
    expect(document.activeElement).toBe(link('c'));
    await arrow('ArrowUp');
    await arrow('ArrowUp');
    expect(cards('Backlog')).toEqual(['c', 'a', 'b']);
    await arrow('ArrowDown');
    expect(cards('Backlog')).toEqual(['a', 'c', 'b']);
    expect(document.activeElement).toBe(link('c'));
    expect(server.sent(place('c'))).toEqual([{ after: 'a' }, { after: null }, { after: 'a' }]);
  });

  it('stays what the server knows when a key is pressed again before it has answered', async () => {
    let answer = () => {};
    const answered = new Promise<void>((resolve) => { answer = resolve; });
    const server = serve({ [place('c')]: async () => { await answered; return useTaskStore().find('c')!; } });
    await board(at('a', 'b', 'c'));
    link('c').focus();
    await arrow('ArrowUp');
    await arrow('ArrowUp');
    expect(cards('Backlog')).toEqual(['a', 'c', 'b']);
    answer();
    await settle();
    await arrow('ArrowUp');
    expect(cards('Backlog')).toEqual(['c', 'a', 'b']);
    expect(server.sent(place('c'))).toEqual([{ after: 'a' }, { after: null }]);
  });

  it('is not theirs to change while it is by the last change', async () => {
    const server = serve({});
    await board(at('a', 'b'));
    useBoardStore().change({ order: 'changed' });
    await settle();
    await press('More for “Task b”');
    expect(says()).not.toContain('To top');
    await press('More for “Task b”');
    link('b').focus();
    await arrow('ArrowUp');
    expect(server.calls.filter((c) => c.call.endsWith('/move'))).toEqual([]);
  });
});

describe('a card of a board with many', () => {
  /** How often the cards have been drawn since this was asked last. */
  function counted() {
    const drawn = [TaskCard, RoutineCard].map((c) => vi.spyOn(c as unknown as { render: () => unknown }, 'render'));
    return () => drawn.reduce((n, { mock }) => n + mock.calls.splice(0).length, 0);
  }
  const old = { created_at: '2026-12-01T10:00:00Z', updated_at: '2026-12-01T10:00:00Z' };
  beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'], now: Date.parse('2026-12-25T10:00:00Z') }));
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('is drawn again only when it says something else', async () => {
    serve({ 'GET /shipping': aPage({ repositories: [aRepository()], coming: [work('w', { pull: aPull({ number: 7 }) })] }) });
    const drawn = counted();
    await board([
      { id: 'd', status: 'done', commit_hashes: { '/repo': 'a1' }, ...old }, { id: 'back', takes_back: 'd', ...old }, { id: 'w', status: 'waiting', ...old },
      { id: 'b', depends_on: ['w'], ...old }, { id: 'new', created_at: '2026-12-25T09:59:30Z' },
      { id: 'run', status: 'in_progress', ...old, started_at: '2026-12-25T09:58:30Z' },
      { id: 'r', kind: 'routine', routine_enabled: true, routine_next_run: '2026-12-25T12:00:45Z', ...old },
    ]);
    expect(column('Done').textContent).toContain('Reverting');
    expect(column('Waiting').textContent).toContain('#7');
    drawn();
    vi.advanceTimersByTime(1000);
    await settle();
    expect(drawn()).toBe(0);

    useTaskStore().put(aTask({ id: 'new', title: 'Renamed', created_at: '2026-12-25T09:59:30Z' }));
    await settle();
    expect(cards('Backlog')).toContain('new');
    expect(drawn()).toBe(1);

    const live = () => column('In progress').querySelector('.task-card__live')!.textContent;
    expect(live()).toBe('Running · 1m');
    vi.advanceTimersByTime(30_000);
    await settle();
    expect(live()).toBe('Running · 2m');
    expect(drawn(), 'once in a minute').toBe(1);
  });

  it('does not go through all tasks for itself', async () => {
    serve({});
    let asked = 0;
    const many = Array.from({ length: 40 }, (_, i) => ({ id: `d${i}`, status: 'done' as const, commit_hashes: { '/repo': 'a1' }, get takes_back() { asked++; return undefined; } }));
    useTaskStore().replace(many.map((t) => Object.defineProperties(aTask(), Object.getOwnPropertyDescriptors(t)) as Task));
    await show(Page, { pinia });
    expect(cards('Done')).toHaveLength(many.length);
    expect(asked).toBeLessThan(5 * many.length);
  });
});

describe('the dialogs of the board', () => {
  it('do not come back with it after the person has gone to another page', async () => {
    serve({});
    const ui = useUiStore();
    const shown = ref(true);
    useTaskStore().replace([aTask({ id: 'a' })]);
    await show({ render: () => (shown.value ? h(BoardPage) : null) }, { pinia });
    [ui.newTask, ui.showTrash] = [true, true];
    await settle();
    shown.value = false;
    await settle();
    expect([ui.newTask, ui.showTrash]).toEqual([false, false]);
  });
});

describe('a workspace without a task', () => {
  const columns = () => [...document.querySelectorAll('section[data-board-column]')].map((s) => s.getAttribute('aria-label'));

  it('has its columns, and the button for the first task in the backlog', async () => {
    serve({});
    await board([]);
    expect(columns()).toEqual(['Backlog', 'In progress', 'Waiting', 'Done']);
    expect(says()).not.toContain('No tasks yet');
    await press('New task', column('Backlog'));
    expect(useUiStore().newTask).toBe(true);
  });

  it('has one place for the first task in a list, and no heads over nothing', async () => {
    serve({});
    useBoardStore().change({ layout: 'list' });
    await board([]);
    expect(says()).toContain('No tasks yet');
    await press('New task');
    expect(useUiStore().newTask).toBe(true);
  });
});

describe('the open task', () => {
  const open = () => document.querySelector('main.open-task')?.textContent ?? '';

  it('is the one in the address, and follows the server', async () => {
    serve({});
    const { router } = await board([{ id: 'a', prompt: 'Greet' }], '/board?task=a');
    expect(open()).toContain('Task a');
    useTaskStore().put(aTask({ id: 'a', title: 'Renamed' }));
    await settle();
    expect(open()).toContain('Renamed');
    useTaskStore().remove('a');
    await settle();
    expect(open()).toBe('');
    expect(router.currentRoute.value.query.task).toBeUndefined();
    expect(document.querySelector('[role="alertdialog"], [role="dialog"]')).toBeNull();
  });

  it('may be an archived one', async () => {
    serve({ 'GET /tasks/z': aTask({ id: 'z', title: 'Long ago', status: 'done', archived: true }) });
    await board([{ id: 'a' }], '/board?task=z');
    expect(open()).toContain('Long ago');
  });

  it('says that there is none with that address', async () => {
    serve({ 'GET /tasks/x': new Refusal(404, 'Not found.', 'task_not_found') });
    const { router } = await board([{ id: 'a' }], '/board?task=x');
    expect(says()).toContain('This task is not in this workspace.');
    expect(router.currentRoute.value.query.task).toBeUndefined();
  });

  it('says why it cannot be loaded', async () => {
    serve({ 'GET /tasks/x': new Refusal(500, 'The disk is full.') });
    await board([{ id: 'a' }], '/board?task=x');
    expect(says()).toContain('The disk is full.');
  });
});
