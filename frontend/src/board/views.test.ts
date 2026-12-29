import { beforeEach, describe, expect, it } from 'vitest';
import { settingsWith } from '../../tests/models';
import { control, key, openWorkspace, press, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Project, Task } from '../api/types';
import { GLYPH_COLOR } from '../lib/labels';
import { useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useBoardStore } from './board';
import BoardPage from './BoardPage.vue';
import type { Placed } from './placed';
import type { BoardView } from './view';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  localStorage.clear();
  pinia = stores();
  openWorkspace('one', ['/repo']);
  useConfigStore().server = settingsWith({ model: 'gpt-5' });
});
const PROJECTS = [{ id: '', name: 'General' }, { id: 'web', name: 'Website' }] as Project[];
const TASKS: Partial<Task>[] = [
  { id: 'plan', tags: ['ui', 'priority:high'] }, { id: 'work', status: 'in_progress', project: 'web' }, { id: 'look', status: 'waiting', tags: ['docs'], project: 'web' },
  { id: 'broken', status: 'failed' }, { id: 'over', status: 'done' },
];
async function board(view: Partial<BoardView> = {}, tasks = TASKS) {
  useTaskStore().replace(tasks.map((t, position) => aTask({ title: `Task ${t.id}`, position, ...t })));
  useProjectsStore().tell(PROJECTS);
  useBoardStore().change(view);
  return show(BoardPage, { pinia });
}
const groups = () => [...document.querySelectorAll('section[aria-label]')].filter((s) => s.querySelector('.board-cards')).map((s) => s.getAttribute('aria-label')!);
const group = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
const ids = (within: ParentNode) => [...within.querySelectorAll('[data-task]')].map((el) => el.getAttribute('data-task')!);
const shown = () => Object.fromEntries(groups().map((name) => [name, ids(group(name))]));
const card = (id: string) => document.querySelector<HTMLElement>(`[data-task="${id}"]`)!;
const states = (id: string) => [...card(id).querySelectorAll('.glyph[aria-label]')].map((g) => g.getAttribute('aria-label'));

interface List { attrs: { group: { put: () => boolean } }; props: { modelValue: Placed[] }; emit: (name: string, value: unknown) => void }
const list = (within: ParentNode) => (within.querySelector('.board-cards') as unknown as { __vueParentComponent: List }).__vueParentComponent;
/** Drags a card from one group into another, as far as that lets it. */
async function drag(id: string, from: string, to: string): Promise<boolean> {
  const source = list(group(from));
  const oldIndex = source.props.modelValue.findIndex((c) => c.id === id);
  const element = source.props.modelValue[oldIndex];
  source.emit('start', { oldIndex });
  await settle();
  const allowed = list(group(to)).attrs.group.put();
  if (allowed) list(group(to)).emit('change', { added: { element, newIndex: 0 } });
  source.emit('end', {});
  await settle();
  return allowed;
}

describe('the state of a task', () => {
  it('is on a card or a line only where the head over it does not say it', async () => {
    serve({});
    await board();
    expect(TASKS.map((t) => states(t.id!))).toEqual([[], [], [], ['Failed'], []]);
    useBoardStore().change({ group: 'project' });
    await settle();
    expect(TASKS.map((t) => states(t.id!))).toEqual([['Backlog'], ['In progress'], ['Waiting'], ['Failed'], ['Done']]);
    useBoardStore().change({ layout: 'list' });
    await settle();
    expect(TASKS.map((t) => states(t.id!))).toEqual([['Backlog'], ['In progress'], ['Waiting'], ['Failed'], ['Done']]);
    useBoardStore().change({ group: 'status' });
    await settle();
    expect(TASKS.map((t) => states(t.id!))).toEqual([[], [], [], ['Failed'], []]);
  });
});

