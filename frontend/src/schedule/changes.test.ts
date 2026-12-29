import { beforeEach, expect, test } from 'vitest';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, wordsOf, type Answers, type Said } from '../../tests/page';
import type { Calendar, EditableEvent, PlannedEvent } from '../api/types';
import { addDays, dateField, startOfDay, withOffset } from '../lib/days';
import { removeStored } from '../lib/storage';
import { useDialogStore } from '../ui/dialog';
import SchedulePage from './SchedulePage.vue';

const at = (days: number, hour: number) => withOffset(new Date(addDays(startOfDay(Date.now()), days)).setHours(hour, 0));
const OWN: Calendar = { id: 'own', account: '', name: 'Wallfacer', writable: true };
const PRIVATE: Calendar = { id: 'a/private', account: 'ana@example.com', name: 'Private', writable: true };
const READ: Calendar = { id: 'a/team', account: 'ana@example.com', name: 'Team' };
const HIDDEN: Calendar = { ...PRIVATE, id: 'a/old', name: 'Old', hidden: true };

/** One of a series in the calendar of the person at Google. */
const YOGA: PlannedEvent = {
  calendar: PRIVATE.id, uid: 'yoga@google.com', id: 'yoga_1', title: 'Yoga', occurrence: at(1, 18), start: at(1, 18), end: at(1, 19),
  link: 'https://www.google.com/calendar/event?eid=1',
};
const ONE = 'GET /api/schedule/events/yoga_1';
const alone: EditableEvent = { id: 'yoga_1', calendar: PRIVATE.id, uid: YOGA.uid, version: '"7"', occurrence: YOGA.occurrence, title: 'Yoga', start: YOGA.start, end: YOGA.end };
const series: EditableEvent = { ...alone, id: 'yoga', version: '"5"', occurrence: undefined, start: at(-6, 18), end: at(-6, 19), repeat: { at: '18:00', days: [2], zone: 'UTC' } };

beforeEach(() => removeStored('wallfacer-schedule-calendar'));

async function open<Call extends string>(events: PlannedEvent[] = [], answers?: Answers<Call>, calendars = [OWN, READ, HIDDEN, PRIVATE]) {
  const server = serve({
    'GET /api/schedule': () => ({ calendars, events, problems: [] }), 'GET /api/flows': [], 'GET /api/agents': [], 'PUT /api/schedule/plan': null,
    'POST /api/schedule/events': (e: EditableEvent) => ({ calendar: 'own', ...e, id: `is-${e.id}`, uid: 'new@google.com', version: '"1"' }),
    [ONE]: (_: unknown, url: URL) => (url.searchParams.get('series') ? series : alone),
    'PUT /api/schedule/events/yoga_1': (e: object) => ({ ...alone, ...e }), 'PUT /api/schedule/events/yoga': (e: object) => ({ ...series, ...e }),
    'DELETE /api/schedule/events/yoga_1': null, 'DELETE /api/schedule/events/yoga': null,
  }, answers);
  return { ...await show(SchedulePage, { pinia: stores(), at: '/schedule' }), server };
}
const queries = (server: ReturnType<typeof serve>, call: string) => server.calls.filter((c) => c.call === call).map((c) => c.query);
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;
const chosen = () => wordsOf(control('Calendar', dialog()));

async function add(title: string) {
  await press('New entry');
  await fill(field('Title'), title);
}

test('while only the own calendar can be written to, there is none to choose', async () => {
  await open([], {}, [OWN, READ, HIDDEN]);
  await press('New entry');
  expect(() => control('Calendar', dialog())).toThrow();
});

test('an event goes into the calendar that was chosen, and the choice is remembered', async () => {
  const { server } = await open();
  await add('Dentist');
  expect(chosen()).toBe('Wallfacer');
  await press('Calendar', dialog());
  expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Wallfacer Only on this computer', 'Private ana@example.com']);
  await press(/^Private/);
  await press('Add the event');
  expect(server.sent('POST /api/schedule/events')).toEqual([expect.objectContaining({ title: 'Dentist', calendar: PRIVATE.id, id: expect.stringMatching(/^[0-9a-f]{32}$/) })]);
  // What should happen is for the event as the calendar has it.
  expect(server.sent('PUT /api/schedule/plan')).toEqual([{ calendar: PRIVATE.id, uid: 'new@google.com', workspace: 'one', all_day: false, remind: 10 }]);

  await add('Lunch');
  expect(chosen()).toBe('Private');
  await press('Task');
  expect(() => control('Calendar', dialog())).toThrow();
});

