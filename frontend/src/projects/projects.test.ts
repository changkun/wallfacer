// The projects of a workspace: the menu that chooses one, the dialog that names one, and what
// the board and the task forms make of them.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { alerts, control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, together, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aPerson, aView } from '../../tests/board';
import { choose, GENERAL, REPORTS, SEARCH, withProjects } from '../../tests/projects';
import { aTask, historyOf } from '../../tests/task';
import type { Project, SharedBoardView } from '../api/types';
import BoardPage from '../board/BoardPage.vue';
import Topbar from '../shell/Topbar.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import WorkspaceMenu from '../shell/WorkspaceMenu.vue';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useTeamStore } from '../team/team';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import ProjectDialog from './ProjectDialog.vue';
import { useProjectsStore } from './projects';

const Page = {
  components: { BoardPage, ConfirmDialog, ProjectDialog, Toaster, Topbar },
  template: '<Topbar /><BoardPage /><ProjectDialog /><ConfirmDialog /><Toaster />',
};

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  sessionStorage.clear();
  openWorkspace('one', ['/repo']);
});

const TASKS = [
  aTask({ id: 'a', title: 'Clean up', position: 0 }), aTask({ id: 'b', title: 'Export as CSV', position: 1, project: 'p1' }),
  aTask({ id: 'c', title: 'Sort the list', position: 2 }), aTask({ id: 'd', title: 'Draw a chart', position: 3, project: 'p1' }),
];
async function board<Call extends string>(answers?: Answers<Call>, tasks = TASKS) {
  const server = serve({ 'GET /tasks/behind': { behind: {} }, 'GET /api/flows': [], 'GET /api/agents': [] }, answers);
  useTaskStore().replace(tasks);
  return { ...await show(Page, { pinia }), server };
}
const cards = () => [...document.querySelectorAll('[data-task]')].map((el) => el.getAttribute('data-task')!).join('');
const card = (id: string) => document.querySelector<HTMLElement>(`[data-task="${id}"]`)!;
const bar = () => document.querySelector('header')!;
const menuButton = () => bar().querySelector<HTMLElement>('[aria-haspopup="menu"]');
const menu = () => (menuButton() ? wordsOf(menuButton()!) : undefined);
const openMenu = () => press(menu()!, bar());
async function open(project: string) {
  await openMenu();
  await press(project, document.querySelector('[role="menu"]')!);
}
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;

describe('a workspace with one project', () => {
  it('says nothing of projects', async () => {
    await board();
    useProjectsStore().tell([GENERAL]);
    await settle();
    expect(menu()).toBeUndefined();
    useUiStore().newTask = true;
    await settle();
    expect(() => control('Project')).toThrow();
    expect(document.body.textContent).not.toContain('General');
  });

  it('gets another one from the menu of workspaces', async () => {
    serve({ 'GET /api/workspaces': { workspaces: [], folder_window: true }, 'GET /api/team/boards': { boards: [] } });
    useWorkspacesStore().workspaces = [{ id: 'one', name: 'app', folders: ['/repo'] }] as never;
    await show({ components: { WorkspaceMenu, ProjectDialog }, template: '<WorkspaceMenu :collapsed="false" /><ProjectDialog />' }, { pinia });
    await press(/^Workspace: app/);
    await press('New project…');
    expect(dialog().getAttribute('aria-label') ?? wordsOf(dialog())).toContain('New project');
    expect(document.activeElement).toBe(field('Name'));
  });
});

