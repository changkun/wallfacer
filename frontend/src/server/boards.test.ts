// A board that the team shares, on the page of its server.
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { BoardPerson, BoardTask, SharedBoardView } from '../api/types';
import { aBoardTask, aDetail, anEntry, aPerson, aView, hoursAgo } from '../../tests/board';
import { aFile, aKept, drop, keeper, listed } from '../../tests/files';
import { alerts, control, FakeStream, field, fill, press, Refusal, settle, textIn, together, windowIs, wordsOf, type Answers } from '../../tests/page';
import { open, words } from '../../tests/server';

afterEach(() => { localStorage.clear(); vi.restoreAllMocks(); });

const AT = '/api/o/acme/boards';
const APP = { id: 'app', name: 'App', owner: 'bo', repositories: ['git.example.com/acme/app'] };
const live = (id = 'app') => FakeStream.of(`${AT}/${id}/live`);
async function says(news: SharedBoardView) {
  live(news.board.id).send('board', news);
  await settle();
}
async function openBoard<Call extends string>(view: SharedBoardView, answers?: Answers<Call>, address = '/o/acme') {
  const server = await open(address, together({ [`GET ${AT}`]: { boards: [APP] } }, answers));
  live().begin();
  await says(view);
  return server;
}

const column = (name: string) => document.querySelector(`section[aria-label="${name}"]`)!;
const titles = (name: string) => [...column(name).querySelectorAll('[data-card-link]')].map(wordsOf);
const card = (title: string) => [...document.querySelectorAll('article')].find((a) => wordsOf(a.querySelector('[data-card-link]')!) === title)!;
/** What a card says beside its title: whose it is, the notes, and what stands at its foot. */
const facts = (title: string) => [...card(title).querySelectorAll('.team-card__person, li, .task-card__facts > *, .task-card__waited')].map((el) => el.getAttribute('aria-label') ?? wordsOf(el));
const buttons = (within: ParentNode) => [...within.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? wordsOf(b));
/** Drags a task of the backlog to another place, as the list says it when the mouse lets go. */
async function drag(title: string, newIndex: number) {
  const { __vueParentComponent: list } = column('Backlog').querySelector('.team-columns__list') as unknown as { __vueParentComponent: { props: { modelValue: BoardTask[] }; emit: (name: string, value: unknown) => void } };
  const oldIndex = titles('Backlog').indexOf(title);
  list.emit('change', { moved: { element: list.props.modelValue[oldIndex], oldIndex, newIndex } });
  await settle();
}
const dialogs = () => [...document.querySelectorAll('[role="dialog"]')];
/** The question over the page, or else what is open. */
const dialog = () => document.querySelector('[role="alertdialog"]') ?? dialogs().at(-1)!;
/** Presses an entry of the list or the menu that is open. */
const pick = (name: string | RegExp) => press(name, document.querySelector('[role="listbox"], [role="menu"]')!);
async function choose(name: string, option: string | RegExp) {
  (document.querySelector('[role="dialog"]') ?? document).querySelector<HTMLElement>(`[role="combobox"][aria-label="${name}"]`)!.click();
  await settle();
  await pick(option);
}

