import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { aFile, drop, keeping, listed, paste } from '../../tests/files';
import { alerts, control, field, press, Refusal, serve, settle, show, stores, textIn } from '../../tests/page';
import type { AttachedFile } from '../api/types';
import FilesField from './FilesField.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const LABEL = 'Files that go with the text';
const text = () => field('Text');
const large = (name: string) => Object.defineProperty(aFile(name), 'size', { value: 30 * 1024 * 1024 });

async function open(files: AttachedFile[] = []) {
  const state = { text: ref(''), files: ref(files), of: ref('a') };
  await show(defineComponent(() => () => h(FilesField, {
    label: 'Text', of: state.of.value,
    modelValue: state.text.value, 'onUpdate:modelValue': (to: string) => { state.text.value = to; },
    files: state.files.value, 'onUpdate:files': (to: AttachedFile[]) => { state.files.value = to; },
  })), { pinia });
  return state;
}

describe('files for an agent', () => {
  it('that are dropped are kept by the server and listed, and are not written into the text', async () => {
    const s = serve(keeping());
    const { files } = await open();
    expect(await drop(text(), { files: [aFile('server log.txt', 'it broke'), aFile('wanted.png', 'x', 'image/png')] })).toBe(false);
    expect(s.calls.map((c) => c.query.name)).toEqual(['server log.txt', 'wanted.png']);
    expect(files.value.map((f) => f.id)).toEqual(['f1', 'f2']);
    expect(listed(LABEL)).toEqual(['server log.txt', 'wanted.png']);
    expect(textIn(text())).toBe('');
    const [log, picture] = document.querySelectorAll<HTMLAnchorElement>(`[aria-label="${LABEL}"] a`);
    expect(log.getAttribute('href')).toBe('/api/o/local/w/one/attachments/f1');
    expect(log.querySelector('img')).toBeNull();
    expect(picture.querySelector('img')!.getAttribute('src')).toBe('/api/o/local/w/one/attachments/f2');
  });

  it('that are chosen are added to the others, and each can be removed', async () => {
    serve(keeping());
    await open([{ id: 'f0', name: 'a.txt', size: 1, type: 'text/plain' }]);
    const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
    Object.defineProperty(input, 'files', { value: [aFile('b.txt')] });
    input.dispatchEvent(new Event('change'));
    await settle();
    expect(listed(LABEL)).toEqual(['a.txt', 'b.txt']);
    await press('Remove a.txt');
    expect(listed(LABEL)).toEqual(['b.txt']);
  });

  it('that are pasted are taken, and a picture gets the time as its name', async () => {
    serve(keeping());
    await open();
    expect(await paste(text(), { files: [aFile('image.png', 'x', 'image/png')] })).toBe(false);
    expect(listed(LABEL)[0]).toMatch(/^picture-\d{6}\.png$/);
    // A system that copies files adds their names as text.
    expect(await paste(text(), { files: [aFile('a.txt'), aFile('b.txt')], text: 'a.txt\rb.txt' })).toBe(false);
    expect(listed(LABEL).slice(1)).toEqual(['a.txt', 'b.txt']);
  });

  it('are not made of a picture that a program adds to a text', async () => {
    const s = serve(keeping());
    await open();
    await paste(text(), { files: [aFile('image.png', 'x', 'image/png')], text: 'Total 12' });
    await paste(text(), { text: ', and words' });
    expect(s.calls).toEqual([]);
    expect(textIn(text())).toBe('Total 12, and words');
  });

  it('that cannot go with it are refused before anything is sent', async () => {
    const s = serve(keeping());
    await open();
    await drop(text(), { files: [large('film.mov'), aFile('a.txt'), aFile('src')], folders: ['src'] });
    expect(alerts()).toEqual(['A folder cannot be added. Add the files in it. “film.mov” has 30 MB, and a file can have 25 MB at most.']);
    expect(listed(LABEL)).toEqual(['a.txt']);
    await drop(text(), { files: Array.from({ length: 20 }, (_, i) => aFile(`${i}.txt`)) });
    expect(alerts()).toEqual(['At most 20 files can go with one text, and 21 files would.']);
    expect(s.calls).toHaveLength(1);
    await press('Remove a.txt');
    expect(alerts()).toEqual([]);
  });

  it('that the server refuses do not hold up the others', async () => {
    const { 'POST /attachments': keep } = keeping();
    serve({ 'POST /attachments': (file: File, url: URL) => (url.searchParams.get('name') === 'a.txt' ? new Refusal(500, 'The disk is full.') : keep(file, url)) });
    await open();
    await drop(text(), { files: [aFile('a.txt'), aFile('b.txt')] });
    expect(listed(LABEL)).toEqual(['b.txt']);
    expect(alerts()).toEqual(['A file was not added. The disk is full.']);
  });

  it('that arrive after the field is about something else stay away from it', async () => {
    let arrive = (_: unknown) => {};
    serve({ 'POST /attachments': () => new Promise((r) => { arrive = r; }) });
    const { files, of } = await open();
    await drop(text(), { files: [aFile('a.txt')] });
    expect(listed(LABEL)).toEqual(['a.txt']); // on its way
    of.value = 'b';
    await settle();
    arrive({ id: 'f1', name: 'a.txt', size: 1, type: 'text/plain' });
    await settle();
    expect(files.value).toEqual([]);
    expect(listed(LABEL)).toEqual([]);
  });

  it('that miss the field do not replace the page', async () => {
    const s = serve(keeping());
    await open();
    expect(await drop(document.body, { files: [aFile('a.txt')] })).toBe(false);
    expect(await drop(document.body, { text: 'words' })).toBe(true);
    expect(s.calls).toEqual([]);
    expect(control('Add files')).toBeTruthy();
  });
});
