import { beforeEach, describe, expect, it } from 'vitest';
import { settingsWith } from '../../tests/models';
import { control, key, openWorkspace, press, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Project, Task } from '../api/types';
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

  it('divide the columns once more, across', async () => {
    serve({});
    await board({ rows: 'project' });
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
    expect(group('Done')).toBeNull();
  });
});

describe('the menu of the board', () => {
  const line = (name: string) => document.querySelector<HTMLElement>(`[role="combobox"][aria-label="${name}"]`);
  async function choose(name: string, option: string) {
    line(name)!.click();
    await settle();
    await press(option, document.querySelector('[role="listbox"]')!);
  }

  it('has rows only for columns, and never the same as these', async () => {
    serve({});
    await board();
    await press('Display');
    await choose('Rows', 'Project');
    await choose('Columns', 'Project');
    expect(useBoardStore().view).toMatchObject({ group: 'project', rows: 'none' });
    await press('List');
    expect(useBoardStore().view.layout).toBe('list');
    expect([line('Rows'), line('Columns')]).toEqual([null, null]);
    expect(line('Groups')).toBeTruthy();
  });

  it('offers no rows where there is nothing else to divide by', async () => {
    serve({});
    await board({}, []);
    useProjectsStore().tell([]);
    await press('Display');
    expect(line('Columns')).toBeTruthy();
    expect(line('Rows')).toBeNull();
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
    for (const layout of ['list', 'board'] as const) {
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