describe('the columns', () => {
  it('say whose each task is, where it comes from, and what it waits for', async () => {
    await openBoard(aView([
      aBoardTask('second', { position: 2, asked: 'ada', asked_by: 'bo' }), aBoardTask('first', { position: 1, needs: ['parser', 'second'], reporter: 'ada' }),
      aBoardTask('parser', { status: 'in_progress', owner: 'bo', since: hoursAgo(2) }),
      aBoardTask('totals', { status: 'waiting', owner: 'ada', needs_person: true, pulls: ['https://git.example.com/acme/app/pull/12'] }),
      aBoardTask('rounding', { status: 'done', owner: 'chen', tags: ['ui'] }),
    ]));
    expect(titles('Backlog')).toEqual(['first', 'second']);
    expect(titles('In progress')).toEqual(['parser']);
    expect(titles('Waiting')).toEqual(['totals']);
    expect(titles('Done')).toEqual(['rounding']);
    expect(facts('first')).toEqual(['Blocked by 2 tasks', 'Unassigned', 'from you']);
    expect(facts('second')).toEqual(['Bo asked you', 'Unassigned', 'from Bo']);
    expect(facts('parser')).toEqual(['Bo']);
    expect(facts('totals')).toEqual(['You', 'Waiting for you', 'Pull request #12', 'from Bo', '1h']);
    expect(facts('rounding')).toEqual(['Chen', 'ui', 'from Bo']);
  });

  it('are there before the first task, with the button for it in the backlog', async () => {
    await openBoard(aView([]));
    expect(['Backlog', 'In progress', 'Waiting', 'Done'].map((name) => titles(name))).toEqual([[], [], [], []]);
    await press('New task', column('Backlog'));
    expect(field('Description')).toBeTruthy();
  });

  it('are the parts of one page on a phone, what waits first, and what is done as one line', async () => {
    windowIs(390);
    const task = (title: string, status: BoardTask['status'], owner = 'bo') => aBoardTask(title, { status, owner });
    await openBoard(aView([task('later', 'backlog'), task('parser', 'in_progress'), task('totals', 'waiting'), task('rounding', 'done', 'chen')]));
    const parts = () => [...document.querySelectorAll('section[data-board-column]')].map((s) => s.getAttribute('aria-label'));
    expect(parts()).toEqual(['Waiting', 'In progress', 'Backlog', 'Done']);
    expect(titles('Done')).toEqual([]);
    await press(/^Done/, column('Done'));
    expect(titles('Done')).toEqual(['rounding']);
    await choose('Assignee', 'Chen');
    expect(parts()).toEqual(['Done']);
    await choose('Assignee', 'Unassigned');
    expect(words()).toContain('No matching tasks');
    expect(words()).not.toContain('No tasks yet');
  });

  it('leave the button for a new task to the bar on a phone', async () => {
    windowIs(390);
    await openBoard(aView([aBoardTask('parser', { status: 'in_progress', owner: 'bo' })]));
    await press('New task');
    expect(field('Description')).toBeTruthy();
  });

  it('say the project of a task, when there are several', async () => {
    const task = aBoardTask('totals', { project: 'p1' });
    const project = { id: 'p1', name: 'Reports', goal: '', lead: 'bo', specs: [], version: 1 };
    const { sent } = await openBoard(aView([task, aBoardTask('free')], { projects: [project, { ...project, id: 'p2', name: 'Old', closed: hoursAgo(1) }] }), {
      [`GET ${AT}/app/tasks/totals`]: aDetail(task), [`GET ${AT}/app/tasks/free`]: aDetail(aBoardTask('free')), [`PATCH ${AT}/app/tasks/totals`]: task,
    });
    expect([facts('totals'), facts('free')]).toEqual([['Reports', 'Unassigned', 'from Bo'], ['Unassigned', 'from Bo']]);
    await press('totals', card('totals'));
    expect(wordsOf(dialog())).toContain('ProjectReports');
    await press('Edit', dialog());
    document.querySelector<HTMLElement>('[role="combobox"][aria-label="Project"]')!.click();
    await settle();
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['General', 'Reports']);
    await pick('General');
    await press('Save');
    expect(sent(`PATCH ${AT}/app/tasks/totals`)).toEqual([expect.objectContaining({ project: '' })]);
    await says(aView([{ ...task, project: '' }]));
    expect(facts('totals')).toEqual(['Unassigned', 'from Bo']);
    expect(wordsOf(dialog())).not.toContain('Project');
  });

  it('follow what changes, and forget what is gone', async () => {
    await openBoard(aView([aBoardTask('a'), aBoardTask('b')]));
    await says(aView([aBoardTask('a', { status: 'in_progress', owner: 'bo' }), aBoardTask('b', { gone: true }), aBoardTask('c')], { whole: false, revision: 2 }));
    expect(titles('Backlog')).toEqual(['c']);
    expect(titles('In progress')).toEqual(['a']);
  });

  it('forget by themselves what was over long ago', async () => {
    const over = (title: string, leaves: number) => aBoardTask(title, { status: 'done', leaves: hoursAgo(-leaves) });
    await openBoard(aView([over('later', 1), over('soon', 0.5)]));
    expect(titles('Done')).toEqual(['later', 'soon']);
    vi.spyOn(Date, 'now').mockReturnValue(Date.parse(hoursAgo(-0.6)));
    await says(aView([aBoardTask('new')], { whole: false, revision: 2 }));
    expect(titles('Done')).toEqual(['later']);
  });

  it('show the tasks of one person, or those that nobody has', async () => {
    await openBoard(aView([aBoardTask('free'), aBoardTask('mine', { owner: 'ada' }), aBoardTask('his', { owner: 'bo' })], { people: [aPerson('ada'), aPerson('bo', { sees: false }), aPerson('dia', { sees: false })] }));
    await choose('Assignee', 'You');
    expect(titles('Backlog')).toEqual(['mine']);
    expect(wordsOf(column('Backlog'))).toContain('1 of 3');
    await choose('Assignee', 'Unassigned');
    expect(titles('Backlog')).toEqual(['free']);
    // Bo has left, but a task of theirs is still there. Dia has nothing to do with it.
    await choose('Assignee', 'Bo');
    expect(titles('Backlog')).toEqual(['his']);
    expect(() => control('Dia')).toThrow();
    // The last one of Bo goes, and with it the choice.
    await says(aView([aBoardTask('his', { gone: true })], { whole: false, people: [aPerson('ada')] }));
    expect(titles('Backlog')).toEqual(['free', 'mine']);
  });

  it('take the order that a person drags the backlog into, and give it back when the server refuses it', async () => {
    const { sent } = await openBoard(aView([aBoardTask('a', { position: 1 }), aBoardTask('b', { position: 2, owner: 'bo' }), aBoardTask('c', { position: 3 })]),
      { 'POST /api/o/acme/boards/app/tasks/c/move': null, 'POST /api/o/acme/boards/app/tasks/a/move': new Refusal(503, 'The server cannot do this now.') });
    await drag('c', 0);
    expect(titles('Backlog')).toEqual(['c', 'a', 'b']);
    await says(aView([aBoardTask('c', { position: 0.5 })], { whole: false, revision: 2 }));
    await drag('a', 0);
    expect(sent('POST /api/o/acme/boards/app/tasks/c/move')).toEqual([{ after: '' }]);
    expect(sent('POST /api/o/acme/boards/app/tasks/a/move')).toEqual([{ after: '' }]);
    expect(alerts()).toEqual(['The task was not moved. The server cannot do this now.']);
    expect(titles('Backlog')).toEqual(['c', 'a', 'b']);
  });
});