describe('the groups', () => {
  it('are those of what the person chooses, and change no task', async () => {
    const server = serve({});
    await board({ group: 'project' });
    expect(shown()).toEqual({ General: ['broken', 'plan', 'over'], Website: ['look', 'work'] });
    // The head says the project, so the cards do not.
    expect(card('look').querySelector('[title="Project Website"]')).toBeNull();
    useBoardStore().change({ group: 'tag' });
    await settle();
    expect(shown()).toEqual({ docs: ['look'], ui: ['plan'], 'No tag': ['broken', 'work', 'over'] });
    expect(card('look').querySelector('[title="Project Website"]')).toBeTruthy();
    useBoardStore().change({ group: 'model' });
    await settle();
    expect(groups()).toEqual(['GPT-5']);
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
  });

  it('are lanes across the columns of the states', async () => {
    serve({});
    await board({ layout: 'lanes', lanes: 'project', group: 'tag' });
    expect(ids(group('Website'))).toEqual(['work', 'look']);
    const cells = [...group('Website').querySelectorAll('[role="group"][data-board-column]')].map((c) => [c.getAttribute('aria-label'), ids(c)]);
    expect(cells).toEqual([['Backlog', []], ['In progress', ['work']], ['Waiting', ['look']], ['Done', []]]);
    await press(/^Website/);
    expect(ids(group('Website'))).toEqual([]);
  });

  it('are the usual ones when the workspace has nothing of what was chosen', async () => {
    serve({});
    await board({ group: 'tag' }, [{ id: 'a' }]);
    expect(groups()).toEqual(['Backlog', 'In progress', 'Waiting', 'Done']);
  });

  it('leave out what is done, or only what was done long ago', async () => {
    serve({});
    const longAgo = new Date(Date.now() - 8 * 24 * 3600_000).toISOString();
    await board({ finished: 'week' }, [...TASKS, { id: 'old', status: 'done', updated_at: longAgo }]);
    expect(ids(group('Done'))).toEqual(['over']);
    useBoardStore().change({ finished: 'none' });
    await settle();
    expect(ids(group('Done'))).toEqual([]);
  });

  it('have no controls of a state when they are no states', async () => {
    serve({});
    openWorkspace('one', ['/repo'], { parallel_limit: 3 });
    await board({ group: 'tag' }, [{ id: 'a', tags: ['done'] }, { id: 'b', tags: ['progress'], status: 'done' }]);
    expect(groups()).toEqual(['done', 'progress']);
    expect(() => control('Finished tasks')).toThrow();
    expect(() => control('max 3')).toThrow();
  });
});

describe('the menu View of the board', () => {
  const panel = () => document.querySelector<HTMLElement>('[role="dialog"][aria-label="View"]')!;
  const tiles = () => [...panel().querySelectorAll<HTMLElement>('[role="radio"]')];
  const tile = (name: string) => tiles().find((t) => wordsOf(t) === name)!;
  async function arrange(name: string) {
    tile(name).click();
    await settle();
  }
  const rows = () => [...panel().querySelectorAll('[role="combobox"], [role="group"]')].map((r) => r.getAttribute('aria-label'));
  const row = (name: string) => panel().querySelector<HTMLElement>(`[role="combobox"][aria-label="${name}"]`)!;
  async function open(name: string) {
    row(name).click();
    await settle();
    return [...document.querySelectorAll<HTMLElement>('[role="listbox"] [role="option"]')];
  }
  async function choose(name: string, option: string) {
    (await open(name)).find((o) => wordsOf(o) === option)!.click();
    await settle();
  }
  const drawn = (name: string) => [...tile(name).querySelectorAll('rect[fill]')].map((r) => r.getAttribute('fill')).sort();

  it('draws each arrangement with the tasks that are shown, and shows it behind the menu at once', async () => {
    serve({});
    await board();
    await press('View');
    expect(tiles().map(wordsOf)).toEqual(['Columns', 'List', 'Lanes']);
    const { todo, run, wait, failed, done } = GLYPH_COLOR;
    for (const name of ['Columns', 'List', 'Lanes']) expect([name, drawn(name)]).toEqual([name, [todo, run, wait, failed, done].sort()]);
    useTaskStore().put(aTask({ id: 'plan', title: 'Task plan', status: 'done' }));
    useBoardStore().filter = 'plan';
    await settle();
    for (const name of ['Columns', 'List', 'Lanes']) expect([name, drawn(name)]).toEqual([name, [done]]);
    useBoardStore().filter = '';
    await arrange('Lanes');
    expect(groups()).toEqual(['General', 'Website']);
    await arrange('List');
    expect([groups(), document.querySelectorAll('.task-card--row').length]).toEqual([['Backlog', 'In progress', 'Waiting', 'Done'], TASKS.length]);
    await arrange('Columns');
    expect(groups()).toEqual(['Backlog', 'In progress', 'Waiting', 'Done']);
  });

  it('has the groups that divide the tasks of this moment, for the lanes others than for the columns', async () => {
    serve({});
    await board();
    await press('View');
    expect((await open('Group')).map(wordsOf)).toEqual(['Status', 'Project', 'Tag']);
    await press('Tag');
    expect(groups()).toEqual(['docs', 'ui', 'No tag']);
    await arrange('Lanes');
    expect((await open('Group')).map(wordsOf)).toEqual(['Project', 'Tag']);
    await press('Project');
    expect(groups()).toEqual(['General', 'Website']);
    // The columns are what they were.
    await arrange('Columns');
    expect(groups()).toEqual(['docs', 'ui', 'No tag']);
    await arrange('List');
    await choose('Group', 'None');
    expect(groups()).toEqual(['Tasks']);
    // One column of everything would be a list.
    await arrange('Columns');
    expect(groups()).toEqual(['Backlog', 'In progress', 'Waiting', 'Done']);
  });

  it('has no lanes where nothing divides the tasks, and the lanes of before are columns then', async () => {
    serve({});
    await board({ layout: 'lanes', lanes: 'tag' }, [{ id: 'a' }, { id: 'b', status: 'waiting' }]);
    expect(groups()).toEqual(['Backlog', 'In progress', 'Waiting', 'Done']);
    await press('View');
    expect([tiles().map(wordsOf), rows()]).toEqual([['Columns', 'List'], ['Order', 'Cards']]);
    expect(tile('Columns').getAttribute('aria-checked')).toBe('true');
  });

  it('has the size of the cards where there are cards: a large one has the text too', async () => {
    serve({});
    await board({}, [{ id: 'a', prompt: 'Greet everyone' }]);
    expect(card('a').textContent).not.toContain('Greet everyone');
    await press('View');
    expect(rows()).toEqual(['Order', 'Cards']);
    await press('Large');
    expect(card('a').textContent).toContain('Greet everyone');
    await arrange('List');
    expect(rows()).toEqual(['Group', 'Order']);
  });
});

