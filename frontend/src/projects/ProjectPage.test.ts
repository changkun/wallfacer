// The page of a project: which one an address shows, its conversation and its other chats, and what a
// person can do with the project itself.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createWebHistory, type Router, type RouterHistory } from 'vue-router';
import { aChat, message, serveChats } from '../../tests/chat';
import { alerts, control, field, fill, key, press, pull, settle, show, stores, textIn, textsIn, windowIs, wordsOf } from '../../tests/page';
import { choose, goTo, openProject, openTab, part, partAtBottom, partsAtBottom } from '../../tests/project';
import { REPORTS, withProjects } from '../../tests/projects';
import { minutesAgo } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import BottomBar from '../shell/BottomBar.vue';
import { useUiStore } from '../stores/ui';
import { useProjectsStore } from './projects';
import ProjectsPage from './ProjectsPage.vue';

let pinia: ReturnType<typeof stores>;
// It is noon: what was done five minutes ago was done today.
beforeEach(() => { vi.useFakeTimers({ now: new Date().setHours(12, 0, 0, 0), toFake: ['Date'] }); pinia = stores(); windowIs(1440); });
afterEach(() => { vi.useRealTimers(); });

const head = () => wordsOf(document.querySelector('header.topbar')!);
const title = () => document.querySelector('h1')?.textContent;
const messages = () => part('Messages') && textsIn(part('Messages')!);
const listed = () => [...document.querySelectorAll('nav[aria-label="Chats"] [data-chat] .list-row__name')].map((el) => el.textContent);
const chats = () => [aChat('a', 'Rail'), aChat('b', 'Doubled rows', { project: 'p1' }), aChat('c', 'Last day of a month', { project: 'p1' })];
const says = (texts: Record<string, string>) => ({ 'GET /agent/messages': (_: unknown, url: URL) => { const said = texts[url.searchParams.get('thread')!]; return said ? [message('user', said)] : []; } });

describe('the address', () => {
  it('names a project, and the first one of the workspace by a word', async () => {
    const { router } = await openProject({ pinia });
    expect(title()).toBe('Reports');
    await router.push('/projects/first');
    await settle();
    expect(title()).toBe('General');
  });

  it('leads to the first project where it names none that is there', async () => {
    const { router } = await openProject({ pinia, at: '/projects/gone' });
    expect([title(), document.querySelector('main')!.textContent]).toEqual([undefined, expect.stringContaining('Project not found')]);
    await press('General');
    expect([title(), router.currentRoute.value.path]).toEqual(['General', '/projects/first']);
  });

  it('does not say so before the projects are known', async () => {
    serveChats([]);
    const { default: ProjectPage } = await import('./ProjectPage.vue');
    await show(ProjectPage, { pinia, at: '/projects/p1', routes: [{ path: '/projects/:project', component: { template: '<div />' } }] });
    expect(document.querySelector('[role="status"][aria-label="Loading"]')).not.toBeNull();
    expect(document.body.textContent).not.toContain('Project not found');
  });

  it('leaves the choice of the other pages as it is', async () => {
    const { router } = await openProject({ pinia });
    expect(useProjectsStore().view).toBe('p1');
    await router.push('/board');
    await settle();
    expect(useProjectsStore().view).toBe('*');
  });
});