describe('a task', () => {
  it('is taken, or declined, with a press on its card', async () => {
    const { sent } = await openBoard(aView([aBoardTask('free'), aBoardTask('asked', { asked: 'ada', asked_by: 'bo' }), aBoardTask('his', { owner: 'bo' })]),
      { 'POST /api/o/acme/boards/app/tasks/free/owner': aBoardTask('free', { owner: 'ada' }), 'POST /api/o/acme/boards/app/tasks/asked/owner': aBoardTask('asked') });
    expect([buttons(card('free')), buttons(card('asked')), buttons(card('his'))]).toEqual([['Take'], ['Take', 'Decline'], []]);
    await press('Take', card('free'));
    await press('Decline', card('asked'));
    expect([sent(`POST ${AT}/app/tasks/free/owner`), sent(`POST ${AT}/app/tasks/asked/owner`)]).toEqual([[{ do: 'take' }], [{ do: 'decline' }]]);
  });

  it('says why it was not taken', async () => {
    await openBoard(aView([aBoardTask('free')]), { [`POST ${AT}/app/tasks/free/owner`]: new Refusal(409, 'Somebody else has taken this task.') });
    await press('Take', card('free'));
    expect(alerts()).toEqual(['The task was not changed. Somebody else has taken this task.']);
  });

  it('tells what is to be done and what happened', async () => {
    const task = aBoardTask('parser', { owner: 'bo', reporter: 'ada', status: 'waiting', needs_person: true, pulls: ['https://git.example.com/acme/app/pull/12'], messages: 2, last_by: 'bo', last_at: hoursAgo(1), tags: ['ui'], needs: ['lexer'] });
    const { at, sent } = await openBoard(aView([task, aBoardTask('lexer', { status: 'in_progress', owner: 'chen' })]), {
      [`GET ${AT}/app/tasks/parser`]: aDetail(task, {
        wrote: { ...aDetail(task).wrote, text: 'Read **tabs** too', criteria: 'All tests pass' },
        entries: [
          anEntry('wrote', 'ada', 9), anEntry('asked', 'ada', 8, { other: 'chen' }), anEntry('declined', 'chen', 7), anEntry('asked', 'ada', 6, { other: 'eli' }), anEntry('declined', 'ada', 5),
          anEntry('took', 'bo', 4), anEntry('changed', 'ada', 3), anEntry('said', 'ada', 2, { text: 'With **spaces**?' }), anEntry('said', 'bo', 1, { text: 'No.' }),
        ],
      }),
      [`POST ${AT}/app/tasks/parser/messages`]: null,
    });
    expect(facts('parser')).toContain('New message from Bo');
    await press('parser');
    expect(at()).toBe('/o/acme?board=app&task=parser');
    await press('4 earlier');
    const said = [...dialog().querySelectorAll('.thread li')].map(wordsOf);
    expect(said).toEqual([
      'You created the task 9h ago', 'You asked Chen to take it 8h ago', 'Chen declined 7h ago', 'You asked someone to take it 6h ago', 'You withdrew the request 5h ago',
      'Bo took the task 4h ago', 'You edited the task 3h ago', 'You2h agoWith spaces?', 'Bo1h agoNewNo.',
    ]);
    const fact = (name: string) => wordsOf([...dialog().querySelectorAll('dt')].find((d) => d.textContent === name)!.nextElementSibling!);
    expect(['Assignee', 'Created by', 'Blocked by', 'Pull request', 'Tags'].map(fact)).toEqual(['Bo', 'You', 'lexer', '#12', 'ui']);
    expect(wordsOf(dialog())).toContain('Read tabs too');
    expect(wordsOf(dialog())).toContain('All tests pass');
    expect(wordsOf(dialog())).toContain('The agent sees it only if Bo forwards it.');

    await fill(field('Message to the team'), 'Fine');
    await press('Send');
    expect(sent(`POST ${AT}/app/tasks/parser/messages`)).toEqual([{ text: 'Fine' }]);
    // Seen now.
    await press('Close');
    expect(at()).toBe('/o/acme?board=app');
    expect(facts('parser')).toContain('2 messages');
  });

  it('is loaded again when it changes, and stays open when it leaves the board', async () => {
    const task = aBoardTask('parser');
    let text = 'Before';
    await openBoard(aView([task]), { [`GET ${AT}/app/tasks/parser`]: () => aDetail(task, { wrote: { ...aDetail(task).wrote, text } }) }, '/o/acme?board=app&task=parser');
    expect(wordsOf(dialog())).toContain('Before');
    text = 'After';
    await says(aView([{ ...task, version: 2 }], { whole: false }));
    expect(wordsOf(dialog())).toContain('After');
    await says(aView([{ ...task, gone: true }], { whole: false }));
    expect(wordsOf(dialog())).toContain('After');
    expect(() => control('Take', dialog())).toThrow();
  });

  it('says when there is none', async () => {
    await openBoard(aView([]), { [`GET ${AT}/app/tasks/x`]: new Refusal(404, 'There is no such task on this board.') }, '/o/acme?board=app&task=x');
    expect(alerts()).toEqual(['The task could not be loaded. There is no such task on this board.Retry']);
  });

  it('is left to somebody, by whoever has it', async () => {
    const task = aBoardTask('mine', { owner: 'ada', status: 'in_progress' });
    const { sent } = await openBoard(aView([task]), { [`GET ${AT}/app/tasks/mine`]: aDetail(task), [`POST ${AT}/app/tasks/mine/owner`]: task }, '/o/acme?board=app&task=mine');
    await press('Assign…', dialog());
    await pick(/^Chen/);
    await press('Assign…', dialog());
    await pick('Unassigned');
    expect(sent(`POST ${AT}/app/tasks/mine/owner`)).toEqual([{ do: 'give_back', to: 'chen' }, { do: 'give_back' }]);
  });

  it('is offered to somebody while nobody has it', async () => {
    const task = aBoardTask('free', { asked: 'chen', asked_by: 'ada' });
    const { sent } = await openBoard(aView([task]), { [`GET ${AT}/app/tasks/free`]: aDetail(task), [`POST ${AT}/app/tasks/free/owner`]: task }, '/o/acme?board=app&task=free');
    await press('Ask…', dialog());
    await pick(/^Bo/);
    await press('Stop asking', dialog());
    expect(sent(`POST ${AT}/app/tasks/free/owner`)).toEqual([{ do: 'ask', to: 'bo' }, { do: 'decline' }]);
  });

  it('is taken from somebody only after a question', async () => {
    const task = aBoardTask('his', { owner: 'chen', status: 'waiting' });
    const answers = { [`GET ${AT}/app/tasks/his`]: aDetail(task), [`POST ${AT}/app/tasks/his/owner`]: task };
    const { sent } = await openBoard(aView([task]), answers, '/o/acme?board=app&task=his');
    expect(() => control('Take over', dialog())).toThrow();
    const withChen = (now: Partial<BoardPerson>) => says(aView([], { whole: false, people: [aPerson('ada'), aPerson('bo'), aPerson('chen', { sees: false, ...now })] }));
    // The computer of Chen is off for some days.
    await withChen({});
    expect(() => control('Take over', dialog())).toThrow();
    await withChen({ gone: true });
    await press('Take over', dialog());
    expect(wordsOf(dialog())).toContain('Take over from Chen?');
    await press('Cancel', dialog());
    expect(sent(`POST ${AT}/app/tasks/his/owner`)).toEqual([]);
    await press('Take over', dialog());
    await press('Take over', dialog());
    expect(sent(`POST ${AT}/app/tasks/his/owner`)).toEqual([{ do: 'take', from: 'chen' }]);
  });

  it('is up to the lead of its project, too', async () => {
    const reports = { id: 'p1', name: 'Reports', goal: '', lead: 'ada', specs: [], version: 1 };
    const [his, free] = [aBoardTask('his', { owner: 'chen', status: 'waiting', project: 'p1' }), aBoardTask('free', { project: 'p1' })];
    await openBoard(aView([his, free], { projects: [reports] }), { [`GET ${AT}/app/tasks/his`]: aDetail(his), [`GET ${AT}/app/tasks/free`]: aDetail(free) }, '/o/acme?board=app&task=his');
    expect(control('Take over', dialog())).toBeTruthy();
    await press('Close');
    await press('free', card('free'));
    expect(control('Delete', dialog())).toBeTruthy();
    await says(aView([], { whole: false, projects: [{ ...reports, lead: 'chen' }] }));
    expect(() => control('Delete', dialog())).toThrow();
  });

  it('is withdrawn by whoever wrote it', async () => {
    const task = aBoardTask('free', { reporter: 'ada' });
    const { sent, at } = await openBoard(aView([task]), { [`GET ${AT}/app/tasks/free`]: aDetail(task), [`DELETE ${AT}/app/tasks/free`]: null }, '/o/acme?board=app&task=free');
    await press('Delete', dialog());
    await press('Delete', dialog());
    expect(sent(`DELETE ${AT}/app/tasks/free`)).toHaveLength(1);
    expect(at()).toBe('/o/acme?board=app');
  });
});

