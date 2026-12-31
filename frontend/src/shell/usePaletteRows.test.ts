import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Task } from '../api/types';
import { useSpecStore } from '../stores/specs';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { alerts, fill, key, press, Refusal, settle } from '../../tests/page';
import { TASKS, chat, event, field, groups, look, menu, note, openSearch, rowOf, says, selected, task } from '../../tests/search';
import { toTask } from '../../tests/task';

const state = (title: string) => rowOf(title).querySelector('[role="img"]')?.getAttribute('aria-label');
const said = () => document.querySelector('[role="dialog"] [role="status"]');
const nothing = () => said()?.textContent;
/** Until the server has answered what a list asked for at once. */
const later = async () => { await new Promise((r) => { setTimeout(r, 5); }); await settle(); };
const choose = (name: string) => press(name, document.querySelector('[role="radiogroup"]')!);

describe('the search before anything is typed', () => {
  it('shows what needs the person, what goes on, what was changed last, and where work begins', async () => {
    await openSearch({
      tasks: [...TASKS, task('cccccccc', 'Sum the hours', 'failed', 6), task('dddddddd', 'Sign out', 'in_progress', 1)],
      chats: [chat('one', 'Names of the parts', 3), chat('two', 'Columns', 2), chat('old', 'Put away', 8, { archived: true })],
      busy: 'two',
    });
    expect(groups()).toEqual({
      Waiting: ['Sum the hours', 'Fix the rail'],
      Running: ['Columns', 'Sign out'],
      Recent: ['Ship the sheet', 'Names of the parts'],
      Actions: ['New task', 'New chat', 'Open folder…'],
    });
  });

  it('says beside the name of a state why a task has it, or for how long, and elsewhere the state in words', async () => {
    const hooks = [{ id: 'h', name: 'Every command is documented', moment: 'done', outcome: 'failed', ended: '2026-09-05T10:00:00Z' }] as never;
    await openSearch({ tasks: [
      ...TASKS, task('cccccccc', 'Sum the hours', 'failed', 6, { failure_category: 'timeout' }), task('ffffffff', 'Document it', 'waiting', 5, { hooks }),
      task('eeeeeeee', 'Rename it', 'waiting', 4, { alone: 5, inbox: [toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2' }, asks: true })] }),
      task('dddddddd', 'Sign out', 'in_progress', 1, { started_at: new Date(Date.now() - 150_000).toISOString() }),
    ], busy: 'one' });
    expect([state('Fix the rail'), says('Fix the rail')]).toEqual(['Waiting', expect.stringMatching(/^Fix the rail · Ready to review · \S/)]);
    expect(says('Document it')).toContain('· “Every command is documented” failed ·');
    expect(says('Rename it')).toContain('· Paused after 5 turns ·');
    expect([state('Sum the hours'), says('Sum the hours')]).toEqual(['Failed', expect.stringContaining('· Timed out ·')]);
    expect([state('Sign out'), says('Sign out')]).toEqual(['Running', expect.stringMatching(/ · 2m 3\ds$/)]);
    expect([state('Names of the parts'), says('Names of the parts')]).toEqual(['Running', 'Names of the parts · Answering']);
    expect(state('Ship the sheet')).toBe('Not started');
    await fill(field(), 'fix the rail');
    expect(says('Fix the rail')).toMatch(/^Fix the rail · Waiting · \S/);
  });

  it('shows no group without rows, and nothing that needs a workspace while none is open', async () => {
    await openSearch({ tasks: [], chats: [], workspace: '' });
    expect(groups()).toEqual({ Actions: ['Open folder…'] });
    await fill(field(), 'settings');
    expect(groups().Actions).toEqual(['Settings']);
  });

  it('says how many there are when it shows only the first', async () => {
    await openSearch({ tasks: Array.from({ length: 9 }, (_, i) => task(`waiting${i}`, `Task ${i}`, 'waiting', i + 1)) });
    expect(groups()['Waiting · 6 of 9']).toEqual(['Task 8', 'Task 7', 'Task 6', 'Task 5', 'Task 4', 'Task 3']);
  });

  it('asks for the chats each time it opens', async () => {
    const { server } = await openSearch();
    await key(field(), 'Escape');
    server.state.chats = [chat('new', 'Made elsewhere', 9)];
    useUiStore().showPalette = true;
    await settle();
    expect(groups().Recent).toContain('Made elsewhere');
  });
});

describe('a type without a text', () => {
  it('shows its things, the newest first', async () => {
    await openSearch({
      chats: [chat('one', 'Older', 3), chat('two', 'Newer', 4)],
    });
    const shown: Record<string, string[]> = {};
    for (const name of ['Tasks', 'Chats', 'Specs', 'Files', 'Artifacts', 'Routines', 'Agents']) {
      await choose(name);
      expect(Object.keys(groups())).toEqual([name]);
      Object.assign(shown, groups());
    }
    expect(shown).toEqual({
      Tasks: ['Fix the rail', 'Ship the sheet'], Chats: ['Newer', 'Older'], Specs: ['Alpha'], Files: ['style.css', 'week.html'], Artifacts: ['Release plan'], Routines: ['Nightly audit'],
      Agents: ['Implement', 'Careful change', 'Planner'],
    });
    await choose('Docs');
    expect(groups().Docs).toContain('The map of the plan');
  });

  it('asks the server for the notes and the events only then', async () => {
    const { server } = await openSearch({ answers: { 'GET /notes': { notes: [note('n1', 'Weekly planning'), note('n2', 'Recording of Dec 21, 10:00')] }, 'GET /api/schedule/search': [event('e1', 'Review', 4)] } });
    const asked = () => server.calls.filter((c) => /notes|schedule/.test(c.call)).map((c) => [c.call, c.query.q ?? '']);
    await later();
    expect(asked()).toEqual([]);
    await choose('Notes');
    await later();
    expect(groups()).toEqual({ Notes: ['Weekly planning', 'Recording of Dec 21, 10:00'] });
    await choose('Events');
    await later();
    expect(groups()).toEqual({ Events: ['Review'] });
    expect(asked()).toEqual([['GET /notes', ''], ['GET /api/schedule/search', '']]);
  });

  it('says in one sentence that there are none', async () => {
    await openSearch({ tasks: [], chats: [], answers: { 'GET /files': { files: [] }, 'GET /pages': { pages: [] }, 'GET /specs/tree': { groups: [] }, 'GET /api/flows': [], 'GET /api/agents': [] } });
    const said: unknown[] = [];
    for (const name of ['Tasks', 'Chats', 'Specs', 'Files', 'Artifacts', 'Routines', 'Agents', 'Notes', 'Events']) { await choose(name); await later(); said.push(nothing()); }
    expect(said).toEqual([
      'No tasks yet.', 'No chats yet.', 'No specs yet.', 'No files yet.', 'No artifacts yet.', 'No routines yet.', 'No agents yet.', 'No notes yet.', 'No events.',
    ]);
  });

  it('says why its things could not be loaded, and not that there are none', async () => {
    await openSearch({ answers: { 'GET /files': new Refusal(500, 'The disk is gone.') } });
    expect(alerts()).toEqual([]);
    await choose('Files');
    expect(alerts()).toEqual(['The files could not be loaded. The disk is gone.']);
    expect(nothing()).toBeUndefined();
  });

  it('says why the notes could not be loaded', async () => {
    await openSearch({ answers: { 'GET /notes': new Refusal(500, 'The notes could not be read.') } });
    await choose('Notes');
    await later();
    expect(alerts()).toEqual(['The notes could not be loaded. The notes could not be read.']);
    expect(nothing()).toBeUndefined();
  });

  it('says that its things are on their way', async () => {
    const never = () => new Promise<never>(() => {});
    await openSearch({ answers: { 'GET /files': never, 'GET /notes': never } });
    for (const name of ['Files', 'Notes']) {
      await choose(name);
      expect(said()?.getAttribute('aria-label')).toBe('Loading');
    }
  });
});

describe('the search for a text', () => {
  it('shows what it finds by its type, or only the type that is chosen', async () => {
    await openSearch({
      tasks: [task('aaaaaaaa', 'Alpha task', 'done', 4), task('eeeeeeee', 'Alpha routine', 'backlog', 9, { kind: 'routine', routine_interval_seconds: 86400 })],
      chats: [chat('one', 'Alpha chat', 3)],
      answers: { 'GET /files': { files: ['app/docs/alpha.css'] }, 'GET /api/docs-search': [{ slug: 'guide/board', title: 'Board', snippet: 'the alpha of it' }] },
    });
    useWorkspacesStore().workspaces = [{ id: 'two', name: 'Alpha space', folders: ['/srv/alpha'] }] as never;
    await look('alpha');
    expect(Object.entries(groups())).toEqual([
      ['Tasks', ['Alpha task']], ['Chats', ['Alpha chat']], ['Specs', ['Alpha']], ['Files', ['alpha.css']],
      ['Routines', ['Alpha routine']], ['Actions', ['Open workspace Alpha space']], ['Docs', ['Board']],
    ]);
    await choose('Chats');
    expect(groups()).toEqual({ Chats: ['Alpha chat'] });
  });

  it('finds a file by its own name and path, not by the folder of the workspace', async () => {
    await openSearch({ answers: { 'GET /files': { files: ['app/docs/map.css', 'app/main.go'] } } });
    await look('app');
    expect(groups().Files).toBeUndefined();
    await look('docs');
    expect(groups().Files).toEqual(['map.css']);
    await look('app/');
    expect(groups().Files).toEqual(['map.css', 'main.go']);
  });

  it.each([
    ['nightly', 'Nightly audit', '/board?task=eeeeeeee'], ['names of', 'Names of the parts', '/chat?chat=one'], ['alpha', 'Alpha', '/plan?spec=specs/a.md'],
    ['style.css', 'style.css', '/files?file=/srv/app/style.css'], ['map of the plan', 'The map of the plan', '/docs/guide/plan-map'],
    ['comes first', 'Careful change', '/settings?tab=agents&workflow=careful'], ['planner', 'Planner', '/settings?tab=agents&agent=planner'],
  ])('for “%s” opens %s where it lives', async (text, title, address) => {
    const { router } = await openSearch();
    await fill(field(), text);
    rowOf(title).click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe(address);
  });

  it.each([
    ['Workspace settings', '/settings?tab=workspace'], ['Instructions', '/settings?tab=prompts'],
  ])('opens the page %s of the settings', async (title, address) => {
    const { router } = await openSearch();
    await fill(field(), title.toLowerCase());
    rowOf(title).click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe(address);
  });

  it('finds pages and commands, and shows the keys that do the same', async () => {
    const { router } = await openSearch();
    await fill(field(), 'usage');
    expect(groups().Actions).toEqual(['Usage']);
    await fill(field(), 'keyboard shortcuts');
    expect(rowOf('Shortcuts').querySelector('kbd')?.textContent).toBe('?');
    await fill(field(), 'new chat');
    await key(field(), 'Enter');
    expect(router.currentRoute.value.path).toBe('/chat');
  });

  it('runs the command whose name begins with the text, whatever else has its words', async () => {
    await openSearch({
      tasks: [task('aaaaaaaa', 'Open folder in the menu', 'waiting', 4)],
      answers: { 'GET /api/docs-search': [{ slug: 'guide/workspaces', title: 'Workspaces', snippet: 'Open folder… opens the window' }] },
    });
    await look('Open fol');
    expect(Object.keys(groups())).toEqual(['Actions', 'Tasks', 'Docs']);
    expect(selected()).toBe('Open folder…');
    await look('folder');
    expect(Object.keys(groups())).toEqual(['Tasks', 'Actions', 'Docs']);
  });

  it('goes on to choosing a folder, also for the words "new workspace"', async () => {
    await openSearch();
    await fill(field(), 'new workspace');
    expect(selected()).toBe('Open folder…');
    await key(field(), 'Enter');
    expect(useUiStore().showWorkspaces).toBe(true);
    expect(useUiStore().folderWanted).toBe(true);
  });

  it('names the folder of a spec when two folders have one at the same path', async () => {
    const spec = (title: string) => ({ path: 'specs/a.md', spec: { title, status: 'drafted' as const }, children: [] });
    const { router } = await openSearch({ answers: { 'GET /specs/tree': { groups: [
      { workspace: '/srv/app', label: 'app', nodes: [spec('Alpha')] }, { workspace: '/srv/web', label: 'web', nodes: [spec('Alpine')] },
    ] } } });
    await fill(field(), 'alpine');
    await key(field(), 'Enter');
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/a.md', folder: '/srv/web' });
  });

  it('shows the place in the text where it was found, and marks it', async () => {
    await openSearch({ tasks: [task('aaaaaaaa', 'Ship', 'backlog', 4, { prompt: `${'word '.repeat(30)}a\nneedle here` })] });
    await fill(field(), 'needle');
    expect(says('Ship')).toMatch(/…word (word )+a needle here$/);
    expect(rowOf('Ship').querySelector('mark')?.textContent).toBe('needle');
    await fill(field(), 'ship');
    expect(says('Ship')).not.toContain('word');
  });

  it('marks the words in a name, and shows a text without the marks of Markdown', async () => {
    await openSearch({
      tasks: [task('aaaaaaaa', 'Reports by tag', 'backlog', 4), task('bbbbbbbb', 'Hours', 'backlog', 4, { prompt: 'Add `tally week --by tag`:\n\n- **reads** the notes' })],
      answers: { 'GET /tasks/search': [{ ...task('cccccccc', 'Sweep', 'done', 3, { archived: true }), matched_field: 'oversight', snippet: '…ly` says **reads** and `tal…' }] },
    });
    await look('re');
    expect(groups().Tasks).toEqual(['Reports by tag', 'Hours', 'Sweep']);
    expect(rowOf('Reports by tag').querySelector('.palette-title mark')?.textContent).toBe('Re');
    expect(says('Hours')).toMatch(/…tally week --by tag: reads the notes$/);
    expect(says('Sweep')).toMatch(/…ly says reads and tal…$/);
  });

  it('finds and marks up to three letters only where a word begins', async () => {
    const tasks = [task('aaaaaaaa', 'Are there three addresses', 'backlog', 4), task('bbbbbbbb', 'There is a report', 'backlog', 5), task('cccccccc', 'Hours', 'backlog', 3, { prompt: 'Are they there? Then retry.' })];
    await openSearch({ tasks });
    /** The words that have a mark, and where in them it is. */
    const marked = (title: string) => [...rowOf(title).querySelectorAll('mark')].map((mark) => {
      const line = document.createRange();
      line.setStartBefore(mark);
      line.setEndAfter(mark.parentElement!.lastChild!);
      return `${mark.textContent}|${line.toString().slice(mark.textContent!.length).split(' ')[0]}`;
    });
    await fill(field(), 're');
    expect(groups().Tasks).toEqual(['There is a report', 'Hours']);
    expect([marked('There is a report'), marked('Hours')]).toEqual([['re|port'], ['re|try.']]);
    await fill(field(), 'addr');
    expect(marked('Are there three addresses')).toEqual(['addr|esses']);
    await fill(field(), 'here');
    expect(groups().Tasks).toEqual(['There is a report', 'Are there three addresses', 'Hours']);
  });

  it('adds archived tasks and the text of the docs from the server', async () => {
    await openSearch({ answers: {
      'GET /tasks/search': [
        task('bbbbbbbb', 'Fix the rail', 'waiting', 5),
        { ...task('cccccccc', 'Sweep', 'done', 3, { archived: true }), matched_field: 'oversight', snippet: 'the rail &lt;b&gt; &amp; more' },
        { ...task('ffffffff', 'Rail check', 'backlog', 2, { kind: 'routine', routine_interval_seconds: 3600 }), matched_field: 'title', snippet: 'Rail check' },
      ] as Task[],
      'GET /api/docs-search': [{ slug: 'guide/usage', title: 'Usage Guide', snippet: 'about the rail' }],
    } });
    await look('rail');
    expect(groups()).toMatchObject({ Tasks: ['Fix the rail', 'Sweep'], Routines: ['Rail check'], Docs: ['Usage Guide'] });
    expect(says('Sweep')).toMatch(/^Sweep · Archived · .*the rail <b> & more$/);
    expect(rowOf('Sweep').querySelector('mark')?.textContent).toBe('rail');
    const mark = rowOf('Sweep').querySelector('.palette-icon svg')!;
    expect([mark.getAttribute('aria-label'), mark.getAttribute('style')]).toEqual(['Done', 'color: var(--ink-4);']); // in grey, for what is put away
    expect(rowOf('Usage Guide').querySelector('.palette-snippet')?.textContent).toBe('about the rail');
    expect(says('Rail check')).toBe('Rail check · Every hour · Paused');
  });

  afterEach(() => { vi.useRealTimers(); });

  it('shows the notes and the events that the server finds, with what the title does not say', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: Date.parse('2026-09-01T10:00:00Z') });
    const { server } = await openSearch({ answers: {
      'GET /notes': { notes: [
        note('n1', 'Weekly planning', { people: ['Ada', 'Chen'], about: 'We **moved** the export.' }), note('n2', 'Ada and the rail', { people: ['Ada', 'Mo'], about: 'It bends.' }), note('n3', 'Rail', { about: 'Nobody came.' }),
      ] },
      'GET /api/schedule/search': [
        event('e1', 'Review', 4, { place: 'Room 12', people: [{ name: 'Ada Meier', me: true }, { name: 'Ada Lovelace', email: 'ada@example.com' }] }),
        event('e2', 'Lunch with Ada', 5, { place: 'Corner' }),
      ],
    } });
    await look('ada');
    expect(server.calls.filter((c) => /notes|schedule/.test(c.call)).map((c) => [c.call, c.query.q])).toEqual([['GET /notes', 'ada'], ['GET /api/schedule/search', 'ada']]);
    expect(groups()).toMatchObject({ Notes: ['Weekly planning', 'Ada and the rail', 'Rail'], Events: ['Review', 'Lunch with Ada'] });
    expect(says('Weekly planning')).toMatch(/· \w+ \d+.*Ada, Chen$/);
    expect(says('Ada and the rail')).toMatch(/^Ada and the rail · \w+ \d+ · It bends\.$/);
    expect(says('Rail')).toMatch(/Nobody came\.$/); // it stands further down in the note
    expect(says('Review')).toMatch(/^Review · .*Sep 4.*Ada Lovelace ada@example.com$/);
    expect(says('Review')).not.toMatch(/Meier|Room/);
    expect(says('Lunch with Ada')).not.toContain('Corner');
    await look('room review ada');
    expect(says('Review')).toMatch(/Room 12 · Ada Lovelace ada@example.com$/);
  });

  it('opens a note, and an event on its day', async () => {
    const answers = {
      'GET /notes': { notes: [note('n/1', 'Weekly planning')] },
      'GET /api/schedule/search': [event('e1', 'Review', 4), event('e2', 'Holiday', 7, { start: '2026-09-07T00:00:00+14:00', all_day: true })],
    };
    for (const [title, address] of [['Weekly planning', '/notes/n%2F1'], ['Review', '/schedule?view=week&day=2026-09-04&event=e1&at=2026-09-04T10:00:00'], ['Holiday', '/schedule?view=week&day=2026-09-07&event=e2&at=2026-09-07T00:00:00%2B14:00']]) {
      document.body.replaceChildren();
      const { router } = await openSearch({ answers });
      await look('e');
      rowOf(title).click();
      await settle();
      expect(router.currentRoute.value.fullPath).toBe(address);
    }
  });

  it('names everything that was not searched', async () => {
    const broken = new Refusal(500, 'broken');
    await openSearch({ answers: { 'GET /tasks/search': broken, 'GET /notes': broken, 'GET /api/schedule/search': broken, 'GET /api/docs-search': broken } });
    await look('rail');
    expect(alerts()).toEqual(['Could not search archived tasks, notes, events and docs. The server did not respond.']);
  });

  it('shows the tags of a task found by them as the board does', async () => {
    await openSearch({ answers: { 'GET /tasks/search': [
      { ...task('cccccccc', 'Audit', 'waiting', 3, { tags: ['spawned-by:88888888', 'cli'] }), matched_field: 'tags', snippet: 'spawned-by:88888888' },
    ] } });
    await look('by');
    expect(says('Audit')).toContain('cli, routine');
  });

  it('says what was not searched when the server does not answer', async () => {
    await openSearch({ answers: { 'GET /tasks/search': new Refusal(500, 'broken') } });
    await look('rail');
    expect(alerts()).toEqual(['Could not search archived tasks. The server did not respond.']);
    expect(groups().Tasks).toEqual(['Fix the rail']);
    await choose('Chats');
    expect(alerts()).toEqual([]);
  });

  it('says that nothing was found only when the server has answered', async () => {
    await openSearch();
    await fill(field(), 'zebra');
    expect(said()?.getAttribute('aria-label')).toBe('Loading');
    await look('zebras');
    expect(nothing()).toBe('No results for “zebras”.');
  });

  it('tells an archived spec from the others', async () => {
    await openSearch();
    useSpecStore().applyTree({ groups: [{ workspace: '/srv/app', label: 'app', nodes: [{ path: 'specs/old.md', spec: { title: 'Old plan', status: 'archived' } }] }] } as never);
    await fill(field(), 'old plan');
    expect(says('Old plan')).toBe('Old plan · Archived · specs/old.md');
  });
});

it('the search offers for a task what its state allows', async () => {
  await openSearch({ tasks: [task('aaaaaaaa', 'Ship the sheet', 'backlog', 4)] });
  await press('More for “Ship the sheet”');
  expect(menu()).toEqual(['Start', 'Plan']);
});
