import { beforeEach, expect, test, vi } from 'vitest';
import { h } from 'vue';
import { alerts, aWorkspace, control, FakeStream, field, fill, press, Refusal, serve, settle, show, stores, textIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aTask, toTask } from '../../tests/task';
import Topbar from '../shell/Topbar.vue';
import type { Day, EditableEvent, EventPlan, PlannedEvent, Schedule, Task } from '../api/types';
import { addDays, dateField, startOfDay, startOfWeek, withOffset, zoneHere } from '../lib/days';
import { date, time, times, weekday } from '../lib/format';
import { readPermission } from '../lib/notifications';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { useDialogStore } from '../ui/dialog';
import AgendaView from './AgendaView.vue';
import SchedulePage from './SchedulePage.vue';

const today = startOfDay(Date.now());
const at = (days: number, hour: number, minute = 0) => new Date(addDays(today, days)).setHours(hour, minute);
const anEvent = (over: Partial<PlannedEvent> = {}): PlannedEvent => ({
  calendar: 'own', uid: 'e1', id: over.calendar ? undefined : 'e1', title: 'Review', start: withOffset(at(1, 10)), end: withOffset(at(1, 11)), ...over,
});
const CALENDARS = [{ id: 'own', account: '', name: 'Wallfacer', writable: true }, { id: 'work', account: 'a', name: 'Work', color: '#0b8043' }];

const NOTHING: Day = { waiting: [], to_decide: [], landed: [], unread: [] };

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

/** What the server gives for an event that is saved. */
const saved = (id: string) => (sent: EditableEvent) => ({ calendar: 'own', uid: id, ...sent, id });

async function open<Call extends string>(events: PlannedEvent[], answers?: Answers<Call>, { at: address = '/schedule', tasks = [] }: { at?: string; tasks?: Task[] } = {}) {
  const server = serve({
    'GET /api/schedule': { calendars: CALENDARS, events, problems: [] } satisfies Schedule, 'GET /api/day': NOTHING, 'PUT /api/schedule/plan': null, 'GET /api/flows': [], 'GET /api/agents': [], 'GET /routines/runs': { runs: [] },
    'POST /api/schedule/events': saved('new'), 'PUT /api/schedule/events/e1': saved('e1'),
    'DELETE /api/schedule/events/e1': null, 'POST /tasks': aTask(), 'POST /routines': {},
  }, answers);
  useTaskStore().replace(tasks);
  const page = await show(SchedulePage, { pinia, at: address });
  return { ...page, server };
}
const days = () => [...document.querySelectorAll('section h2')].map((heading) => wordsOf(heading.closest('section')!));
const details = () => document.querySelector<HTMLElement>('aside:not([aria-label="For you"])')!;

test('the agenda has the next days with what takes place, and today even when nothing does', async () => {
  await open([anEvent(), anEvent({ uid: 'e2', title: '', start: withOffset(at(3, 9)), end: withOffset(at(3, 9)) })], {}, {
    tasks: [aTask({ id: 't1', title: 'Tidy up', status: 'backlog', scheduled_at: withOffset(at(1, 8)) })],
  });
  expect(days()).toHaveLength(3);
  expect(days()[0]).toMatch(/^Today ?.*No events today\.$/);
  expect(days()[1]).toMatch(new RegExp(`^Tomorrow ?.*${time(at(1, 8))} ?Tidy up ?Task starts ?${times(at(1, 10), at(1, 11))} ?Review`));
  expect(days()[2]).toContain('Busy');
});

test('the agenda marks what is planned for an event', async () => {
  const plan = { calendar: 'own', uid: 'e1', workspace: 'one' };
  await open([anEvent({ title: 'All', plan: { ...plan, remind: 0, write_up: true, task: 'Do it.' } }), anEvent({ uid: 'e2', title: 'None' })]);
  const marks = (title: string) => [...control(new RegExp(title)).querySelectorAll('[role="img"]')];
  expect(marks('All').map((mark) => mark.getAttribute('aria-label'))).toEqual(['Notes', 'Starts a task']);
  expect(marks('None')).toEqual([]);
  // The row has one column for them, so more than one element would begin a second line.
  expect(control(/All/).lastElementChild!.contains(marks('All')[0])).toBe(true);
});