/** The field of a sheet in which the task is written, with its button. */
const sheet = () => document.querySelector<HTMLElement>('.sheet-write')!;

describe('the text of a task', () => {
  const task = aBoardTask('parser');
  const other = aBoardTask('lexer');
  const at = '/o/acme?board=app&task=parser';

  it('is changed in place', async () => {
    const { sent } = await openBoard(aView([task, other]), { [`GET ${AT}/app/tasks/parser`]: aDetail(task), [`PATCH ${AT}/app/tasks/parser`]: task }, at);
    await press('Edit', dialog());
    expect(textIn(field('Description'))).toBe('Do **parser**');
    expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
    await fill(field('Description'), 'Do it');
    await press('Insert', sheet());
    await press('Blocked by', document.querySelector('[role="menu"]')!);
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Backloglexer']);
    await pick(/lexer$/);
    await press('Save');
    expect(sent(`PATCH ${AT}/app/tasks/parser`)).toEqual([{ title: '', text: 'Do it', criteria: '', project: '', tags: [], needs: ['lexer'], files: [], version: 1 }]);
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
  });

  it('has files, which the server of the team keeps', async () => {
    const files = [aKept('old', 'old.txt'), { ...aKept('lost', 'lost.png', 'image/png'), missing: true }];
    const { calls, sent } = await openBoard(aView([task]), {
      [`GET ${AT}/app/tasks/parser`]: aDetail(task, { wrote: { ...aDetail(task).wrote, files } }), [`PATCH ${AT}/app/tasks/parser`]: task, [`POST ${AT}/app/files`]: keeper(),
    }, at);
    const shown = 'Attachments';
    expect([...document.querySelectorAll(`[aria-label="${shown}"] li`)].map(wordsOf)).toEqual(['old.txt1 B', 'lost.pngNot available']);
    expect([...document.querySelectorAll(`[aria-label="${shown}"] a`)].map((a) => a.getAttribute('href'))).toEqual([`${AT}/app/files/old`]);

    await press('Edit', dialog());
    await drop(field('Description'), { files: [aFile('new.txt')] });
    expect(calls.at(-1)).toMatchObject({ call: `POST ${AT}/app/files`, query: { name: 'new.txt' } });
    await press('Remove lost.png');
    expect(listed('Files to attach')).toEqual(['old.txt', 'new.txt']);
    await press('Save');
    expect(sent(`PATCH ${AT}/app/tasks/parser`)).toMatchObject([{ files: [{ id: 'old' }, { id: 'f1', name: 'new.txt' }] }]);
  });

  it('is not saved while a file is on its way, and says when there is no room for it', async () => {
    let arrives: (answer: Refusal) => void = () => {};
    await openBoard(aView([task]), { [`GET ${AT}/app/tasks/parser`]: aDetail(task), [`POST ${AT}/app/files`]: () => new Promise((done) => { arrives = done; }) }, at);
    await press('Edit', dialog());
    await fill(field('Description'), 'Do it');
    await drop(field('Description'), { files: [aFile('new.txt')] });
    expect(control('Save').title).toBe('A file is still uploading.');
    arrives(new Refusal(409, 'The files on this board take up all the room there is.'));
    await settle();
    expect(alerts().filter(Boolean)).toEqual(['A file was not added. The files on this board take up all the room there is.']);
    expect((control('Save') as HTMLButtonElement).disabled).toBe(false);
  });

  it('is not lost by a press beside the form', async () => {
    await openBoard(aView([task]), { [`GET ${AT}/app/tasks/parser`]: aDetail(task) }, at);
    await press('Edit', dialog());
    await fill(field('Description'), 'Do it');
    await press('Close', dialog());
    expect(wordsOf(dialog())).toContain('Discard changes?');
    await press('Cancel');
    expect(textIn(field('Description'))).toBe('Do it');
  });

  it('is a sheet on a phone, and saved from its field', async () => {
    windowIs(390);
    const { sent } = await openBoard(aView([task]), { [`GET ${AT}/app/tasks/parser`]: aDetail(task), [`PATCH ${AT}/app/tasks/parser`]: task }, at);
    await press('Edit', dialog());
    expect(dialog().classList.contains('is-sheet')).toBe(true);
    expect(sheet().contains(field('Description'))).toBe(true);
    await fill(field('Description'), 'Read tabs');
    await press('Save', sheet());
    expect(sent(`PATCH ${AT}/app/tasks/parser`)).toMatchObject([{ text: 'Read tabs' }]);
  });

  it('shows what somebody else has written before it replaces that', async () => {
    let now = aDetail(task);
    let refuses = true;
    const { sent } = await openBoard(aView([task]), {
      [`GET ${AT}/app/tasks/parser`]: () => now,
      [`PATCH ${AT}/app/tasks/parser`]: () => (refuses ? new Refusal(409, 'Somebody has changed this task in the meantime.') : task),
    }, at);
    await press('Edit', dialog());
    await fill(field('Description'), 'Mine');
    await press('Save');
    expect(alerts()).toEqual(['The task was not saved. Somebody has changed this task in the meantime.']);
    now = { ...now, version: 2, changed_by: 'chen', wrote: { ...now.wrote, text: 'Theirs' } };
    await says(aView([{ ...task, version: 2, changed_by: 'chen' }], { whole: false }));
    expect(wordsOf(dialog())).toContain('Chen changed this task while you were editing.');
    expect(wordsOf(dialog())).toContain('Theirs');
    expect(textIn(field('Description'))).toBe('Mine');
    refuses = false;
    await press('Overwrite');
    expect(sent(`PATCH ${AT}/app/tasks/parser`).map((b) => (b as { version: number }).version)).toEqual([1, 2]);
  });
});

