import { EditorView } from '@codemirror/view';
import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { alerts, control, FakeStream, key, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import EditorTabStrip from './EditorTabStrip.vue';
import ExplorerPanel from './ExplorerPanel.vue';
import FileEditor from './FileEditor.vue';
import { BOARD_TAB_ID, useEditorTabsStore } from './editorTabs';

const Page = defineComponent(() => {
  const tabs = useEditorTabsStore();
  tabs.restore();
  return () => [h(ExplorerPanel), h(EditorTabStrip), tabs.tabs.map((t) => h(FileEditor, { key: t.path, path: t.path }))];
});

type Refused = Refusal | Uint8Array;
let disk: Record<string, string | Refused>;
let pinia: ReturnType<typeof stores>;
const version = (text: string) => `"${text.length}-${text}"`.replace(/[^\x20-\x7e]/g, '?');

function start(more: Parameters<typeof serve>[0] = {}) {
  return serve({
    'GET /explorer/tree': (_: never, url: URL) => {
      const folder = url.searchParams.get('path')!;
      const names = new Map<string, string>();
      for (const path of Object.keys(disk).filter((p) => p.startsWith(`${folder}/`))) {
        const [name, ...rest] = path.slice(folder.length + 1).split('/');
        names.set(name, rest.length ? 'dir' : 'file');
      }
      return [...names].map(([name, type]) => ({ name, type, modified: '' }));
    },
    'GET /explorer/file': (_: never, url: URL) => {
      const file = disk[url.searchParams.get('path')!];
      if (file === undefined) return new Refusal(404, 'This file does not exist any more.', 'file_not_found');
      if (file instanceof Refusal) return file;
      if (typeof file !== 'string') return new Response(file as BodyInit, { headers: { 'Content-Type': 'text/plain', ETag: '"b"' } });
      if (file.includes('\0')) return Response.json({ binary: true, size: 7 }, { headers: { 'X-File-Binary': 'true', 'X-File-Size': '7' } });
      return new Response(file, { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: version(file) } });
    },
    'GET /git/status': [{ path: '/w/app', is_git_repo: true }],
    ...more,
  });
}
/** Saves as the server does: only over the version that the save names. */
const saving = (calls: () => ReturnType<typeof start>) => (body: { path: string; content: string }) => {
  const asked = calls().calls.at(-1)!.headers['If-Match'];
  if (asked && asked !== version(disk[body.path] as string ?? '')) return new Refusal(409, 'This file was changed.', 'file_changed');
  disk[body.path] = body.content;
  return Response.json({ status: 'ok', size: body.content.length }, { headers: { ETag: version(body.content) } });
};

beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app']);
  disk = { '/w/app/a.txt': 'hello\n', '/w/app/.git/HEAD': 'x', '/w/app/src/b.txt': 'b', '/w/app/z.txt': 'z' };
});