describe('the conversation', () => {
  it('is the chat of the project that was used last', async () => {
    await openProject({ pinia, chats: chats(), answers: says({ a: 'About the rail', b: 'Rows are doubled', c: 'A day is missing' }) });
    expect(messages()).toBe('Rows are doubled');
  });

  it('is the one that the address names, or a new one', async () => {
    const { router } = await openProject({ pinia, at: '/projects/p1?chat=c', chats: chats(), answers: says({ c: 'A day is missing' }) });
    expect(messages()).toBe('A day is missing');
    await router.push('/projects/p1?chat=new');
    await settle();
    expect(document.body.textContent).toContain('What should we work on?');
  });

  it('is the one of the link also when the server goes on with another one', async () => {
    const lately = { project: 'p1', updated: minutesAgo(1) };
    await openProject({ pinia, at: '/projects/p1?chat=c', chats: [aChat('b', 'Doubled rows', lately), aChat('c', 'Last day of a month', { project: 'p1' })], answers: says({ b: 'Rows are doubled', c: 'A day is missing' }) });
    expect(messages()).toBe('A day is missing');
  });

  it('is shown in its own project, where the address has another', async () => {
    const { router } = await openProject({ pinia, at: '/projects/first?chat=b', chats: chats(), answers: says({ b: 'Rows are doubled' }) });
    expect([title(), messages(), router.currentRoute.value.fullPath]).toEqual(['Reports', 'Rows are doubled', '/projects/p1?chat=b']);
  });

  it('is on the page of the first project beside its work, where it was opened there', async () => {
    const { router } = await openProject({ pinia, at: '/projects/first?view=history', chats: chats(), answers: says({ a: 'About the rail' }) });
    await press(/^Rail/, part('Chats')!);
    expect([title(), messages(), router.currentRoute.value.fullPath, openTab()]).toEqual(['General', 'About the rail', '/projects/first?chat=a', 'Work']);
  });

  it('begins with a first message, in this project', async () => {
    const server = await openProject({ pinia });
    await fill(field('Message'), 'Rows are doubled');
    await press('Send');
    expect(server.sent('POST /agent/sessions')).toEqual([{ project: 'p1' }]);
    expect(server.asked).toEqual([{ thread: 'made0', text: 'Rows are doubled' }]);
    await server.finish('Each run adds all rows again.');
    expect(messages()).toContain('Each run adds all rows again.');
  });

  it('takes what another part of the console wants to have written, and opens no window over it', async () => {
    await openProject({ pinia, at: '/projects/p1?view=history', chats: chats() });
    useChatWindowStore().begin({ text: 'Export the ' });
    await settle();
    expect([textIn(field('Message')), useChatWindowStore().open, listed()]).toEqual(['Export the ', false, []]);
    expect(document.activeElement).toBe(field('Message'));
  });
});

describe('the pane beside the conversation', () => {
  const edge = () => document.querySelector('.project-side [role="separator"]');
  const width = () => document.querySelector<HTMLElement>('.project-side')!.style.width;
  const kept = () => localStorage.getItem('wallfacer-project-side-width');
  beforeEach(() => { vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(420); });
  afterEach(() => { vi.restoreAllMocks(); });

  it('is as wide as the person pulls it, and leaves the conversation enough room', async () => {
    await openProject({ pinia });
    expect([width(), edge()!.getAttribute('aria-valuenow'), kept()]).toEqual(['', '420', null]);
    await pull(edge()!, -100);
    expect([width(), kept()]).toEqual(['520px', '520']);
    await pull(edge()!, 900);
    expect(width()).toBe('300px');
    await pull(edge()!, -2000);
    expect(width()).toBe('1040px');
    await key(edge()!, 'ArrowRight');
    expect([width(), kept()]).toEqual(['1020px', '1020']);
  });

  it('keeps that for the next visit, and has its usual width again after a double click', async () => {
    localStorage.setItem('wallfacer-project-side-width', '500');
    await openProject({ pinia });
    expect(width()).toBe('500px');
    // The presses of a double click choose nothing.
    await pull(edge()!, 0);
    edge()!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await settle();
    expect([width(), kept()]).toEqual(['', null]);
    await pull(edge()!, 0);
    expect(kept()).toBeNull();
  });

  it('has all of a narrow page, and no edge', async () => {
    localStorage.setItem('wallfacer-project-side-width', '500');
    windowIs(1000);
    await openProject({ pinia, at: '/projects/p1?tab=work' });
    expect([width(), edge()]).toEqual(['', null]);
  });
});