describe('a new task', () => {
  it('is there for whoever takes it, unless somebody is asked', async () => {
    const { sent } = await openBoard(aView([]), { [`POST ${AT}/app/tasks`]: aBoardTask('new') });
    await press('New task');
    expect((control('Add') as HTMLButtonElement).disabled).toBe(true);
    await fill(field('Description'), 'Read tabs');
    // Closing keeps it.
    await press('Close');
    await press('New task');
    expect(textIn(field('Description'))).toBe('Read tabs');
    await press('Add');
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    for (const [who, name] of [[/^Chen/, 'Chen'], [/^Me/, 'Me']] as const) {
      await press('New task');
      expect(textIn(field('Description'))).toBe('');
      await fill(field('Description'), `For ${name}`);
      await fill(field('Title'), name);
      await choose('Assignee', who);
      await press('Add');
    }
    const empty = { criteria: '', project: '', tags: [], needs: [], files: [] };
    expect(sent(`POST ${AT}/app/tasks`)).toEqual([
      { ...empty, title: '', text: 'Read tabs' }, { ...empty, title: 'Chen', text: 'For Chen', ask: 'chen' }, { ...empty, title: 'Me', text: 'For Me', mine: true },
    ]);
  });

  it('is written on a sheet of a phone, and added from its field', async () => {
    windowIs(390);
    const { sent } = await openBoard(aView([]), { [`POST ${AT}/app/tasks`]: aBoardTask('new') });
    await press('New task');
    expect(dialog().classList.contains('is-sheet')).toBe(true);
    expect(sheet().contains(field('Description'))).toBe(true);
    await fill(field('Description'), 'Read tabs');
    await press('Add', sheet());
    expect(sent(`POST ${AT}/app/tasks`)).toMatchObject([{ text: 'Read tabs' }]);
  });

  it('stays in the form when it does not arrive', async () => {
    await openBoard(aView([]), { [`POST ${AT}/app/tasks`]: new Refusal(500, 'Something went wrong.') });
    await press('New task');
    await fill(field('Description'), 'Read tabs');
    await press('Add');
    expect(alerts()).toEqual(['The task was not added. Something went wrong.']);
    expect(textIn(field('Description'))).toBe('Read tabs');
  });
});

