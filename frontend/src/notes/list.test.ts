// The list of the notes, and the ways to make one.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { alerts, control, field, fill, gone, press, Refusal, serve, settle, show, stores, textIn, windowIs, wordsOf, type Answers, type Said } from '../../tests/page';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import type { Entry } from './server';
import { aNote, anEntry, NotesWithQuestions } from '../../tests/notes';
import { aBrowserWithoutSound, aBrowserWithSound } from '../../tests/sound';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  aBrowserWithoutSound();
});

const open = <Call extends string>(answers: Answers<Call>) => {
  const server = serve(answers);
  return show(NotesWithQuestions, { pinia, at: '/notes' }).then((page) => ({ ...page, server }));
};
const days = () => [...document.querySelectorAll('section h2')].map((h) => [h.textContent, h.nextElementSibling?.textContent]);
const rows = () => [...document.querySelectorAll('section li')].map(wordsOf);
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;
/** A drop of a file, as the browser tells of it. */
function drop(on: Element, name: string, text: string) {
  const event = new Event('drop', { bubbles: true, cancelable: true });
  Object.assign(event, { dataTransfer: { files: [new File([text], name)] } });
  on.dispatchEvent(event);
  return settle();
}

it('lists the notes by day, with what is left to do', async () => {
  vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 11, 28, 12) });
  await open({ 'GET /notes': { notes: [
    anEntry({ id: 'c', at: new Date(2026, 11, 22, 15, 30).toISOString(), name: 'Recording of Dec 22, 15:30', about: '', state: 'writing' }),
    anEntry({ id: 'b', at: new Date(2026, 11, 21, 15, 0).toISOString(), name: 'Retro', people: ['Anna', 'Bob', 'Cleo'], about: 'We **agreed**.', open: 2, state: 'done' }),
    anEntry({ id: 'a', at: new Date(2026, 11, 21, 9, 0).toISOString() }),
  ] } });
  expect(days()).toEqual([['Tuesday', 'Dec 22'], ['Monday', 'Dec 21']]);
  expect(rows()[0]).toContain('Recording of Dec 22, 15:30');
  expect(rows()[0]).toContain('Summarizing');
  expect(rows()[1]).toMatch(/^\d+:00 [AP]M ?Retro ?2 proposals ?Anna and 2 others · We agreed\.$/);
  expect(control(/Retro/).getAttribute('href')).toBe('/notes/b');
});

it('says that there are none, and never so when they could not be loaded', async () => {
  let answer: Said<'GET /notes'> = new Refusal(500, 'The notes could not be read.');
  await open({ 'GET /notes': () => answer });
  expect(alerts()).toEqual([expect.stringContaining('The notes could not be loaded. The notes could not be read.')]);
  expect(document.body.textContent).not.toContain('No notes yet');
  answer = { notes: [] };
  await press('Retry');
  expect(document.body.textContent).toContain('No notes yet');
  // There is nothing to search.
  expect(document.querySelector('[type="search"]')).toBeNull();
});

it('searches once somebody stops typing, and keeps the search while a note is open', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  const later = async (ms: number) => { await vi.advanceTimersByTimeAsync(ms); await nextTick(); };
  const server = serve({ 'GET /notes': (_: never, url: URL) => ({ notes: url.searchParams.get('q') === 'retro' ? [anEntry({ name: 'Retro' })] : [anEntry(), anEntry({ id: 'b' })] }), 'GET /notes/2026-12-21-planning': aNote() });
  const showing = show(NotesWithQuestions, { pinia, at: '/notes' });
  await later(10);
  const { router } = await showing;
  for (const text of ['r', 're', 'retro']) {
    const input = field('Search notes') as HTMLInputElement;
    input.value = text;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await later(50);
  }
  await later(300);
  expect(server.calls.map((c) => c.query.q)).toEqual([undefined, 'retro']);
  expect(rows()).toHaveLength(1);
  await router.push('/notes/2026-12-21-planning');
  await later(10);
  await router.push('/notes');
  await later(10);
  expect((field('Search notes') as HTMLInputElement).value).toBe('retro');
  expect(rows()).toHaveLength(1);
});