describe('the menu of Done', () => {
  const longAgo = new Date(Date.now() - 8 * 24 * 3600_000).toISOString();
  const items = () => [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')];
  const checked = () => items().filter((i) => i.getAttribute('aria-checked') === 'true').map(wordsOf);
  const DONE = [{ id: 'new', status: 'done' }, { id: 'old', status: 'done', updated_at: longAgo }, { id: 'older', status: 'cancelled', updated_at: longAgo }] as Partial<Task>[];

  it.each(['columns', 'list', 'lanes'] as const)('has which finished tasks are shown, and the head has how many are not: %s', async (layout) => {
    serve({});
    await board({ layout }, [...TASKS, ...DONE.map((t) => ({ ...t, project: 'web' }))]);
    await press('Finished tasks');
    expect([items().map(wordsOf), checked()]).toEqual([['All', 'Week', 'None', 'Archive'], ['All']]);
    await press('Week');
    expect(['new', 'old', 'older'].map((id) => !!card(id))).toEqual([true, false, false]);
    expect(control('2 hidden')).toBeTruthy();
    await press('Finished tasks');
    expect(checked()).toEqual(['Week']);
    await press('None');
    expect(card('new')).toBeNull();
    await press('4 hidden');
    expect(['new', 'old', 'older'].map((id) => !!card(id))).toEqual([true, true, true]);
    expect(() => control(/hidden$/)).toThrow();
  });

  it('puts away what is shown, and says so when that is not all', async () => {
    const server = serve({ 'POST /tasks/archive-done': { archived: ['new'] } });
    await board({ finished: 'week' }, DONE);
    await press('Finished tasks');
    await press(/^Archive/, document.querySelector('[role="menu"]')!);
    expect(items()).toEqual([]);
    expect(server.sent('POST /tasks/archive-done')).toEqual([{ ids: ['new'] }]);
    await press('Finished tasks');
    expect(items().at(-1)!.textContent).toContain('Shown tasks only');
    await press('All');
    await press('Finished tasks');
    expect(items().at(-1)!.textContent).not.toContain('Shown');
  });

  it('is there when nothing is left in a list', async () => {
    serve({});
    await board({ layout: 'list', finished: 'none' }, [{ id: 'new', status: 'done' }]);
    expect(groups()).toEqual(['Backlog', 'In progress', 'Done']);
    useBoardStore().change({ group: 'project' });
    await settle();
    expect(document.body.textContent).toContain('No open tasks');
  });
});

describe('a column', () => {
  const COLUMNS = ['Backlog', 'In progress', 'Waiting', 'Done'];
  const isOpen = (name: string) => control(new RegExp(`^${name}`), group(name)).getAttribute('aria-expanded') === 'true';

  it('keeps its width when it becomes empty, and folds only by a press', async () => {
    serve({});
    await board({}, [{ id: 'work', status: 'in_progress' }]);
    expect(COLUMNS.map(isOpen)).toEqual([true, true, true, true]);
    useTaskStore().replace([aTask({ id: 'work', title: 'Task work', status: 'waiting' })]);
    await settle();
    expect(COLUMNS.map(isOpen)).toEqual([true, true, true, true]);

    await press(/^Waiting/, group('Waiting'));
    await press(/^Backlog/, group('Backlog'));
    expect(COLUMNS.map(isOpen)).toEqual([false, true, false, true]);
    expect(ids(group('Waiting'))).toEqual([]);
    expect(control('New task', group('Backlog'))).toBeTruthy();
    // The browser keeps it while another view is shown.
    for (const layout of ['list', 'columns'] as const) {
      useBoardStore().change({ layout });
      await settle();
    }
    expect(COLUMNS.map(isOpen)).toEqual([false, true, false, true]);
    await press(/^Waiting/, group('Waiting'));
    expect(ids(group('Waiting'))).toEqual(['work']);
  });

  it('leads to the archive also when it is folded', async () => {
    serve({ 'GET /tasks/archived': { tasks: [aTask({ id: 'z', title: 'Long ago', status: 'done', archived: true })], next: '', total: 1 } });
    await board({}, [{ id: 'work', status: 'in_progress' }]);
    await press(/^Done/, group('Done'));
    await press('Archived tasks', group('Done'));
    await settle();
    expect(group('Done').textContent).toContain('Long ago');
  });
});

describe('a card that is dropped', () => {
  it('starts in In progress, and lands in no other column of a state', async () => {
    const server = serve({ 'PATCH /tasks/plan': aTask({ id: 'plan', status: 'in_progress' }) });
    await board();
    expect(await drag('plan', 'Backlog', 'Waiting')).toBe(false);
    expect(await drag('plan', 'Backlog', 'Done')).toBe(false);
    expect(await drag('over', 'Done', 'In progress')).toBe(false);
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
    expect(await drag('plan', 'Backlog', 'In progress')).toBe(true);
    expect(server.sent('PATCH /tasks/plan')).toEqual([{ status: 'in_progress' }]);
  });

  it('belongs to the project of its new column', async () => {
    const server = serve({ 'POST /projects/web/work': null });
    await board({ group: 'project' });
    expect(await drag('plan', 'General', 'Website')).toBe(true);
    expect(server.sent('POST /projects/web/work')).toEqual([{ tasks: ['plan'] }]);
  });

  it('has the tag of its new column in place of the one it was under, and keeps the others', async () => {
    const server = serve({ 'PATCH /tasks/plan': aTask({ id: 'plan' }) });
    await board({ group: 'tag' });
    expect(await drag('plan', 'ui', 'docs')).toBe(true);
    expect(server.sent('PATCH /tasks/plan')).toEqual([{ tags: ['docs', 'priority:high'] }]);
  });

  it('cannot be given a model that way', async () => {
    serve({});
    await board({ group: 'model' }, [{ id: 'a' }, { id: 'b', model_override: 'opus' }]);
    const [one, other] = groups();
    expect(await drag(ids(group(one))[0], one, other)).toBe(false);
  });
});

describe('the list', () => {
  it('has a line for each task, under the heads of its groups', async () => {
    serve({});
    await board({ layout: 'list' });
    expect(shown()).toEqual({ Backlog: ['plan'], 'In progress': ['work'], Waiting: ['look', 'broken'], Done: ['over'] });
    await press(/^Waiting/);
    expect(ids(group('Waiting'))).toEqual([]);
  });

  it('is gone through with the arrow keys, over the heads', async () => {
    serve({});
    await board({ layout: 'list' });
    const link = (id: string) => card(id).querySelector<HTMLElement>('[data-card-link]')!;
    link('plan').focus();
    for (const id of ['work', 'look', 'broken']) {
      await key(document.activeElement as HTMLElement, 'ArrowDown');
      expect(document.activeElement).toBe(link(id));
    }
    await key(document.activeElement as HTMLElement, 'ArrowUp');
    expect(document.activeElement).toBe(link('look'));
  });

  it('is narrowed by the filter as the columns are', async () => {
    serve({});
    await board({ layout: 'list' });
    useBoardStore().filter = 'broken';
    await settle();
    expect(ids(document)).toEqual(['broken']);
    expect(group('Waiting').textContent).toContain('1 of 2');
  });
});