const anItem = (over: Partial<Day['waiting'][number]> = {}) => ({
  workspace: 'one', title: 'Add a search', text: 'The task failed', path: '/board?task=t1', at: withOffset(Date.now() - 2 * 3_600_000),
  task: aTask({ status: 'failed', failure_category: 'agent_error' }), ...over,
});
const called = (id: string, name: string) => ({ ...aWorkspace(id, ['/srv/app']).workspace, name });
const group = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`);

test('a task that is paused says so, by the limit of its own workspace', async () => {
  useWorkspacesStore().workspaces = [called('one', 'Parser'), { ...called('two', 'Website'), turns_alone: 3 }];
  const paused = aTask({ status: 'waiting', alone: 3, inbox: [toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2' }, asks: true })] });
  await open([], { 'GET /api/day': { ...NOTHING, waiting: [anItem({ title: 'In one', task: paused }), anItem({ workspace: 'two', title: 'In two', task: paused })] } satisfies Day });
  await press(/^Waiting/);
  expect(wordsOf(group('Waiting')!)).toMatch(/In one ?Ready to review · Parser · 2h ago ?In two ?Paused after 3 turns · Website · 2h ago$/);
});

test('on a phone a row of the agenda has the start and the name', async () => {
  windowIs(390);
  await open([anEvent({ place: 'Room 4', title: 'Quarterly review with the whole team' }), anEvent({ uid: 'e2', title: 'Party', start: withOffset(at(1, 22)), end: withOffset(at(2, 1)) })], {}, {
    tasks: [aTask({ id: 't1', title: 'Tidy up', status: 'backlog', scheduled_at: withOffset(at(40, 8)) })],
  });
  await press('More');
  const rows = () => [...document.querySelectorAll('.agenda-row')].map(wordsOf);
  const start = (ms: number) => time(ms).replace(/\s/g, '.');
  expect(rows()).toEqual([
    expect.stringMatching(new RegExp(`^${start(at(1, 10))} ?Quarterly review with the whole team$`)), expect.stringMatching(new RegExp(`^${start(at(1, 22))} ?Party$`)),
    expect.stringMatching(new RegExp(`^${start(at(2, 0))} ?Party$`)), expect.stringMatching(new RegExp(`^${start(at(40, 8))} ?Tidy up$`)),
  ]);
});

test('a day of the agenda has no year, also when the next one begins', async () => {
  const newYear = new Date(2027, 0, 1).getTime();
  const entry = { key: 'e', title: 'Brunch', start: newYear, end: addDays(newYear, 1), allDay: true };
  await show(AgendaView, { pinia: stores(), props: { entries: [entry], from: addDays(newYear, -1), to: addDays(newYear, 1), now: addDays(newYear, -1), chosen: '' } });
  expect(days()).toEqual([expect.stringMatching(/^Today ?Dec 31/), expect.stringMatching(/^Tomorrow ?Jan 1 ?All day/)]);
});

const merged = (n: number) => Array.from({ length: n }, (_, i) => anItem({ title: `Change ${i + 1}`, text: '', path: `/board?task=l${i + 1}`, task: undefined }));
const glyphs = (of: Element) => [...of.querySelectorAll<SVGElement>('.glyph')].map((g) => g.style.color);

test('above the agenda is what waits for the person in any workspace, with the state and the words of the board, and it opens there', async () => {
  useWorkspacesStore().workspaces = [called('one', 'Parser'), called('two', 'Website')];
  const { server, router } = await open([], {
    'POST /api/workspaces/two/open': aWorkspace('two', ['/srv/app']),
    'GET /api/day': {
      ...NOTHING, waiting: [anItem(), anItem({ workspace: 'two', title: 'Fix the header', text: '', path: '/board?task=t2', task: aTask({ status: 'waiting' }) }),
        anItem({ title: 'shop.example is down', text: 'No response', task: undefined })],
      landed: merged(5),
    } satisfies Day,
  });
  expect([wordsOf(group('Waiting')!), wordsOf(group('Merged')!)]).toEqual([expect.stringMatching(/^Waiting ?3$/), expect.stringMatching(/^Merged ?5$/)]);
  expect(group('Proposals')).toBeNull();
  await press(/^Waiting/);
  expect(wordsOf(group('Waiting')!)).toMatch(/^Waiting ?3 ?Add a search ?Agent error · Parser · 2h ago ?Fix the header ?Ready to review · Website · 2h ago ?shop.example is down ?No response · Parser · 2h ago$/);
  expect(glyphs(group('Waiting')!)).toEqual(['var(--warn)', 'var(--err)', 'var(--warn)', 'var(--warn)']);
  await press(/^Merged/);
  expect(glyphs(group('Merged')!)).toEqual(Array(6).fill('var(--ok)'));
  await press(/Fix the header/);
  expect(router.currentRoute.value.fullPath).toBe('/board?task=t2');
  expect(server.sent('POST /api/workspaces/two/open')).toHaveLength(1);
});

test('what waits is put away by a second press', async () => {
  await open([], { 'GET /api/day': { ...NOTHING, landed: merged(4) } });
  await press(/^Merged/);
  expect(wordsOf(group('Merged')!)).toContain('Change 4');
  await press(/^Merged/);
  expect(wordsOf(group('Merged')!)).toMatch(/^Merged ?4$/);
});

const DECIDE: Day = { ...NOTHING, to_decide: [anItem({ title: 'Planning', text: '2 proposals', task: undefined })] };
test('the only workspace does not say its name', async () => {
  useWorkspacesStore().workspaces = [called('one', 'Parser')];
  await open([], { 'GET /api/day': DECIDE });
  expect(wordsOf(group('Proposals')!)).toMatch(/^Planning ?2 proposals · 2h ago$/);
});

test('on a phone what waits is above the agenda with it, several of a kind in one row', async () => {
  windowIs(390);
  let answer: (day: Day) => void;
  await open([anEvent()], { 'GET /api/day': (() => new Promise<Day>((r) => { answer = r; })) as never });
  expect(document.body.textContent).not.toContain('Review');
  answer!({ ...DECIDE, waiting: [anItem(), anItem({ title: 'Fix the header', path: '/board?task=t2' })] });
  await settle();
  expect(document.body.textContent).toContain('Review');
  const buttons = () => [...document.querySelectorAll('aside button')].map(wordsOf);
  expect(buttons()).toEqual([expect.stringMatching(/^Waiting ?2$/), expect.stringMatching(/^Planning ?2 proposals$/)]);
  await press(/^Waiting/);
  expect(buttons()).toEqual([expect.stringMatching(/^Waiting ?2$/), expect.stringMatching(/^Add a search ?Agent error$/), expect.stringMatching(/^Fix the header ?Agent error$/), expect.stringMatching(/^Planning/)]);
});

test('the week has the events alone', async () => {
  await open([], { 'GET /api/day': DECIDE }, { at: '/schedule?tab=week' });
  expect(group('Proposals')).toBeNull();
});

test('an event of the agenda opens beside its words, and what waits stays', async () => {
  await open([anEvent(), anEvent({ uid: 'e2', id: 'e2', title: 'Dinner' })], { 'GET /api/day': DECIDE });
  lies({ '.agenda-row__what': { left: 100, top: 60, width: 500, height: 40 }, '.event-window': { left: 0, top: 0, width: 320, height: 200 } });
  await press(/Review/);
  expect(details().getAttribute('aria-label')).toBe('Review');
  expect([panel().left, panel().top]).toEqual(['604px', '60px']);
  expect(group('Proposals')).not.toBeNull();
  await press(/Dinner/);
  expect(details().getAttribute('aria-label')).toBe('Dinner');
  document.querySelector('h2')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  await settle();
  expect(details()).toBeNull();
});

test('a workspace that cannot be read is named', async () => {
  useWorkspacesStore().workspaces = [called('one', 'Parser')];
  await open([], { 'GET /api/day': { ...NOTHING, unread: ['one'] } });
  expect(document.body.textContent).toContain('Items from Parser could not be loaded.');
});

test('the events are there when what waits cannot be loaded', async () => {
  await open([], { 'GET /api/day': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('Your items could not be loaded. The disk is full.');
  expect(document.body.textContent).toContain('No events today.');
});

test('a schedule that cannot be read is not called empty', async () => {
  await open([], { 'GET /api/schedule': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('The events could not be loaded. The disk is full.');
  expect(document.body.textContent).not.toContain('No events today');
});

test('a calendar that fails is named with the way to its settings, and the others are shown', async () => {
  const problems = [{ account: 'a', name: 'Work', code: 'refused' as const, since: withOffset(at(0, 8)) }, { account: '', name: '', code: 'failed' as const, since: '' }];
  await open([], { 'GET /api/schedule': { calendars: CALENDARS, events: [anEvent()], problems } });
  const said = [...document.querySelectorAll('[role="status"]')].map(wordsOf);
  expect(said[0]).toMatch(/^Work: This calendar is no longer available at this URL\./);
  expect(said[1]).toMatch(/^Connected calendars: Something went wrong\./);
  expect(control('Settings').getAttribute('href')).toBe('/settings?tab=calendars');
  expect(document.body.textContent).toContain('Review');
});

const own = { calendars: CALENDARS.slice(0, 1), events: [], problems: [] };
test('an empty agenda offers to connect a calendar', async () => {
  await open([], { 'GET /api/schedule': own });
  expect(control('Connect calendar').getAttribute('href')).toBe('/settings?tab=calendars');
});

test.each([
  ['an event', { ...own, events: [anEvent()] }],
  ['a connected calendar', { ...own, calendars: CALENDARS }],
  ['a connected calendar that fails', { ...own, problems: [{ account: '', name: '', code: 'failed' as const, since: '' }] }],
])('an agenda with %s does not', async (_, answer) => {
  await open([], { 'GET /api/schedule': answer });
  expect(() => control('Connect calendar')).toThrow();
});

test('it follows what is changed elsewhere', async () => {
  const { server } = await open([]);
  const before = server.sent('GET /api/schedule').length;
  FakeStream.of('/api/schedule/stream').send('changed', {});
  await settle();
  expect(server.sent('GET /api/schedule')).toHaveLength(before + 1);
});

test('an event of a series is opened, and the reminder is for each of them or for one', async () => {
  const occurrence = withOffset(at(1, 10));
  const { server, router } = await open([anEvent({
    calendar: 'work', occurrence, place: 'Room 4', call: 'https://meet.example/x', people: [{ name: 'Ada', answer: 'declined' }, { email: 'me@example.org', me: true }], text: 'Bring the numbers.',
  })]);
  await press(/Review/);
  expect(router.currentRoute.value.query).toMatchObject({ event: 'e1', at: occurrence });
  expect(wordsOf(details())).toMatch(/Room 4 Work .*Ada ?Declined ?me@example\.org \(you\).*Bring the numbers\./);
  expect(control('Join').getAttribute('href')).toBe('https://meet.example/x');
  expect(() => control('Edit event')).toThrow();

  await press('Reminder');
  await press('30 minutes before');
  await press('Event');
  await press('Reminder');
  await press('5 minutes before');
  const plan = { calendar: 'work', uid: 'e1', workspace: 'one' };
  expect(server.sent('PUT /api/schedule/plan')).toEqual([{ ...plan, remind: 30 }, { ...plan, occurrence, remind: 5 }]);
});

test('what happens at an event is switched on one by one, and its task is saved with a text', async () => {
  let plan: EventPlan | undefined;
  const { server } = await open([], {
    'GET /api/schedule': () => ({ calendars: CALENDARS, events: [anEvent({ plan })], problems: [] }),
    'PUT /api/schedule/plan': (sent: EventPlan) => { plan = sent; return null; },
  });
  await press(/Review/);
  await press('Write brief');
  await press('Create note');
  await press('Write summary');
  await press('Create note');
  expect(control('Create note').getAttribute('aria-checked')).toBe('false');
  expect(plan).toEqual({ calendar: 'own', uid: 'e1', workspace: 'one', prepare: true, write_up: true });

  const before = server.sent('PUT /api/schedule/plan').length;
  await press('Start task');
  expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Prompt'), 'Collect the open questions.');
  expect(server.sent('PUT /api/schedule/plan')).toHaveLength(before);
  await press('Save');
  expect(plan).toMatchObject({ prepare: true, task: 'Collect the open questions.' });
  expect(() => control('Save')).toThrow();

  await press('Start task');
  expect(plan).not.toHaveProperty('task');
  expect(() => field('Prompt')).toThrow();
});

test('an event names its calendar only when there is another one', async () => {
  const only = { calendars: CALENDARS.slice(0, 1), events: [anEvent({ place: 'Room 4' })], problems: [] } satisfies Schedule;
  await open([], { 'GET /api/schedule': only });
  await press(/Review/);
  expect(wordsOf(details())).toMatch(/Room 4 ?Note/);
});
test('an event names its calendar beside others', async () => {
  await open([anEvent({ calendar: 'work', place: 'Room 4' })]);
  await press(/Review/);
  expect(wordsOf(details())).toMatch(/Room 4 ?Work ?Note/);
});

const taskShown = () => details().querySelector<HTMLElement>('[aria-label="Task"]');
test('an event shows the task that was started at it, in place of what to start', async () => {
  const plan = { calendar: 'own', uid: 'e1', workspace: 'one', task: 'Update the numbers.' };
  const from = (event: PlannedEvent) => aTask({ id: 't1', title: 'Update the numbers', status: 'in_progress', from_event: { ...event, title: 'Review' } });
  const begun = anEvent({ plan, start: withOffset(Date.now() - 600_000), end: withOffset(Date.now() + 3_600_000) });
  const { router } = await open([begun, anEvent({ uid: 'e2', title: 'Other', plan: { ...plan, uid: 'e2' } })], {}, { tasks: [from(begun)] });
  await press(/Other/);
  expect(control('Start task', details())).toBeTruthy();
  expect(taskShown()).toBeNull();
  await press(/Review/);
  expect(control('Create note', details())).toBeTruthy();
  expect(() => control('Start task', details())).toThrow();
  expect(wordsOf(taskShown()!)).toBe('TaskRunningUpdate the numbers');
  await press(/Update the numbers/, details());
  expect(router.currentRoute.value.fullPath).toBe('/board?task=t1');
});

test('one of a series shows its task, and what to start at the others', async () => {
  const start = withOffset(Date.now() - 600_000);
  const event = anEvent({ start, end: withOffset(Date.now() + 3_600_000), occurrence: start, plan: { calendar: 'own', uid: 'e1', workspace: 'one', task: 'Again.' } });
  await open([event], {}, { tasks: [aTask({ id: 't1', title: 'Numbers of today', from_event: { ...event, title: 'Review' } })] });
  await press(/Review/);
  expect(wordsOf(details())).toContain('Numbers of today');
  expect(control('Start task', details())).toBeTruthy();
  await press('Event');
  expect(() => control('Start task', details())).toThrow();
});

test('the text of a task is kept when it cannot be saved', async () => {
  await open([anEvent()], { 'PUT /api/schedule/plan': new Refusal(500, 'The disk is full.') });
  await press(/Review/);
  await press('Start task');
  await fill(field('Prompt'), 'Collect the open questions.');
  await press('Save');
  expect(textIn(field('Prompt'))).toBe('Collect the open questions.');
  expect((control('Save') as HTMLButtonElement).disabled).toBe(false);
});

test('nothing is offered to happen at an event that is over, except when it takes place again', async () => {
  const over = { start: withOffset(Date.now() - 7_200_000), end: withOffset(Date.now() - 3_600_000) };
  const { router } = await open([anEvent({ uid: 'e1', title: 'Once', ...over }), anEvent({ uid: 'e2', title: 'Weekly', occurrence: over.start, ...over })]);
  await router.push(`/schedule?event=e1&at=${encodeURIComponent(over.start)}`);
  await settle();
  expect(details().getAttribute('aria-label')).toBe('Once');
  expect(() => control('Write brief')).toThrow();
  await router.push(`/schedule?event=e2&at=${encodeURIComponent(over.start)}`);
  await settle();
  expect(control('Write brief')).toBeTruthy();
});

test('many people and a long text are folded, so nothing scrolls inside of the window', async () => {
  const people = Array.from({ length: 9 }, (_, i) => ({ name: `Guest ${i + 1}` }));
  await open([anEvent({ people, text: `${'Dial in. '.repeat(100)}The last words.` })]);
  await press(/Review/);
  const part = (name: string) => details().querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
  expect(part('People').querySelectorAll('li')).toHaveLength(6);
  await press('More', part('People'));
  expect(part('People').querySelectorAll('li')).toHaveLength(9);
  expect(wordsOf(part('Description'))).not.toContain('The last words.');
  await press('More', part('Description'));
  expect(wordsOf(part('Description'))).toMatch(/The last words\. ?Less$/);
});

test('an event is a sheet at the foot of a phone, with the ways into it before what is done at it and one place to scroll', async () => {
  windowIs(390);
  const call = 'https://meet.example/x';
  await open([anEvent({ call, place: call, people: [{ name: 'Ada' }] })]);
  await press(/Review/);
  const sheet = document.querySelector<HTMLElement>('[role="dialog"]')!;
  expect(sheet.querySelector('h2')!.textContent).toBe('Review');
  expect(sheet.contains(details())).toBe(true);
  expect(wordsOf(details())).toMatch(/^Tomorrow, .+ [AP]M ?Wallfacer ?Join ?Note ?Automation ?Write brief ?Before ?Create note ?At start ?Start task ?At start ?Write summary ?After ?Reminder/);
  // The address of its call is not its place as well.
  expect(details().textContent).not.toContain(call);
  await press('Close');
  // What fades away is only a picture of it.
  expect(document.querySelector('.app-dialog:not([inert])')).toBeNull();
});

test('a new event is a sheet with a row for each of its values, on a phone too', async () => {
  windowIs(390);
  await open([]);
  await press('New event');
  const rows = () => [...document.querySelectorAll('.option__name')].map((name) => name.textContent);
  expect(rows()).toEqual(['Date', 'Time', 'Repeat', 'Reminder', 'Automation']);
  // Its button is in the field.
  expect([...document.querySelectorAll('.sheet-write button')].map((b) => b.getAttribute('aria-label') ?? wordsOf(b as HTMLElement))).toEqual(['Insert', 'Add']);
  await press('Insert');
  await press('Location');
  expect(rows()).toContain('Location');
  expect(document.activeElement).toBe(field('Location'));
  // A day has no time, and as many rows.
  const before = rows().length;
  await press('All day');
  expect(rows()).toHaveLength(before);
  expect(rows()).toContain('Until');
});

test('the note of an event is opened', async () => {
  const { server, router } = await open([anEvent()], { 'POST /notes/event': { id: '2026-12-26-review' } });
  await press(/Review/);
  await press('Open note');
  expect(server.sent('POST /notes/event')).toEqual([{ calendar: 'own', uid: 'e1', start: anEvent().start }]);
  expect(router.currentRoute.value.path).toBe('/notes/2026-12-26-review');
});

test('a reminder leads to its event also when that was moved meanwhile', async () => {
  await open([anEvent()], {}, { at: `/schedule?event=e1&at=${encodeURIComponent(withOffset(at(1, 7)))}` });
  expect(details().getAttribute('aria-label')).toBe('Review');
});

test('an event of the person is changed, and its plan only when that changed', async () => {
  const own = { id: 'e1', title: 'Review', start: withOffset(at(1, 10)), end: withOffset(at(1, 11)) };
  const { server } = await open([anEvent({ plan: { calendar: 'own', uid: 'e1', workspace: 'one', remind: 10 } })], { 'GET /api/schedule/events/e1': own });
  await press(/Review/);
  await press('Edit event');
  await fill(field('Title'), 'Final review');
  await press('Save');
  expect(server.sent('PUT /api/schedule/events/e1')).toEqual([{ title: 'Final review', place: '', text: '', start: own.start, end: own.end }]);
  expect(server.sent('PUT /api/schedule/plan')).toEqual([]);
});

test('one of a series can be deleted, and all of them after a question', async () => {
  const occurrence = withOffset(at(1, 10));
  const { server } = await open([anEvent({ occurrence })]);
  await press(/Review/);
  await press('More actions');
  await press('Delete event');
  await press(/Review/);
  await press('More actions');
  await press('Delete series');
  expect(useDialogStore().active?.title).toBe('Delete “Review”?');
  useDialogStore().accept();
  await settle();
  expect(server.calls.filter((c) => c.call === 'DELETE /api/schedule/events/e1').map((c) => c.query)).toEqual([{ occurrence }, {}]);
});

test('a new event is made with its reminder', async () => {
  const { server } = await open([]);
  await press('New event');
  expect((control('Add') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Title'), 'Dentist');
  await fill(field('Day'), '2030-03-04');
  await fill(field('From'), '14:00');
  await fill(field('To'), '14:45');
  await press('Add');
  expect(server.sent('POST /api/schedule/events')).toEqual([
    { title: 'Dentist', place: '', text: '', start: withOffset(Date.parse('2030-03-04T14:00')), end: withOffset(Date.parse('2030-03-04T14:45')) },
  ]);
  expect(server.sent('PUT /api/schedule/plan')).toEqual([{ calendar: 'own', uid: 'new', workspace: 'one', all_day: false, remind: 10 }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

/** Adds an event on a day, which the server has from then on. */
async function added(day: number, address: string) {
  const events: PlannedEvent[] = [];
  const page = await open([], {
    'GET /api/schedule': (_: unknown, url: URL) => {
      const [from, to] = [url.searchParams.get('from')!, url.searchParams.get('to')!].map(Date.parse);
      return { calendars: CALENDARS, events: events.filter((e) => Date.parse(e.start) >= from && Date.parse(e.start) < to), problems: [] };
    },
    'POST /api/schedule/events': (sent: EditableEvent) => { events.push(anEvent({ ...sent, uid: 'new', id: 'new' })); return { calendar: 'own', uid: 'new', ...sent, id: 'new' }; },
  }, { at: address });
  await press('New event');
  await fill(field('Title'), 'Dentist');
  await fill(field('Day'), dateField(at(day, 12)));
  await fill(field('From'), '14:00');
  await press('Add');
  return page.router.currentRoute.value.query;
}

test.each([
  ['in the agenda', '/schedule', 20, undefined],
  ['in the agenda on a day after its last one', '/schedule', 100, 'week'],
  ['in the week on another day', '/schedule?tab=week', 30, 'week'],
])('a new event is open when it is added %s', async (_, address, day, tab) => {
  const { tab: now } = await added(day, address);
  expect(now).toBe(tab);
  expect(details().getAttribute('aria-label')).toBe('Dentist');
  expect(control(/Dentist/, document.querySelector('.schedule__list')!)).toBeTruthy();
});

test('the week stays when a new event is in it', async () => {
  const { day } = await added(7, `/schedule?tab=week&day=${dateField(startOfWeek(at(7, 12)))}`);
  expect(day).toBe(dateField(startOfWeek(at(7, 12))));
  expect(details().getAttribute('aria-label')).toBe('Dentist');
});

test('the week goes to the first day on which a new series takes place', async () => {
  const day = at(30, 12);
  const { router } = await open([], {}, { at: '/schedule?tab=week' });
  await press('New event');
  await fill(field('Title'), 'Yoga');
  await fill(field('Day'), dateField(day));
  await press('Repeat');
  await press('Daily');
  // What is left is the weekday before that of the first day.
  for (let i = 0; i < 6; i++) await press(weekday(new Date(addDays(day, i)).getDay(), 'long'));
  await press('Add');
  expect(router.currentRoute.value.query.day).toBe(dateField(addDays(day, 6)));
});

test('a new entry is left without a question until something is written', async () => {
  await open([]);
  await press('New event');
  await fill(field('From'), '07:30');
  await press('Task');
  await press('Event');
  await press('Close');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await press('New event');
  await press('Insert');
  await press('Description');
  await fill(field('Description'), 'Bring the numbers.');
  await press('Close');
  expect(useDialogStore().active?.title).toBe('Discard changes?');
  useDialogStore().dismiss();
  await settle();
  expect(textIn(field('Description'))).toBe('Bring the numbers.');
  await fill(field('Description'), '');
  await press('Task');
  await fill(field('Prompt'), 'Tidy up.');
  await press('Close');
  expect(useDialogStore().active?.title).toBe('Discard changes?');
});

test('the end of a new event goes along with its start, and one on the next day says so', async () => {
  const { server } = await open([]);
  await press('New event');
  await fill(field('Title'), 'Dentist');
  await fill(field('Day'), '2030-03-04');
  await fill(field('From'), '14:00');
  await fill(field('To'), '14:45');
  await fill(field('From'), '');
  await fill(field('From'), '16:30');
  expect(textIn(field('To'))).toBe('17:15');
  const dialog = document.querySelector('[role="dialog"]')!;
  const nextDay = date(Date.parse('2030-03-05T00:00'));
  expect(wordsOf(dialog)).not.toContain(nextDay);
  await fill(field('To'), '16:00');
  expect(wordsOf(dialog)).toContain(nextDay);
  await fill(field('From'), '09:00');
  await fill(field('To'), '10:00');
  await press('Add');
  expect(server.sent('POST /api/schedule/events')).toEqual([
    expect.objectContaining({ start: withOffset(Date.parse('2030-03-04T09:00')), end: withOffset(Date.parse('2030-03-04T10:00')) }),
  ]);
});

test('the last day of a new event goes along with its first day', async () => {
  const { server } = await open([]);
  await press('New event');
  await fill(field('Title'), 'Fair');
  await fill(field('Day'), '2030-03-04');
  await press('All day');
  await fill(field('Last day'), '2030-03-06');
  await fill(field('Day'), '2030-04-10');
  expect(textIn(field('Last day'))).toBe('2030-04-12');
  await press('Add');
  expect(server.sent('POST /api/schedule/events')).toEqual([expect.objectContaining({ all_day: true, end: withOffset(Date.parse('2030-04-13T00:00')) })]);
});

test('what happens at a new event is chosen with it', async () => {
  const { server } = await open([]);
  await press('New event');
  await fill(field('Title'), 'Planning');
  // Work of an agent alone is a task, and what one does at an event has another name.
  expect([...document.querySelectorAll('[role="dialog"] button')].map(wordsOf).filter((name) => name === 'Task')).toHaveLength(1);
  await press('Automation');
  await press('Write brief');
  await press('Write summary');
  await press('Start task');
  expect((control('Add') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Prompt'), 'Collect the open questions.');
  expect(control('Automation: Brief, Task, Summary')).toBeTruthy();
  await press('Add');
  expect(server.sent('PUT /api/schedule/plan')).toEqual([
    { calendar: 'own', uid: 'new', workspace: 'one', all_day: false, remind: 10, prepare: true, write_up: true, task: 'Collect the open questions.' },
  ]);
});

test('nothing is planned for a new event that is over', async () => {
  const { server } = await open([]);
  await press('New event');
  await fill(field('Title'), 'Dentist');
  await press('Automation');
  await press('Write brief');
  await fill(field('Day'), '2020-03-04');
  expect(() => control(/^Automation/)).toThrow();
  await press('Add');
  expect(server.sent('POST /api/schedule/events')).toHaveLength(1);
  expect(server.sent('PUT /api/schedule/plan')).toEqual([]);
});

test('what happens at an event is changed together with it', async () => {
  const plan = { calendar: 'own', uid: 'e1', workspace: 'one', remind: 5, notes: true, task: 'Tidy up.' };
  const { server } = await open([anEvent({ plan })], { 'GET /api/schedule/events/e1': { id: 'e1', title: 'Review', start: anEvent({}).start, end: anEvent({}).end } });
  await press(/Review/);
  await press('Edit event');
  const dialog = document.querySelector<HTMLElement>('[role="dialog"]')!;
  await press('Automation: Note, Task', dialog);
  const panel = document.querySelector<HTMLElement>('[role="dialog"][aria-label="Automation"]')!;
  await press('Start task', panel);
  await press('Write brief', panel);
  await press('Save', dialog);
  expect(server.sent('PUT /api/schedule/plan')).toEqual([{ calendar: 'own', uid: 'e1', workspace: 'one', all_day: false, remind: 5, notes: true, prepare: true }]);
});

test('an event whose reminder was not saved is not made twice', async () => {
  let works = false;
  const { server } = await open([], { 'PUT /api/schedule/plan': () => (works ? null : new Refusal(500, 'The disk is full.')), 'PUT /api/schedule/events/new': saved('new') });
  await press('New event');
  await fill(field('Title'), 'Dentist');
  await press('Add');
  expect(alerts()).toContain('Not saved. The disk is full.');
  works = true;
  await press('Add');
  expect(server.sent('POST /api/schedule/events')).toHaveLength(1);
  expect(server.sent('PUT /api/schedule/events/new')).toHaveLength(1);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;
const dialogTitle = () => dialog().querySelector('h2')!.textContent;
test('work is put on the schedule in the form of a new task, and what an event has already goes along', async () => {
  const { server } = await open([]);
  await press('New event');
  await fill(field('Title'), 'Check the links');
  await fill(field('Day'), '2030-03-04');
  await fill(field('From'), '07:30');
  await press('Task');
  expect([dialogTitle(), textIn(field('Prompt'))]).toEqual(['New task', 'Check the links']);
  await fill(field('Prompt'), 'Look for links that are dead.');
  expect(control(/^Model/, dialog())).toBeTruthy();
  await press('Insert');
  await press('Requirements');
  await fill(field('Requirements'), 'No link is dead.');
  await press('Add');
  expect(server.sent('POST /tasks')).toEqual([
    { prompt: 'Look for links that are dead.', criteria: 'No link is dead.', scheduled_at: new Date('2030-03-04T07:30').toISOString() },
  ]);
});

test('work that is done again and again is a routine, and is shown on the day of its first run', async () => {
  const first = at(7, 7, 30);
  const { server, router } = await open([], { 'POST /routines': { id: 'r1', routine_next_run: withOffset(first) } }, { at: '/schedule?tab=week' });
  await press('New event');
  await press('Task');
  await fill(field('Prompt'), 'Look for links that are dead.');
  await press(/^Schedule/);
  // It is on the schedule, so it has a time.
  expect(() => control('Later')).toThrow();
  expect(() => control('Now')).toThrow();
  await press('Repeat');
  expect(dialogTitle()).toBe('New routine');
  await fill(field('Time'), '07:30');
  await press('Add', dialog());
  expect(server.sent('POST /routines')).toEqual([{ prompt: 'Look for links that are dead.', daily: { at: '07:30', days: [], zone: zoneHere() } }]);
  expect(router.currentRoute.value.query.day).toBe(dateField(first));
});

test('an event that repeats is a routine on the same days, and an event again with the time of the routine', async () => {
  await open([]);
  await press('New event');
  await press('Repeat');
  await press('Daily');
  await press(weekday(0, 'long'));
  await fill(field('From'), '08:00');
  await press('Task');
  expect(dialogTitle()).toBe('New routine');
  await press(/^Schedule/);
  expect([textIn(field('Time')), control(weekday(0, 'long')).getAttribute('aria-pressed')]).toEqual(['08:00', 'false']);
  await fill(field('Time'), '11:00');
  await press('Event');
  expect([textIn(field('From')), textIn(field('To'))]).toEqual(['11:00', '12:00']);
  expect(control(/^Repeat/, dialog()).textContent).not.toContain('Once');
});

test('work cannot begin in the past', async () => {
  await open([]);
  await press('New event');
  await press('Task');
  await fill(field('Prompt'), 'Tidy up.');
  await press(/^Schedule/);
  await fill(field('Date and time'), '2020-03-04T07:30');
  const add = control('Add', dialog()) as HTMLButtonElement;
  expect([add.disabled, add.title]).toEqual([true, 'Choose a time in the future.']);
});

test('on a phone work is a sheet too, which says why it was not added', async () => {
  windowIs(390);
  await open([], { 'POST /tasks': new Refusal(500, 'The disk is full.') });
  await press('New event');
  await press('Task');
  await fill(field('Prompt'), 'Tidy up.');
  const adds = [...document.querySelectorAll('button')].filter((b) => wordsOf(b) === 'Add');
  expect(adds).toHaveLength(1);
  await press('Add');
  expect(alerts()).toContain('Not saved. The disk is full.');
  expect(textIn(field('Prompt'))).toBe('Tidy up.');
});

test('the week shows seven days, goes to the next one, and begins an entry where it is pressed', async () => {
  const { server, router } = await open([], {}, { at: '/schedule?tab=week&day=2027-01-06' });
  const asked = () => server.calls.filter((c) => c.call === 'GET /api/schedule').at(-1)!.query;
  expect(addDays(Date.parse(asked().from), 7)).toBe(Date.parse(asked().to));
  const first = asked().from.slice(0, 10);
  await press('Next week');
  expect(asked().from.slice(0, 10)).toBe(dateField(addDays(Date.parse(`${first}T00:00`), 7)));
  expect(router.currentRoute.value.query.tab).toBe('week');

  // Of the twelve hours from 8:00 on, this is a little more than five and a half.
  const column = document.querySelectorAll('.week__column')[2];
  Object.defineProperty(column, 'clientHeight', { value: 1200 });
  const pressed = new MouseEvent('click', { bubbles: true });
  Object.defineProperty(pressed, 'offsetY', { value: 570 });
  column.dispatchEvent(pressed);
  await settle();
  expect(textIn(field('From'))).toBe('13:30');
  expect(textIn(field('Day'))).toBe(dateField(addDays(Date.parse(`${first}T00:00`), 9)));
});

const inWeek = (name: RegExp) => control(name, document.querySelector('.week')!);
const freePlace = () => document.querySelector<HTMLElement>('.week__column')!;

test('the week has events at any hour, and an open one lies over it until something else is pressed', async () => {
  const review = anEvent({ start: withOffset(at(0, 22)), end: withOffset(at(0, 23)) });
  const dinner = anEvent({ uid: 'e2', title: 'Dinner', start: withOffset(at(0, 4)), end: withOffset(at(0, 5)) });
  await open([review, dinner], {}, { at: `/schedule?tab=week&event=e1&at=${encodeURIComponent(review.start)}` });
  expect(details().getAttribute('aria-label')).toBe('Review');
  inWeek(/Dinner/).dispatchEvent(new Event('pointerdown', { bubbles: true }));
  inWeek(/Dinner/).click();
  await settle();
  expect(details().getAttribute('aria-label')).toBe('Dinner');
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
  await settle();
  expect(details()).toBeNull();

  inWeek(/Review/).click();
  await settle();
  freePlace().click();
  await settle();
  expect(details()).toBeNull();
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  freePlace().click();
  await settle();
  expect(document.querySelector('[role="dialog"]')).not.toBeNull();
});

/** Gives what matches a place on the screen, which a page that is not drawn does not have. */
function lies(places: Record<string, { left: number; top: number; width: number; height: number }>) {
  const at = (el: Element) => Object.entries(places).find(([selector]) => el.matches(selector))?.[1] ?? { left: 0, top: 0, width: 0, height: 0 };
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function rect(this: HTMLElement) {
    const { left, top, width, height } = at(this);
    return { left, top, width, height, right: left + width, bottom: top + height, x: left, y: top, toJSON: () => '' };
  });
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockImplementation(function width(this: HTMLElement) { return at(this).width; });
}
const panel = () => details().parentElement!.style;

test('an event of the week opens beside the place that was pressed', async () => {
  lies({
    '[title="First"]': { left: 100, top: 40, width: 80, height: 18 }, '[title="Second"]': { left: 400, top: 60, width: 80, height: 18 },
    '.event-window': { left: 0, top: 0, width: 320, height: 200 },
  });
  const whole = { start: dateField(today), end: dateField(addDays(today, 1)), all_day: true };
  await open([anEvent({ title: 'First', ...whole }), anEvent({ uid: 'e2', id: 'e2', title: 'Second', ...whole })], {}, { at: '/schedule?tab=week' });
  await press('First');
  expect([panel().left, panel().top]).toEqual(['184px', '40px']);
  await press('Second');
  expect([panel().left, panel().top]).toEqual(['484px', '60px']);
  await press('Second');
  expect(details()).toBeNull();
});

test('an event of several days opens beside the day that was pressed', async () => {
  await open([anEvent({ title: 'Fair', start: '2027-01-05', end: '2027-01-08', all_day: true })], {}, { at: '/schedule?tab=week&day=2027-01-06' });
  const fair = [...document.querySelectorAll<HTMLElement>('[title="Fair"]')];
  expect(fair).toHaveLength(3);
  lies({ '.event-window': { left: 0, top: 0, width: 320, height: 200 } });
  fair.forEach((el, i) => { el.getBoundingClientRect = () => ({ left: 100 * (i + 1), top: 40, right: 100 * (i + 1) + 80, bottom: 58, width: 80, height: 18, x: 0, y: 0, toJSON: () => '' }); });
  fair.at(-1)!.click();
  await settle();
  expect(panel().left).toBe('384px');
});

test('the agenda gives the time of an event in one line, and each day its part of one over midnight', async () => {
  await open([
    anEvent({ title: 'Review' }), anEvent({ uid: 'e2', id: 'e2', title: 'Release', start: withOffset(at(1, 22)), end: withOffset(at(2, 1)) }),
    anEvent({ uid: 'e3', id: 'e3', title: 'Deadline', start: withOffset(at(1, 12)), end: withOffset(at(1, 12)) }),
  ]);
  const said = (day: number) => [...document.querySelectorAll('.agenda-day')].find((d) => d.textContent!.includes(date(at(day, 0), at(day, 0))))!
    .querySelectorAll('.agenda-row__time');
  expect([...said(1)].map((t) => t.textContent)).toEqual([times(at(1, 10), at(1, 11)), time(at(1, 12)), `from ${time(at(1, 22))}`]);
  expect([...said(2)].map((t) => t.textContent)).toEqual([`until ${time(at(2, 1))}`]);
});

test('the line of the present time does not cross out the event that is on', async () => {
  await open([anEvent({ start: withOffset(Date.now() - 60_000), end: withOffset(Date.now() + 60_000) })], {}, { at: '/schedule?tab=week' });
  // What comes later in the page lies over what comes before it.
  const line = document.querySelector('.week__now')!;
  expect(line.compareDocumentPosition(inWeek(/Review/)) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

test('the week folds whole days when there are many', async () => {
  const whole = (n: number, day: number) => anEvent({ uid: `w${n}`, title: `Fair ${n}`, start: withOffset(at(day, 0)), end: withOffset(at(day + 1, 0)), all_day: true });
  await open([1, 2, 3, 4, 5].map((n) => whole(n, 0)), {}, { at: '/schedule?tab=week' });
  expect(() => inWeek(/Fair 3/)).toThrow();
  await press('3 more');
  expect(inWeek(/Fair 5/)).toBeTruthy();
  await press('Show fewer');
  expect(() => inWeek(/Fair 3/)).toThrow();
});

test('a phone has one day of the week, below a line with all seven', async () => {
  windowIs(390);
  const review = anEvent({ start: '2027-01-06T10:00:00Z', end: '2027-01-06T11:00:00Z' });
  const { server, router } = await open([review], {}, { at: '/schedule?tab=week&day=2027-01-05' });
  const asked = () => { const { from, to } = server.calls.filter((c) => c.call === 'GET /api/schedule').at(-1)!.query; return [from.slice(0, 10), to.slice(0, 10)]; };
  const [first, last] = asked();
  expect(Date.parse(last) - Date.parse(first)).toBe(7 * 86_400_000);
  expect(document.querySelectorAll('.week__column')).toHaveLength(1);
  const strip = [...document.querySelectorAll('[aria-label="Days"] button')];
  expect(strip).toHaveLength(7);
  expect(strip.filter((d) => d.getAttribute('aria-pressed') === 'true').map((d) => d.getAttribute('aria-label'))).toEqual(['Tuesday, Jan 5']);
  expect(strip.filter((d) => d.classList.contains('busy')).map((d) => d.getAttribute('aria-label'))).toEqual(['Wednesday, Jan 6']);
  expect(() => inWeek(/Review/)).toThrow();
  await press('Wednesday, Jan 6');
  expect(inWeek(/Review/)).toBeTruthy();
  // The other days of the week are there already.
  expect(asked()).toEqual([first, last]);
  await press('Next week');
  expect(router.currentRoute.value.query.day).toBe('2027-01-13');
  await press('Today');
  expect(router.currentRoute.value.query.day).toBe(dateField(today));
});

test.each([[1200, true], [700, false]])('the days of the week are in a bar of %i pixels: %s', async (width, inBar) => {
  windowIs(width);
  serve({ 'GET /api/schedule': { calendars: CALENDARS, events: [], problems: [] } satisfies Schedule, 'GET /api/flows': [], 'GET /routines/runs': { runs: [] } });
  await show({ render: () => [h(Topbar), h(SchedulePage)] }, { pinia, at: '/schedule?tab=week' });
  expect(document.querySelector('header')!.contains(control('Next week'))).toBe(inBar);
});

test('the agenda goes on with the next day that has something, and says when nothing follows', async () => {
  await open([anEvent(), anEvent({ uid: 'e2', title: 'Far away', start: withOffset(at(40, 9)), end: withOffset(at(40, 10)) })]);
  expect(document.body.textContent).not.toContain('Far away');
  expect(document.body.textContent).not.toContain('No more events until');
  await press('More');
  expect(document.body.textContent).toContain('Far away');
  expect(() => control('More')).toThrow();
  expect(document.body.textContent).toContain(`No more events until ${date(at(60, 0), at(60, 0))}.`);
});

const audit = (over: Partial<Task> = {}) => aTask({ id: 'r1', kind: 'routine', title: 'Audit', routine_enabled: true, routine_daily: { at: '09:00', days: [], zone: 'UTC' }, ...over });
const run = (day: number, routine = 'r1') => ({ routine, at: withOffset(at(day, 9)) });
test('the agenda has the next run of each routine, and follows what is changed about it', async () => {
  let runs = [run(1), run(2), run(2, 'r2'), run(3, 'r2')];
  const { server } = await open([], { 'GET /routines/runs': () => ({ runs }) }, { tasks: [audit(), audit({ id: 'r2', title: 'Report' })] });
  expect(days().slice(1)).toEqual([expect.stringMatching(/^Tomorrow.*Audit$/), expect.stringMatching(/Report$/)]);
  expect(days()[2]).not.toContain('Audit');
  const { from, to } = server.calls.find((c) => c.call === 'GET /routines/runs')!.query;
  expect([Date.parse(from), Date.parse(to)]).toEqual([today, addDays(today, 61)]);
  runs = [run(3)];
  useTaskStore().replace([audit({ routine_daily: { at: '09:00', days: [3], zone: 'UTC' } })]);
  await settle();
  expect(days().filter((day) => day.includes('Audit'))).toEqual([expect.stringContaining(date(at(3, 0), at(3, 0)))]);
});

test('the week has every run of a routine as a mark, which takes no room from the events', async () => {
  const next = addDays(startOfWeek(today), 7);
  const nine = (day: number) => withOffset(new Date(addDays(next, day)).setHours(9));
  const runs = [{ routine: 'r1', at: nine(0) }, { routine: 'r1', at: nine(1) }, { routine: 'r2', at: nine(1) }, { routine: 'r3', at: nine(2) }];
  const { router } = await open([anEvent({ start: nine(0), end: withOffset(new Date(next).setHours(10)) })], { 'GET /routines/runs': { runs } }, {
    at: `/schedule?tab=week&day=${dateField(next)}`,
    tasks: [audit(), audit({ id: 'r2', title: 'Report' }), audit({ id: 'r3', title: 'Watch', routine_daily: undefined, routine_interval_seconds: 3600 })],
  });
  expect(inWeek(/Review/).style.width).toContain('/ 1 ');
  const columns = [...document.querySelectorAll('.week__column')];
  const marks = (of: Element) => [...of.querySelectorAll('button')].map((b) => b.getAttribute('aria-label')).filter(Boolean);
  const start = time(nine(0));
  expect(marks(columns[0])).toEqual([`${start} Audit`]);
  expect(marks(columns[1])).toEqual(['2 runs']);
  // One that runs all day long is at the name of the day.
  expect(marks(document.querySelectorAll('.week__day')[2])).toEqual(['Watch']);
  await press('2 runs');
  await press(`${start} Report`);
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Edit routine');
  expect(router.currentRoute.value.query.event).toBeUndefined();
});

test('the events are there when the runs of the routines cannot be loaded', async () => {
  await open([anEvent()], { 'GET /routines/runs': new Refusal(500, 'The disk is full.') });
  expect(alerts()).toEqual([expect.stringContaining('The routines could not be loaded. The disk is full.')]);
  expect(control(/Review/)).toBeTruthy();
});

test('a routine is opened from the day on which it runs, and all of them have a tab', async () => {
  await open([], { 'GET /routines/runs': { runs: [{ routine: 'r1', at: withOffset(at(1, 9)) }] } }, { tasks: [audit()] });
  await press(/Audit/);
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Edit routine');
  await press('Close');
  document.querySelector<HTMLElement>('[role="tab"]:nth-child(3)')!.click();
  await settle();
  expect(control('Runs “Audit” on schedule')).toBeTruthy();
});

test('an event with a reminder says so when the browser blocks notifications', async () => {
  vi.stubGlobal('Notification', { permission: 'denied' });
  readPermission();
  const plan = { calendar: 'own', uid: 'e1', workspace: 'one' };
  await open([anEvent({ title: 'Reminded', plan: { ...plan, remind: 10 } }), anEvent({ uid: 'e2', id: 'e2', title: 'Noted', plan: { ...plan, uid: 'e2', notes: true } })]);
  await press(/Reminded/);
  expect(control('Settings', details()).getAttribute('href')).toBe('/settings?tab=notifications');
  expect(details().textContent).toContain('Notifications are blocked in this browser.');
  await press(/Noted/);
  expect(details().textContent).not.toContain('Notifications are blocked');
});

test('the browser is asked whether it may show reminders when the first one is set', async () => {
  const ask = vi.fn(async () => 'granted');
  vi.stubGlobal('Notification', { permission: 'default', requestPermission: ask });
  await open([anEvent()]);
  expect(ask).not.toHaveBeenCalled();
  await press(/Review/);
  await press('Reminder');
  await press('At the start');
  expect(ask).toHaveBeenCalledTimes(1);
});
