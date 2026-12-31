// What stands beside the conversation of a project: its work, its plan and its notes, and a task that
// is opened from there.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createWebHistory, type RouterHistory } from 'vue-router';
import type { Task } from '../api/types';
import { aBoardTask, aView } from '../../tests/board';
import { anEntry } from '../../tests/notes';
import { control, field, fill, key, press, Refusal, settle, stores, textsIn, windowIs, wordsOf } from '../../tests/page';
import { lines, openProject, openTab, part, parts, side } from '../../tests/project';
import { aChange, aPage, aRepository, minutesAgo } from '../../tests/shipping';
import { aSpec, aTree } from '../../tests/specs';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useTeamStore } from '../team/team';
import { useProjectsStore } from './projects';

let pinia: ReturnType<typeof stores>;
// It is noon: what was done two hours ago was done today.
beforeEach(() => { vi.useFakeTimers({ now: new Date().setHours(12, 0, 0, 0), toFake: ['Date'] }); pinia = stores(); windowIs(1440); });
afterEach(() => { vi.useRealTimers(); });

const hoursAgo = (n: number) => minutesAgo(n * 60);
const task = (id: string, over: Partial<Task> = {}) => aTask({ id, title: id, project: 'p1', ...over });
const withPage = (...repositories: ReturnType<typeof aRepository>[]) => ({ 'GET /shipping': aPage({ repositories }) });
const landed = (title: string, n: number, project = 'p1', over = {}) => aChange(title, n, { task: { id: title, title, project }, ...over });

describe('the work', () => {
  it('has a part for what waits, what is done now and what begins later, and none for what there is nothing of', async () => {
    await openProject({ pinia, tasks: [
      task('Export', { status: 'waiting' }), task('Hours', { status: 'in_progress', started_at: minutesAgo(4), steps: [{ name: 'Tests', started: minutesAgo(4) }] as Task['steps'] }),
      task('Report', { depends_on: ['Export'] }), task('Old', { status: 'cancelled' }), aTask({ id: 'x', title: 'Of another project', status: 'waiting' }),
    ] });
    expect(parts()).toEqual(['Waiting', 'In progress', 'Backlog']);
    expect([lines('In progress'), lines('Backlog')]).toEqual([['Running Hours Tests · 4m'], ['Not started Report After Export']]);
    expect(side()).not.toContain('Of another project');
  });

  it('says of a task whose parts work how many are done', async () => {
    await openProject({ pinia, tasks: [task('Name', { status: 'waiting', parts: { all: 3, done: 2, going: 1 } as Task['parts'] })] });
    expect(lines('In progress')).toEqual(['Running Name 2 of 3 parts · <1m']);
  });

  it('says when a task and a routine begin', async () => {
    const at = new Date(Date.now() + 40 * 24 * 3600_000);
    at.setHours(9, 0, 0, 0);
    await openProject({ pinia, tasks: [
      task('Monthly file', { kind: 'routine', routine_enabled: true, routine_next_run: at.toISOString() } as Partial<Task>),
      task('Later', { scheduled_at: at.toISOString() }), task('Two', { depends_on: ['Later', 'Monthly file'] }),
    ] });
    const day = at.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
    expect(lines('Backlog')).toEqual([expect.stringMatching(`^Not started Later ${day}.*9:00`), 'Not started Two After 2 tasks', expect.stringMatching(`^Routine Monthly file ${day}.*9:00`)]);
  });

  it('tells of what waits why, and offers its step and its changes', async () => {
    const server = await openProject({ pinia, answers: { 'GET /tasks/sizes': { sizes: { Export: { files: 2, added: 84, removed: 12 } } }, 'POST /tasks/{id}/done': {} }, tasks: [
      task('Export', { status: 'waiting', worktree_paths: { '/srv/app': '/w' }, evidence: { shown: 3, not_checked: 0 } as Task['evidence'], updated_at: minutesAgo(1) }),
      task('Round', { status: 'waiting', session_id: 's', updated_at: minutesAgo(9), result: 'Also the entries that are there already?', stop_reason: 'question' } as Partial<Task>),
    ] });
    const cards = lines('Waiting');
    expect(cards[0]).toBe('Export 3 of 3 requirements · +84 −12 Merge Changes');
    expect(control('Changes of “Export”').getAttribute('href')).toBe('/board?task=Export&tab=changes');
    await press('Merge “Export”');
    expect(server.calls.some((c) => c.call === 'POST /tasks/Export/done')).toBe(true);
  });

  it('follows the board while it is open, also a task that is moved to another project', async () => {
    await openProject({ pinia, tasks: [task('Export', { status: 'in_progress' }), task('Hours')] });
    useTaskStore().put(task('Export', { status: 'waiting' }));
    await settle();
    expect(parts()).toEqual(['Waiting', 'Backlog']);
    useTaskStore().put(task('Export', { status: 'waiting', project: '' }));
    await settle();
    expect(parts()).toEqual(['Backlog']);
  });

  it('is one quiet line while there is none', async () => {
    await openProject({ pinia });
    expect(side()).toBe('No tasks yet');
  });

  it('is found by the words of its names', async () => {
    await openProject({ pinia, tasks: [task('Export the week'), task('Round up', { status: 'waiting' })] });
    await press('Filter');
    await fill(field('Filter work'), 'week exp');
    expect(parts()).toEqual(['Backlog']);
    await fill(field('Filter work'), 'nothing');
    expect(side()).toBe('No tasks match “nothing”.');
    await key(field('Filter work'), 'Escape');
    expect(parts()).toEqual(['Waiting', 'Backlog']);
  });

  it('has the filter in the line of the tabs until it is left with nothing in it', async () => {
    await openProject({ pinia, tasks: [task('Export the week')] });
    await press('Filter');
    const filter = field('Filter work');
    expect(filter.closest('header')!.querySelector('[role="tablist"]')).toBeTruthy();
    expect(document.activeElement).toBe(filter);
    await fill(filter, 'week');
    filter.blur();
    await settle();
    expect(filter.isConnected).toBe(true);
    await fill(filter, '');
    filter.focus();
    filter.blur();
    await settle();
    expect(filter.isConnected).toBe(false);
    expect(control('Filter')).toBeTruthy();
  });

  it('gets a new task in the dialog, on this page', async () => {
    const { router } = await openProject({ pinia });
    await press('New task');
    expect([useUiStore().newTask, router.currentRoute.value.path, !!document.querySelector('[role="dialog"], dialog')]).toEqual([true, '/projects/p1', true]);
  });

  it('says so when it could not be loaded', async () => {
    await openProject({ pinia, answers: { 'GET /shipping': new Refusal(500, 'The disk is full.', 'internal') }, tasks: [task('Export')] });
    expect(side()).toContain('What has landed could not be loaded. The disk is full.');
    expect(parts()).toEqual(['Backlog']);
  });
});

