// The list of the notes, and the ways to make one.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { alerts, control, field, fill, gone, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../tests/page';
import { aNote, anEntry, NotesWithQuestions } from '../../tests/notes';
import { useToastStore } from '../ui/toast';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
afterEach(() => vi.useRealTimers());

const open = (answers: Record<string, unknown>) => {
  const server = serve(answers);
  return show(NotesWithQuestions, { pinia, at: '/notes' }).then((page) => ({ ...page, server }));
};
const days = () => [...document.querySelectorAll('section h2')].map((h) => h.textContent);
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
  await open({ 'GET /notes': { notes: [
    anEntry({ id: 'c', at: new Date(2026, 11, 22, 15, 30).toISOString(), title: '', about: '', state: 'writing' }),
    anEntry({ id: 'b', at: new Date(2026, 11, 21, 15, 0).toISOString(), title: 'Retro', people: ['Anna', 'Bob', 'Cleo'], about: 'We **agreed**.', open: 2, state: 'done' }),
    anEntry({ id: 'a', at: new Date(2026, 11, 21, 9, 0).toISOString() }),
  ] } });
  expect(days()).toEqual([expect.stringMatching(/ Dec 22$/), expect.stringMatching(/ Dec 21$/)]);
  expect(rows()[0]).toContain('Without a title');
  expect(rows()[0]).toContain('Is written up');
  expect(rows()[1]).toMatch(/^Retro ?2 to do.*Anna and 2 others · We agreed\.$/);
  expect(control(/^Retro/).getAttribute('href')).toBe('/notes/b');
});

it('says that there are none, and never so when they could not be loaded', async () => {
  let answer: unknown = new Refusal(500, 'The notes could not be read.');
  await open({ 'GET /notes': () => answer });
  expect(alerts()).toEqual([expect.stringContaining('The notes could not be loaded. The notes could not be read.')]);
  expect(document.body.textContent).not.toContain('Write down a thought');
  answer = { notes: [] };
  await press('Try again');
  expect(document.body.textContent).toContain('Write down a thought, or paste the transcript');
});

it('searches once somebody stops typing, and keeps the search while a note is open', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  const later = async (ms: number) => { await vi.advanceTimersByTimeAsync(ms); await nextTick(); };
  const server = serve({ 'GET /notes': (_: never, url: URL) => ({ notes: url.searchParams.get('q') === 'retro' ? [anEntry({ title: 'Retro' })] : [] }), 'GET /notes/2026-12-21-planning': aNote() });
  const showing = show(NotesWithQuestions, { pinia, at: '/notes' });
  await later(10);
  const { router } = await showing;
  for (const text of ['r', 're', 'retro']) {
    const input = field('Search the notes') as HTMLInputElement;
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
  expect((field('Search the notes') as HTMLInputElement).value).toBe('retro');
  expect(rows()).toHaveLength(1);
});

it('makes an empty note and opens it', async () => {
  const { server, router } = await open({ 'GET /notes': { notes: [] }, 'POST /notes': aNote({ id: 'new', title: '', text: '' }), 'GET /notes/new': aNote({ id: 'new', title: '', text: '' }) });
  await press('New note');
  expect(server.sent('POST /notes')).toEqual([{}]);
  expect(router.currentRoute.value.path).toBe('/notes/new');
  expect(field('Title')).toBeTruthy();
});

it('says when a note was not made', async () => {
  await open({ 'GET /notes': { notes: [] }, 'POST /notes': gone });
  await press('New note');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The note was not made.')]);
});

it('makes a note of a transcript that is pasted', async () => {
  const { server, router } = await open({ 'GET /notes': { notes: [] }, 'POST /notes': aNote({ id: 'x' }), 'GET /notes/x': aNote({ id: 'x' }) });
  await press('Paste a transcript');
  expect((control('Make a note') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Title'), ' Weekly ');
  await fill(field('When it was'), '2026-12-21T10:00');
  await fill(field('Transcript'), 'Anna: Hello.');
  await press('Make a note');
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
  await press('Paste a transcript');
  await fill(field('Transcript'), 'Anna: Hello.');
  await press('Make a note');
  expect(alerts()).toEqual(['The transcript was not saved. The transcript is too long.']);
  expect(textIn(field('Transcript'))).toBe('Anna: Hello.');
  await press('Close');
  await press('Stay');
  expect(textIn(field('Transcript'))).toBe('Anna: Hello.');
  await press('Close');
  await press('Leave');
  expect(dialog()).toBeNull();
});
