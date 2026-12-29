// Making, renaming and deleting in the list of files, over a server that keeps a small disk.
import { EditorView } from '@codemirror/view';
import { beforeEach, expect, it } from 'vitest';
import { h } from 'vue';
import Topbar from '../shell/Topbar.vue';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, windowIs, wordsOf } from '../../tests/page';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import { useEditorTabsStore } from './editorTabs';
import FilesPage from './FilesPage.vue';

let disk: Map<string, string>;
let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app', '/w/lib']);
  disk = new Map([['/w/app/src/cart.ts', 'cart'], ['/w/app/src/deep/tax.ts', 'tax'], ['/w/app/go.mod', 'module'], ['/w/app/empty/', ''], ['/w/lib/index.ts', 'index']]);
});

const isFolder = (path: string) => [...disk.keys()].some((p) => p.startsWith(`${path}/`));
function listed(folder: string) {
  const inside = [...disk.keys()].filter((p) => p.startsWith(`${folder}/`)).map((p) => p.slice(folder.length + 1).split('/')[0]).filter(Boolean);
  return [...new Set(inside)].sort().map((name) => ({ name, type: isFolder(`${folder}/${name}`) ? 'dir' as const : 'file' as const, modified: '' }));
}
const TAKEN = new Refusal(409, 'This name is already taken.', 'file_exists');
type Made = { folder: string; name: string; type: string };
type Renamed = { path: string; name: string };

async function open(at = '/files') {
  const server = serve({
    'GET /pages': { pages: [] }, 'GET /comments': { threads: [] }, 'GET /git/status': [],
    'GET /explorer/tree': (_: never, url: URL) => listed(url.searchParams.get('path')!),
    'GET /explorer/file': (_: never, url: URL) => new Response(disk.get(url.searchParams.get('path')!) ?? '', { headers: { 'Content-Type': 'text/plain', ETag: '"1"' } }),
    'POST /explorer/entry': ({ folder, name, type }: Made) => {
      if (disk.has(`${folder}/${name}`)) return TAKEN;
      disk.set(`${folder}/${name}${type === 'dir' ? '/' : ''}`, '');
      return null;
    },
    'PATCH /explorer/entry': ({ path, name }: Renamed) => {
      const to = `${path.slice(0, path.lastIndexOf('/'))}/${name}`;
      if (disk.has(to)) return TAKEN;
      disk = new Map([...disk].map(([p, text]) => [p === path || p.startsWith(`${path}/`) ? to + p.slice(path.length) : p, text]));
      return null;
    },
    'DELETE /explorer/entry': (_: never, url: URL) => {
      const path = url.searchParams.get('path')!;
      disk = new Map([...disk].filter(([p]) => p !== path && !p.startsWith(`${path}/`)));
      return null;
    },
  });
  const page = await show({ render: () => [h(Topbar), h(FilesPage), h(ConfirmDialog)] }, { pinia, at });
  return { ...page, server };
}

