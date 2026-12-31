// What agents have made to be looked at: all of it as pictures, and one of them open.
import { EditorView } from '@codemirror/view';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, type Component } from 'vue';
import type { PageFile } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { artifactLink } from '../lib/links';
import Topbar from '../shell/Topbar.vue';
import { notText } from '../../tests/files';
import { fieldAtFoot, withFoot } from '../../tests/foot';
import { alerts, control, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, WithHeaders, wordsOf, type Answers } from '../../tests/page';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import { useToastStore } from '../ui/toast';
import ArtifactsPage from './ArtifactsPage.vue';
import FilesPage from './FilesPage.vue';

// The frame has nothing to load here.
Object.assign((window as unknown as { happyDOM: { settings: object } }).happyDOM.settings, { disableIframePageLoading: true });

const PLAN = '/kept/one/pages/Release plan.html';
let pinia: ReturnType<typeof stores>;
let pages: PageFile[] | Refusal;
const page = (path: string, more: Partial<PageFile> = {}): PageFile => ({ folder: '/kept/one/pages', path, part: false, url: `/page/TICKET/${path}`, size: 2048, modified: '2026-01-02T10:00:00Z', ...more });

beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app']);
  pages = [page('Release plan.html'), page('report/index.html'), page('report/days.html', { part: true }), page('map.svg'), page('photo.png')];
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });

function open<Call extends string>(at = '/artifacts', more?: Answers<Call>, component = ArtifactsPage as Component) {
  const server = serve({
    'GET /pages': () => (pages instanceof Refusal ? pages : { pages }), 'GET /files': { files: [] }, 'GET /files/touched': [], 'GET /comments': { threads: [] }, 'GET /git/status': [], 'GET /explorer/tree': [],
    'GET /explorer/file': (_: never, url: URL) => {
      const path = url.searchParams.get('path')!;
      return path.endsWith('.png') ? notText() : new Response(`one\ntwo\n${path}\n`, { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: '"1"' } });
    },
  }, more);
  return show({ render: () => [h(Topbar), h(withFoot(component)), h(ConfirmDialog)] }, { pinia, at }).then((shown) => ({ ...shown, server }));
}
const later = async () => { vi.advanceTimersByTime(5000); await settle(); };
const frame = () => document.querySelector<HTMLIFrameElement>('main iframe[title]:not([title=""])');
const editor = () => EditorView.findFromDOM(document.querySelector('.code-editor .cm-editor')!)!;
const write = async (text: string) => { editor().dispatch({ changes: { from: 0, insert: text } }); await settle(); };
const question = () => document.querySelector('[role="alertdialog"]')!;
const says = () => wordsOf(document.body);
const listed = () => [...document.querySelectorAll('.artifact-card')].map((card) => card.querySelector('a')!.textContent);
const menu = () => document.querySelector('[role="menu"]')!;
/** Presses a command in the menu of the open artifact, which is that of the bar on a phone. */
async function inMenu(what: string) {
  await press(/^More (for|actions)/);
  await press(what, menu());
}