describe('the project that is chosen', () => {
  it('is what the board shows, also after the page is loaded again', async () => {
    const Live = { components: { Page }, setup() { useLiveTasks(); }, template: '<Page />' };
    serve({ 'GET /tasks/behind': { behind: {} } });
    useTaskStore().replace(TASKS);
    await show(Live, { pinia });
    FakeStream.of('/tasks/stream').send('projects', [GENERAL, REPORTS]);
    await settle();
    expect(menu()).toBe('All projects');
    expect([cards(), wordsOf(card('b'))]).toEqual(['abcd', expect.stringContaining('Reports')]);
    await open('Reports');
    expect([menu(), cards()]).toEqual(['Reports', 'bd']);
    expect(menuButton()!.querySelector('.mark-tile')!.textContent).toBe('R'); // the mark that its cards had
    expect(wordsOf(card('b'))).not.toContain('Reports');
    await open('General');
    expect(cards()).toBe('ac');

    const kept = { ...localStorage };
    pinia = stores();
    for (const [key, value] of Object.entries(kept)) localStorage.setItem(key, value);
    useTaskStore().replace(TASKS);
    document.body.innerHTML = '';
    await show(Page, { pinia });
    // Before the server has said which there are.
    expect([menu(), cards()]).toEqual(['General', 'ac']);
  });

  it('belongs to its workspace, and goes when the project is not there any more', async () => {
    await board();
    await withProjects();
    await open('Reports');
    openWorkspace('two', ['/other']);
    await settle();
    expect(menu()).toBeUndefined();
    openWorkspace('one', ['/repo']);
    await settle();
    expect(menu()).toBe('Reports');
    useProjectsStore().tell([GENERAL, SEARCH]);
    await settle();
    expect(menu()).toBe('All projects');
  });

  it('keeps the cards of the others in their order', async () => {
    const { server } = await board({ 'POST /tasks/d/move': aTask({ id: 'd', position: 1, project: 'p1' }) });
    await withProjects();
    await open('Reports');
    const { useBoardStore } = await import('../board/board');
    const [b, d] = useBoardStore().columns.backlog.shown;
    void useBoardStore().drop(d, [d, b]);
    await open('All projects');
    expect(cards()).toBe('adbc');
    expect(server.sent('POST /tasks/d/move')).toEqual([{ after: 'a' }]);
  });

  it('has its own archive', async () => {
    const { server } = await board({ 'GET /tasks/archived': { tasks: [aTask({ id: 'z', archived: true, status: 'done', project: 'p1' })], next: '', total: 1 } });
    await withProjects();
    const asked = () => server.calls.filter((c) => c.call === 'GET /tasks/archived').map((c) => c.query.project);
    await press('Archived');
    await settle();
    expect(asked()).toEqual([undefined]);
    await open('General');
    await vi.waitFor(() => expect(asked()).toEqual([undefined, 'first']));
  });
});

describe('a new task', () => {
  it('belongs to the project that is shown, or to another one', async () => {
    const { server } = await board({ 'POST /tasks': aTask() });
    await withProjects();
    const add = async () => {
      useUiStore().newTask = true;
      await settle();
      await fill(field('Prompt'), 'Print it');
    };
    await add();
    expect(control('Project').textContent).toContain('General');
    await press('Add');
    await open('Reports');
    await add();
    expect(control('Project').textContent).toContain('Reports');
    await press('Add');
    await add();
    await choose('Project', 'General');
    await press('Add');
    expect(server.sent('POST /tasks').map((b) => (b as { project?: string }).project)).toEqual([undefined, 'p1', undefined]);
  });
});

describe('an open task', () => {
  const facts = () => [...document.querySelectorAll<HTMLElement>('details')].find((d) => d.textContent!.trim().startsWith('Details'))!;
  it('goes to another project in its details, and stays when the server refuses', async () => {
    const server = serve({
      'GET /tasks/behind': { behind: {} }, 'GET /tasks/a': TASKS[0], 'GET /tasks/a/events': historyOf([]),
      'POST /projects/p1/work': new Refusal(409, 'This project is closed. Open it again first.'),
    });
    useTaskStore().replace(TASKS);
    await withProjects();
    await show(Page, { pinia, at: '/board?task=a' });
    await press('Details');
    await choose('Project', 'Reports', facts());
    expect(server.sent('POST /projects/p1/work')).toEqual([{ tasks: ['a'] }]);
    expect(alerts().join()).toContain('The project was not changed. This project is closed.');
    expect(control('Project', facts()).textContent).toContain('General');

    server.answers({ 'POST /projects/p1/work': null });
    await choose('Project', 'Reports', facts());
    expect(server.sent('POST /projects/p1/work')).toHaveLength(2);
    expect(control('Project', facts()).textContent).toContain('Reports');
  });
});

describe('a phone', () => {
  it('has the project in the one bar, and no line of its own for it', async () => {
    windowIs(390);
    await board();
    await withProjects();
    expect(menu()).toBe('All projects');
    expect(document.querySelectorAll('.project-menu')).toHaveLength(1);
  });
});

