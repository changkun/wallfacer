import { EditorView } from '@codemirror/view';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import type { ArtifactInfo } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { fileLink } from '../lib/links';
import { routes } from '../router';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import FilesPage from './FilesPage.vue';
import { useFileTreeStore } from './fileTree';

// The frame has nothing to load here.
Object.assign((window as unknown as { happyDOM: { settings: object } }).happyDOM.settings, { disableIframePageLoading: true });

let pinia: ReturnType<typeof stores>;
let pages: ArtifactInfo[] | Refusal | null;
const NAMES = ['app/src/cart.ts', 'app/src/cart.test.ts', 'app/README.md', 'lib/cart/index.ts', 'app/artifacts/deck.html'];
const page = (path: string, modified = '2026-01-02T10:00:00Z'): ArtifactInfo => ({ name: path.split('/').at(-1)!, path, url: `/artifact/TICKET/${path}`, size: 2048, modified });
/** What is on disk: a folder holds what its names say, a file its own path. */
const inFolder = (folder: string) => {
  const here = [...NAMES, 'app/artifacts/map.svg', 'app/artifacts/style.css'].map((n) => `/w/${n}`).filter((p) => p.startsWith(`${folder}/`)).map((p) => p.slice(folder.length + 1).split('/'));
  return [...new Map(here.map(([name, ...rest]) => [name, rest.length ? 'dir' : 'file']))].map(([name, type]) => ({ name, type, modified: '' }));
};

beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app', '/w/lib']);
  pages = [page('style.css'), page('deck.html'), page('report/index.html'), page('map.svg'), page('photo.png')];
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => { vi.useRealTimers(); });

function open(address = '/files', more: Parameters<typeof serve>[0] = {}) {
  const server = serve({
    'GET /artifacts': () => (pages instanceof Refusal ? pages : { artifacts: pages }),
    'GET /files': { files: NAMES },
    'GET /comments': { threads: [] },
    'GET /git/status': [],
    'GET /explorer/tree': (_: never, url: URL) => inFolder(url.searchParams.get('path')!),
    'GET /explorer/file': (_: never, url: URL) => {
      const path = url.searchParams.get('path')!;
      if (path.includes('gone')) return new Refusal(404, 'This file does not exist any more.', 'file_not_found');
      if (path.endsWith('.png')) return Response.json({ binary: true, size: 7 }, { headers: { 'X-File-Binary': 'true', 'X-File-Size': '7' } });
      return new Response(`one\ntwo\n${path}\n`, { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: '"1"' } });
    },
    ...more,
  });
  return show(FilesPage, { pinia, at: address }).then((shown) => ({ ...shown, server }));
}
const later = async () => { vi.advanceTimersByTime(5000); await settle(); };
const frame = () => document.querySelector('iframe');
const editor = () => EditorView.findFromDOM(document.querySelector('.cm-editor')!)!;
const line = () => editor().state.doc.lineAt(editor().state.selection.main.head).number;
const says = () => wordsOf(document.body);
const tab = () => document.querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('title');
const current = () => document.querySelector('[role="treeitem"][aria-selected="true"]')?.getAttribute('title');
const found = () => [...document.querySelectorAll('[aria-label="Files found"] button')].map((b) => b.getAttribute('title'));
const listed = () => [...document.querySelectorAll('.pages__row:not(.pages__row--new) .pages__name')].map((n) => n.textContent);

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
    expect(alerts()).toEqual(['/etc/hosts is not in a folder of this workspace.']);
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
    await press('Clear the search');
    expect(found()).toEqual([]);
    expect(current()).toBe('/w/lib/cart/index.ts');
  });

  it('says that nothing has this name, and why the names could not be loaded', async () => {
    await open();
    await fill(field('Find a file'), 'zebra');
    expect(says()).toContain('No file has this in its name.');
    document.body.replaceChildren();
    await open('/files', { 'GET /files': new Refusal(500, 'The disk is gone.') });
    await fill(field('Find a file'), 'cart');
    expect(alerts()[0]).toContain('The files could not be loaded. The disk is gone.');
  });
});

