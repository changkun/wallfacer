// Files on a phone, where a folder and an open file are pages of their own.
import { EditorView } from '@codemirror/view';
import { beforeEach, expect, it } from 'vitest';
import { h } from 'vue';
import type { CommentThread } from '../api/types.gen';
import { useChatWindowStore } from '../chat/chatWindow';
import Topbar from '../shell/Topbar.vue';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { control, field, fill, key, openWorkspace, press, serve, settle, show, stores, textsIn, windowIs, WithHeaders, wordsOf, type Answers } from '../../tests/page';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import FilesPage from './FilesPage.vue';

let pinia: ReturnType<typeof stores>;
let disk: string[];
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/w/app']);
  windowIs(390);
  disk = ['/w/app/src/cart.ts', '/w/app/src/deep/tax.ts', '/w/app/README.md', '/w/app/main.go'];
});

const listed = (folder: string) => {
  const inside = disk.filter((p) => p.startsWith(`${folder}/`)).map((p) => p.slice(folder.length + 1).split('/'));
  return [...new Map(inside.map(([name, ...rest]) => [name, rest.length ? 'dir' : 'file']))].map(([name, type]) => ({ name, type, modified: '' }));
};
async function open<Call extends string>(at = '/files', more?: Answers<Call>) {
  const server = serve({
    'GET /pages': { pages: [] }, 'GET /files/touched': [], 'GET /files': { files: disk.map((p) => p.slice(3)) }, 'GET /comments': { threads: [] }, 'GET /git/status': [],
    'GET /explorer/tree': (_: never, url: URL) => listed(url.searchParams.get('path')!),
    'GET /explorer/file': () => new Response('one\ntwo\nthree\n', { headers: { 'Content-Type': 'text/plain', ETag: '"1"' } }),
    'PUT /explorer/file': new WithHeaders({ status: 'ok', size: 1 }, { ETag: '"2"' }),
    'POST /explorer/entry': ({ folder, name, type }: { folder: string; name: string; type: string }) => { disk.push(`${folder}/${name}${type === 'dir' ? '/' : ''}`); return null; },
    'PATCH /explorer/entry': ({ path, name }: { path: string; name: string }) => {
      const to = `${path.slice(0, path.lastIndexOf('/'))}/${name}`;
      disk = disk.map((p) => (p === path || p.startsWith(`${path}/`) ? to + p.slice(path.length) : p));
      return null;
    },
    'DELETE /explorer/entry': (_: never, url: URL) => { const path = url.searchParams.get('path')!; disk = disk.filter((p) => p !== path && !p.startsWith(`${path}/`)); return null; },
  }, more);
  const page = await show({ render: () => [h(Topbar), h(withFoot(FilesPage)), h(ConfirmDialog)] }, { pinia, at });
  return { ...page, server };
}
const title = () => wordsOf(document.querySelector('.topbar__beside h1') ?? document.createElement('p'));
const rows = () => [...document.querySelectorAll('.entry-row')].map((row) => textsIn(row));
const editor = () => EditorView.findFromDOM(document.querySelector('.code-editor .cm-editor')!)!;
const write = async (text: string) => { editor().dispatch({ changes: { from: 0, insert: text } }); await settle(); };
const menu = () => document.querySelector('[role="menu"]')!;
const inMenu = async (what: string) => { await press('More actions'); await press(what, menu()); };
const commands = () => [...menu().querySelectorAll('[role^="menuitem"]')].map(wordsOf);

it('leads from folder to folder, each with its name above and a way back', async () => {
  const { router } = await open();
  expect(rows()).toEqual(['src', 'README.md', 'main.go']);
  await press('src');
  expect([title(), rows()]).toEqual(['src', ['cart.ts', 'deep']]);
  expect(document.querySelectorAll('main [aria-haspopup]')).toHaveLength(0); // what can be done with it is in the bar
  await press('deep');
  await press('tax.ts');
  expect([title(), router.currentRoute.value.query.file]).toEqual(['tax.ts', '/w/app/src/deep/tax.ts']);
  await press('deep');
  expect([title(), rows()]).toEqual(['deep', ['tax.ts']]);
  await press('src');
  await press('All files');
  expect(rows()).toEqual(['src', 'README.md', 'main.go']);
});

it('has one row for each folder of the workspace where there are several', async () => {
  openWorkspace('one', ['/w/app', '/w/lib']);
  await open();
  expect(rows()).toEqual(['app', 'lib']);
  await press('app');
  await press('src');
  await press('app');
  expect(title()).toBe('app');
  expect(() => control('More actions')).not.toThrow();
  await press('More actions');
  expect(commands()).not.toContain('Rename'); // a folder of the workspace has its name from elsewhere
});

