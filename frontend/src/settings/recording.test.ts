import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, textsIn, wordsOf, type Answers } from '../../tests/page';
import { aBrowserWithSound } from '../../tests/sound';
import type { SpeechSettings } from '../api/types';
import { offerDictation } from '../recording/dictation';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import SettingsPage from './SettingsPage.vue';

const NOTHING: SpeechSettings = {
  by: 'nobody', language: '', keep: 'not', problem: 'nobody',
  program: { path: '', found: '', model: '', models: [] }, service: { address: '', model: '', has_key: false },
};
const MODEL = { path: '/Users/me/.cache/whisper.cpp/ggml-small.bin', name: 'small', size: 488_000_000 };
const SERVICE = { address: 'https://speech.example.com', model: 'm', has_key: true };

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());

/** The tab in a frame that offers to speak, with a server that keeps what is chosen. */
async function open<Call extends string>(first: Partial<SpeechSettings> = {}, answers?: Answers<Call>) {
  const pinia = stores();
  const browser = aBrowserWithSound();
  let now: SpeechSettings = { ...NOTHING, ...first };
  const server = serve({
    'GET /api/speech': () => now,
    'PATCH /api/speech': ({ program, model, ...rest }: Record<string, string>) => {
      now = { ...now, ...rest, program: { ...now.program, ...(program !== undefined && { path: program }), ...(model !== undefined && { model }) } };
      return now;
    },
    'PUT /api/speech/service': ({ key, ...service }: Record<string, string>) => {
      now = { ...now, problem: undefined, service: { ...now.service, ...service, has_key: !!key || now.service.has_key } };
      return now;
    },
    'DELETE /api/speech/service': () => { now = { ...NOTHING }; return now; },
    'GET /api/config': () => ({ speech: now.by !== 'nobody' }),
  }, answers);
  useConfigStore().server = { speech: now.by !== 'nobody' } as never;
  await show(defineComponent(() => { offerDictation(); return () => h(SettingsPage); }), { pinia, at: '/settings?tab=recording' });
  return { server, browser };
}
const says = () => wordsOf(document.body);
/** Who transcribes, as the row says it. */
const by = () => control('Transcription').textContent!.trim();
async function select(name: string, option: string | RegExp) {
  await press(name);
  await press(option, document.querySelector('[role="listbox"]')!);
}

it('is off at first, and says what a service gets where one is chosen', async () => {
  const { server } = await open();
  expect([...document.querySelectorAll('.settings-tab .row')].map(textsIn)).toEqual(['Transcription Off']);
  await press('Transcription');
  expect(says()).toMatch(/Service.*Sends each recording with the note title and the names of the participants/);
  await press(/^Service/);
  expect(server.sent('PATCH /api/speech')).toEqual([{ by: 'service' }]);
  expect(by()).toBe('Service');
  expect(useConfigStore().server!.speech).toBe(true);
});

it('shows what is chosen when a change was not saved', async () => {
  await open({}, { 'PATCH /api/speech': new Refusal(500, 'The change could not be saved.') });
  await select('Transcription', 'This computer');
  expect(by()).toBe('Off');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The change was not saved. The change could not be saved.']);
});

it('offers the models that are on this computer', async () => {
  const { server } = await open({ by: 'program', problem: 'no_model', program: { path: '', found: '/opt/homebrew/bin/whisper-cli', model: '', models: [MODEL] } });
  expect(field('Program').getAttribute('placeholder')).toBe('/opt/homebrew/bin/whisper-cli');
  expect(says()).toContain('No model is selected for whisper-cli');
  expect((control('Record') as HTMLButtonElement).disabled).toBe(true);
  expect(document.querySelector('[aria-label="Model file"]')).toBeNull();
  await select('Model', /^small, 465 MB/);
  expect(server.sent('PATCH /api/speech')).toEqual([{ model: MODEL.path }]);
  await select('Model', 'Other…');
  expect(textIn(field('Model file'))).toBe('');
  await fill(field('Model file'), ' /models/ggml-large.bin ');
  expect(server.sent('PATCH /api/speech').at(-1)).toEqual({ model: '/models/ggml-large.bin' });
  expect(textIn(field('Model file'))).toBe('/models/ggml-large.bin');
});

it('says how to get the program, and why a path is not taken', async () => {
  await open({ by: 'program', problem: 'no_program' }, { 'PATCH /api/speech': new Refusal(422, 'There is no program at this path.') });
  expect(says()).toContain('run “brew install whisper.cpp”');
  expect((field('Program') as HTMLInputElement).placeholder).toBe('/…/whisper-cli');
  await fill(field('Program'), '/nothing');
  expect(alerts()).toEqual(['Not saved. There is no program at this path.']);
  expect(textIn(field('Program'))).toBe('/nothing');
});

it('saves a service, and never shows its key', async () => {
  const { server } = await open({ by: 'service', problem: 'no_address' });
  expect(document.body.textContent).not.toMatch(/Test|Transcription is off/);
  await fill(field('API base URL'), ' https://speech.example.com ');
  await fill(field('Model'), 'm');
  await fill(field('API key'), 'sk-1');
  await press('Save');
  expect(server.sent('PUT /api/speech/service')).toEqual([{ address: 'https://speech.example.com', model: 'm', key: 'sk-1' }]);
  expect((control('Record') as HTMLButtonElement).disabled).toBe(false);
  expect(textIn(field('API key'))).toBe('');
  expect(field('API key').getAttribute('placeholder')).toBe('Saved');
  await fill(field('Model'), 'm2');
  await press('Save');
  expect(server.sent('PUT /api/speech/service').at(-1)).toEqual({ address: 'https://speech.example.com', model: 'm2' });
  await press('Remove');
  expect(by()).toBe('Off');
});

it('says why a service is not saved, and keeps what was typed', async () => {
  await open({ by: 'service', service: SERVICE }, { 'PUT /api/speech/service': new Refusal(422, 'This is not the address of a service.') });
  await fill(field('API base URL'), 'http://speech.example.com');
  await press('Save');
  expect(alerts()).toEqual(['The service was not saved. This is not the address of a service.']);
  await press('Discard');
  expect(textIn(field('API base URL'))).toBe(SERVICE.address);
  expect(alerts()).toEqual([]);
});

it('tries it for some seconds, and shows what was understood', async () => {
  const { browser, server } = await open({ by: 'service', service: SERVICE, problem: undefined }, { 'POST /api/speech': { text: 'We ship on Monday.' } });
  await press('Record');
  await browser.hears(3);
  expect(says()).toContain('Stops after 10 seconds');
  await press('Stop');
  expect(says()).toContain('“We ship on Monday.”');
  await press('Record');
  expect(says()).not.toContain('We ship');
  await vi.advanceTimersByTimeAsync(10_000);
  await settle();
  expect(says()).toContain('“We ship on Monday.”');
  expect(server.sent('POST /api/speech')).toHaveLength(2);
  expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
});

it('has the language where somebody transcribes, and how long sound is kept only when that was changed', async () => {
  const { server } = await open({ by: 'service', keep: 'month', service: SERVICE, problem: undefined });
  const rows = () => [...document.querySelectorAll('section[aria-label="Recording"] .row')].map(textsIn);
  expect(rows()).toEqual(['Transcription Service', 'Language Automatic', 'Keep recordings 30 days Reset']);
  await select('Language', 'German');
  await press('Reset Keep recordings');
  expect(server.sent('PATCH /api/speech')).toEqual([{ language: 'de' }, { keep: 'not' }]);
  expect(rows()).toEqual(['Transcription Service', 'Language German']);
});