describe('the pages of the workspace', () => {
  it('are listed above the files, without what they are made of, and open as pages', async () => {
    await open();
    expect(listed()).toEqual(['deck.html', 'report/index.html']);
    await press(/^deck\.html/);
    expect(tab()).toBe('/w/app/artifacts/deck.html');
    expect(frame()!.getAttribute('src')).toBe('/artifact/TICKET/deck.html');
    expect(control('Open in a new tab').getAttribute('href')).toBe('/artifact/TICKET/deck.html');
  });

  it('are a few at first', async () => {
    pages = Array.from({ length: 7 }, (_, i) => page(`${i}.html`));
    await open();
    expect(listed()).toHaveLength(5);
    await press('Show 2 more');
    expect(listed()).toHaveLength(7);
    await press('Show fewer');
    expect(listed()).toHaveLength(5);
  });

  it('run without the key of the server and without the rights of the console', async () => {
    window.__WALLFACER__ = { serverApiKey: 'k3', version: '' };
    try {
      await open('/files?file=artifacts/deck.html');
      expect(document.documentElement.outerHTML).not.toContain('k3');
      expect(frame()!.getAttribute('sandbox')!.split(' ')).toContain('allow-scripts');
      expect(frame()!.getAttribute('sandbox')).not.toContain('allow-same-origin');
    } finally {
      delete window.__WALLFACER__;
    }
  });

  it('show their source', async () => {
    const { server } = await open('/files?file=artifacts/deck.html', { 'PUT /explorer/file': () => Response.json({}, { headers: { ETag: '"2"' } }) });
    expect(document.querySelector('.cm-editor')).toBeNull();
    expect(says()).not.toContain('Save');
    await press('Source');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain('/w/app/artifacts/deck.html');
    editor().dispatch({ changes: { from: 0, insert: 'mine ' } });
    await press('Page');
    const asked = () => server.calls.filter((c) => c.call === 'GET /artifacts').length;
    const before = asked();
    await press('Save');
    expect(asked()).toBe(before + 1);
  });

  it('are shown also when they are too long for the editor', async () => {
    const tooLong = new Refusal(413, 'This file is larger than 2 MB.', 'file_too_large');
    await open('/files?file=artifacts/deck.html&line=2', { 'GET /explorer/file': tooLong });
    expect(frame()!.title).toBe('deck.html');
    expect(says()).not.toMatch(/cannot be shown|Source/);
  });

  it('are not the files that they are made of', async () => {
    await open('/files?file=artifacts/style.css');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain('style.css');
  });

  it('are asked for again when the person comes back', async () => {
    await open();
    document.body.replaceChildren();
    pages = [page('later.html')];
    await open();
    expect(listed()).toEqual(['later.html']);
  });

  it('are at their source for a line of it', async () => {
    await open('/files?file=artifacts/deck.html&line=2');
    expect([frame(), line()]).toEqual([null, 2]);
  });

  it('can be pictures, which have a source only when they are text', async () => {
    await open('/files?file=artifacts/photo.png');
    expect(frame()!.title).toBe('photo.png');
    expect(says()).not.toMatch(/binary file|Source/);
    document.body.replaceChildren();
    await open('/files?file=artifacts/map.svg');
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
    await open('/files?file=artifacts/deck.html');
    const before = frame();
    pages = [page('new.html'), page('deck.html', '2026-01-02T11:00:00Z')];
    await later();
    expect(listed()).toEqual(['new.html', 'deck.html']);
    expect(frame()).toBe(before);
    await press('Show the new version');
    expect(frame()).not.toBe(before);
    expect(says()).not.toContain('This file was changed');
  });

  it('stay when the list cannot be loaded again', async () => {
    await open('/files?file=artifacts/deck.html');
    const before = frame();
    pages = new Refusal(500, 'The disk is gone.');
    await later();
    expect(alerts()[0]).toContain('The pages could not be loaded. The disk is gone.');
    expect(frame()).toBe(before);
  });

  it('say where they are when there is none, and show the first one that comes', async () => {
    pages = null;
    await open();
    expect(says()).toContain('app/artifacts');
    pages = [page('first.html')];
    await later();
    expect(listed()).toEqual(['first.html']);
  });

  it('say that the file of a link is not there', async () => {
    await open('/files?file=artifacts/gone.html');
    expect(frame()).toBeNull();
    expect(alerts()[0]).toContain('The file cannot be shown.');
  });

  it('begin in the chat, with a prompt that says where they go', async () => {
    await open();
    await press('New page');
    expect(useChatWindowStore().open).toBe(true);
    expect(useChatWindowStore().begun?.text).toContain('one HTML file in the folder artifacts/.');
  });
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
  it('shows the list or the file, and leads back to the list', async () => {
    const { router } = await open();
    expect(listFirst()).toBe(true);
    await press(/^deck\.html/);
    expect(listFirst()).toBe(false);
    await press('All files');
    expect(listFirst()).toBe(true);
    await router.push(fileLink('/w/app/README.md'));
    await settle();
    expect(listFirst()).toBe(false);
  });

  it('is at the list again when the page is asked for without a file', async () => {
    const { router } = await open('/files?file=/w/app/README.md');
    await router.push('/files');
    await settle();
    expect([listFirst(), router.currentRoute.value.query.file]).toEqual([true, '/w/app/README.md']);
  });
});