describe('the dialog', () => {
  it('makes a project, which is shown at once', async () => {
    const { server } = await board({ 'POST /projects': (b: Project) => ({ ...b, id: 'p2' }) });
    await withProjects();
    await openMenu();
    await press('New…');
    expect((control('Create') as HTMLButtonElement).disabled).toBe(true);
    await fill(field('Name'), ' Search ');
    await fill(field('Goal'), 'Find anything');
    await press('Create');
    expect(server.sent('POST /projects')).toEqual([{ name: 'Search', goal: 'Find anything' }]);
    expect(dialog()).toBeNull();
    expect(menu()).toBe('Search');
  });

  it('says why a project was not saved, and keeps what was written', async () => {
    await board({ 'POST /projects': new Refusal(409, 'Another project has this name. Choose another one.') });
    await withProjects();
    await openMenu();
    await press('New…');
    await fill(field('Name'), 'Reports');
    await press('Create');
    expect(alerts().join()).toContain('Another project has this name.');
    expect(textIn(field('Name'))).toBe('Reports');
  });

  it('changes the name and the goal, and closes and opens a project again', async () => {
    let now = REPORTS;
    const { server } = await board({ 'PATCH /projects/p1': (b: { closed?: boolean }) => (now = { ...now, ...b, closed: b.closed ? '2026-12-27T10:00:00Z' : undefined }) }, [
      TASKS[0], TASKS[2], aTask({ id: 'e', status: 'done', project: 'p1' }),
    ]);
    await withProjects();
    await open('Reports');
    const edit = async () => { await openMenu(); await press('Edit…'); };
    await edit();
    expect([textIn(field('Name')), textIn(field('Goal'))]).toEqual(['Reports', 'A **PDF** each month']);
    await fill(field('Name'), 'Printing');
    await press('Save');
    expect(menu()).toBe('Printing');
    await edit();
    await press('Close project');
    expect(server.sent('PATCH /projects/p1').at(-1)).toEqual({ closed: true });
    // The work of a closed one is seen only when it is asked for.
    expect([menu(), cards()]).toEqual(['All projects', 'ac']);
    await openMenu();
    expect(wordsOf(control(/^Printing/))).toBe('Printing Closed');
    await press(/^Printing/);
    expect(cards()).toBe('e');
    expect(useProjectsStore().forNew).toBe('');
    await edit();
    await press('Reopen');
    expect(server.sent('PATCH /projects/p1').at(-1)).toEqual({ closed: false });
  });

  it('cannot close the first one, and says when another has open tasks', async () => {
    await board({ 'PATCH /projects/p1': new Refusal(409, '2 tasks of this project are open. Finish or move them first.') });
    await withProjects();
    await open('General');
    await openMenu();
    await press('Edit…');
    expect(() => control('Close project')).toThrow();
    await press('Close');
    await open('Reports');
    await openMenu();
    await press('Edit…');
    await press('Close project');
    expect(alerts().join()).toContain('The project was not changed. 2 tasks of this project are open.');
    expect(dialog()).toBeTruthy();
  });
});

describe('a project of a team', () => {
  const at = '/projects/p1';
  const onBoard = (lead: string, of: Project = REPORTS): SharedBoardView['projects'][number] => ({ ...of, lead, specs: [], version: 1 });
  async function team<Call extends string>(lead: string, owner = 'bo', answers?: Answers<Call>) {
    const { server } = await board(together({ [`PATCH ${at}`]: REPORTS, [`POST ${at}/lead`]: null }, answers));
    await withProjects(SEARCH);
    useTeamStore().tell({ state: 'here', view: aView([], { projects: [onBoard(lead)], board: { owner } }) });
    await open('Reports');
    return server;
  }
  const words = () => wordsOf(dialog());

  it('is changed by its lead, who can leave it to somebody', async () => {
    const server = await team('ada');
    await openMenu();
    await press('Edit…');
    expect(wordsOf(control('Lead'))).toBe('You');
    await fill(field('Name'), 'Month end');
    await press('Save');
    await openMenu();
    await press('Edit…');
    await choose('Lead', 'Chen');
    await press('Save');
    expect(server.sent(`PATCH ${at}`)).toHaveLength(2);
    expect(server.sent(`POST ${at}/lead`)).toEqual([{ person: 'chen' }]);
  });

  it('is only read by the others', async () => {
    await team('chen');
    await openMenu();
    await press('Details…');
    expect(words()).toContain('Lead: Chen');
    expect(words()).toContain('A PDF each month');
    expect(() => field('Name')).toThrow();
    expect(() => control('Close project')).toThrow();
    // Chen has left, and nobody else leads it than the owner of the board.
    useTeamStore().tell({ state: 'here', view: aView([], { projects: [onBoard('chen')], people: [aPerson('ada'), aPerson('bo'), aPerson('chen', { sees: false, gone: true })] }) });
    await settle();
    expect(words()).toContain('Lead: Bo');
  });

  it('is up to the owner of the board, too, as is all other work', async () => {
    await team('chen', 'ada');
    await openMenu();
    await press('Edit…');
    expect(wordsOf(control('Lead'))).toBe('Chen');
    await press('Close');
    await open('General');
    await openMenu();
    await press('Edit…');
    expect(() => control('Lead')).toThrow();
    expect(field('Name')).toBeTruthy();
  });

  it('is the own one of whoever has just made it', async () => {
    await team('chen');
    await open('Search');
    await openMenu();
    await press('Edit…');
    expect(field('Name')).toBeTruthy();
    expect(() => control('Lead')).toThrow();
    await press('Close');
    await open('General');
    await openMenu();
    expect(control('Details…')).toBeTruthy();
  });

  it('stays with its lead when the server says no', async () => {
    await team('ada', 'bo', { [`POST ${at}/lead`]: new Refusal(403, 'Only the lead can do that.') });
    await openMenu();
    await press('Edit…');
    await choose('Lead', 'Chen');
    await press('Save');
    expect(alerts()).toEqual(['The project was not saved. Only the lead can do that.']);
  });
});