describe('the list of artifacts', () => {
  it('shows each as a small picture with the name that people call it, and a press opens it', async () => {
    const { router } = await open();
    expect(listed()).toEqual(['Release plan', 'report', 'map.svg', 'photo.png']);
    const [plan, , map] = document.querySelectorAll('.artifact-card');
    const small = plan.querySelector('iframe')!;
    expect([small.getAttribute('src'), small.closest('[inert]') !== null, small.getAttribute('loading')]).toEqual(['/page/TICKET/Release plan.html', true, 'lazy']);
    expect(small.getAttribute('sandbox')).not.toContain('allow-same-origin');
    expect(map.querySelector('img')!.getAttribute('src')).toBe('/page/TICKET/map.svg');
    await press('Release plan');
    expect(router.currentRoute.value.query.file).toBe(PLAN);
    expect([frame()!.getAttribute('src'), listed()]).toEqual(['/page/TICKET/Release plan.html', []]);
    await press('All artifacts');
    expect([router.currentRoute.value.fullPath, listed().length]).toEqual(['/artifacts', 4]);
  });

  it('shows all of them', async () => {
    pages = Array.from({ length: 12 }, (_, i) => page(`${i}.html`));
    await open();
    expect(listed()).toHaveLength(12);
  });

  it('says what comes here while there is none, and shows the first one that is made', async () => {
    pages = [];
    await open();
    expect(says()).toContain('Slides, reports and charts that agents make appear here.');
    pages = [page('first.html')];
    await later();
    expect(listed()).toEqual(['first']);
  });

  it('says why they could not be loaded, and keeps those that it has', async () => {
    pages = new Refusal(500, 'The disk is gone.');
    await open();
    expect(alerts()[0]).toContain('The artifacts could not be loaded. The disk is gone.');
    pages = [page('first.html')];
    await press('Retry');
    expect(listed()).toEqual(['first']);
  });

  it('asks for them again when the person comes back', async () => {
    await open();
    document.body.replaceChildren();
    pages = [page('later.html')];
    await open();
    expect(listed()).toEqual(['later']);
  });

  it.each([[1200], [390]])('begins one in a chat, in a window of %i', async (width) => {
    windowIs(width);
    await open();
    await press('New');
    expect(useChatWindowStore().begun?.text).toBe('Make a web page that shows ');
  });
});