const row = (name: string) => [...document.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((r) => r.textContent!.trim() === name)!;
const rows = () => [...document.querySelectorAll('[role="treeitem"]')].map((r) => r.textContent!.trim());
const open = async (name: string) => { row(name).click(); await settle(); };
const editor = () => EditorView.findFromDOM(document.querySelector('.cm-editor')!)!;
const shownText = () => editor().state.sliceDoc();
const write = async (text: string) => { const v = editor(); v.dispatch({ changes: { from: v.state.doc.length, insert: text } }); await settle(); };
const said = () => document.querySelector('header [role="status"]')!.textContent;
const tabNames = () => [...document.querySelectorAll('[role="tab"]')].map((t) => t.textContent!.replace(/\s+/g, ' ').trim());
const changedOnDisk = async (folder = '/w/app') => { FakeStream.of('/explorer/stream').send('refresh', { paths: [folder] }); await settle(); };

describe('the files', () => {
  it('shows every folder of the workspace, without the data of git', async () => {
    openWorkspace('one', ['/w/app', '/w/lib']);
    disk['/w/lib/util.go'] = 'x';
    start();
    await show(Page, { pinia });
    expect(rows()).toEqual(['app', 'a.txt', 'src', 'z.txt', 'lib', 'util.go']);
  });

  it('tells two folders of one name apart', async () => {
    openWorkspace('one', ['/x/app', '/w/app']);
    start();
    await show(Page, { pinia });
    expect(rows().filter((r) => r.endsWith('app'))).toEqual(['x/app', 'w/app']);
  });

  it('reads a file in the second folder from that folder', async () => {
    openWorkspace('one', ['/w/app', '/w/lib']);
    disk['/w/lib/util.go'] = 'x';
    const server = start();
    await show(Page, { pinia });
    await open('util.go');
    expect(server.calls.find((c) => c.call === 'GET /explorer/file')!.query).toEqual({ workspace: '/w/lib', path: '/w/lib/util.go' });
  });

  it('is used with the keys', async () => {
    start();
    await show(Page, { pinia });
    expect(document.activeElement).toBe(row('app'));
    await key(document.activeElement!, 'ArrowDown');
    await key(document.activeElement!, 'ArrowDown');
    expect(document.activeElement).toBe(row('src'));
    await key(document.activeElement!, 'ArrowRight');
    expect(rows()).toContain('b.txt');
    await key(document.activeElement!, 'ArrowRight');
    expect(document.activeElement).toBe(row('b.txt'));
    await key(document.activeElement!, 'ArrowLeft');
    expect(document.activeElement).toBe(row('src'));
    await key(document.activeElement!, 'ArrowLeft');
    expect(rows()).not.toContain('b.txt');
    await key(document.activeElement!, 'End');
    expect(document.activeElement).toBe(row('z.txt'));
    await key(document.activeElement!, 'Enter');
    expect(shownText()).toBe('z');
    expect(document.querySelectorAll('[role="treeitem"][tabindex="0"]')).toHaveLength(1);
  });

  it('says why a folder cannot be read, and tries again', async () => {
    let fails = true;
    start({ 'GET /explorer/tree': () => (fails ? new Refusal(500, 'No permission.') : [{ name: 'c.txt', type: 'file' }]) });
    await show(Page, { pinia });
    expect(alerts()[0]).toContain('The folder could not be read. No permission.');
    fails = false;
    await press('Try again');
    expect(rows()).toEqual(['app', 'c.txt']);
  });

  it('follows what happens in an open folder', async () => {
    start();
    await show(Page, { pinia });
    disk['/w/app/new.txt'] = '';
    await changedOnDisk();
    expect(rows()).toContain('new.txt');
  });

  it('has the task prompts below, closed, with their state and age in words', async () => {
    const ago = new Date(Date.now() - 3 * 3600_000).toISOString();
    useTaskStore().replace([aTask({ id: '1', title: 'Rotate the keys', updated_at: ago }), aTask({ id: '2', title: 'Look again', status: 'waiting' }), aTask({ id: '3', title: 'Nightly', kind: 'routine' })]);
    start();
    const { router } = await show(Page, { pinia });
    expect(document.body.textContent).not.toContain('Rotate the keys');
    await press(/^Task prompts/);
    expect(control(/^Rotate/).textContent).toContain('Backlog · 3h ago');
    expect(document.body.textContent).not.toMatch(/Look again|Nightly/);
    await press('Include waiting tasks');
    await press(/^Look again/);
    expect(router.currentRoute.value.fullPath).toBe('/board?task=2');
  });
});

describe('the editor', () => {
  it.each([
    ['JSON', '{\n    "id": 12345678901234567890, "n": 1.0, "list": [1, 2, 3]}\n'],
    ['JSON with a content', '{"content": "only this", "other": [1,2,3]}'],
    ['an empty file', ''],
    ['line ends of Windows', 'one\r\ntwo\r\n'],
    ['line ends of both kinds', 'one\r\ntwo\nthree\n'],
    ['the mark some files begin with', '\ufeffone\n'],
  ])('shows and saves the exact text: %s', async (_, text) => {
    disk['/w/app/a.txt'] = text;
    const server: ReturnType<typeof start> = start({ 'PUT /explorer/file': saving(() => server) });
    await show(Page, { pinia });
    await open('a.txt');
    expect(shownText()).toBe(text);
    await write('!');
    await press('Save');
    expect(disk['/w/app/a.txt']).toBe(`${text}!`);
  });

  it('shows no text for a file that is none', async () => {
    disk['/w/app/a.txt'] = 'a\0b';
    disk['/w/app/z.txt'] = new Uint8Array([0x63, 0x61, 0x66, 0xe9]);
    start();
    await show(Page, { pinia });
    await open('a.txt');
    expect(document.querySelector('.file-editor')!.textContent).toContain('This is a binary file of 7 B.');
    await open('z.txt');
    expect(document.querySelector('.file-editor')!.textContent).toContain('This is a binary file of 4 B.');
    expect(document.querySelector('.cm-editor')).toBeNull();
  });

  it('names the size and the limit of a file that is too large', async () => {
    disk['/w/app/a.txt'] = new Refusal(413, 'Too large.', 'file_too_large', { size: 5 * 1024 * 1024, max: 2 * 1024 * 1024 });
    start();
    await show(Page, { pinia });
    await open('a.txt');
    expect(alerts()[0]).toContain('It has 5 MB, and this editor takes files up to 2 MB.');
  });

  it('follows a file that changes on disk', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    disk['/w/app/a.txt'] = 'by an agent\n';
    await changedOnDisk();
    expect(shownText()).toBe('by an agent\n');
    expect(alerts()).toEqual([]);
  });

  it('keeps both texts when a file changes that is being edited', async () => {
    const server: ReturnType<typeof start> = start({ 'PUT /explorer/file': saving(() => server) });
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine\n');
    disk['/w/app/a.txt'] = 'hello\nby an agent\n';
    await press('Save');
    expect(disk['/w/app/a.txt']).toBe('hello\nby an agent\n');
    expect(shownText()).toBe('hello\nmine\n');
    expect(alerts()[0]).toContain('This file was changed on disk while you were editing it.');

    await press('See the differences');
    const lines = [...document.querySelectorAll('[role="dialog"] .diff-line')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
    expect(lines).toEqual(expect.arrayContaining([expect.stringContaining('mine'), expect.stringContaining('by an agent')]));
    await press('Overwrite', document.querySelector('[role="dialog"]')!);
    expect(disk['/w/app/a.txt']).toBe('hello\nmine\n');
    expect(alerts()).toEqual([]);
  });

  it('tells of a change that came after the one it told about', async () => {
    const server: ReturnType<typeof start> = start({ 'PUT /explorer/file': saving(() => server) });
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine');
    disk['/w/app/a.txt'] = 'second';
    await changedOnDisk();
    disk['/w/app/a.txt'] = 'third';
    await press('Overwrite');
    expect(disk['/w/app/a.txt']).toBe('third');
    expect(useEditorTabsStore().tabs[0].disk!.text).toBe('third');
  });

  it('asks before it takes the text from the disk instead', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine');
    disk['/w/app/a.txt'] = 'theirs';
    await changedOnDisk();
    await press('Reload');
    useDialogStore().dismiss();
    await settle();
    expect(shownText()).toBe('hello\nmine');
    await press('Reload');
    useDialogStore().accept();
    await settle();
    expect(shownText()).toBe('theirs');
    expect(said()).toBe('');
  });

  it('keeps the text of a file that was deleted, and can save it again', async () => {
    const server: ReturnType<typeof start> = start({ 'PUT /explorer/file': saving(() => server) });
    await show(Page, { pinia });
    await open('a.txt');
    delete disk['/w/app/a.txt'];
    await changedOnDisk();
    expect(alerts()[0]).toContain('This file was deleted on disk.');
    await press('Save it again');
    expect(disk['/w/app/a.txt']).toBe('hello\n');
  });

  it('says that a save makes a commit, what went wrong, and when it is saved', async () => {
    let fails = true;
    start({ 'PUT /explorer/file': () => (fails ? new Refusal(500, 'The disk is full.') : Response.json({}, { headers: { ETag: '"new"' } })) });
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine');
    expect(said()).toBe('Not saved. Saving also makes a commit.');
    await press('Save');
    expect(alerts()[0]).toContain('The file was not saved. The disk is full.');
    fails = false;
    await key(document, 's', { ctrlKey: true });
    expect(said()).toMatch(/^Saved \d/);
    expect(alerts()).toEqual([]);
  });

  it('still counts as not saved what was written during the save', async () => {
    let answer = () => {};
    start({ 'PUT /explorer/file': () => new Promise((done) => { answer = () => done(Response.json({}, { headers: { ETag: '"new"' } })); }) });
    await show(Page, { pinia });
    await open('a.txt');
    await write('one');
    await press('Save');
    await write('two');
    answer();
    await settle();
    expect(said()).toContain('Not saved');
    expect(shownText()).toBe('hello\nonetwo');
  });

  it('keeps the browser from offering to save the page', async () => {
    start();
    await show(Page, { pinia });
    const press = new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true });
    document.dispatchEvent(press);
    expect(press.defaultPrevented).toBe(true);
  });
});

