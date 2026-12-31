import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import type { Project } from '../api/types';
import type { AgentAtWork } from '../api/types.gen';
import { useChatStore } from '../chat/chats';
import ProjectDialog from '../projects/ProjectDialog.vue';
import { useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import Toaster from '../ui/Toaster.vue';
import { aChat } from '../../tests/chat';
import { anItem, inboxOf } from '../../tests/inbox';
import { settingsWith } from '../../tests/models';
import { alerts, control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { GENERAL, REPORTS, SEARCH, withProjects } from '../../tests/projects';
import { minutesAgo } from '../../tests/shipping';
import { aSpec, aTree } from '../../tests/specs';
import { aTask } from '../../tests/task';
import AppRail from './AppRail.vue';
import BottomBar from './BottomBar.vue';
import { useAgentsStore } from '../stores/agents';
import { useLiveTasks } from './useLiveTasks';
import { usePageTitle } from './usePageTitle';

const DAY = 24 * 60 * 60_000;
const daysAgo = (n: number) => new Date(Date.now() - n * DAY).toISOString();

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace();
});

const Rail = { components: { AppRail, ProjectDialog, Toaster }, props: ['collapsed'], template: '<AppRail :collapsed="!!collapsed" /><ProjectDialog /><Toaster />' };
/** The rail beside a page that is empty. */
async function rail<Call extends string>({ at = '/board', collapsed = false, projects = [SEARCH], chats = [] as ReturnType<typeof aChat>[], busy = '', answers = undefined as Answers<Call> | undefined } = {}) {
  const server = serve({ 'GET /git/status': [], 'GET /agent/sessions': { threads: chats, active_id: '', busy_thread_id: busy }, 'GET /agent/messages': [] }, answers);
  const page = await show(Rail, { pinia, props: { collapsed }, at });
  await withProjects(...projects);
  return { ...page, server };
}
const nav = () => document.querySelector('nav[aria-label="Pages"]')!;
const entry = (name: string | RegExp) => control(name, nav());
const projects = () => [...document.querySelectorAll('[data-project] a')].map((a) => a.querySelector('.nav-label')!.textContent);
const current = () => [...nav().querySelectorAll('[aria-current="page"]')].map((a) => a.querySelector('.nav-label')!.textContent);
const numbers = () => [...nav().querySelectorAll('a')].filter((a) => /\d/.test(a.querySelector('.page-sign')?.textContent ?? '')).map((a) => a.getAttribute('aria-label'));
const menuOf = () => [...document.querySelectorAll('[role="menuitem"]')].map((m) => wordsOf(m));