describe('the work on a phone', () => {
  const TASKS = [task('Export', { status: 'waiting' }), task('Hours', { status: 'in_progress' }), task('Report')];
  const answer = withPage(aRepository({ waiting: [landed('Read entries', 2)] }));

  it('has the backlog last, below what the next release has', async () => {
    windowIs(390);
    await openProject({ pinia, at: '/projects/p1?tab=work', tasks: TASKS, answers: answer });
    expect(parts()).toEqual(['Waiting', 'In progress', 'Merged', 'Backlog']);
  });

  it('has it before that in a wide window', async () => {
    await openProject({ pinia, tasks: TASKS, answers: answer });
    expect(parts()).toEqual(['Waiting', 'In progress', 'Backlog', 'Merged']);
  });

  it('shows the backlog once it is known what stands before it, so that it does not move', async () => {
    windowIs(390);
    let say = (_: unknown) => {};
    await openProject({ pinia, at: '/projects/p1?tab=work', tasks: TASKS, answers: { 'GET /shipping': () => new Promise((done) => { say = done; }) } as never });
    expect(parts()).toEqual(['Waiting', 'In progress']);
    say(answer['GET /shipping']);
    await settle();
    expect(parts()).toEqual(['Waiting', 'In progress', 'Merged', 'Backlog']);
  });

  it('shows it as well when that could not be loaded', async () => {
    windowIs(390);
    await openProject({ pinia, at: '/projects/p1?tab=work', answers: { 'GET /shipping': new Refusal(500, 'The disk is full.', 'internal') }, tasks: TASKS });
    expect(parts()).toEqual(['Waiting', 'In progress', 'Backlog']);
  });
});