describe('the other chats of the project', () => {
  let history: RouterHistory | undefined;
  beforeEach(() => { window.history.replaceState(null, '', '/'); });
  afterEach(() => { history?.destroy(); history = undefined; });

  it('are behind an icon, which also leads back', async () => {
    history = createWebHistory();
    await openProject({ pinia, chats: chats(), answers: says({ b: 'Rows are doubled' }), history });
    await press('History');
    expect([listed(), part('Messages')?.closest<HTMLElement>('.talk')!.style.display]).toEqual([['Doubled rows', 'Last day of a month'], 'none']);
    const steps = window.history.length;
    await press('History');
    await expect.poll(() => location.search).toBe('');
    await settle();
    expect([listed(), window.history.length]).toEqual([[], steps]);
  });

  it('have what came of each and when it was used last', async () => {
    const made = (chat: string, id: string, status: 'waiting' | 'in_progress' | 'done') => aTask({ id, status, project: 'p1', from_chat: { chat, proposal: id } });
    await openProject({ pinia, at: '/projects/p1?view=history', tasks: [made('b', '1', 'waiting'), made('b', '2', 'in_progress'), made('b', '3', 'done'), made('c', '4', 'done')],
      chats: [aChat('b', 'Doubled rows', { project: 'p1', updated: minutesAgo(5) }), aChat('c', 'Last day', { project: 'p1', updated: minutesAgo(3 * 1440) })] });
    expect([...document.querySelectorAll('[data-chat]')].map(textsIn)).toEqual(['Doubled rows 3 tasks, 1 waiting 5m ago', expect.stringMatching(/^Last day 1 task done [A-Z][a-z]{2} \d+/)]);
  });

  it('are found by their names, and one that is pressed is the conversation', async () => {
    const { router } = await openProject({ pinia, at: '/projects/p1?view=history', chats: chats(), answers: says({ c: 'A day is missing' }) });
    await fill(field('Search chats'), 'month day');
    expect(listed()).toEqual(['Last day of a month']);
    await press(/^Last day of a month/, part('Chats')!);
    expect([messages(), router.currentRoute.value.fullPath]).toEqual(['A day is missing', '/projects/p1?chat=c']);
  });

  it('can be begun anew, renamed, cleared, moved, put away and deleted', async () => {
    const server = await openProject({ pinia, at: '/projects/p1?view=history', chats: chats(), answers: {
      ...says({ b: 'Rows are doubled' }), 'DELETE /agent/messages': { status: 'cleared' }, 'POST /projects/{project}/work': null, 'DELETE /agent/sessions/{id}': null,
    } });
    await choose('More for “Doubled rows”', 'Rename');
    await fill(field('Chat name'), 'Rows twice');
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await settle();
    expect(listed()).toEqual(['Rows twice', 'Last day of a month']);

    await choose('More for “Rows twice”', 'Clear');
    await press('Clear', document.querySelector('[role="alertdialog"]')!);
    expect(server.calls.filter((c) => c.call === 'DELETE /agent/messages').map((c) => c.query)).toEqual([{ thread: 'b' }]);

    await choose('More for “Rows twice”', 'Move to General');
    expect(server.sent('POST /projects/first/work')).toEqual([{ chats: ['b'] }]);

    await choose('More for “Last day of a month”', 'Archive');
    expect(listed()).toEqual(['Rows twice']);
    await press(/^Archived/);
    await press('Delete “Last day of a month”');
    await press('Delete', document.querySelector('[role="alertdialog"]')!);
    expect(server.calls.some((c) => c.call === 'DELETE /agent/sessions/c')).toBe(true);

    await press('New chat');
    expect([listed(), useChatStore().open]).toEqual([[], 'new']);
  });

  it('are left by one that is moved to another project while it is open', async () => {
    const server = await openProject({ pinia, chats: chats(), answers: says({ b: 'Rows are doubled', c: 'A day is missing' }) });
    server.state.chats = server.state.chats.map((c) => (c.id === 'b' ? { ...c, project: '' } : c));
    await useChatStore().list.reload();
    await settle();
    expect([title(), messages()]).toEqual(['Reports', 'A day is missing']);
  });
});