describe('the tabs', () => {
  it('uses one tab for the files that are only looked at', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    await open('z.txt');
    expect(tabNames()).toEqual(['Board', 'z.txt']);
    row('z.txt').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await open('a.txt');
    expect(tabNames()).toEqual(['Board', 'z.txt', 'a.txt']);
  });

  it('keeps a file that was edited, and asks before it is closed', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine');
    await open('z.txt');
    expect(tabNames()).toEqual(['Board', 'a.txt, not saved', 'z.txt']);
    await press('Close a.txt');
    useDialogStore().dismiss();
    await settle();
    expect(tabNames()).toHaveLength(3);
    await press('Close a.txt');
    useDialogStore().accept();
    await settle();
    expect(tabNames()).toEqual(['Board', 'z.txt']);
  });

  it('shows the neighbor of a file that is closed, and the board after the last', async () => {
    disk['/w/app/m.txt'] = 'm';
    start();
    await show(Page, { pinia });
    const tabs = useEditorTabsStore();
    for (const name of ['a', 'm', 'z']) tabs.openFile('/w/app', `/w/app/${name}.txt`, { keep: true });
    tabs.activeId = '/w/app/m.txt';
    await settle();
    await key(control(/^Close m/).previousElementSibling!, 'Delete');
    expect(tabs.activeId).toBe('/w/app/z.txt');
    await press('Close z.txt');
    await press('Close a.txt');
    expect(tabs.activeId).toBe(BOARD_TAB_ID);
  });

  it('puts the folder before the name of two files that have the same', async () => {
    disk['/w/app/src/a.txt'] = 'other';
    start();
    await show(Page, { pinia });
    const tabs = useEditorTabsStore();
    tabs.openFile('/w/app', '/w/app/a.txt', { keep: true });
    tabs.openFile('/w/app', '/w/app/src/a.txt', { keep: true });
    await settle();
    expect(tabNames()).toEqual(['Board', 'app/a.txt', 'src/a.txt']);
  });

  it('brings the open files back after a reload', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    pinia = stores();
    openWorkspace('one', ['/w/app']);
    document.body.innerHTML = '';
    await show(Page, { pinia });
    expect(tabNames()).toEqual(['Board', 'a.txt']);
    expect(shownText()).toBe('hello\n');
  });

  it('follows a folder in the workspace that is open now, also when both have it', async () => {
    start();
    await show(Page, { pinia });
    openWorkspace('two', ['/w/app']);
    await settle();
    const [one, two] = FakeStream.all.filter((f) => f.address.includes('/explorer/stream'));
    expect([one.address, two.address].map((a) => a.split('?')[0])).toEqual(['/api/o/local/w/one/explorer/stream', '/api/o/local/w/two/explorer/stream']);
    expect([one.open, two.open]).toEqual([false, true]);
  });

  it('keeps the files of a workspace, with what was written, while another one is open', async () => {
    start();
    await show(Page, { pinia });
    await open('a.txt');
    await write('mine');
    openWorkspace('two', ['/w/other']);
    await settle();
    expect(document.querySelectorAll('[role="tab"]')).toHaveLength(0);
    expect(useEditorTabsStore().activeId).toBe(BOARD_TAB_ID);
    const leaving = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(leaving);
    expect(leaving.defaultPrevented).toBe(true);
    openWorkspace('one', ['/w/app']);
    await settle();
    expect(shownText()).toBe('hello\nmine');
  });
});

