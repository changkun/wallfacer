// An open note: writing in it, its transcript, and having it written up.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { aNote, NotesWithQuestions } from '../../tests/notes';
import { alerts, control, field, fill, openWorkspace, press, Refusal, serve, show, stores, textIn, wordsOf, type Answers } from '../../tests/page';
import { aBrowserWithSound } from '../../tests/sound';
import { useToastStore } from '../ui/toast';
import type { NoteTranscript } from '../api/types.gen';
import type { Note } from './server';

const HERE = '/notes/2026-12-21-planning';
let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
});
afterEach(() => vi.useRealTimers());

/** Lets this much time pass, with everything that happens meanwhile. */
async function pass(ms = 10) {
  await vi.advanceTimersByTimeAsync(ms);
  await nextTick();
}
/** Does something that waits for the page. */
async function during(work: Promise<unknown>) {
  let over = false;
  void work.finally(() => { over = true; });
  while (!over) await pass();
  return work;
}
const says = () => wordsOf(document.body);
const toasts = () => useToastStore().toasts.map((t) => t.message);

/** A server that keeps one note, as the real one does: each change is a version. */
async function open<Call extends string>(over: Partial<Note> = {}, answers?: Answers<Call>) {
  let now = aNote(over);
  let n = 1;
  const store = (change: Partial<Note>) => { now = { ...now, ...change, version: `v${++n}` }; };
  const server = serve({
    [`GET ${HERE}`]: () => now,
    [`PUT ${HERE}`]: (body: { title: string; text: string; version: string }) => {
      if (body.version !== now.version) return new Refusal(409, 'The note was changed meanwhile.', 'note_changed', { note: now });
      store({ title: body.title.trim(), text: body.text.trim(), empty: !body.title.trim() && !body.text.trim() });
      return now;
    },
    'GET /notes': { notes: [] },
  }, answers);
  const { router } = await during(show(NotesWithQuestions, { pinia, at: HERE })) as Awaited<ReturnType<typeof show>>;
  return { server, router, store, note: () => now };
}
const write = (text: string) => during(fill(field('Text'), text));

describe('leaving', () => {
  const nothing = { title: '', name: 'Note of Dec 21, 10:00', text: '', empty: true };

  it('deletes a note into which nobody has put anything', async () => {
    const { server, router } = await open(nothing, { [`DELETE ${HERE}`]: null });
    await during(router.push('/notes'));
    expect(server.calls.filter((c) => c.call === `DELETE ${HERE}`).map((c) => c.query)).toEqual([{ if: 'empty' }]);
    // The list is read once the note is gone.
    expect(server.calls.map((c) => c.call).slice(-2)).toEqual([`DELETE ${HERE}`, 'GET /notes']);
  });

  it('keeps one in which somebody has just written', async () => {
    const { server, router } = await open(nothing, { [`DELETE ${HERE}`]: null });
    await write('Ship it.');
    await during(router.push('/notes'));
    expect(server.sent(`PUT ${HERE}`)).toHaveLength(1);
    expect(server.sent(`DELETE ${HERE}`)).toEqual([]);
  });
});

describe('writing', () => {
  it('saves by itself after a pause, and says so only while it does', async () => {
    const { server, note } = await open();
    await write('Ship it on Mon');
    expect(says()).toContain('Saving…');
    await write('Ship it on Monday. ');
    await pass(1000);
    expect(server.sent(`PUT ${HERE}`)).toEqual([{ title: 'Planning', text: 'Ship it on Monday. ', version: 'v1' }]);
    expect(says()).not.toMatch(/Sav/);
    // The space at the end stays while somebody writes, although the file does not have it.
    expect(textIn(field('Text'))).toBe('Ship it on Monday. ');
    await during(fill(field('Title'), 'Plan'));
    await pass(1000);
    expect(note()).toMatchObject({ title: 'Plan', text: 'Ship it on Monday.' });
  });

  it('keeps what is typed while the server is not there, and saves it before the page is left', async () => {
    let there = false;
    const { router, server } = await open({}, { [`PUT ${HERE}`]: (body: Partial<Note>) => (there ? aNote({ ...body, version: 'v2' }) : new Refusal(500, 'The note could not be saved.')) });
    await write('More');
    await pass(1000);
    expect(alerts()).toEqual([expect.stringContaining('The note was not saved. The note could not be saved.')]);
    void router.push('/board');
    await pass();
    await during(press('Cancel'));
    expect(router.currentRoute.value.path).toBe(HERE);
    expect(textIn(field('Text'))).toBe('More');
    there = true;
    void router.push('/board');
    await pass();
    expect(router.currentRoute.value.path).toBe('/board');
    expect(server.sent(`PUT ${HERE}`).at(-1)).toMatchObject({ text: 'More' });
  });

  it('shows what was changed by hand, as long as nothing is typed', async () => {
    const { store } = await open();
    store({ text: 'By hand' });
    await pass(31_000);
    expect(textIn(field('Text'))).toBe('By hand');
  });

  it('saves the last words in their own workspace when another one is opened', async () => {
    const { server, router } = await open();
    await write('Last words');
    openWorkspace('two');
    await pass();
    expect(router.currentRoute.value.path).toBe('/notes');
    expect(server.calls.filter((c) => c.call.startsWith('PUT')).map((c) => [c.call, c.body])).toEqual([
      ['PUT /api/o/local/w/one/notes/2026-12-21-planning', { title: 'Planning', text: 'Last words', version: 'v1' }],
    ]);
  });
});

