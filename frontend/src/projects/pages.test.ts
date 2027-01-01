// What the pages beside the board show of a project, and where work goes that begins on them.
import { beforeEach, describe, expect, it } from 'vitest';
import { aChat, attach, serveChats } from '../../tests/chat';
import { ChatsPage, openName } from '../../tests/chatsPage';
import { anEntry, aNote, NotesWithQuestions } from '../../tests/notes';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf } from '../../tests/page';
import { choose, SEARCH, withProjects } from '../../tests/projects';
import { field as searchField, groups, openSearch, rowOf } from '../../tests/search';
import { aSpec, aTree } from '../../tests/specs';
import { aTask } from '../../tests/task';
import { useChatStore } from '../chat/chats';
import SpecFacts from '../plan/SpecFacts.vue';
import SpecList from '../plan/SpecList.vue';
import SchedulePage from '../schedule/SchedulePage.vue';
import Topbar from '../shell/Topbar.vue';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import Toaster from '../ui/Toaster.vue';
import { ALL, useProjectsStore } from './projects';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
const showProject = async (id: string) => { useProjectsStore().show(id); await settle(); };

describe('the chats', () => {
  const list = () => [...document.querySelectorAll('[data-chat]')].map((el) => el.getAttribute('data-chat'));
  const chats = () => [aChat('a', 'Rail'), aChat('b', 'Monthly report', { project: 'p1' }), aChat('t', 'Task: Export', { project: 'p1', mode: 'task', task_id: 'x' })];

  it('are those of the project, and a chat of another one makes room for a new one', async () => {
    serveChats(chats());
    await withProjects(SEARCH);
    await show(ChatsPage, { pinia });
    expect([list(), openName()]).toEqual([['a', 'b', 't'], 'Rail']);
    await showProject('p1');
    expect([list(), openName()]).toEqual([['b', 't'], 'New chat']);
    await press(/^Monthly report/);
    await showProject(ALL);
    expect([list(), openName()]).toEqual([['a', 'b', 't'], 'Monthly report']);
    await showProject('p2');
    expect(document.querySelector('nav')!.textContent).toContain('No chats yet');
  });

  it('begin in the project that is shown, or in that of the spec they are about', async () => {
    const server = serveChats(chats(), { 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/a.md', { title: 'Export' }, { project: 'p1' })] }) });
    await withProjects(SEARCH);
    await showProject('p2');
    await show(ChatsPage, { pinia });
    const ask = async (text: string) => {
      await press('New chat', document.querySelector('nav')!);
      await fill(field('Message'), text);
      await press('Send');
    };
    await ask('Where do we begin?');
    await server.finish();
    await press('New chat', document.querySelector('nav')!);
    await attach('Export');
    await fill(field('Message'), 'Which format?');
    await press('Send');
    expect(server.sent('POST /agent/sessions')).toEqual([{ project: 'p2' }, { project: 'p1' }]);
  });

  it('go to another project from their menu, unless they are about a task', async () => {
    const server = serveChats(chats(), { 'POST /projects/p2/work': null });
    await withProjects(SEARCH);
    await show(ChatsPage, { pinia });
    await showProject('p1');
    server.state.chats = server.state.chats.map((c) => (c.id === 'b' ? { ...c, project: 'p2' } : c));
    await press('More for “Monthly report”');
    await press('Move to Search');
    expect([server.sent('POST /projects/p2/work'), list()]).toEqual([[{ chats: ['b'] }], ['t']]);
    await press('More for “Task: Export”');
    expect(() => control('Move to Search')).toThrow();
  });

  it('do not open the last one of another project on the next visit', async () => {
    localStorage.setItem('wallfacer-project:one', 'p1');
    pinia = stores();
    serveChats(chats());
    await withProjects();
    await show(ChatsPage, { pinia });
    expect(openName()).toBe('New chat');
    useChatStore().choose('a'); // as a link does
    await settle();
    expect(openName()).toBe('Rail');
  });
});

describe('the specs', () => {
  const tree = (project = '') => aTree({ '/srv/app': [
    aSpec('specs/local/a.md', { title: 'Rail' }), aSpec('specs/local/b.md', { title: 'Export' }, { project: project || 'p1' }),
    aSpec('specs/cloud/c.md', { title: 'Hosting' }),
  ] });
  const rows = () => [...document.querySelectorAll('[role="treeitem"]')].map((el) => textsIn(el));

  it('are those of the project, beside the prompts of its tasks', async () => {
    serve({
      'GET /specs/tree': tree(), 'GET /specs/stale-candidates': { candidates: [] },
      'GET /explorer/task-prompts': [{ task_id: 'x', title: 'Sort it', status: 'backlog' }, { task_id: 'y', title: 'Print it', status: 'backlog' }],
    });
    useTaskStore().replace([aTask({ id: 'x' }), aTask({ id: 'y', project: 'p1' })]);
    await useSpecStore().fetchTree();
    await withProjects();
    await show(SpecList, { props: { words: '' }, pinia, at: '/plan' });
    expect(rows()).toEqual(['local 2', 'cloud 1']);
    await showProject('p1');
    expect(rows()).toEqual(['local 1']);
    expect(() => control(/^Sort it/)).toThrow();
    await press(/^Tasks/);
    control(/^Print it/);
    document.querySelector<HTMLElement>('[role="treeitem"]')!.click();
    await settle();
    expect(rows()).toEqual(['local 1', 'Export']);
  });

  it('go to another project with a press, where the facts are', async () => {
    let now = tree();
    const server = serve({ 'GET /specs/tree': () => now, 'POST /projects/first/work': null, 'POST /projects/p2/work': new Refusal(409, 'This project is closed. Open it again first.') });
    await useSpecStore().fetchTree();
    await withProjects(SEARCH);
    const Facts = { components: { SpecFacts, Toaster }, setup: () => ({ specs: useSpecStore() }), template: '<SpecFacts :spec="specs.tree[1]" :task="null" /><Toaster />' };
    await show(Facts, { pinia });
    await choose('Project', 'Search');
    expect(alerts().join()).toContain('The project was not changed. This project is closed.');
    now = aTree({ '/srv/app': [aSpec('specs/local/a.md'), aSpec('specs/local/b.md', { title: 'Export' })] });
    await choose('Project', 'General');
    expect(server.sent('POST /projects/first/work')).toEqual([{ specs: [{ folder: '/srv/app', path: 'specs/local/b.md' }] }]);
    expect(control('Project').textContent).toContain('General');
  });
});

describe('the notes', () => {
  const NOTES = [anEntry({ id: 'n1', name: 'Weekly', about: 'We talked.' }), anEntry({ id: 'n2', name: 'Numbers', project: 'p1', people: ['Anna'] })];
  const notes = () => [...document.querySelectorAll('main ul a')].map(wordsOf);

  it('are those of the project, and name it where all are shown', async () => {
    const server = serve({ 'GET /notes': { notes: NOTES }, 'POST /notes': aNote({ id: 'new', project: 'p1' }), 'GET /notes/new': aNote({ id: 'new', project: 'p1' }) });
    await withProjects(SEARCH);
    await show(NotesWithQuestions, { pinia, at: '/notes' });
    expect(notes().join()).toMatch(/Numbers.*Reports · Anna/);
    expect(notes().join()).toMatch(/Weekly.*We talked/);
    expect(notes().join()).not.toContain('General');
    await showProject('p1');
    expect(notes()).toEqual([expect.stringMatching(/Numbers.*Anna/)]);
    expect(notes().join()).not.toContain('Reports');
    await fill(field('New note'), 'Count again.');
    await press('Save');
    expect(server.sent('POST /notes')).toEqual([{ project: 'p1', text: 'Count again.' }]);
  });

  it('are chosen by their project from a mark in the bar of a phone, where the pages of the Library have the room', async () => {
    windowIs(390);
    serve({ 'GET /notes': { notes: NOTES } });
    await withProjects(SEARCH);
    await show({ components: { NotesWithQuestions, Topbar }, template: '<Topbar /><NotesWithQuestions />' }, { pinia, at: '/notes' });
    expect(notes()).toHaveLength(2);
    await press('Project: All projects', document.querySelector('header')!);
    await press('Reports', document.querySelector('[role="menu"]')!);
    expect(notes()).toEqual([expect.stringMatching(/Numbers/)]);
    expect(control('Project: Reports', document.querySelector('header')!).textContent!.trim()).toBe('R');
  });

  it('go to another project from the side', async () => {
    const server = serve({ 'GET /notes/n1': aNote({ id: 'n1' }), 'POST /projects/p1/work': null });
    await withProjects();
    await show(NotesWithQuestions, { pinia, at: '/notes/n1' });
    server.calls.length = 0;
    await choose('Project', 'Reports');
    expect(server.sent('POST /projects/p1/work')).toEqual([{ notes: ['n1'] }]);
  });
});

describe('a routine', () => {
  it('says its project, and changes it in its form', async () => {
    const routine = aTask({ id: 'r1', kind: 'routine', title: 'Weekly cleanup', prompt: 'Clean up.', routine_interval_seconds: 3600, routine_enabled: true, project: 'p1' });
    const server = serve({
      'GET /api/flows': [], 'GET /api/agents': [], 'GET /api/config': {}, 'GET /api/schedule': { calendars: [], events: [], problems: [] }, 'GET /routines/runs': { runs: [] },
      'POST /projects/first/work': null, 'POST /routines': {},
    });
    useTaskStore().replace([routine]);
    await withProjects();
    await show(SchedulePage, { pinia, at: '/schedule?tab=routines' });
    expect(document.querySelector('.routine')!.textContent).toContain('Reports');
    await press('Weekly cleanup');
    await choose('Project', 'General');
    await press('Save');
    expect(server.sent('POST /projects/first/work')).toEqual([{ tasks: ['r1'] }]);
    expect(server.calls.filter((c) => c.call.startsWith('PATCH'))).toEqual([]);

    await press('New routine');
    await fill(field('Task'), 'Sum up.');
    await choose('Project', 'Reports');
    await press('Add');
    expect(server.sent('POST /routines')).toEqual([expect.objectContaining({ project: 'p1' })]);
  });
});

describe('the search', () => {
  it('finds a project by its name, and leads to its page', async () => {
    const { router } = await openSearch({ tasks: [] });
    await withProjects({ id: 'p3', name: 'First release', goal: '', closed: '2026-01-10T10:00:00Z' });
    await press('Projects', document.querySelector('[role="radiogroup"]')!);
    expect(groups().Projects).toEqual(['General', 'Reports', 'First release']);
    await fill(searchField(), 'repo');
    expect(groups().Projects).toEqual(['Reports']);
    rowOf('Reports').click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/projects/p1');
  });

  it('makes a project, and begins a chat in none or in the one that the page is about', async () => {
    const { router } = await openSearch({ tasks: [] });
    await withProjects();
    await router.push('/projects/p1');
    await fill(searchField(), 'new project');
    expect(groups().Actions).toEqual(['New project…']);
    await fill(searchField(), 'new chat');
    expect(groups().Actions).toEqual(['New chat', 'New chat in Reports']);
    rowOf('New chat in Reports').click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/projects/p1?chat=new');
    useUiStore().showPalette = true;
    await settle();
    await fill(searchField(), 'new chat');
    rowOf('New chat').click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/chat?chat=new');
  });

  it('begins a chat on Plan in the project of the open spec, or in the one that is shown', async () => {
    const { router } = await openSearch({ tasks: [], answers: { 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/a.md', {}, { project: 'p1' }), aSpec('specs/b.md')] }) } });
    await withProjects(SEARCH);
    await useSpecStore().fetchTree();
    const at = async (address: string) => { await router.push(address); await fill(searchField(), 'new chat'); return groups().Actions; };
    expect(await at('/plan?spec=specs/a.md')).toEqual(['New chat', 'New chat in Reports']);
    expect(await at('/plan?spec=specs/b.md')).toEqual(['New chat']);
    expect(await at('/plan')).toEqual(['New chat']);
    await showProject('p2');
    expect(await at('/plan?view=map')).toEqual(['New chat', 'New chat in Search']);
  });
});