describe('the connection for changes', () => {
  it('is one for the list and the open files, and rests while the page is out of sight', async () => {
    start();
    await show(Page, { pinia });
    await open('src');
    await open('b.txt');
    const live = FakeStream.held;
    expect(live()).toHaveLength(1);
    expect(new URL(live()[0].url, 'http://x').searchParams.get('paths')!.split(',').sort()).toEqual(['/w/app', '/w/app/src']);
    Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true });
    document.dispatchEvent(new Event('visibilitychange'));
    expect(live()).toHaveLength(0);
    disk['/w/app/src/b.txt'] = 'later';
    Reflect.deleteProperty(document, 'visibilityState');
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    live()[0].send('connected', {});
    await settle();
    expect(shownText()).toBe('later');
  });
});

describe('the width', () => {
  const drag = (from: number, to: number) => {
    const edge = document.querySelector('[role="separator"]')!;
    edge.dispatchEvent(new MouseEvent('pointerdown', { clientX: from, bubbles: true }));
    window.dispatchEvent(new MouseEvent('pointermove', { clientX: to }));
    window.dispatchEvent(new MouseEvent('pointerup'));
    return settle();
  };
  it('changes by dragging and with the keys, within limits, and closes when drawn shut', async () => {
    start();
    let closed = 0;
    await show(ExplorerPanel, { pinia, props: { onClose: () => { closed++; } } });
    const width = () => Number(document.querySelector('[role="separator"]')!.getAttribute('aria-valuenow'));
    await drag(260, 360);
    expect(width()).toBe(360);
    await key(document.querySelector('[role="separator"]')!, 'ArrowLeft');
    expect(width()).toBe(340);
    await drag(340, 160);
    expect(width()).toBe(200);
    expect(closed).toBe(0);
    await drag(200, 40);
    expect(closed).toBe(1);
  });
  it('is let go when the browser takes the finger for itself', async () => {
    start();
    await show(ExplorerPanel, { pinia });
    const edge = document.querySelector('[role="separator"]')!;
    const before = edge.getAttribute('aria-valuenow');
    edge.dispatchEvent(new MouseEvent('pointerdown', { clientX: 260, bubbles: true }));
    window.dispatchEvent(new MouseEvent('pointercancel'));
    window.dispatchEvent(new MouseEvent('pointermove', { clientX: 360 }));
    await settle();
    expect(edge.getAttribute('aria-valuenow')).toBe(before);
  });
  it('is at most half the window, also when it was chosen in a larger one', async () => {
    localStorage.setItem('wallfacer-explorer-width', '5000');
    start();
    await show(ExplorerPanel, { pinia });
    expect(document.querySelector('[role="separator"]')!.getAttribute('aria-valuenow')).toBe(String(window.innerWidth / 2));
  });
});
