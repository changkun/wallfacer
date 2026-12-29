import { EditorView } from '@codemirror/view';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import type { PageFile } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { fileLink } from '../lib/links';
import { routes } from '../router';
import Topbar from '../shell/Topbar.vue';
import { notText } from '../../tests/files';
import { alerts, control, FakeStream, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, windowIs, WithHeaders, wordsOf, type Answers } from '../../tests/page';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import { useToastStore } from '../ui/toast';
import FilesPage from './FilesPage.vue';
import { useFileTreeStore } from './fileTree';

// The frame has nothing to load here.
Object.assign((window as unknown as { happyDOM: { settings: object } }).happyDOM.settings, { disableIframePageLoading: true });

let pinia: ReturnType<typeof stores>;
let pages: PageFile[] | Refusal;
/** What the server answers for the page that a file of a repository is, after its address. */
let ofFile: Partial<PageFile> | Refusal;
const NAMES = ['app/src/cart.ts', 'app/src/cart.test.ts', 'app/README.md', 'lib/cart/index.ts', 'app/docs/deck.html'];
const page = (path: string, more: Partial<PageFile> = {}): PageFile => ({ folder: '/kept/one/pages', path, part: false, url: `/page/TICKET/${path}`, size: 2048, modified: '2026-01-02T10:00:00Z', ...more });
/** What is on disk: a folder holds what its names say, a file its own path. */
const inFolder = (folder: string) => {
  const here = [...NAMES, 'app/docs/map.svg', 'app/docs/style.css'].map((n) => `/w/${n}`).filter((p) => p.startsWith(`${folder}/`)).map((p) => p.slice(folder.length + 1).split('/'));
  return [...new Map(here.map(([name, ...rest]) => [name, rest.length ? 'dir' : 'file']))].map(([name, type]) => ({ name, type, modified: '' }));
};

beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app', '/w/lib']);
  pages = [page('Release plan.html'), page('report/index.html'), page('report/days.html', { part: true }), page('map.svg'), page('photo.png')];
  ofFile = {};
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });

function open<Call extends string>(address = '/files', more?: Answers<Call>) {
  const server = serve({
    'GET /pages': () => (pages instanceof Refusal ? pages : { pages }),
    'GET /files': { files: NAMES },
    'GET /comments': { threads: [] },
    'GET /git/status': [],
    'GET /explorer/tree': (_: never, url: URL) => inFolder(url.searchParams.get('path')!),
    'GET /explorer/page': (_: never, url: URL) => {
      const [folder, path] = ['workspace', 'path'].map((name) => url.searchParams.get(name)!);
      if (path.includes('gone')) return new Refusal(404, 'This file does not exist any more.', 'file_not_found');
      return ofFile instanceof Refusal ? ofFile : page(path.slice(folder.length + 1), { folder, url: `/page/OTHER/${path.split('/').pop()}`, ...ofFile });
    },
    'GET /explorer/file': (_: never, url: URL) => {
      const path = url.searchParams.get('path')!;
      if (path.includes('gone')) return new Refusal(404, 'This file does not exist any more.', 'file_not_found');
      if (path.endsWith('.png')) return notText();
      return new Response(`one\ntwo\n${path}\n`, { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: '"1"' } });
    },
  }, more);
  return show({ render: () => [h(Topbar), h(FilesPage)] }, { pinia, at: address }).then((shown) => ({ ...shown, server }));
}
const later = async () => { vi.advanceTimersByTime(5000); await settle(); };
const frame = () => document.querySelector('iframe');
const editor = () => EditorView.findFromDOM(document.querySelector('.cm-editor')!)!;
const line = () => editor().state.doc.lineAt(editor().state.selection.main.head).number;
const question = () => document.querySelector('[role="alertdialog"], [role="dialog"]');
const says = () => wordsOf(document.body);
const tab = () => document.querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('title');
const current = () => document.querySelector('[role="treeitem"][aria-selected="true"]')?.getAttribute('title');
const changedOnDisk = async (folder: string) => { FakeStream.of('/explorer/stream').send('refresh', { paths: [folder] }); await settle(); };
const found = () => [...document.querySelectorAll('[aria-label="Search results"] button')].map((b) => b.getAttribute('title'));
const list = () => document.querySelector<HTMLElement>('section[aria-labelledby="files-pages"]')!;
const listed = () => [...list().querySelectorAll('button[title]')].map((row) => row.getAttribute('title'));