describe('the project itself', () => {
  it('has how much of it is done beside its name, with what is in the archive and without routines', async () => {
    const task = (id: string, status: 'done' | 'backlog' | 'cancelled', over = {}) => aTask({ id, status, project: 'p1', ...over });
    const { calls } = await openProject({ pinia, answers: { 'GET /tasks/archived': { tasks: [], next: '', total: 3 } }, tasks: [
      task('a', 'done'), task('b', 'done'), task('c', 'backlog'), task('d', 'cancelled'), task('r', 'backlog', { kind: 'routine' }), aTask({ id: 'other', status: 'done' }),
    ] });
    expect(head()).toContain('5 of 6 done');
    expect(calls.find((c) => c.call === 'GET /tasks/archived')!.query).toMatchObject({ project: 'p1', status: 'done' });
  });

  it('is renamed in the bar', async () => {
    const server = await openProject({ pinia, answers: { 'PATCH /projects/{project}': { ...REPORTS, name: 'Monthly report' } } });
    await choose('Project actions', 'Rename');
    await fill(field('Project name'), 'Monthly report');
    field('Project name').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await settle();
    expect([server.sent('PATCH /projects/p1'), title()]).toEqual([[{ name: 'Monthly report' }], 'Monthly report']);
  });

  it('has its goal in the dialog of the project', async () => {
    await openProject({ pinia });
    await choose('Project actions', 'Goal…');
    expect(useProjectsStore().editing).toEqual({ id: 'p1' });
  });

  it('is closed, which the page says until it is reopened, and the first one cannot be', async () => {
    const server = await openProject({ pinia, answers: { 'PATCH /projects/{project}': ({ closed }: { closed: boolean }) => ({ ...REPORTS, ...(closed && { closed: '2026-12-01T10:00:00Z' }) }) } });
    await choose('Project actions', 'Close project');
    expect(head()).toContain('Closed');
    expect(document.body.textContent).toContain('This project is closed');
    expect(() => control('New task')).toThrow();
    await press('Reopen', part('Chat')!);
    expect([server.sent('PATCH /projects/p1'), head()]).toEqual([[{ closed: true }, { closed: false }], expect.not.stringContaining('Closed')]);
    await server.router.push('/projects/first');
    await settle();
    await press('Project actions');
    expect([...document.querySelectorAll('[role="menuitem"]')].map(textsIn)).toEqual(['Rename', 'Goal…']);
  });

  it('says why it was not changed', async () => {
    await openProject({ pinia });
    await choose('Project actions', 'Close project');
    expect(alerts().join()).toContain('The project was not closed.');
  });
});

describe('what is begun or chosen in one project', () => {
  const goToProject = async (router: Router, path: string) => { await router.push(path); await settle(); };

  it('stays there: a message that was not sent', async () => {
    const { router } = await openProject({ pinia });
    await fill(field('Message'), 'Rows are doubled');
    await goToProject(router, '/projects/first');
    expect(textIn(field('Message'))).toBe('');
    await fill(field('Message'), 'Where do we begin?');
    await goToProject(router, '/projects/p1');
    expect(textIn(field('Message'))).toBe('Rows are doubled');
  });

  it('stays there: a note that was not added', async () => {
    const { router } = await openProject({ pinia, at: '/projects/p1?tab=notes' });
    await fill(field('New note'), 'The last day is missing');
    await goToProject(router, '/projects/first?tab=notes');
    expect(textIn(field('New note'))).toBe('');
    await goToProject(router, '/projects/p1?tab=notes');
    expect(textIn(field('New note'))).toBe('The last day is missing');
  });

  it('stays there: the part of the page that is open', async () => {
    const { router } = await openProject({ pinia });
    await goTo('Notes');
    await goToProject(router, '/projects/first');
    expect(openTab()).toBe('Work');
    await goToProject(router, '/projects/p1');
    expect(openTab()).toBe('Notes');
  });
});