it('makes a note of what is written at the top, and stays there', async () => {
  const notes: Entry[] = [];
  const { server, router } = await open({ 'GET /notes': () => ({ notes }), 'POST /notes': () => { notes.push(anEntry({ name: 'Ship it on Friday.' })); return aNote(); } });
  await fill(field('New note'), ' Ship it on Friday.\n');
  await press('Save');
  expect(server.sent('POST /notes')).toEqual([{ text: 'Ship it on Friday.' }]);
  expect(router.currentRoute.value.path).toBe('/notes');
  expect(rows()).toEqual([expect.stringContaining('Ship it on Friday.')]);
  expect(textIn(field('New note'))).toBe('');
});

it('has one dark button: Record, and Save once something is written', async () => {
  aBrowserWithSound();
  await open({ 'GET /notes': { notes: [] } });
  const dark = () => [...document.querySelectorAll<HTMLElement>('.btn:not(.quiet, .ghost), .solid')].map((b) => b.getAttribute('aria-label') ?? wordsOf(b));
  expect(dark()).toEqual(['Record']);
  await fill(field('New note'), 'Ship it');
  expect(dark()).toEqual(['Save']);
  expect(control('Record')).toBeTruthy();
  await fill(field('New note'), '');
  expect(dark()).toEqual(['Record']);
});

it('keeps what was written until it is saved, for each workspace', async () => {
  await open({ 'GET /notes': { notes: [] }, 'POST /notes': gone });
  await fill(field('New note'), 'A thought');
  field('New note').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true }));
  await settle();
  expect(alerts()).toEqual([expect.stringContaining('The note was not saved.')]);
  expect(textIn(field('New note'))).toBe('A thought');
  pinia = stores();
  await open({ 'GET /notes': { notes: [] } });
  expect(textIn([...document.querySelectorAll('[aria-label="New note"][role="textbox"]')].at(-1)!)).toBe('A thought');
});

it('makes a note of a transcript that is pasted', async () => {
  const { server, router } = await open({ 'GET /notes': { notes: [] }, 'POST /notes': aNote({ id: 'x' }), 'GET /notes/x': aNote({ id: 'x' }) });
  await press('Transcript');
  expect((control('Create') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Title'), ' Weekly ');
  await fill(field('Date'), '2026-12-21T10:00');
  await fill(field('Transcript'), 'Anna: Hello.');
  await press('Create');
  expect(server.sent('POST /notes')).toEqual([{ title: 'Weekly', at: new Date(2026, 11, 21, 10).toISOString(), transcript: 'Anna: Hello.' }]);
  expect(dialog()).toBeNull();
  expect(router.currentRoute.value.path).toBe('/notes/x');
});

it('takes a file that is dropped on the page, with its name as the title', async () => {
  await open({ 'GET /notes': { notes: [] } });
  await drop(document.querySelector('main')!, 'team_sync.vtt', 'WEBVTT\n\nhello');
  expect(textIn(field('Title'))).toBe('team sync');
  expect(textIn(field('Transcript'))).toBe('WEBVTT\n\nhello');
});

it('keeps the transcript when the server refuses it, and asks before it is lost', async () => {
  await open({ 'GET /notes': { notes: [] }, 'POST /notes': new Refusal(413, 'The transcript is too long.', 'transcript_too_long') });
  await press('Transcript');
  await fill(field('Transcript'), 'Anna: Hello.');
  await press('Create');
  expect(alerts()).toEqual(['The transcript was not saved. The transcript is too long.']);
  expect(textIn(field('Transcript'))).toBe('Anna: Hello.');
  await press('Close');
  await press('Keep editing');
  expect(textIn(field('Transcript'))).toBe('Anna: Hello.');
  await press('Close');
  await press('Discard');
  expect(dialog()).toBeNull();
});

it('has the ways to begin a note at the foot of a phone, with Record at its end', async () => {
  windowIs(390);
  aBrowserWithSound();
  const server = serve({ 'GET /notes': { notes: [anEntry()] }, 'POST /notes': aNote() });
  await show(withFoot(NotesWithQuestions), { pinia, at: '/notes' });
  expect(fieldAtFoot()).toBe(field('New note'));
  const buttons = () => atFoot().flatMap((e) => [...e.querySelectorAll('button')]).map((b) => b.getAttribute('aria-label') ?? wordsOf(b));
  expect(fieldAtFoot()!.closest('.md-field')!.textContent).toContain('Write a note…');
  expect(buttons()).toEqual(['Insert', 'Transcript', 'Record']);
  await press('Transcript');
  expect(dialog().textContent).toContain('New note');
  await press('Close');
  await fill(field('New note'), 'Ship it on Friday.');
  await press('Save');
  expect(server.sent('POST /notes')).toEqual([{ text: 'Ship it on Friday.' }]);
});
