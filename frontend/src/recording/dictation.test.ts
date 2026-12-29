// Speaking in place of typing: the microphone in a field for text, and "Try it" in the
// settings, with a browser and a server that stand in.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { alerts, control, field, key, press, Refusal, serve, settle, show, stores, textIn, wordsOf, type Answer } from '../../tests/page';
import { aBrowserWithoutSound, aBrowserWithSound, type Devices } from '../../tests/sound';
import { EditorView } from '@codemirror/view';
import { useConfigStore } from '../stores/config';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { useToastStore } from '../ui/toast';
import { offerDictation } from './dictation';

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());

const toasts = () => useToastStore().toasts.map((t) => t.message);
const offered = () => !!document.querySelector('[aria-label="Dictate"]');
const outer = vi.fn();

/** A field with a text in which "|" is the cursor, in a frame that offers to speak. */
async function write(marked: string, { answer = { text: 'Ship it.' }, devices = {}, speech = true }: { answer?: Answer<'POST /api/speech'>; devices?: Devices; speech?: boolean } = {}) {
  const pinia = stores();
  const browser = aBrowserWithSound(devices);
  const server = serve({ 'POST /api/speech': answer });
  useConfigStore().server = { speech } as never;
  const [from, to] = [marked.indexOf('|'), marked.lastIndexOf('|') - 1];
  const value = ref(marked.replaceAll('|', ''));
  const shown = ref(true);
  outer.mockReset();
  await show(defineComponent(() => {
    offerDictation();
    return () => h('div', { onKeydown: outer }, shown.value ? h(MarkdownField, { label: 'Text', modelValue: value.value, 'onUpdate:modelValue': (v: string) => { value.value = v; } }) : []);
  }), { pinia });
  const editor = EditorView.findFromDOM(field('Text'))!;
  editor.focus();
  editor.dispatch({ selection: { anchor: from, head: Math.max(from, to) } });
  await settle();
  return { browser, server, value, editor, leave: async () => { shown.value = false; await settle(); } };
}

it.each([
  ['|', 'Ship it.'],
  ['We said:|', 'We said: Ship it.'],
  ['We said: |', 'We said: Ship it.'],
  ['|later', 'Ship it. later'],
  ['one |two| three', 'one Ship it. three'],
])('puts what was said at the cursor: %s', async (marked, after) => {
  const { browser, server, value, editor } = await write(marked);
  await press('Dictate');
  await browser.hears(2);
  await press('Stop dictation');
  expect(value.value).toBe(after);
  expect(editor.state.selection.main.head).toBe(after.indexOf('Ship it.') + 'Ship it.'.length + (after.includes('. later') ? 1 : 0));
  expect((server.sent('POST /api/speech')[0] as Blob).size).toBe(2 * 2 * 16_000);
  expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
  expect(offered()).toBe(true);
});

it('shows the time, and ends by itself after five minutes', async () => {
  const { value } = await write('|');
  await press('Dictate');
  await vi.advanceTimersByTimeAsync(65_000);
  await settle();
  expect(wordsOf(document.body)).toContain('1:05');
  await vi.advanceTimersByTimeAsync(234_000);
  await settle();
  expect(value.value).toBe('');
  await vi.advanceTimersByTimeAsync(1000);
  await settle();
  expect(value.value).toBe('Ship it.');
});

it('gives up with Escape, which nothing around the field uses then', async () => {
  const { browser, server, value } = await write('|');
  await press('Dictate');
  await browser.hears(2);
  await key(field('Text'), 'Escape');
  expect(offered()).toBe(true);
  expect(server.sent('POST /api/speech')).toEqual([]);
  expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
  expect([value.value, outer.mock.calls.length]).toEqual(['', 0]);
  await key(field('Text'), 'Escape');
  expect(outer).toHaveBeenCalledTimes(1);
});

it('lets go of the microphone when the field is gone', async () => {
  const { browser, server, leave } = await write('|');
  await press('Dictate');
  await leave();
  expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
  expect(server.sent('POST /api/speech')).toEqual([]);
});

it.each([
  [{ devices: { refuses: 'NotAllowedError' } }, /^The microphone could not be used\. Microphone access is blocked\./],
  [{ answer: new Refusal(422, 'Nothing was heard.') }, /^The dictation could not be transcribed\. Nothing was heard\.$/],
])('says why it did not work, and can be used again: %j', async (how, why) => {
  const { browser, value } = await write('Before|', how);
  await press('Dictate');
  if (!('devices' in how)) await press('Stop dictation');
  expect(toasts()).toEqual([expect.stringMatching(why)]);
  expect(alerts()).toEqual([]);
  expect((control('Dictate') as HTMLButtonElement).disabled).toBe(false);
  expect(browser.held()).toEqual({ tracks: [], contexts: 0 });
  expect(textIn(field('Text'))).toBe(value.value);
  expect(value.value).toBe('Before');
});

it('is there only while something is chosen that writes down, in a browser with a microphone', async () => {
  await write('|', { speech: false });
  expect(offered()).toBe(false);
  useConfigStore().server = { speech: true } as never;
  await settle();
  expect(offered()).toBe(true);
  document.body.innerHTML = '';
  aBrowserWithoutSound();
  const pinia = stores();
  useConfigStore().server = { speech: true } as never;
  await show(defineComponent(() => { offerDictation(); return () => h(MarkdownField, { label: 'Text', modelValue: '' }); }), { pinia });
  expect(offered()).toBe(false);
});