describe('two who write', () => {
  const both = async () => {
    const page = await open();
    page.store({ text: 'From the other' });
    await write('Mine');
    await pass(1000);
    expect(says()).toContain('This note was changed elsewhere.');
    expect(document.querySelector('.conflict')!.textContent).toContain('From the other');
    // Reading the note again, as the page does now and then, does not decide it.
    await pass(31_000);
    expect(textIn(field('Text'))).toBe('Mine');
    return page;
  };

  it('can keep what this person typed', async () => {
    const { note } = await both();
    await during(press('Keep mine'));
    expect(note().text).toBe('Mine');
    expect(says()).not.toContain('changed elsewhere');
  });

  it('can take the other text', async () => {
    const { note, server } = await both();
    await during(press('Use other'));
    expect(textIn(field('Text'))).toBe('From the other');
    await pass(1000);
    expect(note().text).toBe('From the other');
    expect(server.sent(`PUT ${HERE}`)).toHaveLength(1);
  });
});

describe('writing up', () => {
  it('saves what was typed first, and puts what the agent wrote above what is typed meanwhile', async () => {
    let now = aNote();
    const { server } = await open({}, {
      [`GET ${HERE}`]: () => now,
      [`PUT ${HERE}`]: (body: { text: string; version: string }) => {
        const text = now.version === 'v3' && body.version === 'v2' ? `A summary.\n\n## My notes\n\n${body.text}` : body.text;
        now = { ...now, text, version: now.version === 'v1' ? 'v2' : 'v4' };
        return now;
      },
      [`POST ${HERE}/write-up`]: () => { now = { ...now, write_up: { state: 'writing' } }; return now; },
    });
    await write('Typed');
    await during(press('Summarize'));
    expect(server.calls.map((c) => c.call).filter((c) => !c.startsWith('GET'))).toEqual([`PUT ${HERE}`, `POST ${HERE}/write-up`]);
    expect(says()).toContain('Summarizing…');
    expect(() => control('Summarize')).toThrow();

    now = { ...now, version: 'v3', text: 'A summary.\n\n## My notes\n\nTyped', write_up: { state: 'done' } };
    await write('Typed, and more');
    await pass(4000);
    expect(textIn(field('Text'))).toBe('A summary.\n\n## My notes\n\nTyped, and more');
    expect(now.text).toBe('A summary.\n\n## My notes\n\nTyped, and more');
    expect(says()).not.toContain('An agent writes');
  });

  it('shows what the agent wrote soon after it is done', async () => {
    const { store } = await open({ write_up: { state: 'writing' } });
    store({ text: 'A summary.', write_up: { state: 'done' } });
    await pass(4000);
    expect(textIn(field('Text'))).toBe('A summary.');
    expect(says()).not.toContain('An agent writes');
  });

  it('says that it waits for the recording, and follows what comes of that', async () => {
    const { store } = await open({ text: 'Typed', sound: { state: 'listening', done: 0.5 }, write_up: { state: 'planned' } });
    expect(says()).toContain('Transcribing: 50%.');
    expect(() => control('Summarize')).toThrow();
    // What comes has its room above what was typed.
    const coming = document.querySelector('[aria-label="Loading"]')!;
    expect(coming.compareDocumentPosition(field('Text')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // The sound is done a moment before the agent begins.
    store({ sound: { state: '' }, transcript: true });
    await pass(4000);
    store({ write_up: { state: 'writing' } });
    await pass(4000);
    expect(says()).toContain('Summarizing…');
  });

  it('says why it failed and starts again', async () => {
    const { server } = await open({ write_up: { state: 'failed', problem: 'limit' } }, { [`POST ${HERE}/write-up`]: new Refusal(409, 'This note is already being summarized.', 'note_being_written_up') });
    expect(alerts()).toEqual(['The note was not summarized. The agent is at its usage limit. Try again later.']);
    expect(() => control('Summarize')).toThrow();
    await during(press('Retry'));
    expect(server.sent(`POST ${HERE}/write-up`)).toHaveLength(1);
    expect(alerts().at(-1)).toBe('The note was not summarized. This note is already being summarized.');
  });

  it('is offered once there is something in the note, and until then Record is the one thing to do', async () => {
    aBrowserWithSound();
    await open({ text: '' });
    const isMain = () => !control('Record').classList.contains('quiet');
    expect(isMain()).toBe(true);
    expect(() => control('Summarize')).toThrow();
    await write('A thought');
    expect(control('Summarize')).toBeTruthy();
    expect(isMain()).toBe(false);
  });
});

describe('the brief', () => {
  const EVENT = { calendar: 'own', uid: 'e1', title: 'Planning', start: '2026-12-21T10:00:00Z', end: '2026-12-21T11:00:00Z' };
  const START = `POST ${HERE}/brief`;

  it('belongs to a note of an event only', async () => {
    await open();
    expect(() => control('Brief')).toThrow();
  });

  it('is asked for, and is there soon after the agent is done', async () => {
    const { server, store, note } = await open({ event: EVENT }, { [START]: (): Note => { store({ brief: { state: 'writing' } }); return note(); } });
    await during(press('Brief'));
    await during(press('Write'));
    expect(server.sent(START)).toHaveLength(1);
    expect(says()).toContain('Writing the brief…');
    expect(() => control('Write')).toThrow();
    store({ brief: { state: 'done', text: 'Two of **three** landed.', since: '2026-12-21T09:40:00Z', from: [{ id: '2026-12-14-planning', title: 'Planning', at: '2026-12-14T10:00:00Z' }] } });
    await pass(4000);
    expect(says()).toMatch(/Two of three landed\. Written .*, from Planning of /);
    expect(control('Planning', document.querySelector('.brief__from')!).getAttribute('href')).toBe('/notes/2026-12-14-planning');
    expect(control('Rewrite')).toBeTruthy();
  });

  it('is tried again when there is none', async () => {
    const { server, store, note } = await open({ event: EVENT, brief: { state: 'failed', problem: 'no_answer' } }, { [START]: (): Note => { store({ brief: { state: 'writing' } }); return note(); } });
    await during(press('Brief'));
    await during(press('Retry'));
    expect(server.sent(START)).toHaveLength(1);
    expect(alerts()).toEqual([]);
  });

  it('says why it is missing and keeps the one that was there', async () => {
    await open({ event: EVENT, brief: { state: 'failed', problem: 'limit', text: 'The brief of yesterday.' } }, { [START]: new Refusal(409, 'The brief is being written already.', 'note_being_written_up') });
    await during(press('Brief'));
    expect(alerts()).toEqual(['The brief was not written. The agent is at its usage limit. Try again later.']);
    expect(says()).toContain('The brief of yesterday.');
    await during(press('Rewrite'));
    expect(alerts().at(-1)).toBe('The brief was not written. The brief is being written already.');
  });
});

describe('the transcript', () => {
  const LINES = { lines: [{ at: 5, speaker: 'Anna', text: 'Hello.' }, { at: 65, speaker: 'Anna', text: 'We begin.' }, { speaker: '', text: '<img src=x onerror=alert(1)>' }] };

  it('says who spoke and when, as text', async () => {
    await open({ transcript: true }, { [`GET ${HERE}/transcript`]: LINES });
    await during(press('Transcript'));
    expect([...document.querySelectorAll('ol li')].map(wordsOf)).toEqual(['0:05AnnaHello.', '1:05We begin.', '<img src=x onerror=alert(1)>']);
    expect(document.querySelector('ol img')).toBeNull();
  });

  it('appears when it comes from elsewhere while the tab is open', async () => {
    const { store, note } = await open({}, { [`GET ${HERE}/transcript`]: (): NoteTranscript => (note().transcript ? LINES : { lines: [] }) });
    await during(press('Transcript'));
    store({ transcript: true });
    await pass(31_000);
    expect(document.querySelectorAll('ol li')).toHaveLength(3);
  });

  it('is added to a note without one', async () => {
    let now = aNote();
    const { server } = await open({}, {
      [`GET ${HERE}`]: () => now, [`GET ${HERE}/transcript`]: () => (now.transcript ? LINES : { lines: [] }),
      [`POST ${HERE}/transcript`]: () => { now = { ...now, transcript: true }; return now; },
    });
    await during(press('Transcript'));
    expect(says()).toContain('No transcript yet.');
    await during(press('Add transcript'));
    await during(fill(field('Transcript'), 'Anna: Hello.'));
    await during(press('Add', document.querySelector('[role="dialog"]')!));
    expect(server.sent(`POST ${HERE}/transcript`)).toEqual([{ text: 'Anna: Hello.' }]);
    expect(document.querySelectorAll('ol li')).toHaveLength(3);
  });
});

it('is deleted after a question, with what was typed in it', async () => {
  const { server, router } = await open({}, { [`DELETE ${HERE}`]: null });
  await write('More');
  await during(press('More actions'));
  await during(press('Delete'));
  await during(press('Delete'));
  await pass(1000);
  expect(server.calls.map((c) => c.call).filter((c) => !c.startsWith('GET'))).toEqual([`DELETE ${HERE}`]);
  expect(router.currentRoute.value.path).toBe('/notes');
  expect(toasts()).toEqual(['Note deleted.']);
});

it('says when there is no such note, and when a part of it cannot be read', async () => {
  await open({}, { [`GET ${HERE}`]: new Refusal(404, 'There is no such note.') });
  expect(alerts()).toEqual([expect.stringContaining('The note could not be loaded. There is no such note.')]);
});

it('says when the file with its time and its people cannot be read', async () => {
  await open({ broken: true });
  expect(alerts()).toEqual([expect.stringContaining('note.json')]);
});
