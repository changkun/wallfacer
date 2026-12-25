// What an open note says about its recording: how far it is written down, why not, and
// how long it can be heard.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { aNote, NotesWithQuestions } from '../../tests/notes';
import { alerts, control, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import type { Note } from './server';

type Sound = NonNullable<Note['sound']>;
const HERE = '/notes/2026-12-21-planning';

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());

/** Shows a note with a recording. speech says whether something is chosen that writes down what is said. */
async function open(sound: Sound, { speech = true, ...answers }: Record<string, unknown> & { speech?: boolean } = {}) {
  const pinia = stores();
  useConfigStore().server = { speech } as never;
  const now = { note: aNote({ sound }) };
  const server = serve({
    [`GET ${HERE}`]: () => now.note, [`GET ${HERE}/transcript`]: () => ({ lines: now.note.transcript ? [{ speaker: 'Me', text: 'We ship.', at: 0 }] : [] }),
    'GET /notes': { notes: [] }, ...answers,
  });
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
    expect(says()).toContain('What was said is being written down. You can go on typing.');
    now.note = { ...now.note, sound: { state: 'listening', seconds: 60, done: 0.4 } };
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
    expect(says()).toContain('What was said is being written down: 40%.');
    now.note = { ...now.note, transcript: true, sound: { state: '', seconds: 60, heard: 60 } };
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
    expect(says()).not.toContain('being written down');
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
  it('is kept while nobody does it, and leads to the settings', async () => {
    await open({ state: 'kept', problem: 'nobody', seconds: 60 }, { speech: false });
    expect(says()).toContain('The recording is kept. Nothing is chosen that writes it down.');
    expect(control('Settings').getAttribute('href')).toBe('/settings?tab=recording');
    expect(offers('Write it down')).toBe(false);
  });

  it('can be written down later', async () => {
    const { server } = await open({ state: 'kept', problem: 'nobody', seconds: 60 }, { [`POST ${HERE}/sound/transcribe`]: aNote({ sound: { state: 'waiting' } }) });
    await press('Write it down');
    expect(server.sent(`POST ${HERE}/sound/transcribe`)).toHaveLength(1);
  });

  it.each([
    [{ state: 'failed', problem: 'unreachable' }, 'The recording is not written down. The service does not answer. The sound is kept.', false],
    [{ state: 'failed', problem: 'refused' }, 'The recording is not written down. The service does not accept the key. The sound is kept.', true],
    [{ state: 'failed', problem: 'silent' }, 'Nobody was heard in the recording', false],
    [{ state: 'kept', missing: 2, problem: 'limited' }, '2 parts of the recording could not be written down. The service takes no more for now', false],
  ] as [Sound, string, boolean][])('says why, and can be tried again: %j', async (sound, why, inSettings) => {
    await open(sound, { [`POST ${HERE}/sound/transcribe`]: new Refusal(409, 'All that was recorded is in the transcript already.') });
    expect(alerts()).toEqual([expect.stringContaining(why)]);
    expect(offers('Settings')).toBe(inSettings);
    await press('Try again');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The recording is not written down. All that was recorded is in the transcript already.']);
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
    expect(says()).toMatch(/1:02:05 recorded\. It is deleted on Jan 3, 2099/);
    delete window.__WALLFACER__;
  });

  it('is deleted after a question, and the transcript stays', async () => {
    const { server } = await open({ state: 'kept', seconds: 60, heard: 60 }, { [`DELETE ${HERE}/sound`]: aNote({ transcript: true, sound: { state: '', seconds: 60, heard: 60 } }) });
    await press('Transcript');
    expect(says()).toContain('It is kept.');
    await press('Delete');
    await press('Cancel');
    expect(server.sent(`DELETE ${HERE}/sound`)).toEqual([]);
    await press('Delete');
    await press('Delete the recording');
    expect(server.sent(`DELETE ${HERE}/sound`)).toHaveLength(1);
  });
});