const names = () => [...document.querySelectorAll('.file-row__name')].map(wordsOf);
const row = (name: string) => [...document.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((r) => wordsOf(r.querySelector('.file-row__name')!) === name)!;
const tabs = () => [...document.querySelectorAll('[role="tab"]')].map(wordsOf);
const editor = () => EditorView.findFromDOM(document.querySelector('.cm-editor')!)!;
const commands = () => [...document.querySelectorAll('[role="menuitem"]')].map(wordsOf);
const question = () => wordsOf(document.querySelector('[role="alertdialog"]')!);
async function pick(name: string, command: string) {
  await point(name);
  await press(`More for “${name}”`);
  await press(command, document.querySelector('[role="menu"]')!);
}
async function choose(name: string) {
  row(name).click();
  await settle();
}
async function point(name: string) {
  row(name).dispatchEvent(new PointerEvent('pointerenter'));
  await settle();
}

it('makes a file in a folder, and opens it', async () => {
  const { server } = await open();
  await pick('src', 'New file');
  expect(names()).toContain('cart.ts'); // the folder has opened
  await fill(field('File name'), 'tax.ts');
  await key(field('File name'), 'Enter');
  expect(server.sent('POST /explorer/entry')).toEqual([{ workspace: '/w/app', folder: '/w/app/src', name: 'tax.ts', type: 'file' }]);
  expect(names()).toContain('tax.ts');
  expect(tabs()).toEqual(['tax.ts']);
  await settle();
  expect(document.activeElement).toBe(editor().contentDOM);
});

it('makes a file from the bar in the folder that the person is in', async () => {
  const { server } = await open('/files?file=/w/app/src/cart.ts');
  const make = async (name: string) => {
    await press('New file');
    await fill(field('File name'), name);
    await key(field('File name'), 'Enter');
  };
  await make('a.ts');
  await choose('index.ts');
  await make('b.ts');
  await choose('app');
  await make('c.ts');
  expect((server.sent('POST /explorer/entry') as Made[]).map((m) => `${m.folder}/${m.name}`)).toEqual(['/w/app/src/a.ts', '/w/lib/b.ts', '/w/app/c.ts']);
});

it('makes a folder, says why a name is refused, and makes nothing without one', async () => {
  const { server } = await open();
  await pick('app', 'New folder');
  await fill(field('Folder name'), 'go.mod');
  await key(field('Folder name'), 'Enter');
  expect(alerts()).toEqual(['The folder was not created. This name is already taken.']);
  await fill(field('Folder name'), 'docs');
  await key(field('Folder name'), 'Enter');
  expect(names()).toContain('docs');
  expect(document.activeElement).toBe(row('docs'));
  await pick('docs', 'New folder');
  await key(field('Folder name'), 'Escape');
  expect(() => field('Folder name')).toThrow();
  expect(document.activeElement).toBe(row('docs'));
  // A press somewhere else ends it too, and has the focus.
  await pick('docs', 'New folder');
  field('Find a file').focus();
  await settle();
  expect(() => field('Folder name')).toThrow();
  expect(document.activeElement).toBe(field('Find a file'));
  expect(server.sent('POST /explorer/entry')).toHaveLength(2);
});

it('renames a folder, and what is open in it keeps what was written', async () => {
  const { server, router } = await open('/files?file=/w/app/src/cart.ts');
  editor().dispatch({ changes: { from: 0, insert: 'my ' } });
  await settle();
  await pick('src', 'Rename');
  await fill(field('New name'), 'source');
  await key(field('New name'), 'Enter');
  expect(server.sent('PATCH /explorer/entry')).toEqual([{ workspace: '/w/app', path: '/w/app/src', name: 'source' }]);
  expect(names()).toEqual(['app', 'empty', 'go.mod', 'source', 'cart.ts', 'deep', 'lib', 'index.ts']);
  expect(document.activeElement).toBe(row('source'));
  await settle();
  expect(editor().state.doc.toString()).toBe('my cart');
  expect(useEditorTabsStore().isDirty('/w/app/source/cart.ts')).toBe(true);
  expect(router.currentRoute.value.query.file).toBe('/w/app/source/cart.ts');
});

it('chooses the name of a file without its ending, by the key that other lists have', async () => {
  await open();
  await choose('index.ts');
  await key(row('index.ts'), 'F2');
  const name = field('New name') as HTMLInputElement;
  expect([name.selectionStart, name.selectionEnd]).toEqual([0, 5]);
  // A folder of the workspace has its name from elsewhere.
  await key(name, 'Escape');
  await key(row('lib'), 'F2');
  expect(() => field('New name')).toThrow();
  // A key on the button is for its menu, and not for the row.
  await point('lib');
  await key(control('More for “lib”'), 'Enter');
  expect(row('lib').getAttribute('aria-expanded')).toBe('true');
  await key(control('More for “lib”'), 'ArrowDown');
  expect(commands()).toEqual(['New file', 'New folder']);
  expect(wordsOf(document.activeElement!)).toBe('New file');
});

it('deletes a file once the person knows that it is gone then, with what is not saved in it', async () => {
  const { server } = await open('/files?file=/w/app/go.mod');
  await key(row('go.mod'), 'Delete');
  expect(question()).toContain('“go.mod” will be permanently deleted.');
  await press('Cancel');
  expect(server.sent('DELETE /explorer/entry')).toHaveLength(0);
  editor().dispatch({ changes: { from: 0, insert: 'my ' } });
  await settle();
  await pick('go.mod', 'Delete');
  expect(question()).toContain('“go.mod” will be permanently deleted, with your unsaved changes.');
  await press('Delete');
  expect(names()).not.toContain('go.mod');
  expect(tabs()).toEqual([]);
  expect(document.activeElement).toBe(row('app'));
});

it('names what a folder has in it before that is deleted too', async () => {
  const { server } = await open();
  const asked = () => server.calls.filter((c) => c.call === 'DELETE /explorer/entry').map((c) => c.query);
  await pick('empty', 'Delete');
  expect(question()).toContain('“empty” will be permanently deleted.');
  await press('Delete');
  await pick('src', 'Delete');
  expect(question()).toContain('“src” and everything in it will be permanently deleted.');
  await press('Delete');
  expect(asked()).toEqual([{ workspace: '/w/app', path: '/w/app/empty' }, { workspace: '/w/app', path: '/w/app/src', contents: 'true' }]);
  expect(names()).toEqual(['app', 'go.mod', 'lib', 'index.ts']);
});

it('has "New file" beside the list where a narrow window has only one of them', async () => {
  windowIs(390);
  await open();
  expect(control('New file')).toBeTruthy();
  await choose('index.ts');
  expect(() => control('New file')).toThrow();
});