describe('what has landed', () => {
  it('is what the next release has of the project, each task once', async () => {
    await openProject({ pinia, answers: withPage(aRepository({ waiting: [
      landed('Read entries', 3, 'p1', { at: hoursAgo(2) }), landed('Sign in', 2, ''), landed('Read entries', 1, 'p1', { at: hoursAgo(60) }), aChange('fix a typo', 4),
    ] })) });
    expect(lines('Merged')).toEqual(['Merged Read entries 2h ago']);
    expect(wordsOf(part('Merged')!)).toMatch(/^Merged ?1/);
  });

  it('goes out with a press, which names the other projects that go with it', async () => {
    const server = await openProject({ pinia, answers: {
      ...withPage(aRepository({ waiting: [landed('Read entries', 2), landed('Sign in', 1, '')] })), 'GET /shipping/release': { version: 'v0.7.1', notes: '' }, 'POST /shipping/release': { tag: 'v0.7.1' },
    } });
    await press('Release', part('Merged')!);
    const dialog = document.querySelector('[role="dialog"], dialog')!;
    expect(textsIn(dialog)).toContain('Projects General, Reports');
    await press('Release v0.7.1', dialog);
    expect(server.sent('POST /shipping/release')).toMatchObject([{ folder: '/code/tally', version: 'v0.7.1' }]);
  });

  it('has the last release below it, with where it runs', async () => {
    vi.setSystemTime('2026-12-28T10:00:00Z');
    await openProject({ pinia, answers: withPage(aRepository({ waiting: [], releases: [{ tag: 'v1.4.0', at: '2026-10-02T10:00:00Z', tasks: 3, url: '', commits: 4, kinds: [], live: true }] })) });
    expect(textsIn(document.querySelector('[aria-label="Releases"]')!)).toBe('v1.4.0 Oct 2 Live');
    expect(control(/^v1\.4\.0/).getAttribute('href')).toBe('/shipping?repository=tally&tab=releases');
    expect(part('Merged')).toBeNull();
  });

  it('is what landed in the last seven days in a workspace without releases, and has no button', async () => {
    const done = (id: string, days: number) => task(id, { status: 'done', updated_at: hoursAgo(days * 24), merges: [{ at: hoursAgo(days * 24), commits: { '/srv/app': 'abc' } }] as unknown as Task['merges'], commit_hashes: { '/srv/app': 'abc' } });
    await openProject({ pinia, answers: withPage(aRepository({ folder: '/srv/app', by_tag: false, waiting: [], releases: [] })), tasks: [done('Early', 6), done('Older', 8)] });
    expect(lines('Merged')).toEqual([expect.stringMatching(/^Merged Early /)]);
    expect(() => control('Release')).toThrow();
  });

  it('stands apart for each repository, with its own button', async () => {
    await openProject({ pinia, answers: withPage(
      aRepository({ folder: '/srv/app', name: 'app', waiting: [landed('Read entries', 1)] }), aRepository({ folder: '/srv/site', name: 'site', waiting: [landed('New page', 2)] }),
      aRepository({ folder: '/srv/lib', name: 'lib', waiting: [landed('Of another', 3, '')], releases: [{ tag: 'v9.0.0', at: '2026-10-02T10:00:00Z', tasks: 3, url: '', commits: 4, kinds: [] }] }),
    ) });
    expect(parts()).toEqual(['Merged, app', 'Merged, site']);
    expect(document.querySelectorAll('.project-side button.lead')).toHaveLength(2);
    expect(side()).not.toContain('v9.0.0');
  });

  it('shows the first of many', async () => {
    await openProject({ pinia, answers: withPage(aRepository({ waiting: Array.from({ length: 60 }, (_, i) => landed(`Task ${i}`, 1)), waiting_next: 'more' })) });
    expect([lines('Merged').length, wordsOf(part('Merged')!)]).toEqual([7, expect.stringContaining('60+')]);
    await press('54 more');
    expect(lines('Merged')).toHaveLength(60);
  });
});

describe('the board of a team', () => {
  it('has the tasks of the others with who has them, and only those that the person can see', async () => {
    await openProject({ pinia, tasks: [task('Mine')] });
    useTeamStore().tell({ state: 'here', view: aView([aBoardTask('Of Bo', { project: 'p1', owner: 'bo', status: 'in_progress' }), aBoardTask('Elsewhere', { project: '', owner: 'bo' })]) });
    await settle();
    expect([lines('In progress'), lines('Backlog')]).toEqual([['Running Of Bo Bo'], ['Not started Mine']]);
  });
});

describe('the plan', () => {
  const tree = aTree({ '/srv/app': [
    aSpec('specs/a.md', { title: 'Monthly report', status: 'drafted' }, { project: 'p1', state: 'drafted' } as never), aSpec('specs/b.md', { title: 'Of General' }, { state: 'drafted' } as never),
    aSpec('specs/c.md', { title: 'Old', status: 'archived' }, { project: 'p1', state: 'archived' } as never),
  ] });

  it('has the specs of the project with the next step of each', async () => {
    const server = await openProject({ pinia, at: '/projects/p1?tab=plan', answers: { 'GET /specs/tree': tree } });
    expect([parts(), lines('Drafted')]).toEqual([['Drafted'], ['Drafted Monthly report Validate']]);
    await press('Monthly report');
    expect([server.router.currentRoute.value.fullPath, useProjectsStore().view]).toEqual(['/plan?spec=specs/a.md', 'p1']);
  });

  it('leads to the list of all projects and to the map', async () => {
    const { router } = await openProject({ pinia, at: '/projects/p1?tab=plan', answers: { 'GET /specs/tree': tree } });
    await press('Plan actions');
    await press('Map');
    expect([router.currentRoute.value.fullPath, useProjectsStore().view]).toEqual(['/plan?view=map', 'p1']);
    await router.push('/projects/p1?tab=plan');
    await settle();
    await press('Plan actions');
    await press('All projects');
    expect([router.currentRoute.value.fullPath, useProjectsStore().view]).toEqual(['/plan?view=list', '*']);
  });

  it('is one quiet line while there is no spec', async () => {
    await openProject({ pinia, at: '/projects/p1?tab=plan' });
    expect(side()).toBe('No specs yet');
  });
});