test('a calendar that is not there any more is not chosen', async () => {
  await open();
  await press('New entry');
  await press('Calendar', dialog());
  await press(/^Private/);
  document.body.replaceChildren();
  await open([], {}, [OWN, { ...PRIVATE, id: 'b/other', name: 'Other' }]);
  await press('New entry');
  expect(chosen()).toBe('Wallfacer');
});

test('an event that the schedule does not show yet says so', async () => {
  await open();
  await add('Dentist');
  await press('Calendar', dialog());
  await press(/^Private/);
  expect(dialog().textContent).not.toContain('60 days');
  await fill(field('Day'), dateField(addDays(Date.now(), 90)));
  expect(dialog().textContent).toContain('The schedule shows it from 60 days before.');
  await press('Calendar', dialog());
  await press(/^Wallfacer/);
  expect(dialog().textContent).not.toContain('60 days');
});

test('a second try asks for the same event, and one that is there is not made again', async () => {
  let answer: Refusal | undefined = new Refusal(502, 'The calendar did not say whether it made the change.');
  let planned: Said<'PUT /api/schedule/plan'> = new Refusal(500, 'The disk is full.');
  const { server } = await open([], {
    'POST /api/schedule/events': (e: EditableEvent) => answer ?? { ...e, id: 'is-there', uid: 'new@google.com', version: '"1"' },
    'PUT /api/schedule/events/is-there': (e: object) => ({ id: 'is-there', uid: 'new@google.com', ...e }), 'PUT /api/schedule/plan': () => planned,
  });
  await add('Dentist');
  await press('Calendar', dialog());
  await press(/^Private/);
  await press('Add the event');
  expect(alerts()).toContain('It was not saved. The calendar did not say whether it made the change.');
  answer = undefined;
  await press('Add the event');
  const [first, second] = server.sent('POST /api/schedule/events') as EditableEvent[];
  expect(second.id).toBe(first.id);
  expect(alerts()).toContain('It was not saved. The disk is full.');
  planned = null;
  await press('Add the event');
  expect(server.sent('POST /api/schedule/events')).toHaveLength(2);
  expect(server.sent('PUT /api/schedule/events/is-there')).toEqual([expect.objectContaining({ version: '"1"', calendar: PRIVATE.id })]);
});

test('one of a series is changed alone, stays open where it went, and its reminder is its own', async () => {
  const events = [YOGA, { ...YOGA, id: 'yoga_2', occurrence: at(8, 18), start: at(8, 18), end: at(8, 19) }];
  const { server, router } = await open(events, {
    'PUT /api/schedule/events/yoga_1': (e: EditableEvent) => { events[0] = { ...YOGA, ...e }; return { ...alone, ...e }; },
  });
  await press(/Yoga/);
  await press('Edit the event');
  await press('Only this one');
  expect(queries(server, ONE)).toEqual([{ calendar: PRIVATE.id }]);
  expect(dialog().textContent).toContain('Only this one of the series is changed');
  expect(() => control('How often', dialog())).toThrow();
  expect(() => control('Calendar', dialog())).toThrow();
  await fill(field('From'), '20:00');
  await fill(field('To'), '21:00');
  await press('When to be reminded', dialog());
  await press('5 minutes before');
  await press('Save');
  expect(server.sent('PUT /api/schedule/events/yoga_1')).toEqual([{ calendar: PRIVATE.id, version: '"7"', title: 'Yoga', place: '', text: '', start: at(1, 20), end: at(1, 21) }]);
  expect(server.sent('PUT /api/schedule/plan')).toEqual([{ calendar: PRIVATE.id, uid: YOGA.uid, occurrence: YOGA.occurrence, workspace: 'one', all_day: false, remind: 5 }]);
  expect(router.currentRoute.value.query.at).toBe(at(1, 20));
});