describe('without the room for both', () => {
  beforeEach(() => { windowIs(1000); });

  it('has the conversation as the first of its tabs, and the number of what waits at the work', async () => {
    const { router } = await openProject({ pinia, chats: chats(), answers: says({ b: 'Rows are doubled' }), tasks: [aTask({ id: 'a', title: 'Export', status: 'waiting', project: 'p1' })] });
    expect([...document.querySelectorAll('[role="tab"]')].map(textsIn)).toEqual(['Chat', 'Work 1', 'Plan', 'Notes']);
    expect([openTab(), messages(), part('Waiting')]).toEqual(['Chat', 'Rows are doubled', null]);
    await goTo('Work');
    expect([textsIn(part('Waiting')!), router.currentRoute.value.fullPath, part('Chat')!.style.display]).toEqual([expect.stringContaining('Export'), '/projects/p1?tab=work', 'none']);
    await goTo('Chat');
    expect([part('Waiting'), router.currentRoute.value.fullPath, part('Chat')!.style.display]).toEqual([null, '/projects/p1', '']);
  });

  it('goes to the conversation for what begins there', async () => {
    await openProject({ pinia, at: '/projects/p1?tab=plan' });
    await press('New spec');
    expect([openTab(), document.activeElement]).toEqual(['Chat', field('Message')]);
  });

  it('has the other chats in the menu of a phone, and the way to the projects at the left', async () => {
    windowIs(390);
    await openProject({ pinia, chats: chats(), beside: BottomBar });
    expect(control('Projects', document.querySelector('header')!).getAttribute('href')).toBe('/projects');
    await choose('More actions', 'History');
    expect([listed(), partAtBottom()]).toEqual([['Doubled rows', 'Last day of a month'], undefined]);
    await press('Chat', document.querySelector('nav')!);
    expect([listed(), partAtBottom()]).toEqual([[], 'Chat']);
  });

  it('has its parts in the bar at the foot of a phone, and beside that what begins in the open one', async () => {
    windowIs(390);
    const { router } = await openProject({ pinia, beside: BottomBar, tasks: [aTask({ id: 'a', title: 'Export', status: 'waiting', project: 'p1' })] });
    expect([partsAtBottom(), partAtBottom()]).toEqual([['Chat', 'Work, 1 waiting', 'Plan', 'Notes'], 'Chat']);
    expect(() => control('New task')).toThrow();
    await press('Work, 1 waiting');
    expect([textsIn(part('Waiting')!), router.currentRoute.value.fullPath, partAtBottom()]).toEqual([expect.stringContaining('Export'), '/projects/p1?tab=work', 'Work, 1 waiting']);
    await press('New task');
    expect(useUiStore().newTask).toBe(true);
    await press('Notes');
    expect(document.querySelector('.foot-button'), 'the field there is what begins one').toBeNull();
  });

  it('has the filter of a phone in place of the bar, and a button that ends it', async () => {
    windowIs(390);
    await openProject({ pinia, at: '/projects/p1?tab=work', beside: BottomBar, tasks: [aTask({ id: 'a', title: 'Export', status: 'waiting', project: 'p1' })] });
    await choose('More actions', 'Filter');
    await fill(field('Filter work'), 'nothing');
    expect(part('Waiting')).toBeNull();
    await press('Close filter');
    expect([document.querySelector('header input'), textsIn(part('Waiting')!)]).toEqual([null, expect.stringContaining('Export')]);
  });
});

describe('a workspace with one project', () => {
  it('has a page for it with all that there is', async () => {
    const { router } = await openProject({ pinia, at: '/projects/first', chats: [aChat('a', 'Rail')], tasks: [aTask({ id: 'a', title: 'Export', status: 'waiting' })] });
    useProjectsStore().tell([{ id: '', name: 'General', goal: '' }]);
    await settle();
    expect([title(), textsIn(part('Waiting')!), router.currentRoute.value.path]).toEqual(['General', expect.stringContaining('Export'), '/projects/first']);
    await withProjects();
  });

  it('opens it in place of a list with one row, which only a phone has, since the way to the other pages is there', async () => {
    const opens = async (width: number) => {
      windowIs(width);
      const { router } = await show(ProjectsPage, { pinia, at: '/projects' });
      return router.currentRoute.value.path;
    };
    serveChats([], {});
    useProjectsStore().tell([{ id: '', name: 'General', goal: '' }]);
    expect([await opens(1440), await opens(390)]).toEqual(['/projects/first', '/projects']);
    await withProjects();
  });
});
