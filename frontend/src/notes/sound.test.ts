// What an open note says about its recording: how far it is written down, why not, and
// how long it can be heard.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { aNote, NotesWithQuestions } from '../../tests/notes';
import { alerts, control, press, Refusal, serve, settle, show, stores, wordsOf, type Answers } from '../../tests/page';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import type { Note } from './server';

type Sound = NonNullable<Note['sound']>;
const HERE = '/notes/2026-12-21-planning';

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());

/** Shows a note with a recording. speech says whether something is chosen that writes down what is said. */
async function open<Call extends string>(sound: Sound, answers?: Answers<Call>, speech = true, over: Partial<Note> = {}) {
  const pinia = stores();
  useConfigStore().server = { speech } as never;
  const now = { note: aNote({ sound, ...over }) };
  const server = serve({
    [`GET ${HERE}`]: () => now.note, [`GET ${HERE}/transcript`]: () => ({ lines: now.note.transcript ? [{ speaker: 'Me', text: 'We ship.', at: 0 }] : [] }),
    'GET /notes': { notes: [] },
  }, answers);
  await show(NotesWithQuestions, { pinia, at: HERE });
  return { server, now };
}
const says = () => wordsOf(document.body);
const offers = (name: string) => [...document.querySelectorAll('button, a')].some((b) => wordsOf(b) === name);
const player = () => document.querySelector('audio');

describe('what is being written down', () => {
  it('shows how far it is, and the transcript when it is there', async () => {
    const { now } = await open({ state: 'waiting', seconds: 60 });
    await press('Transcript');
    expect(says()).toContain('Transcribing. You can keep typing.');
    now.note = { ...now.note, sound: { state: 'listening', seconds: 60, done: 0.4 } };
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
    expect(says()).toContain('Transcribing: 40%.');
    now.note = { ...now.note, transcript: true, sound: { state: '', seconds: 60, heard: 60 } };
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
    expect(says()).not.toContain('Transcribing');
    expect(says()).toContain('We ship.');
    expect(player()).toBeNull();
  });

  it('can be stopped here when another window records it', async () => {
    const { server } = await open({ state: 'recording' }, { [`POST ${HERE}/sound/stop`]: aNote({ sound: { state: 'waiting' } }) });
    expect(says()).toContain('This note is being recorded in another window.');
    expect(offers('Record')).toBe(false);
    await press('Stop');
    expect(server.sent(`POST ${HERE}/sound/stop`)).toEqual([{ recording: '' }]);
  });
});

describe('what is not written down', () => {
  it('is kept while nobody does it, and offers the step that is missing', async () => {
    await open({ state: 'kept', problem: 'nobody', seconds: 60 }, {}, false);
    expect(says()).toContain('Transcription is not set up. The recording is kept.');
    expect(control('Set up').getAttribute('href')).toBe('/settings?tab=recording');
    expect(offers('Transcribe')).toBe(false);
  });

  it.each([
    [{ state: 'kept', problem: 'nobody', seconds: 60 }], [{ state: 'failed', problem: 'refused', seconds: 60 }], [{ state: 'recording' }],
  ] as [Sound][])('is not being summarized, though that is planned: %o', async (sound) => {
    await open(sound, {}, false, { write_up: { state: 'planned' }, text: '' });
    expect(says()).not.toContain('Summarizing');
    expect(document.querySelector('[aria-label="Loading"]')).toBeNull();
    // There is nothing that could be summarized without it.
    expect(offers('Summarize')).toBe(false);
  });

  it('does not keep what was typed from being summarized', async () => {
    await open({ state: 'kept', problem: 'nobody', seconds: 60 }, {}, false, { write_up: { state: 'planned' }, text: 'We ship.' });
    expect(offers('Summarize')).toBe(true);
  });

  it('can be written down later', async () => {
    const { server } = await open({ state: 'kept', problem: 'nobody', seconds: 60 }, { [`POST ${HERE}/sound/transcribe`]: aNote({ sound: { state: 'waiting' } }) });
    await press('Transcribe');
    expect(server.sent(`POST ${HERE}/sound/transcribe`)).toHaveLength(1);
  });

  it.each([
    [{ state: 'failed', problem: 'unreachable' }, 'The recording was not transcribed. The service did not respond. The audio is kept.', false],
    [{ state: 'failed', problem: 'refused' }, 'The recording was not transcribed. The service rejected the key. The audio is kept.', true],
    [{ state: 'failed', problem: 'no_address' }, 'The recording was not transcribed. The transcription service has no URL. The audio is kept.', true],
    [{ state: 'failed', problem: 'silent' }, 'No speech in the recording', false],
    [{ state: 'kept', missing: 2, problem: 'limited' }, '2 parts of the recording could not be transcribed. Rate limit reached, or the account has no credit left', false],
  ] as [Sound, string, boolean][])('says why, and can be tried again: %j', async (sound, why, inSettings) => {
    await open(sound, { [`POST ${HERE}/sound/transcribe`]: new Refusal(409, 'The recording is already transcribed.') });
    expect(alerts()).toEqual([expect.stringContaining(why)]);
    expect(offers('Settings')).toBe(inSettings);
    await press('Retry');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The recording was not transcribed. The recording is already transcribed.']);
  });
});

describe('what is kept', () => {
  it('can be heard beside the transcript, and says until when', async () => {
    window.__WALLFACER__ = { serverApiKey: 'k', version: '1' };
    await open({ state: 'kept', seconds: 3725, heard: 3725, since: '2026-12-21T10:00:00Z', until: '2099-01-03T10:00:00Z' });
    expect(alerts()).toEqual([]);
    expect(says()).not.toContain('recording');
    await press('Transcript');
    expect(player()!.getAttribute('src')).toBe(`/api/o/local/w/one${HERE}/sound?since=2026-12-21T10%3A00%3A00Z&token=k`);
    expect(says()).toMatch(/1:02:05 · deleted on Jan 3, 2099/);
    delete window.__WALLFACER__;
  });

  it('is deleted after a question, and the transcript stays', async () => {
    const { server } = await open({ state: 'kept', seconds: 60, heard: 60 }, { [`DELETE ${HERE}/sound`]: aNote({ transcript: true, sound: { state: '', seconds: 60, heard: 60 } }) });
    await press('Transcript');
    expect(says()).toContain('1:00');
    await press('Delete');
    await press('Cancel');
    expect(server.sent(`DELETE ${HERE}/sound`)).toEqual([]);
    await press('Delete');
    await press('Delete', document.querySelector('[role="alertdialog"], [role="dialog"], dialog')!);
    expect(server.sent(`DELETE ${HERE}/sound`)).toHaveLength(1);
  });
});