describe('a file in Markdown', () => {
  const read = () => document.querySelector<HTMLElement>('.markdown-file__text')!;
  const photo = () => new Response('png', { headers: { 'Content-Type': 'image/png', 'X-File-Binary': 'true', 'X-File-Size': '3' } });
  const holds = (text: string) => ({ 'GET /explorer/file': (_: never, url: URL) => (
    url.searchParams.get('path')!.endsWith('.md') ? new Response(text, { headers: { 'Content-Type': 'text/plain', ETag: '"1"' } }) : photo()) });

  it('is read as it looks, and written in its source', async () => {
    await open('/files?file=/w/app/README.md', holds('Some **bold** words.\n\n# Cart\n'));
    expect(read().querySelector('h1')!.textContent).toBe('Cart');
    expect(read().querySelector('strong')!.textContent).toBe('bold');
    expect(control('Preview').getAttribute('aria-pressed')).toBe('true');
    expect(() => control('Save')).toThrow();
    await press('Source');
    expect(editor().state.doc.toString()).toContain('**bold**');
    editor().dispatch({ changes: { from: 0, to: 4, insert: 'More' } });
    await press('Preview');
    expect(wordsOf(read())).toContain('More bold words.');
    expect(control('Save')).toBeTruthy();
  });

  it('leads to the files that it names, and shows its pictures', async () => {
    const made = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:one');
    const { server } = await open('/files?file=/w/app/README.md', holds('![Logo](docs/photo.png)\n\n[The code](src/cart.ts) [up](#cart)\n'));
    await vi.waitFor(() => expect(read().querySelector('img')!.getAttribute('src')).toBe('blob:one'));
    expect(server.calls.filter((c) => c.call === 'GET /explorer/file').map((c) => c.query.path)).toEqual(['/w/app/README.md', '/w/app/docs/photo.png']);
    await press('The code');
    expect(tab()).toBe('/w/app/src/cart.ts');
    made.mockRestore();
  });

  it('opens in its source at a line, and where something is not saved', async () => {
    const { router } = await open('/files?file=/w/app/README.md&line=2', holds('One\ntwo\n'));
    expect(line()).toBe(2);
    editor().dispatch({ changes: { from: 0, insert: 'my ' } });
    await settle();
    document.body.replaceChildren();
    await show({ render: () => [h(Topbar), h(FilesPage)] }, { pinia, at: router.currentRoute.value.fullPath.replace(/&line=2/, '') });
    expect(editor().state.doc.toString()).toBe('my One\ntwo\n');
  });
  it('opens in its source when it is empty', async () => {
    await open('/files?file=/w/app/README.md', holds(''));
    expect(editor().state.doc.toString()).toBe('');
  });
});