it('leads back to the folder of a file that a link has opened', async () => {
  await open('/files?file=/w/app/src/cart.ts');
  await press('src');
  expect([title(), rows()]).toEqual(['src', ['cart.ts', 'deep']]);
});

it('looks for a file behind an icon in the bar', async () => {
  await open();
  expect(() => field('Find a file')).toThrow();
  await press('Find a file');
  await fill(field('Find a file'), 'tax');
  const found = () => [...document.querySelectorAll('[aria-label="Search results"] .entry-row__name')].map((name) => name.textContent);
  expect(found()).toEqual(['tax.ts']);
  await key(field('Find a file'), 'Enter');
  expect(title()).toBe('tax.ts');
  await press('All files'); // where it was found
  expect(found()).toEqual(['tax.ts']);
});

it('makes something new in the folder that it shows', async () => {
  const { server } = await open('/files?folder=/w/app/src');
  await press('New');
  await press('File', menu());
  await fill(field('File name'), 'hours.ts');
  await key(field('File name'), 'Enter');
  expect(server.sent('POST /explorer/entry')).toEqual([{ workspace: '/w/app', folder: '/w/app/src', name: 'hours.ts', type: 'file' }]);
  expect(title()).toBe('hours.ts');
  expect(() => control('New')).toThrow();
});

it('renames and deletes what is open from the bar', async () => {
  const { router } = await open('/files?folder=/w/app/src');
  await inMenu('Rename');
  await fill(field('New name'), 'source');
  await key(field('New name'), 'Enter');
  expect([title(), router.currentRoute.value.query.folder]).toEqual(['source', '/w/app/source']);
  await press('cart.ts');
  await inMenu('Rename');
  await fill(field('New name'), 'basket.ts');
  await key(field('New name'), 'Enter');
  expect([title(), router.currentRoute.value.query.file]).toEqual(['basket.ts', '/w/app/source/basket.ts']);
  await inMenu('Delete');
  await press('Delete', document.querySelector('[role="alertdialog"]')!);
  expect([title(), rows()]).toEqual(['source', ['deep']]);
});

it('shows the text of a file alone, and Save once something is written', async () => {
  const { server } = await open('/files?file=/w/app/main.go');
  expect(document.querySelector('.cm-gutters')).toBeNull();
  expect(document.querySelector('[role="tab"]')).toBeNull();
  expect(editor().lineWrapping).toBe(true);
  expect(() => control('Save')).toThrow();
  await write('zero\n');
  await press('Save');
  expect(server.sent('PUT /explorer/file')).toMatchObject([{ content: 'zero\none\ntwo\nthree\n' }]);
  expect(() => control('Save')).toThrow();
});

it('says in the list what is not saved', async () => {
  await open('/files?file=/w/app/src/cart.ts');
  await write('mine');
  await press('src');
  expect(rows()).toContain('cart.ts Not saved');
  await press('All files');
  expect(rows()[0]).toBe('cart.ts'); // below a heading of its own
  await press('cart.ts');
  expect(editor().state.sliceDoc()).toContain('mine');
});

it('asks an agent about the open file from the foot, in a chat of its own', async () => {
  await open('/files?file=/w/app/main.go');
  await fill(fieldAtFoot()!, 'What does it do?');
  await press('Send', atFoot()[0]);
  const chat = useChatWindowStore();
  expect(chat.open).toBe(true);
  expect(chat.outbox).toEqual([{ text: 'What does it do?\n\n@app/main.go', files: [], fresh: true }]);
  expect(wordsOf(fieldAtFoot()!)).toBe('');
});

it('makes room for the keyboard while the file is written in', async () => {
  await open('/files?file=/w/app/main.go');
  editor().contentDOM.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
  await settle();
  expect(fieldAtFoot()).toBeNull();
  editor().contentDOM.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
  await settle();
  expect(fieldAtFoot()).not.toBeNull();
});

it('shows the comments below their lines, and has the command for a new one in the menu', async () => {
  const thread = (id: string, to: number, state: string, text: string): CommentThread => ({
    id, folder: '/w/app', path: 'main.go', from: to, to, lines: 'two', state, receiver: { kind: 'task' }, said: [{ id: `${id}c`, by: 'you', text, at: '2026-01-02T10:00:00Z' }],
  } as unknown as CommentThread);
  await open('/files?file=/w/app/main.go', { 'GET /comments': { threads: [thread('a', 2, 'open', 'Why two?'), thread('b', 3, 'resolved', 'Was wrong.')] } });
  const text = () => textsIn(document.querySelector('.code-editor')!);
  expect(text()).toContain('Why two?');
  expect(text()).not.toContain('Was wrong.');
  await inMenu('Resolved comments');
  expect(text()).toContain('Was wrong.');
  editor().dispatch({ selection: { anchor: 0 } });
  await inMenu('Comment');
  expect(atFoot().map((el) => textsIn(el)).join()).toContain('Comment on line 1');
});