describe('an open artifact', () => {
  it('opens in the browser, and downloads', async () => {
    await open(`/artifacts?file=${PLAN}`);
    const followed: (string | null)[][] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { followed.push([this.getAttribute('href'), this.target, this.download]); });
    await inMenu('Open');
    await inMenu('Download');
    expect(followed).toEqual([['/page/TICKET/Release plan.html', '_blank', ''], ['/page/TICKET/Release plan.html', '', 'Release plan.html']]);
    expect(alerts()).toEqual([]);
  });

  it('has its name in the bar, and closes with the workspace', async () => {
    const { router } = await open(`/artifacts?file=${PLAN}&ws=one`);
    expect(wordsOf(document.querySelector('header h1')!)).toContain('Release plan');
    expect(says()).not.toContain('Release plan.html');
    openWorkspace('two', ['/w/other']);
    await settle();
    expect([frame(), router.currentRoute.value.query]).toEqual([null, { ws: 'one' }]);
  });

  it('shows its source, and saves it', async () => {
    const { server } = await open(`/artifacts?file=${PLAN}`, { 'PUT /explorer/file': new WithHeaders({ status: 'ok', size: 1 }, { ETag: '"2"' }) });
    expect(document.querySelector('.cm-editor')).toBeNull();
    expect(() => control('Save')).toThrow();
    await press('Source');
    expect(frame()).toBeNull();
    expect(editor().state.sliceDoc()).toContain(PLAN);
    expect(document.querySelectorAll('.cm-comments button')).toHaveLength(0);
    await write('mine ');
    await press('Preview');
    // The control that was pressed is still under the pointer.
    expect(control('Save').compareDocumentPosition(control('Source'))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    const asked = () => server.calls.filter((c) => c.call === 'GET /pages').length;
    const before = asked();
    await press('Save');
    expect(server.sent('PUT /explorer/file')).toMatchObject([{ content: expect.stringMatching(/^mine one/) }]);
    expect(asked()).toBe(before + 1);
  });

  it('keeps what is not saved, says so in the list, and takes it back once that is confirmed', async () => {
    await open(`/artifacts?file=${PLAN}`);
    await press('Source');
    await write('mine ');
    await press('All artifacts');
    expect(textsIn(document.querySelector('.artifact-card')!)).toBe('Release plan Not saved');
    await press('Release plan');
    expect(editor().state.sliceDoc()).toMatch(/^mine one/);
    await inMenu('Discard changes');
    await press('Cancel', question());
    expect(editor().state.sliceDoc()).toMatch(/^mine one/);
    await inMenu('Discard changes');
    await press('Discard', question());
    expect(editor().state.sliceDoc()).toMatch(/^one/);
    expect(() => control('Save')).toThrow();
  });

  it('is deleted once that is confirmed, and the others are there then', async () => {
    const { server } = await open(`/artifacts?file=${PLAN}`, { 'DELETE /pages': () => { pages = [page('map.svg')]; return null; } });
    const deleted = () => server.calls.filter((c) => c.call === 'DELETE /pages').map((c) => c.query);
    await inMenu('Delete');
    expect(wordsOf(question())).toContain('“Release plan” will be permanently deleted.');
    await press('Cancel', question());
    expect(deleted()).toEqual([]);
    await inMenu('Delete');
    await press('Delete', question());
    expect(deleted()).toEqual([{ path: 'Release plan.html' }]);
    expect(listed()).toEqual(['map.svg']);
  });

  it('stays when it could not be deleted', async () => {
    await open(`/artifacts?file=${PLAN}`, { 'DELETE /pages': new Refusal(500, 'The disk is full.', 'page_not_deleted') });
    await inMenu('Delete');
    await press('Delete', question());
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The artifact was not deleted. The disk is full.']);
    expect(frame()!.title).toBe('Release plan');
  });

  it('is shown also when it is too long for the editor', async () => {
    await open(`/artifacts?file=${PLAN}&line=2`, { 'GET /explorer/file': new Refusal(413, 'This file is larger than 2 MB.', 'file_too_large') });
    expect(frame()!.title).toBe('Release plan');
    expect(says()).not.toMatch(/could not be opened|Source/);
  });

  it('is at its source for a line of it', async () => {
    const { router } = await open(`/artifacts?file=${PLAN}&line=2`);
    const line = () => editor().state.doc.lineAt(editor().state.selection.main.head).number;
    expect([frame(), line()]).toEqual([null, 2]);
    editor().dispatch({ selection: { anchor: 0 } });
    await router.push(artifactLink(PLAN, 2));
    await settle();
    expect(line()).toBe(2);
  });

  it('can be a picture, which has a source only when it is text', async () => {
    const { router } = await open('/artifacts?file=/kept/one/pages/photo.png');
    expect(frame()!.title).toBe('photo.png');
    expect(says()).not.toMatch(/binary file|Source/i);
    await router.push('/artifacts?file=/kept/one/pages/map.svg');
    await settle();
    expect(control('Picture').getAttribute('aria-pressed')).toBe('true');
    await press('Source');
    expect(frame()).toBeNull();
  });

  it('stays as it is when its file changes, and offers the new version', async () => {
    await open(`/artifacts?file=${PLAN}`);
    const before = frame();
    pages = [page('new.html'), page('Release plan.html', { modified: '2026-01-02T11:00:00Z' })];
    await later();
    expect(frame()).toBe(before);
    await press('Reload');
    expect(frame()).not.toBe(before);
    expect(says()).not.toContain('This file has changed');
  });

  it('stays when the list cannot be loaded again', async () => {
    await open(`/artifacts?file=${PLAN}`);
    const before = frame();
    pages = new Refusal(500, 'The disk is gone.');
    await later();
    expect(frame()).toBe(before);
  });

  it('says that an address names something else', async () => {
    await open('/artifacts?file=/w/app/main.go');
    expect(alerts()).toEqual(['/w/app/main.go is not in this workspace.']);
  });

  it('is no tab in Files', async () => {
    await open(`/artifacts?file=${PLAN}`);
    document.body.replaceChildren();
    await open('/files?file=/w/app/main.go', undefined, FilesPage);
    expect([...document.querySelectorAll('[role="tab"]')].map((tab) => tab.getAttribute('title'))).toEqual(['/w/app/main.go']);
  });

  it('is asked about from the foot of a phone, with the way back above', async () => {
    windowIs(390);
    const { router } = await open(`/artifacts?file=${PLAN}`);
    expect(fieldAtFoot()!.getAttribute('aria-label')).toBe('Ask about this artifact');
    await inMenu('Source');
    expect(frame()).toBeNull();
    await press('All artifacts');
    expect(router.currentRoute.value.fullPath).toBe('/artifacts');
  });
});