describe('the address of a file', () => {
  it('opens the file on its line, and shows it among the others', async () => {
    await open('/files?file=/w/app/src/cart.ts&line=2');
    expect([tab(), line(), current()]).toEqual(['/w/app/src/cart.ts', 2, '/w/app/src/cart.ts']);
  });

  it('begins in the first folder when it is not a whole path, as an agent names a file', async () => {
    await open('/files?file=src/cart.ts');
    expect(tab()).toBe('/w/app/src/cart.ts');
  });

  it('is the one of the list, also when an agent on Windows writes it with other separators', async () => {
    openWorkspace('one', ['C:\\w\\app']);
    const { router } = await open('/files?file=C:\\w\\app\\README.md', { 'GET /explorer/tree': [{ name: 'README.md', type: 'file', modified: '' }] });
    expect(current()).toBe(tab());
    await router.push(fileLink('README.md'));
    await settle();
    expect([...document.querySelectorAll('[role="tab"]')].map((t) => t.getAttribute('title'))).toEqual([tab()]);
  });

  it('leads to the line again when the same link is pressed again', async () => {
    const { router } = await open('/files?file=/w/app/src/cart.ts&line=2');
    editor().dispatch({ selection: { anchor: 0 } });
    await router.push(fileLink('/w/app/src/cart.ts', 2));
    await settle();
    expect(line()).toBe(2);
    await router.push(fileLink('/w/app/README.md', 3));
    await settle();
    expect(router.currentRoute.value.query).toEqual({ file: '/w/app/README.md', line: '3' });
  });

  it('follows the file on top, and the workspace that is open', async () => {
    const { router } = await open('/files?file=/w/app/src/cart.ts&line=2&ws=one');
    const query = () => router.currentRoute.value.query;
    document.querySelector<HTMLElement>('[role="treeitem"][title="/w/app/README.md"]')!.click();
    await settle();
    expect(query()).toEqual({ ws: 'one', file: '/w/app/README.md' });
    openWorkspace('two', ['/w/other']);
    await settle();
    expect(query()).toEqual({ ws: 'one' });
    expect(alerts()).toEqual([]);
  });

  it('says that a file is not in this workspace', async () => {
    await open('/files?file=/etc/hosts');
    expect(alerts()).toEqual(['/etc/hosts is not in this workspace.']);
    openWorkspace('two', ['/w/other']);
    await settle();
    expect(alerts()).toEqual([]);
  });

  it('is found from that of an artifact', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes });
    await router.push('/artifacts?file=report/index.html&ws=one');
    expect(router.currentRoute.value.path).toBe('/files');
    expect(router.currentRoute.value.query).toEqual({ ws: 'one', file: 'artifacts/report/index.html' });
  });
});

describe('the field above the list', () => {
  it('finds files in every folder by their name, and opens the first with Enter', async () => {
    await open();
    await fill(field('Find a file'), 'cart');
    expect(found()).toEqual(['cart.test.ts', 'cart.ts', 'index.ts']);
    await key(field('Find a file'), 'Enter');
    expect(tab()).toBe('/w/app/src/cart.test.ts');
    await press(/^index\.ts/);
    expect(tab()).toBe('/w/lib/cart/index.ts');
    await press('Clear search');
    expect(found()).toEqual([]);
    expect(current()).toBe('/w/lib/cart/index.ts');
  });

  it('says that nothing has this name, and why the names could not be loaded', async () => {
    await open();
    await fill(field('Find a file'), 'zebra');
    expect(says()).toContain('No matching files.');
    document.body.replaceChildren();
    await open('/files', { 'GET /files': new Refusal(500, 'The disk is gone.') });
    await fill(field('Find a file'), 'cart');
    expect(alerts()[0]).toContain('The files could not be loaded. The disk is gone.');
  });
});

const menu = () => document.querySelector('[role="menu"]');
/** Presses a command in the menu of the open page, which is that of the bar on a phone. */
async function inMenu(what: string) {
  await press(/^More (for|actions)/);
  await press(what, menu()!);
}