describe('the settings of a board', () => {
  const mine = aView([], { board: { owner: 'ada' } });

  it('are up to its owner', async () => {
    const { sent } = await openBoard(mine, { [`PATCH ${AT}/app`]: null, [`DELETE ${AT}/app`]: null });
    await press('Board settings');
    await fill(field('Board name'), 'Apps');
    await choose('Board owner', 'Chen');
    expect(wordsOf(dialog())).toContain('Transfer board to Chen?');
    await press('Transfer');
    expect(sent(`PATCH ${AT}/app`)).toEqual([{ name: 'Apps' }, { owner: 'chen' }]);
    await press('Delete…');
    expect(wordsOf(dialog())).toContain('deleted for everyone');
    await press('Delete');
    expect(sent(`DELETE ${AT}/app`)).toHaveLength(1);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });

  it('are only told to the others, until the owner has left', async () => {
    const { sent } = await openBoard(aView([]), { [`PATCH ${AT}/app`]: null });
    await press('Board settings');
    expect(wordsOf(dialog())).toContain('Members');
    expect(() => field('Board name')).toThrow();
    expect(() => control('Take it down…')).toThrow();
    const withBo = (now: Partial<BoardPerson>) => says(aView([], { people: [aPerson('ada'), aPerson('bo', { sees: false, ...now })] }));
    // The computer of Bo is off for some days.
    await withBo({});
    expect(() => control('Take over')).toThrow();
    await withBo({ gone: true });
    expect(wordsOf(dialog())).toContain('Bo left the organization. Any member can take over.');
    expect(() => control('Take it down…')).toThrow();
    await press('Take over');
    expect(sent(`PATCH ${AT}/app`)).toEqual([{ owner: 'ada' }]);
  });
});

