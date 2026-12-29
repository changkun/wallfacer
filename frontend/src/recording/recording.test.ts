// A recording: what is asked before it, what reaches the server, and what is said when
// something is wrong.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { aNote } from '../../tests/notes';
import { alerts, aWorkspace, control, field, fill, gone, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../tests/page';
import { aBrowserWithoutSound, aBrowserWithSound, type Devices } from '../../tests/sound';
import type { Note } from '../notes/server';
import NotesPage from '../notes/NotesPage.vue';
import RecordingMark from '../shell/RecordingMark.vue';
import RecordingWarning from '../shell/RecordingWarning.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useToastStore } from '../ui/toast';
import { useRecorder } from './recorder';

const HERE = '/notes/2026-12-21-planning';
const Console = { components: { NotesPage, RecordingMark, RecordingWarning }, template: '<header><RecordingMark /></header><RecordingWarning /><NotesPage />' };

// The clock runs as always, and can be put forward.
beforeEach(() => vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'], shouldAdvanceTime: true, advanceTimeDelta: 2 }));
afterEach(async () => {
  await useRecorder().stop();
  vi.useRealTimers();
});
async function later(ms: number) {
  await vi.advanceTimersByTimeAsync(ms);
  await settle();
}

const says = () => wordsOf(document.body);
const toasts = () => useToastStore().toasts.map((t) => t.message);
const offers = (name: string) => [...document.querySelectorAll('button')].some((b) => wordsOf(b) === name);

interface Recorded { recording: string; side: string; from: number; to: number; loudest: number }

/** The workspace of the note, as it is also asked for while the tab shows another one. */
const ONE = '/api/o/local/w/one';

/** Shows a note in a browser with sound, and a server that keeps what is recorded, in seconds. */
async function open(devices: Devices = {}, over: Partial<Note> = {}, at = HERE) {
  const pinia = stores();
  const browser = aBrowserWithSound(devices);
  let note = aNote(over);
  let begun = 0;
  const got: Recorded[] = [];
  /** What the server answers in place of taking the sound. */
  const says: { refuses?: () => Refusal } = {};
  const all = serve({
    [`GET ${ONE}${HERE}`]: () => note,
    [`PUT ${ONE}${HERE}`]: (typed: Pick<Note, 'title' | 'text'>) => { note = { ...note, ...typed, name: typed.title || note.name }; return note; },
    [`GET ${ONE}/notes`]: { notes: [] },
    [`POST ${ONE}/notes`]: (made: Partial<Note>) => { note = aNote({ title: '', name: 'Note of Dec 21, 10:00', text: made.text ?? '' }); return note; },
    [`DELETE ${ONE}${HERE}`]: null,
    'POST /api/workspaces/one/open': aWorkspace('one', ['/srv/app']),
    [`POST ${ONE}${HERE}/sound`]: () => {
      note = { ...note, sound: { ...note.sound, state: 'recording' } };
      return { note, recording: `r${++begun}` };
    },
    [`PUT ${ONE}${HERE}/sound/{side}`]: (body: Int16Array, url: URL) => {
      if (says.refuses) return says.refuses();
      const from = Number(url.searchParams.get('at')) / 16_000;
      got.push({ recording: url.searchParams.get('recording')!, side: url.pathname.split('/').at(-1)!, from, to: from + body.length / 16_000, loudest: body.reduce((a, b) => Math.max(a, b), 0) });
      return null;
    },
    [`POST ${ONE}${HERE}/sound/stop`]: () => {
      note = { ...note, sound: { state: 'waiting', seconds: 12 } };
      return note;
    },
  });
  const { router } = await show(Console, { pinia, at });
  return { browser, server: Object.assign(says, { got, all }), router };
}
async function begin(what: 'microphone' | 'call' = 'microphone') {
  await press('Record');
  if (what === 'call') {
    document.querySelectorAll<HTMLInputElement>('[type="radio"]')[1].click();
    await settle();
  }
  await press('Start');
}
const line = () => document.querySelector('[aria-label="Recording"]');
const warned = () => wordsOf(document.querySelector('.recording-warning')!);

describe('from the list of the notes', () => {
  it('makes a note with what is written there once the recording begins, and opens it', async () => {
    const { server, router } = await open({}, {}, '/notes');
    await fill(field('New note'), 'Ask for the budget.');
    await press('Record');
    expect(server.all.sent('POST /notes')).toEqual([]);
    await press('Start');
    expect(server.all.sent('POST /notes')).toEqual([{ text: 'Ask for the budget.' }]);
    expect(router.currentRoute.value.path).toBe(HERE);
    expect(line()).not.toBeNull();
    expect(textIn(field('Text'))).toBe('Ask for the budget.');
    await router.push('/notes');
    await settle();
    expect(textIn(field('New note'))).toBe('');
  });

  it('leaves no note behind when the microphone is refused', async () => {
    const { server, router } = await open({ refuses: 'NotAllowedError' }, {}, '/notes');
    await fill(field('New note'), 'Ask for the budget.');
    await begin();
    expect(alerts()).toEqual([expect.stringContaining('The recording did not start.')]);
    expect(server.all.sent(`DELETE ${HERE}`)).toHaveLength(1);
    expect(router.currentRoute.value.path).toBe('/notes');
    expect(textIn(field('New note'))).toBe('Ask for the budget.');
  });
});

describe('before a recording', () => {
  it('asks once in each note whether all agree', async () => {
    const { browser, server } = await open();
    await press('Record');
    expect(says()).toContain('Get consent from everyone before you record.');
    await press('Close');
    expect(browser.asked).toEqual([]);
    expect(server.all.sent(`POST ${HERE}/sound`)).toEqual([]);
    await begin();
    expect(browser.asked).toEqual(['microphone without echoes']);
    expect(server.all.sent(`POST ${HERE}/sound`)).toEqual([{ call: false }]);
    await browser.hears(12);
    await press('Stop');
    await press('Record');
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(line()).not.toBeNull();
  });

  it('offers the sound of the call only where the browser has it', async () => {
    await open();
    await press('Record');
    expect(says()).not.toContain('The sound of the call');
    expect(document.querySelector('[type="radio"]')).toBeNull();
  });

  it('asks for the sound of the call first, uses no picture, and remembers the choice', async () => {
    const { browser, server } = await open({ shares: true });
    await begin('call');
    expect(browser.asked).toEqual(['call', 'microphone without echoes']);
    expect(server.all.sent(`POST ${HERE}/sound`)).toEqual([{ call: true }]);
    expect(browser.held().tracks).toEqual(['audio', 'audio']);
    await browser.hears(12);
    await press('Stop');
    await press('Record');
    expect(document.querySelectorAll<HTMLInputElement>('[type="radio"]')[1].checked).toBe(true);
    expect(says()).not.toContain('Get consent');
  });

  it.each([
    [{ refuses: 'NotAllowedError' }, 'Microphone access is blocked.'],
    [{ refuses: 'NotFoundError' }, 'No microphone found.'],
    [{ refuses: 'NotReadableError' }, 'Another app may be using it.'],
    [{ shares: true, refusesCall: 'NotAllowedError' }, 'No audio was shared.'],
    [{ shares: true, sharesSound: false }, 'The share has no audio.'],
    [{ shares: true, refuses: 'NotAllowedError' }, 'Microphone access is blocked.'],
  ] as [Devices, string][])('says why it cannot, and lets go of all devices: %j', async (devices, why) => {
    const { browser, server } = await open(devices);
    await begin(devices.shares ? 'call' : 'microphone');
    expect(alerts()).toEqual([expect.stringMatching(/^The recording did not start\. /)]);
    expect(alerts()[0]).toContain(why);
    expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
    expect(server.all.sent(`POST ${HERE}/sound`)).toEqual([]);
    expect(line()).toBeNull();
    await press('Close');
    await press('Record');
    expect(alerts()).toEqual([]);
  });

  it('lets go of the microphone when the server does not begin', async () => {
    const { browser, server } = await open();
    server.all.calls.length = 0;
    vi.stubGlobal('fetch', gone);
    await begin();
    expect(alerts()[0]).toContain('Wallfacer does not answer.');
    expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
  });

  it('is not offered where the browser has no microphone', async () => {
    await open();
    expect(offers('Record')).toBe(true);
    document.body.innerHTML = '';
    aBrowserWithoutSound();
    serve({ [`GET ${HERE}`]: aNote(), 'GET /notes': { notes: [] } });
    await show(Console, { pinia: stores(), at: HERE });
    expect(says()).toContain('Summarize');
    expect(offers('Record')).toBe(false);
  });
});

describe('while it is recorded', () => {
  it('shows the time and the note, and sends both sides every few seconds', async () => {
    const { browser, server } = await open({ shares: true });
    await begin('call');
    await browser.hears(4, { me: 100, others: 200 });
    expect(server.got).toEqual([]);
    await browser.hears(8, { me: 100, others: 200 });
    expect(wordsOf(line()!)).toBe('0:12Stop');
    expect(offers('Record')).toBe(false);
    expect(says()).not.toContain('in another window');
    await press('Stop');
    expect(line()).toBeNull();
    expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
    for (const [side, loudest] of [['me', 100], ['others', 200]] as const) {
      const parts = server.got.filter((p) => p.side === side);
      expect(parts.length).toBeGreaterThan(1);
      expect(parts.every((p, i) => p.from === (i ? parts[i - 1].to : 0) && p.loudest === loudest && p.recording === 'r1')).toBe(true);
      expect(parts.at(-1)!.to).toBe(12);
    }
    expect(server.all.sent(`POST ${HERE}/sound/stop`)).toEqual([{ recording: 'r1' }]);
    expect(says()).toContain('Transcribing');
  });

  it('goes on in another workspace, and leads back', async () => {
    const { browser, server, router } = await open();
    await begin();
    await router.push('/board');
    openWorkspace('two');
    await browser.hears(6);
    expect(server.got).toMatchObject([{ side: 'me', from: 0, to: 5 }]);
    expect(wordsOf(line()!)).toContain('Planning');
    await press(/^Planning/);
    expect(useOpenWorkspaceStore().id).toBe('one');
    expect(router.currentRoute.value.path).toBe(HERE);
  });

  it('shows the title that the note gets while it is recorded, on every page but its own', async () => {
    const { router } = await open({}, { title: '', name: 'Recording of Dec 21, 10:00' });
    await begin();
    expect(wordsOf(line()!)).not.toContain('Recording of');
    // There is nowhere to go, so only Stop is a button.
    expect([...line()!.querySelectorAll('button')].map(wordsOf)).toEqual(['Stop']);
    await fill(field('Title'), 'Retro');
    await router.push('/notes');
    await vi.waitFor(() => expect(wordsOf(line()!)).toContain('Retro'), { timeout: 5000 });
    await press(/^Retro/, line() as HTMLElement);
    expect(router.currentRoute.value.path).toBe(HERE);
  });

  it('is not taken for that of a note with the same name in another workspace', async () => {
    const { router, server } = await open();
    await begin();
    openWorkspace('two');
    let other = aNote();
    server.all.answers({ [`GET ${HERE}`]: () => other, [`PUT ${HERE}`]: ({ title, text }: Pick<Note, 'title' | 'text'>) => (other = { ...other, title, text, name: title }) });
    await vi.waitFor(() => expect(router.currentRoute.value.path).toBe('/notes')); // The note is not in this one.
    await router.push(HERE);
    await settle();
    await fill(field('Title'), 'Retro');
    await vi.waitFor(() => expect(server.all.sent(`PUT ${HERE}`)).toHaveLength(1), { timeout: 5000 });
    expect(wordsOf(line()!)).toContain('Planning');
  });

  it('asks before the window is closed, and only then', async () => {
    const { browser } = await open();
    const asks = () => !window.dispatchEvent(new Event('beforeunload', { cancelable: true }));
    expect(asks()).toBe(false);
    await begin();
    expect(asks()).toBe(true);
    await browser.hears(1);
    await press('Stop');
    expect(asks()).toBe(false);
  });

  it('keeps the sound while the server is away, and sends it when it is back', async () => {
    const { browser, server } = await open();
    await begin();
    await browser.hears(6);
    server.refuses = gone;
    await browser.hears(20);
    expect(warned()).toContain('Wallfacer is not responding. Keep this window open');
    const tries = server.all.calls.length;
    await browser.hears(10);
    expect(server.all.calls.length).toBe(tries); // not with each new part
    server.refuses = undefined;
    await later(3000);
    await browser.hears(1);
    expect(warned()).not.toContain('not responding');
    await press('Stop');
    expect(server.got.at(-1)!.to).toBe(37);
    expect(server.got.every((p, i) => p.from === (i ? server.got[i - 1].to : 0))).toBe(true);
  });

  it('waits after Stop until the server has all of it', async () => {
    const { browser, server } = await open();
    await begin();
    server.refuses = () => new Refusal(500, 'The recording could not be saved.', 'sound_not_saved');
    await browser.hears(6);
    await press('Stop');
    expect((control('Saving…') as HTMLButtonElement).disabled).toBe(true);
    server.refuses = undefined;
    await later(3000);
    expect(server.got).toMatchObject([{ from: 0, to: 6 }]);
    expect(line()).toBeNull();
    expect(toasts()).toEqual([]);
  });

  it('goes on in a new recording when the server was away so long that it ended this one', async () => {
    const { browser, server } = await open({ shares: true });
    await begin('call');
    await browser.hears(6);
    server.refuses = gone;
    await browser.hears(100);
    server.refuses = () => new Refusal(409, 'This recording has ended.', 'note_not_recorded');
    await later(3000);
    await browser.hears(1);
    server.refuses = undefined;
    await browser.hears(1);
    await press('Stop');
    const second = server.got.filter((p) => p.recording === 'r2');
    const sum = (side: string) => server.got.filter((p) => p.side === side).reduce((n, p) => n + p.to - p.from, 0);
    expect([sum('me'), sum('others')]).toEqual([108, 108]);
    expect(Math.min(...second.map((p) => p.from))).toBe(0);
    expect(server.all.sent(`POST ${HERE}/sound/stop`)).toEqual([{ recording: 'r2' }]);
    expect(toasts()).toEqual([]);
  });

  it.each([
    [new Refusal(409, 'This recording has ended.', 'note_not_recorded'), 'It was stopped in another window, or the computer went to sleep.'],
    [new Refusal(507, 'The disk is full.', 'sound_no_space'), 'The disk is full.'],
  ])('ends when the server takes no more: %s', async (refusal, why) => {
    const { browser, server } = await open();
    await begin();
    server.refuses = () => refusal;
    await browser.hears(6);
    expect(line()).toBeNull();
    expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
    expect(toasts()).toEqual([`The recording of “Planning” has ended. ${why}`]);
    expect(server.all.sent(`POST ${HERE}/sound/stop`)).toHaveLength(1);
  });
});

describe('what is wrong with the sound', () => {
  it('says when the microphone hears nothing', async () => {
    const { browser } = await open();
    await begin();
    await browser.hears(29, { me: 3 });
    expect(warned()).not.toContain('No sound');
    await browser.hears(2, { me: 3 });
    expect(warned()).toContain('No sound from the microphone.');
    await browser.hears(1);
    expect(warned()).not.toContain('No sound');
    await browser.mutes(true);
    expect(warned()).toContain('The microphone is muted.');
    await browser.mutes(false);
    expect(warned()).not.toContain('muted');
  });

  it('says when nothing comes from the call, or it is not shared any more', async () => {
    const { browser } = await open({ shares: true });
    await begin('call');
    await browser.hears(61, { me: 1000 });
    expect(warned()).toContain('No sound from the call.');
    await browser.hears(1);
    expect(warned()).not.toContain('No sound');
    await browser.unplugs('others');
    expect(warned()).toContain('The call is no longer shared. Only the microphone is recorded.');
    await browser.unplugs('me');
    await browser.hears(1);
    expect(line()).toBeNull();
    expect(toasts()).toEqual(['The recording of “Planning” has ended. The microphone was disconnected. The recording so far is saved.']);
  });

  it('goes on with the call when the microphone is gone', async () => {
    const { browser } = await open({ shares: true });
    await begin('call');
    await browser.unplugs('me');
    await browser.hears(6, { others: 1000 });
    expect(warned()).toContain('The microphone was disconnected. Only the call is recorded.');
  });
});