describe('the rail', () => {
  it('has a new chat and the search, then what is about the workspace, its projects with the first one last, the work of all, and the chats of none', async () => {
    await rail({ chats: [aChat('a', 'Rail')] });
    const groups = [...nav().querySelectorAll('.rail-group')].map((g) => [...g.querySelectorAll('h2, .nav-label')].map((l) => l.textContent));
    expect(groups).toEqual([
      ['New chat', 'Search'], ['Inbox', 'Schedule', 'Ideas', 'Library'], ['Projects', 'Reports', 'Search', 'General'], ['All projects', 'Board', 'Shipping'], ['Chats', 'Rail'],
    ]);
  });

  it('leads to its pages with a press, and marks the one on screen', async () => {
    const { router } = await rail();
    for (const [name, path] of [['Inbox', '/inbox'], ['Schedule', '/schedule'], ['Ideas', '/notes'], ['Library', '/files'], ['Reports', '/projects/p1'], ['General', '/projects/first'], ['Shipping', '/shipping']]) {
      await press(name, nav());
      expect([router.currentRoute.value.path, current()]).toEqual([path, [name]]);
    }
  });

  it('has the settings behind a gear of their own at its foot, marked while they are open', async () => {
    const { router } = await rail();
    const gear = control('Settings');
    expect(gear.getAttribute('aria-current')).toBeNull();
    gear.click();
    await settle();
    expect([router.currentRoute.value.path, gear.getAttribute('aria-current')]).toEqual(['/settings', 'page']);
    // The costs are a page of the settings, and have their own row in the menu beside it.
    await router.push('/settings?tab=analytics');
    expect(gear.getAttribute('aria-current')).toBeNull();
  });

  it.each([['Library', '/artifacts', '/files?file=/srv/app/main.go'], ['Ideas', '/whiteboard', '/notes/n1']])('leads to the page of %s that was used last, also on the next visit, and marks it on all of them', async (name, last, other) => {
    await rail({ at: last });
    expect(current()).toEqual([name]);
    document.body.replaceChildren();
    const { router } = await rail();
    await router.push('/board');
    await press(name, nav());
    expect(router.currentRoute.value.path).toBe(last);
    await router.push(other);
    expect(current()).toEqual([name]);
  });

  it('marks the project of the plan: that of the open spec, or the one that it shows', async () => {
    const { router } = await rail({ answers: { 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/a.md', {}, { project: 'p1' }), aSpec('specs/b.md')] }) } });
    await useSpecStore().fetchTree();
    const at = async (address: string) => { await router.push(address); await settle(); return current(); };
    expect(await at('/plan?spec=specs/a.md')).toEqual(['Reports']);
    expect(await at('/plan?spec=specs/b.md')).toEqual(['General']);
    expect(await at('/plan')).toEqual([]);
    useProjectsStore().show('p2');
    expect(await at('/plan?view=map')).toEqual(['Search']);
  });

  it('names the pages and the projects in a tooltip once it is folded, and keeps what they say', async () => {
    useTaskStore().replace([aTask({ id: 'b', status: 'in_progress', project: 'p2' })]);
    await rail({ collapsed: true, answers: { 'GET /api/inbox': inboxOf(anItem('a', { project: { id: 'p1', name: 'Reports' } })) } });
    expect(['Library', 'Board', /^Reports/, 'General'].map((name) => entry(name).title)).toEqual(['Library', 'Board', 'Reports', 'General']);
    expect(entry('Reports, 1 waiting').textContent).toContain('1');
    expect(entry('Search, 1 running').querySelector('.glyph')).not.toBeNull();
    control('New project', nav());
  });

  it('opens the task of an agent at work, also when it is folded', async () => {
    useConfigStore().server = settingsWith();
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress' }), aTask({ id: 'b', status: 'waiting' })]);
    const { host, router } = await rail({ collapsed: true, at: '/plan' });
    const work = [...host.querySelectorAll<HTMLElement>('.running__row')];
    expect(work.map((a) => a.title)).toEqual(['Greet\nRunning, Claude']);
    work[0].click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/board?task=a');
  });

  it('lists what else an agent works at, and opens its page', async () => {
    serve({ 'GET /git/status': [], 'GET /tasks/behind': { behind: {} } });
    openWorkspace();
    const Shell = { components: { AppRail }, setup() { useLiveTasks(); }, template: '<AppRail :collapsed="false" />' };
    const { router } = await show(Shell, { pinia, at: '/plan' });
    const tell = async (agents: AgentAtWork[]) => { FakeStream.of('/tasks/stream').send('agents', agents); await settle(); };
    await tell([{ kind: 'note', id: 'n1', name: 'Monday', activity: 'note', started_at: minutesAgo(1) }]);
    expect(textsIn(document.querySelector('[role="group"][aria-label="Running"]')!)).toBe('Running Monday Writing');
    control(/^Monday\. Writing/).click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/notes/n1');
    await tell([]);
    expect(document.querySelector('[role="group"][aria-label="Running"]')).toBeNull();
  });

  it('says what the agent of a task does until the server says that it does nothing', async () => {
    serve({ 'GET /git/status': [], 'GET /tasks/behind': { behind: {} } });
    openWorkspace();
    const Shell = { components: { AppRail }, setup() { useLiveTasks(); }, template: '<AppRail :collapsed="false" />' };
    await show(Shell, { pinia, at: '/plan' });
    const stream = FakeStream.of('/tasks/stream');
    const doing = async (event: string, data: unknown) => { stream.send(event, data); await settle(); return document.querySelector('.running__doing')?.textContent; };
    const task = aTask({ id: 'a', title: 'Greet', status: 'in_progress' });
    const works: AgentAtWork = { kind: 'task', id: 'a', activity: 'implementation', started_at: minutesAgo(1) };
    await doing('snapshot', [task]);
    expect(await doing('agents', [{ ...works, action: { tool: 'Bash', on: 'go test ./...', since: minutesAgo(1) } }])).toBe('Running go test ./...');
    expect(await doing('task-updated', { ...task, title: 'Greet all' }), 'a change of the task is another matter').toBe('Running go test ./...');
    expect(await doing('agents', [works])).toBe('Running');
  });

  it('opens the chat in which an agent answers', async () => {
    const { router } = await rail({ at: '/plan', chats: [aChat('c1', 'Release plan', { project: 'p1' })] });
    await useChatStore().list.reload();
    useAgentsStore().all = [{ kind: 'chat', id: 'c1', activity: 'agent-session', started_at: minutesAgo(1) }];
    await nextTick();
    control(/^Chat\. Answering in “Release plan”/).click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/projects/p1?chat=c1');
  });

  it('opens the search', async () => {
    await rail();
    await press('Search and run commands');
    expect(useUiStore().showPalette).toBe(true);
  });

  it('marks new tasks at the board until it was on screen', async () => {
    const tasks = useTaskStore();
    tasks.replace([aTask({ id: 'a' })]);
    const { router } = await rail({ at: '/schedule' });
    expect(entry(/^Board/).getAttribute('aria-label'), 'the first list is not news').toBeNull();
    tasks.replace([aTask({ id: 'a' }), aTask({ id: 'b' })]);
    await nextTick();
    expect(entry('Board, New tasks').querySelector('.page-sign')!.textContent).toBe('');
    await router.push('/board');
    await router.push('/schedule');
    await settle();
    expect(entry(/^Board/).getAttribute('aria-label')).toBeNull();
  });

  it('marks no task at the board that came up on the page of its project', async () => {
    const tasks = useTaskStore();
    tasks.replace([aTask({ id: 'a' })]);
    await rail({ at: '/projects/p1' });
    useProjectsStore().here = 'p1'; // as its page says
    tasks.replace([aTask({ id: 'a' }), aTask({ id: 'b', project: 'p1' })]);
    await nextTick();
    expect(entry(/^Board/).getAttribute('aria-label')).toBeNull();
    tasks.replace([...tasks.tasks, aTask({ id: 'c', project: 'p2' })]);
    await nextTick();
    expect(entry('Board, New tasks')).toBeTruthy();
  });
});

describe('the numbers', () => {
  const p1 = { id: 'p1', name: 'Reports' };
  const waiting = inboxOf(
    anItem('b', { project: p1 }), anItem('c', { project: p1 }), anItem('d'), anItem('main', { kind: 'branch', project: null }),
    anItem('far', { workspace: 'two' }), anItem('off', { workspace: 'two', project: p1 }),
  );

  it('are what waits for the person, at the Inbox and at each project, and nowhere else', async () => {
    useTaskStore().replace([aTask({ id: 'a', status: 'in_progress' })]);
    await rail({ answers: { 'GET /api/inbox': waiting } });
    // Two of a project, one of the first, a branch that is of none, and two of another workspace.
    expect(numbers()).toEqual(['Inbox, 6 waiting', 'Reports, 2 waiting', 'General, 1 waiting, 1 running']);
    expect(entry(/^Inbox/).querySelector('.page-sign')!.textContent).toBe('6');
  });

  it('are the same on a phone and in the title of the tab', async () => {
    windowIs(390);
    serve({ 'GET /git/status': [], 'GET /api/inbox': waiting });
    const Frame = { components: { AppRail, BottomBar }, setup: () => usePageTitle(ref(false)), template: '<AppRail :collapsed="true" /><BottomBar />' };
    const { router } = await show(Frame, { pinia, at: '/projects/p1' });
    await withProjects();
    expect([...document.querySelectorAll('a[href="/inbox"]')].map((a) => a.getAttribute('aria-label'))).toEqual(['Inbox, 6 waiting', 'Inbox, 6 waiting']);
    expect(document.title).toMatch(/^\(6\) Reports · /);
    await router.push('/settings?tab=agents');
    await settle();
    expect(document.title).toMatch(/^\(6\) Agents · /);
  });

  it('give way to the mark that something runs, a task or an answer', async () => {
    useTaskStore().replace([aTask({ id: 'a', status: 'in_progress', project: 'p1' })]);
    await rail({ chats: [aChat('c1', 'Names', { project: 'p2' })], busy: 'c1' });
    expect(entry('Reports, 1 running').querySelector('.glyph')).not.toBeNull();
    expect(entry('Search, 1 running').querySelector('.glyph')).not.toBeNull();
    expect(entry('General').querySelector('.page-sign')).toBeNull();
    expect(numbers()).toEqual([]);
  });
});

describe('the projects', () => {
  it('are made with +, and open then', async () => {
    const made: Project = { id: 'p9', name: 'Website', goal: '' };
    const { router, server } = await rail({ answers: { 'POST /projects': made } });
    await press('New project', nav());
    await fill(field('Name'), 'Website');
    await press('Create');
    expect(server.sent('POST /projects')).toEqual([{ name: 'Website', goal: '' }]);
    expect(router.currentRoute.value.path).toBe('/projects/p9');
    expect(current()).toEqual(['Website']);
    expect(useProjectsStore().view, 'the other pages show what they showed').toBe('*');
  });

  it('are edited and closed by the menu of their row, and a closed one comes back', async () => {
    const { server, router } = await rail({ answers: { 'PATCH /projects/p1': (body: unknown) => ({ ...REPORTS, ...((body as { closed: boolean }).closed && { closed: daysAgo(0) }) }) } });
    await press('More for “Reports”');
    expect(menuOf()).toEqual(['Edit…', 'Close']);
    await press('Edit…');
    expect((field('Name') as HTMLInputElement).value).toBe('Reports');
    await press('Close', document.querySelector('[role="dialog"]')!);

    await press('More for “Reports”');
    await press('Close');
    expect(server.sent('PATCH /projects/p1')).toEqual([{ closed: true }]);
    expect(projects()).toEqual(['Search', 'General']);
    // Once there is one, + leads there too.
    await press('New project', nav());
    expect(menuOf()).toEqual(['New project…', 'Closed']);
    await press('Closed');
    expect(router.currentRoute.value.fullPath).toBe('/projects?closed=1');
    await press('Undo');
    expect(projects()).toEqual(['Reports', 'Search', 'General']);
  });

  it('are not closed when the server refuses, and the first one never', async () => {
    await rail({ answers: { 'PATCH /projects/p1': new Refusal(409, 'The project still has open tasks.') } });
    await press('More for “Reports”');
    await press('Close');
    expect(alerts().join()).toContain('The project was not closed. The project still has open tasks.');
    expect(projects()).toContain('Reports');
    document.querySelector('[data-project=""]')!.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
    await settle();
    expect(menuOf()).toEqual(['Edit…']);
  });

  it('are behind More after a month without a chat or a task, unless something waits in them', async () => {
    const old = (id: string, name: string): Project => ({ id, name, goal: '', created: daysAgo(90) });
    useTaskStore().replace([aTask({ id: 'a', project: 'task', updated_at: daysAgo(5) }), aTask({ id: 'b', project: 'waits', status: 'waiting', updated_at: daysAgo(80) }), aTask({ id: 'c', project: 'gone', updated_at: daysAgo(40) })]);
    const all = [old('chat', 'Chats'), old('gone', 'Gone'), old('task', 'Tasks'), old('waits', 'Waits'), { id: 'new', name: 'Young', goal: '', created: daysAgo(2) }];
    const { router } = await rail({ projects: all, chats: [aChat('c1', 'One', { project: 'chat', updated: daysAgo(1) })], answers: { 'GET /api/inbox': inboxOf(anItem('b', { project: { id: 'waits', name: 'Waits' } })) } });
    expect(projects()).toEqual(['Reports', 'Chats', 'Tasks', 'Waits', 'Young', 'General']);
    await press('More', nav());
    expect(projects().at(-1)).toBe('Gone');
    await press('More', nav());
    expect(projects()).not.toContain('Gone');
    await router.push('/projects/gone');
    await settle();
    expect(current()).toEqual(['Gone']);
  });

  it('do not jump on the next visit: those behind More are there from the start', async () => {
    const old: Project = { id: 'old', name: 'Old', goal: '', created: daysAgo(90) };
    useTaskStore().replace([]);
    await rail({ projects: [old] });
    expect(projects()).toEqual(['Reports', 'General']);
    const kept = { ...localStorage };
    pinia = stores();
    for (const [key, value] of Object.entries(kept)) localStorage.setItem(key, value);
    openWorkspace();
    document.body.innerHTML = '';
    serve({ 'GET /git/status': [], 'GET /agent/sessions': new Promise(() => {}) as never });
    await show(Rail, { pinia, at: '/board' });
    expect(projects()).toEqual(['Reports', 'General']);
  });

  it('has the one that every workspace has, with the way to make another', async () => {
    await rail({ projects: [] });
    useProjectsStore().tell([GENERAL]);
    await settle();
    expect(projects()).toEqual(['General']);
    control('New project', nav());
  });
});