test('a whole series is changed, and what was changed elsewhere is not lost', async () => {
  const { server } = await open([YOGA], { 'PUT /api/schedule/events/yoga': new Refusal(409, 'This event was changed elsewhere in the meantime.') });
  await press(/Yoga/);
  await press('Edit the event');
  await press('All of the series');
  expect(queries(server, ONE)).toEqual([{ calendar: PRIVATE.id, series: 'true' }]);
  expect(control('How often', dialog())).toBeTruthy();
  await fill(field('Title'), 'Pilates');
  await press('Save');
  expect(server.sent('PUT /api/schedule/events/yoga')).toEqual([expect.objectContaining({ title: 'Pilates', version: '"5"', start: series.start, repeat: series.repeat })]);
  expect(alerts()).toContain('It was not saved. This event was changed elsewhere in the meantime.');
  expect(field('Title', dialog())).toBeTruthy();
});

test('a series that the form cannot show keeps its days', async () => {
  const { server } = await open([YOGA], { [ONE]: { ...series, repeat: undefined, other_repeat: true } });
  await press(/Yoga/);
  await press('Edit the event');
  await press('All of the series');
  expect(dialog().textContent).toContain('Its days can only be changed in its calendar');
  expect((field('Day', dialog()) as HTMLInputElement).disabled).toBe(true);
  await fill(field('Title'), 'Pilates');
  await press('Save');
  expect(server.sent('PUT /api/schedule/events/yoga')).toEqual([expect.objectContaining({ other_repeat: true, start: series.start })]);
});

test('an event of a calendar is deleted as it was when the person was asked', async () => {
  const { server } = await open([YOGA], { [ONE]: (_: unknown, url: URL) => (url.searchParams.get('series') ? { ...series, title: 'Pilates' } : alone) });
  await press(/Yoga/);
  await press('More for the event');
  await press('Delete all of them');
  expect(useDialogStore().active).toMatchObject({ title: 'Delete “Pilates”?', message: expect.stringContaining('It is deleted in its calendar too.') });
  useDialogStore().dismiss();
  await settle();
  expect(queries(server, 'DELETE /api/schedule/events/yoga')).toEqual([]);
  await press('More for the event');
  await press('Delete all of them');
  useDialogStore().accept();
  await settle();
  expect(queries(server, 'DELETE /api/schedule/events/yoga')).toEqual([{ calendar: PRIVATE.id, version: '"5"' }]);

  await press(/Yoga/);
  await press('More for the event');
  await press('Delete only this one');
  expect(queries(server, 'DELETE /api/schedule/events/yoga_1')).toEqual([{ calendar: PRIVATE.id, version: '"7"' }]);
});

test.each([
  ['with other people', { fixed: 'others' as const }, 'This event has other people in it. Change it in its calendar, which lets them know.'],
  ['of a special kind', { fixed: 'special' as const }, 'This is a special kind of event, such as a birthday. Only its calendar can change it.'],
])('an event %s says why it is not changed here, and leads to its calendar', async (_, over, sentence) => {
  await open([{ ...YOGA, id: undefined, ...over }]);
  await press(/Yoga/);
  expect(document.querySelector('aside')!.textContent).toContain(sentence);
  expect(control(/Open in Google Calendar/).getAttribute('href')).toBe(YOGA.link);
  expect(() => control('Edit the event')).toThrow();
  expect(() => control('More for the event')).toThrow();
});

test('an event of a calendar that is only read leads to where changes are allowed', async () => {
  await open([{ ...YOGA, id: undefined, link: 'https://example.com/x' }], {}, [OWN, { ...PRIVATE, writable: false, only_read: true }]);
  await press(/Yoga/);
  expect(control('Allow changes…').getAttribute('href')).toBe('/settings?tab=calendars');
  expect(control(/Open its page/).getAttribute('href')).toBe('https://example.com/x');
});
