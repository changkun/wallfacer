// What the pages beside the board show of a project, and where work goes that begins on them.
import { beforeEach, describe, expect, it } from 'vitest';
import { aChat, serveChats } from '../../tests/chat';
import { anEntry, aNote, NotesWithQuestions } from '../../tests/notes';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textsIn, wordsOf } from '../../tests/page';
import { choose, SEARCH, withProjects } from '../../tests/projects';
import { field as searchField, groups, openSearch, rowOf } from '../../tests/search';
import { aSpec, aTree } from '../../tests/specs';
import { aTask } from '../../tests/task';
import ChatPage from '../chat/ChatPage.vue';
import { useChatStore } from '../chat/chats';
import SpecFacts from '../plan/SpecFacts.vue';
import SpecList from '../plan/SpecList.vue';
import SchedulePage from '../schedule/SchedulePage.vue';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import Toaster from '../ui/Toaster.vue';
import { ALL, useProjectsStore } from './projects';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
const showProject = async (id: string) => { useProjectsStore().show(id); await settle(); };
const moved = (project: string) => ({ [`POST /projects/${project}/work`]: new Response(null, { status: 204 }) });

describe('the chats', () => {
  const list = () => [...document.querySelectorAll('[data-chat]')].map((el) => el.getAttribute('data-chat'));
  const title = () => document.querySelector('h1')?.textContent;
  const chats = () => [aChat('a', 'Rail'), aChat('b', 'Monthly report', { project: 'p1' }), aChat('t', 'Prompt of Export', { project: 'p1', mode: 'task', task_id: 'x' })];

  it('are those of the project, and a chat of another one makes room for a new one', async () => {
    serveChats(chats());
    await withProjects(SEARCH);
    await show(ChatPage, { pinia, at: '/chat' });
    expect([list(), title()]).toEqual([['a', 'b', 't'], 'Rail']);
    await showProject('p1');
    expect([list(), title()]).toEqual([['b', 't'], undefined]);
    await press('Monthly report');
    await showProject(ALL);
    expect([list(), title()]).toEqual([['a', 'b', 't'], 'Monthly report']);
    await showProject('p2');
    expect(document.querySelector('nav')!.textContent).toContain('No chats yet');
  });

  it('begin in the project that is shown, or in that of the spec they are about', async () => {
    const server = serveChats(chats(), { 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/a.md', { title: 'Export' }, { project: 'p1' })] }) });
    await withProjects(SEARCH);
    await showProject('p2');
    await show(ChatPage, { pinia, at: '/chat' });
    const ask = async (text: string) => {
      await press('New chat', document.querySelector('nav')!);
      await fill(field('Message'), text);
      await press('Send');
    };
    await ask('Where do we begin?');
    await server.finish();
    await press('New chat', document.querySelector('nav')!);
    await choose('What the message is about', 'Export');
    await fill(field('Message'), 'Which format?');
    await press('Send');
    expect(server.sent('POST /agent/sessions')).toEqual([{ project: 'p2' }, { project: 'p1' }]);
  });

  it('go to another project from their title, unless they are about a task', async () => {
    const server = serveChats(chats(), moved('p2'));
    await withProjects(SEARCH);
    await show(ChatPage, { pinia, at: '/chat' });
    await press('Monthly report');
    server.state.chats = server.state.chats.map((c) => (c.id === 'b' ? { ...c, project: 'p2' } : c));
    await choose('Project', 'Search');
    expect(server.sent('POST /projects/p2/work')).toEqual([{ chats: ['b'] }]);
    expect(control('Project').textContent).toContain('Search');
    await press('Prompt of Export');
    expect(() => control('Project')).toThrow();
  });

  it('do not open the last one of another project on the next visit', async () => {
    localStorage.setItem('wallfacer-project:one', 'p1');
    pinia = stores();
    serveChats(chats());
    await withProjects();
    await show(ChatPage, { pinia, at: '/chat' });
    expect(title()).toBeUndefined();
    useChatStore().choose('a'); // as a link does
    await settle();
    expect(title()).toBe('Rail');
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
    await show(SpecList, { pinia, at: '/plan' });
    expect(rows()).toEqual(['local 2', 'cloud 1']);
    await showProject('p1');
    expect(rows()).toEqual(['local 1']);
    expect(() => control('Sort it')).toThrow();
    await press(/^Task prompts/);
    control('Print it');
    document.querySelector<HTMLElement>('[role="treeitem"]')!.click();
    await settle();
    expect(rows()).toEqual(['local 1', 'Export Drafted']);
  });

  it('go to another project with a press, where the facts are', async () => {
    let now = tree();
    const server = serve({ 'GET /specs/tree': () => now, ...moved('first'), 'POST /projects/p2/work': new Refusal(409, 'This project is closed. Open it again first.') });
    await useSpecStore().fetchTree();
    await withProjects(SEARCH);
    const Facts = { components: { SpecFacts, Toaster }, setup: () => ({ specs: useSpecStore() }), template: '<SpecFacts :spec="specs.tree[1]" :task="null" /><Toaster />' };
    await show(Facts, { pinia });
    await choose('Project', 'Search');
    expect(alerts().join()).toContain('It was not moved. This project is closed.');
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
    expect(notes()).toEqual([expect.stringMatching(/^Numbers.*Anna/)]);
    expect(notes().join()).not.toContain('Reports');
    await fill(field('New note'), 'Count again.');
    await press('Save');
    expect(server.sent('POST /notes')).toEqual([{ project: 'p1', text: 'Count again.' }]);
  });

  it('go to another project from the side', async () => {
    const server = serve({ 'GET /notes/n1': aNote({ id: 'n1' }), ...moved('p1') });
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
      ...moved('first'), 'POST /routines': {},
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
    await fill(field('What the agent should do'), 'Sum up.');
    await choose('Project', 'Reports');
    await press('Add the routine');
    expect(server.sent('POST /routines')).toEqual([expect.objectContaining({ project: 'p1' })]);
  });
});

describe('the search', () => {
  it('shows a project, on the board when the page shows everything', async () => {
    const { router } = await openSearch({ tasks: [] });
    await router.push('/shipping');
    await fill(searchField(), 'project');
    expect(groups().Actions).toEqual(['New project…']);
    await withProjects();
    expect(groups().Actions).toEqual(expect.arrayContaining(['Show the project General', 'Show the project Reports', 'New project…']));
    expect(groups().Actions).not.toContain('Show all projects');
    rowOf('Show the project Reports').click();
    await settle();
    expect(useProjectsStore().view).toBe('p1');
    expect(router.currentRoute.value.path).toBe('/board');
  });
});