describe('the pages of the workspace', () => {
  it('are listed above the files by what people call them, and open as pages', async () => {
    await open();
    expect(listed()).toEqual(['Release plan', 'report', 'map.svg', 'photo.png']);
    await press(/^Release plan/);
    expect(tab()).toBe('/kept/one/pages/Release plan.html');
    expect(frame()!.getAttribute('src')).toBe('/page/TICKET/Release plan.html');
    const followed: (string | null)[][] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { followed.push([this.getAttribute('href'), this.target, this.download]); });
    await inMenu('Open');
    await inMenu('Download');
    expect(followed).toEqual([['/page/TICKET/Release plan.html', '_blank', ''], ['/page/TICKET/Release plan.html', '', 'Release plan.html']]);
    expect(alerts()).toEqual([]);
  });

  it('are found by their name beside the files', async () => {
    await open();
    await fill(field('Find a file'), 'plan');
    expect(found()).toEqual(['Release plan.html']);
    await key(field('Find a file'), 'Enter');
    expect(frame()!.getAttribute('src')).toBe('/page/TICKET/Release plan.html');
  });

  it('are opened by their address, also after the page was left', async () => {
    await open('/files?file=/kept/one/pages/Release plan.html');
    expect(tab()).toBe('/kept/one/pages/Release plan.html');
    expect(frame()).not.toBeNull();
    expect(says()).toContain('Release plan');
    expect(says()).not.toContain('Release plan.html');
    openWorkspace('two', ['/w/other']);
    await settle();
    expect(tab()).toBeUndefined();
  });

  it('are a few at first', async () => {
    pages = Array.from({ length: 7 }, (_, i) => page(`${i}.html`));
    await open();
    expect(listed()).toHaveLength(5);
    await press('More');
    expect(listed()).toHaveLength(7);
    await press('Less');
    expect(listed()).toHaveLength(5);
  });

  it('run without the key of the server and without the rights of the console', async () => {
    window.__WALLFACER__ = { serverApiKey: 'k3', version: '' };
    try {
      await open('/files?file=docs/deck.html');
      expect(document.documentElement.outerHTML).not.toContain('k3');
      expect(frame()!.getAttribute('sandbox')!.split(' ')).toContain('allow-scripts');
      expect(frame()!.getAttribute('sandbox')).not.toContain('allow-same-origin');
    } finally {
      delete window.__WALLFACER__;
    }
  });

  it('show their source', async () => {
    const { server } = await open('/files?file=/kept/one/pages/Release plan.html', { 'PUT /explorer/file': new WithHeaders({ status: 'ok', size: 1 }, { ETag: '"2"' }) });
    expect(document.querySelector('.cm-editor')).toBeNull();
    expect(says()).not.toContain('Save');
    await press('Source');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain('/kept/one/pages/Release plan.html');
    editor().dispatch({ changes: { from: 0, insert: 'mine ' } });
    await press('Page');
    // The control that was pressed is still under the pointer.
    expect(control('Save').compareDocumentPosition(control('Source'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    const asked = () => server.calls.filter((c) => c.call === 'GET /pages').length;
    const before = asked();
    await press('Save');
    expect(asked()).toBe(before + 1);
  });

  it('are deleted when they are kept, which is asked first, and close', async () => {
    const { server } = await open('/files?file=/kept/one/pages/Release plan.html', { 'DELETE /pages': () => { pages = [page('map.svg')]; return null; } });
    await show(ConfirmDialog, { pinia });
    const deleted = () => server.calls.filter((c) => c.call === 'DELETE /pages').map((c) => c.query);
    await press('Source');
    editor().dispatch({ changes: { from: 0, insert: 'mine ' } });
    await inMenu('Delete');
    expect(wordsOf(question()!)).toContain('“Release plan” will be permanently deleted.');
    await press('Cancel', question()!);
    expect([deleted(), listed()]).toEqual([[], ['Release plan', 'report', 'map.svg', 'photo.png']]);
    await inMenu('Delete');
    await press('Delete', question()!);
    expect(deleted()).toEqual([{ path: 'Release plan.html' }]);
    expect([question(), tab(), listed()]).toEqual([null, undefined, ['map.svg']]);
  });

  it('take no comments at their source', async () => {
    await open('/files?file=/kept/one/pages/Release plan.html');
    await press('Source');
    expect(editor().state.sliceDoc()).toContain('Release plan.html');
    expect(document.querySelectorAll('.cm-comments button')).toHaveLength(0);
  });

  it('stay when they could not be deleted', async () => {
    await open('/files?file=/kept/one/pages/Release plan.html', { 'DELETE /pages': new Refusal(500, 'The disk is full.', 'page_not_deleted') });
    await show(ConfirmDialog, { pinia });
    await inMenu('Delete');
    await press('Delete', question()!);
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The page was not deleted. The disk is full.']);
    expect([tab(), listed()[0]]).toEqual(['/kept/one/pages/Release plan.html', 'Release plan']);
  });

  it('are shown also when they are too long for the editor', async () => {
    const tooLong = new Refusal(413, 'This file is larger than 2 MB.', 'file_too_large');
    const { router } = await open('/files?file=/kept/one/pages/Release plan.html&line=2', { 'GET /explorer/file': tooLong });
    expect(frame()!.title).toBe('Release plan');
    expect(says()).not.toMatch(/could not be opened|Source/);
    await router.push('/files?file=docs/deck.html&line=2');
    await settle();
    expect(frame()!.title).toBe('docs/deck');
  });

  it('are not the files that they are made of', async () => {
    await open('/files?file=docs/style.css');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain('style.css');
  });

  it('are asked for again when the person comes back', async () => {
    await open();
    document.body.replaceChildren();
    pages = [page('later.html')];
    await open();
    expect(listed()).toEqual(['later']);
  });

  it('are at their source for a line of it', async () => {
    await open('/files?file=docs/deck.html&line=2');
    expect([frame(), line()]).toEqual([null, 2]);
  });

  it('can be pictures, which have a source only when they are text', async () => {
    const { router } = await open('/files?file=/kept/one/pages/photo.png');
    expect(frame()!.title).toBe('photo.png');
    expect(says()).not.toMatch(/binary file|Source/);
    await router.push('/files?file=/kept/one/pages/map.svg');
    await settle();
    expect(control('Picture').getAttribute('aria-pressed')).toBe('true');
    await press('Source');
    expect(frame()).toBeNull();
  });

  it('can be anywhere in the workspace, and say when they cannot be shown', async () => {
    let shown: Blob | undefined;
    const drop = vi.fn();
    vi.spyOn(URL, 'createObjectURL').mockImplementation((blob) => { shown = blob as Blob; return 'blob:logo'; });
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(drop);
    const picture = () => new Response(new Uint8Array([137, 80, 78, 71, 0]), { headers: { 'Content-Type': 'image/png', 'X-File-Binary': 'true', 'X-File-Size': '5' } });
    await open('/files?file=src/logo.png', { 'GET /explorer/file': picture });
    const image = document.querySelector<HTMLImageElement>('figure img')!;
    expect([image.alt, image.src, shown?.size]).toEqual(['logo.png', 'blob:logo', 5]);
    expect(says()).toContain('5 B');
    image.dispatchEvent(new Event('error'));
    await settle();
    expect(says()).toContain('This picture cannot be shown. Its file has 5 B.');
    await press('Close logo.png');
    expect(drop).toHaveBeenCalledWith('blob:logo');
  });

  it('stay as they are when their file changes, and offer the new version', async () => {
    await open('/files?file=/kept/one/pages/Release plan.html');
    const before = frame();
    pages = [page('new.html'), page('Release plan.html', { modified: '2026-01-02T11:00:00Z' })];
    await later();
    expect(listed()).toEqual(['new', 'Release plan']);
    expect(frame()).toBe(before);
    await press('Reload');
    expect(frame()).not.toBe(before);
    expect(says()).not.toContain('This file has changed');
  });

  it('stay when the list cannot be loaded again', async () => {
    await open('/files?file=/kept/one/pages/Release plan.html');
    const before = frame();
    pages = new Refusal(500, 'The disk is gone.');
    await later();
    expect(alerts()[0]).toContain('The pages could not be loaded. The disk is gone.');
    expect(frame()).toBe(before);
  });

  it('are a way to make one when there is none, and show the first one that comes', async () => {
    pages = [];
    await open();
    expect(wordsOf(list())).toBe('Pages New');
    pages = [page('first.html')];
    await later();
    expect(listed()).toEqual(['first']);
  });

  it('say that the file of a link is not there', async () => {
    await open('/files?file=docs/gone.html');
    expect(frame()).toBeNull();
    expect(alerts()[0]).toContain('The file could not be opened.');
  });

  it('begin in the chat, with words that work in every repository', async () => {
    await open();
    await press('New page');
    expect(useChatWindowStore().open).toBe(true);
    expect(useChatWindowStore().begun?.text).toBe('Make a web page that shows ');
  });
});

describe('a web page of a repository', () => {
  const at = (version: string) => () => new Response('<h1>Deck</h1>', { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: version } });

  it('is seen as a page wherever it is, and is a file like any other', async () => {
    await open('/files?file=docs/deck.html');
    expect(frame()!.getAttribute('src')).toBe('/page/OTHER/deck.html');
    expect(listed()).not.toContain('docs/deck');
    await press(/^More for/);
    expect(menu()!.textContent).toContain('Download');
    expect(menu()!.textContent).not.toContain('Delete');
    await key(document.activeElement!, 'Escape');
    await press('Source');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain('/w/app/docs/deck.html');
    expect(document.querySelectorAll('.cm-comments button').length).toBeGreaterThan(0);
  });

  it('stays as it is when its file changes, and offers the new version', async () => {
    let version = '"1"';
    await open('/files?file=docs/deck.html', { 'GET /explorer/file': () => at(version)() });
    const before = frame();
    version = '"2"';
    ofFile = { modified: '2026-01-02T11:00:00Z' };
    await changedOnDisk('/w/app/docs');
    expect(frame()).toBe(before);
    await press('Reload');
    expect(frame()).not.toBe(before);
  });

  it('has its source when it could not be loaded, and loads with a press', async () => {
    ofFile = new Refusal(500, 'The disk is gone.');
    await open('/files?file=docs/deck.html');
    expect(alerts()[0]).toContain('The page could not be loaded. The disk is gone.');
    expect(() => control('Source')).not.toThrow();
    ofFile = {};
    await press('Retry');
    expect(frame()!.title).toBe('docs/deck');
  });
});

it('shows a drawing of a repository as the picture that it is, with what is written now', async () => {
  const drawn: Blob[] = [];
  vi.spyOn(URL, 'createObjectURL').mockImplementation((blob) => { drawn.push(blob as Blob); return 'blob:map'; });
  await open('/files?file=docs/map.svg');
  expect(document.querySelector<HTMLImageElement>('figure img')!.alt).toBe('map.svg');
  await press('Source');
  editor().dispatch({ changes: { from: 0, insert: '<svg/>' } });
  await press('Picture');
  expect(drawn.at(-1)!.type).toBe('image/svg+xml');
  expect(await drawn.at(-1)!.text()).toMatch(/^<svg\/>one/);
});

describe('the key of the page', () => {
  it('puts the focus on the file that is open, among the others', async () => {
    await open('/files?file=/w/app/src/cart.ts');
    expect(document.activeElement).toBe(document.body);
    useFileTreeStore().wanted = true;
    await settle();
    expect(document.activeElement!.getAttribute('title')).toBe('/w/app/src/cart.ts');
  });
});

describe('a narrow window', () => {
  const listFirst = () => document.querySelector('.files')!.classList.contains('files--listing');
  beforeEach(() => { windowIs(390); });
  it('shows the list or the file, and leads back to the list', async () => {
    const { router } = await open();
    expect(listFirst()).toBe(true);
    await press(/^Release plan/);
    expect(listFirst()).toBe(false);
    await press('All files');
    expect(listFirst()).toBe(true);
    await router.push(fileLink('/w/app/README.md'));
    await settle();
    expect(listFirst()).toBe(false);
  });

  it('has the choice between a page and its source in a menu', async () => {
    await open('/files?file=docs/deck.html');
    expect(() => control('Source')).toThrow();
    await inMenu('Source');
    expect(frame()).toBeNull();
  });

  it('has the choice between Markdown and its source in a menu', async () => {
    await open('/files?file=README.md');
    expect(document.querySelector('.cm-editor')).toBeNull();
    expect(() => control(/^More for/, document.querySelector('.topbar')!)).toThrow(); // the bar has one menu
    await inMenu('Source');
    expect(editor().state.doc.toString()).toContain('README.md');
  });

  it('is at the list again when the page is asked for without a file, and the address names none', async () => {
    const { router } = await open('/files?file=/w/app/README.md');
    await router.push('/files');
    await settle();
    expect([listFirst(), router.currentRoute.value.query.file]).toEqual([true, undefined]);
  });
});