describe('several boards', () => {
  const BANK = { id: 'bank', name: 'Bank', owner: 'ada', repositories: ['git.example.com/acme/bank'] };

  it('are shown one at a time', async () => {
    const { at } = await openBoard(aView([aBoardTask('a')]), { [`GET ${AT}`]: { boards: [BANK, APP] } });
    expect(titles('Backlog')).toEqual(['a']);
    await choose('Board', /^Bank/);
    expect(at()).toBe('/o/acme?board=bank');
    live('bank').begin();
    await says(aView([aBoardTask('b')], { board: BANK }));
    expect(titles('Backlog')).toEqual(['b']);
  });

  it('go on with another one when this one is not there any more', async () => {
    let boards = [APP, BANK];
    await openBoard(aView([aBoardTask('a')]), { [`GET ${AT}`]: () => ({ boards }) });
    boards = [BANK];
    live().send('gone', {});
    await settle();
    live('bank').begin();
    await says(aView([aBoardTask('b')], { board: BANK }));
    expect(titles('Backlog')).toEqual(['b']);
  });

  it('are beside those that members show', async () => {
    await openBoard(aView([aBoardTask('a')]));
    const shown = FakeStream.all.find((s) => s.url === '/api/o/acme/board')!;
    shown.begin();
    shown.send('workspace', { id: 'w', name: 'Site', person: 'bo', tasks: [] } );
    shown.send('people', [{ id: 'bo', name: 'Bo', connected: true }]);
    await settle();
    expect(titles('Backlog')).toEqual(['a']);
    await choose('Board', /^Member boards/);
    expect(words()).toContain('All workspaces');
  });
});

it('says when the board cannot be had, and asks again', async () => {
  const task: BoardTask = aBoardTask('a');
  let refuses = true;
  await open('/o/acme', {
    [`GET ${AT}`]: { boards: [APP] },
    [`GET ${AT}/app/live`]: () => (refuses ? new Refusal(500, 'Something went wrong.') : new Response(`event: board\ndata: ${JSON.stringify(aView([task]))}\n\n`)),
  });
  expect(alerts().join()).toContain('The board could not be loaded.');
  refuses = false;
  await press('Retry');
  expect(titles('Backlog')).toEqual(['a']);
});