describe('the notes', () => {
  const notes = { 'GET /notes': (_: unknown, url: URL) => ({ notes: [anEntry({ id: 'n1', name: 'Call with the accountant', project: 'p1', at: hoursAgo(1.2), open: 2 }), anEntry({ id: 'n2', name: 'Planning' })].filter((n) => !url.searchParams.get('q') || n.name.includes(url.searchParams.get('q')!)) }) };

  it('are those of the project', async () => {
    await openProject({ pinia, at: '/projects/p1?tab=notes', answers: notes });
    expect([...document.querySelectorAll('.project-side li')].map(textsIn)).toEqual(['Call with the accountant 2 proposals · 1h ago']);
    expect(control(/^Call with/).getAttribute('href')).toBe('/notes/n1');
  });

  it('get another one from the field that "+" opens, in this project', async () => {
    const server = await openProject({ pinia, at: '/projects/p1?tab=notes', answers: { ...notes, 'POST /notes': { id: 'n3' } } });
    expect(() => field('New note')).toThrow();
    await press('New note');
    expect(document.activeElement).toBe(field('New note'));
    await fill(field('New note'), 'The file on the 1st');
    await press('Save');
    expect(server.sent('POST /notes')).toEqual([{ project: 'p1', text: 'The file on the 1st' }]);
    expect(() => field('New note')).toThrow();
  });

  it('begin with the field where there is none', async () => {
    await openProject({ pinia, at: '/projects/p1?tab=notes' });
    expect([!!field('New note'), side()]).toEqual([true, expect.stringContaining('No notes yet')]);
  });
});

describe('a task that is opened from the page', () => {
  let history: RouterHistory;
  beforeEach(() => { window.history.replaceState(null, '', '/'); history = createWebHistory(); });
  afterEach(() => history.destroy());
  const over = () => document.querySelector('.open-task')?.getAttribute('aria-label');
  const back = () => document.querySelector<HTMLElement>('.topbar__over')!;
  const comes = (to: string) => expect.poll(() => location.pathname + location.search).toBe(to).then(settle);

  it('is a panel at the right, over the pane beside the conversation, which can still be used', async () => {
    windowIs(1400);
    await openProject({ pinia, history, at: '/projects/p1?tab=work', tasks: [task('Export')] });
    await press('Export');
    expect([over(), document.querySelector('main.project')!.matches('[inert]'), document.querySelector('.project-side')!.matches('[inert]')]).toEqual(['Export', false, true]);
    await press('Close', document.querySelector('.open-task')!);
    await comes('/projects/p1?tab=work');
    expect([openTab(), document.querySelector('.project-side')!.matches('[inert]')]).toEqual(['Work', false]);
  });

  it('lies over all of it, and the way back names the project and leads to the same tab, as it was left', async () => {
    windowIs(1000);
    const many = Array.from({ length: 5 }, (_, i) => task(`Task ${i}`));
    const { router } = await openProject({ pinia, history, at: '/projects/p1?tab=work', tasks: many });
    await press('Task 3');
    const scroller = document.querySelector<HTMLElement>('.project-side__scroll')!;
    expect([over(), wordsOf(back()), location.pathname + location.search]).toEqual(['Task 3', 'Reports', '/projects/p1?task=Task+3']);
    expect(document.querySelector('main.project')!.matches('[inert]')).toBe(true);
    back().click();
    await comes('/projects/p1?tab=work');
    expect([over(), openTab(), document.querySelector('.project-side__scroll') === scroller, router.currentRoute.value.query.task]).toEqual([undefined, 'Work', true, undefined]);
  });

  it('has its own tabs, which change nothing below', async () => {
    windowIs(1000);
    await openProject({ pinia, history, at: '/projects/p1?tab=work', tasks: [task('Export', { status: 'waiting', worktree_paths: { '/srv/app': '/w' } })], answers: { 'GET /tasks/{id}/diff': { diff: '', files: [] } } as never });
    await press('Changes of “Export”');
    expect(location.search).toBe('?task=Export&tab=changes');
    expect(part('Waiting')).not.toBeNull();
    back().click();
    await comes('/projects/p1?tab=work');
    expect(openTab()).toBe('Work');
  });
});
