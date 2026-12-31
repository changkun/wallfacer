import { EditorView } from '@codemirror/view';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { h, type Component } from 'vue';
import type { CommentThread } from '../api/types.gen';
import { aThread, commentsOnFiles, forLater, said } from '../../tests/comments';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { aTask } from '../../tests/task';
import { control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs } from '../../tests/page';
import Topbar from '../shell/Topbar.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useEditorTabsStore } from './editorTabs';
import FilesPage from './FilesPage.vue';
import { useToastStore } from '../ui/toast';

const TEXT = 'package cart\n\nfunc a() {}\nfunc b() {}\n';
const task = { kind: 'task', id: 't1', name: 'Build the cart' } as const;
const on = (id: string, state: CommentThread['state'] = 'open', over: Partial<CommentThread> = {}) => aThread(id, state, { path: 'cart.go', from: 3, to: 3, lines: 'func a() {}', receiver: task, ...over });

let disk: Record<string, string>;
let threads: CommentThread[];
let server: ReturnType<typeof serve>;
beforeEach(() => {
  threads = [];
  disk = { '/w/app/cart.go': TEXT, '/w/app/other.go': 'package cart\n' };
});
async function open(name = 'cart.go', shown: Component = FilesPage) {
  const pinia = stores();
  server = serve({
    'GET /explorer/tree': Object.keys(disk).map((path) => ({ name: path.slice('/w/app/'.length), type: 'file', modified: '' })),
    'GET /explorer/file': (_: never, url: URL) => {
      const text = disk[url.searchParams.get('path')!];
      return new Response(text, { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: `"${text.length}"` } });
    },
    'GET /git/status': [],
    'GET /pages': { pages: [] },
    ...commentsOnFiles(threads),
  });
  openWorkspace('one', ['/w/app']);
  const page = await show(shown, { pinia, at: '/files' });
  if (name && !matchMedia('(max-width: 900px)').matches) {
    [...document.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((r) => r.textContent!.trim() === name)!.click();
    await settle();
  } else if (name) {
    await press(name);
  }
  return page;
}
const onPhone = { render: () => [h(Topbar), h(withFoot(FilesPage))] };
/** On a phone, where nothing is beside the lines: from the menu, for the line of the caret. */
async function commentOn(line: number) {
  editor().dispatch({ selection: { anchor: editor().state.doc.line(line).from } });
  await press('More actions');
  await press('Comment', document.querySelector('[role="menu"]')!);
}
const editor = () => EditorView.findFromDOM(document.querySelector('.code-editor .cm-editor')!)!;
const signs = () => [...document.querySelectorAll('.cm-comments button.is-sign')].map((el) => el.getAttribute('aria-label'));
const cards = () => [...document.querySelectorAll<HTMLElement>('article')];
const changed = async () => { FakeStream.of('/comments/stream').send('comments', {}); await settle(); };

describe('a comment on code', () => {
  it('begins beside a line, stands below it, and goes to a new task', async () => {
    await open();
    await press('Comment on line 3');
    const box = document.querySelector('.cm-content .code-editor__box')!;
    await fill(field('Comment on line 3'), 'Give it a name.');
    await forLater();
    await press('Comment', box);
    expect(server.sent('POST /comments')).toEqual([{ folder: '/w/app', path: 'cart.go', from: 3, to: 3, lines: 'func a() {}', text: 'Give it a name.' }]);
    expect(cards()[0].textContent).toContain('Give it a name.');
    threads[0].receiver = { kind: 'task', id: '', name: '' };
    await changed();
    expect(control('Send 1 comment').title).toBe('To a new task');
    await press('Send 1 comment');
    expect(cards()[0].textContent).toContain('Sent');
  });
  it('goes to its agent at once while that is ticked, and is said to be not sent when that fails', async () => {
    await open();
    await press('Comment on line 3');
    const box = document.querySelector('.cm-content .code-editor__box')!;
    await fill(field('Comment on line 3'), 'Give it a name.');
    await press('Send', box);
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1'], new: false }]);
    expect(cards()[0].textContent).toContain('Sent');
    server.answers({ 'POST /comments/send': new Refusal(503, 'No agent can run.') });
    await press('Comment on line 4');
    await fill(field('Comment on line 4'), 'This one too.');
    await press('Send', field('Comment on line 4').closest<HTMLElement>('form')!);
    expect(cards()[1].textContent).toContain('Not sent');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The comment was not sent. No agent can run.']);
  });
  it('is on all lines that are selected', async () => {
    await open();
    const { doc } = editor().state;
    editor().dispatch({ selection: { anchor: doc.line(3).from + 2, head: doc.line(5).from } });
    await settle();
    await press('Comment on line 4');
    await fill(field('Comment on line 4'), 'Join these.');
    await forLater();
    await press('Comment', document.querySelector('.code-editor__box')!);
    expect(server.sent('POST /comments')).toMatchObject([{ from: 3, to: 4, lines: 'func a() {}\nfunc b() {}' }]);
  });
  it('is a sign beside its line, which shows it and puts it away', async () => {
    threads = [on('c1', 'answered', { said: [said('a', 'Why?'), said('b', 'Because.', { agent: true })] }), on('c2', 'resolved', { from: 4, to: 4 }), on('c3', 'open', { path: 'other.go' })];
    await open();
    expect(signs()).toEqual(['Show 1 comment on line 3', 'Show 1 comment on line 4']);
    expect(control('Show 1 comment on line 3').closest('[aria-hidden="true"]')).toBeNull();
    expect(cards()).toHaveLength(0);
    await press('Show 1 comment on line 3');
    expect(cards()[0].textContent).toContain('Because.');
    await press('Show 1 comment on line 3');
    expect(cards()).toHaveLength(0);
  });
  it('stays with its folder, and with its spec when that is archived', async () => {
    disk['/w/app/specs/.archive/a.md'] = '# A\n';
    threads = [on('c1', 'open', { folder: '/w/lib' }), on('c2', 'open', { folder: '/w/app', path: 'specs/a.md', from: 1, to: 1 })];
    await open();
    expect(signs()).toEqual([]);
    useEditorTabsStore().openFile('/w/app', '/w/app/specs/.archive/a.md', { line: 1 });
    await settle();
    expect(cards()[0].textContent).toContain('Words of c2');
  });
  it('is on the spec whose file is open, wherever that is', async () => {
    const [app, docs] = ['/kept/specs/app-1/specs', '/w/lib/docs/specs'];
    Object.assign(disk, { [`${app}/a.md`]: '# A\n', [`${docs}/b.md`]: '# B\n' });
    threads = [on('c1', 'open', { folder: '/w/app', path: 'specs/a.md', from: 1, to: 1 }), on('c2', 'open', { folder: '/w/lib', path: 'specs/b.md', from: 1, to: 1 })];
    await open('');
    openWorkspace('one', ['/w/app', '/w/lib']);
    Object.assign(useOpenWorkspaceStore().state!.workspace.specs_at, { '/w/app': { folder: '', dir: app, kept: 1 }, '/w/lib': { folder: 'docs/specs', dir: docs, kept: 0 } });
    for (const [folder, path, id] of [[app, `${app}/a.md`, 'c1'], ['/w/lib', `${docs}/b.md`, 'c2']]) {
      useEditorTabsStore().openFile(folder, path, { line: 1 });
      await settle();
      expect(cards().map((card) => card.textContent)).toEqual([expect.stringContaining(`Words of ${id}`)]);
    }
    await press('Comment on line 2');
    await fill(field('Comment on line 2'), 'And then?');
    await forLater();
    await press('Comment', document.querySelector('.cm-content .code-editor__box:last-child')!);
    expect(server.sent('POST /comments')).toMatchObject([{ folder: '/w/lib', path: 'specs/b.md' }]);
  });
  it('that a task has leads to the task', async () => {
    threads = [on('c1', 'given')];
    await open();
    await press('Show 1 comment on line 3');
    expect(control('Sent').getAttribute('href')).toBe('/board?task=t1');
    // Without room for one more, it lies there until somebody starts it.
    useTaskStore().replace([aTask({ id: 't1', status: 'backlog' })]);
    await settle();
    expect(control('In the backlog').getAttribute('href')).toBe('/board?task=t1');
    useTaskStore().replace([aTask({ id: 't1', status: 'backlog', queued_at: '2026-12-25T10:00:00Z' })]);
    await settle();
    expect(control('Starts next').getAttribute('href')).toBe('/board?task=t1');
  });
  it('that a task has answered leads there until its work is merged', async () => {
    const answer = said('b', 'Changed it to b().', { agent: true, at: '2026-12-25T10:00:00Z' });
    threads = [on('c1', 'answered', { task: 't1', said: [said('a', 'Rename it.'), answer] })];
    await open();
    await press('Show 1 comment on line 3');
    const link = () => [...cards()[0].querySelectorAll('a')].map((a) => `${a.textContent} ${a.getAttribute('href')}`);
    const linksWith = async (task: Parameters<typeof aTask>[0]) => {
      useTaskStore().replace([aTask({ id: 't1', ...task })]);
      await settle();
      return link();
    };
    expect(link()).toEqual([]);
    expect(await linksWith({ status: 'waiting' })).toEqual(['Not merged /board?task=t1']);
    expect(await linksWith({ status: 'waiting', merges: [{ at: '2026-12-25T09:00:00Z' }] })).toEqual(['Not merged /board?task=t1']);
    expect(await linksWith({ status: 'done', merges: [{ at: '2026-12-25T11:00:00Z' }] })).toEqual([]);
    // It goes on with something else.
    expect(await linksWith({ status: 'in_progress', merges: [{ at: '2026-12-25T11:00:00Z' }] })).toEqual([]);
  });
  it('is out of sight while the lines of the file are not those on disk', async () => {
    threads = [on('c1')];
    await open();
    await press('Show 1 comment on line 3');
    editor().dispatch({ changes: { from: 0, insert: '\n' } });
    await settle();
    expect(document.querySelectorAll('.cm-comments button')).toHaveLength(0);
    expect(cards()).toHaveLength(0);
    editor().dispatch({ changes: { from: 0, to: 1 } });
    await settle();
    expect(cards()).toHaveLength(1);
  });
  it('is asked for again when the file has changed on disk', async () => {
    threads = [on('c1')];
    await open();
    disk['/w/app/cart.go'] = `// By an agent.\n${TEXT}`;
    Object.assign(threads[0], { from: 4, to: 4 });
    FakeStream.of('/explorer/stream').send('refresh', { paths: ['/w/app'] });
    await settle();
    expect(signs()).toEqual(['Show 1 comment on line 4']);
  });
});

describe('the comments below the files', () => {
  it('are those on code that are not done, and lead to their lines', async () => {
    threads = [on('c1', 'given'), on('c2', 'resolved'), on('c3', 'open', { path: 'other.go', from: 1, to: 1 }), on('c4', 'open', { path: 'specs/a.md', receiver: { kind: 'chat', id: '', name: '' } })];
    await open('');
    await press(/^Comments/);
    expect([...document.querySelectorAll('[aria-label="Comments"] .panel-row')].map(textsIn)).toEqual(['Words of c3 other.go:1 · Not sent', 'Words of c1 cart.go:3 · Sent']);
    await press(/^Words of c1/);
    expect(editor().state.sliceDoc()).toBe(TEXT);
    expect(cards()[0].textContent).toContain('Words of c1');
  });
  it('are not there without any', async () => {
    await open('');
    expect(() => control(/^Comments/)).toThrow();
  });
  it('have those that lost their lines in a dialog', async () => {
    threads = [on('c1', 'answered', { path: 'gone.go', from: 0, to: 0, lines: 'func old() {}' })];
    await open('');
    await press(/^Comments/);
    await press(/^1 comment/);
    const dialog = document.querySelector('[role="dialog"]')!;
    expect(dialog.textContent).toContain('func old() {}');
    await press('Resolve', dialog);
    expect(() => control(/^Comments/)).toThrow();
  });
  it('go to their agents from any open file, and those on a spec from its own', async () => {
    disk['/w/app/specs/a.md'] = '# A\n';
    threads = [on('c1'), on('c2', 'open', { path: 'other.go', from: 1, to: 1, receiver: { kind: 'task', id: '', name: '' } }), on('c3', 'open', { path: 'specs/a.md', from: 1, to: 1, receiver: { kind: 'chat', id: '', name: '' } })];
    await open('other.go');
    expect(control('Send to').textContent).toContain('“Build the cart”, a new task');
    await press('Send 2 comments');
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1', 'c2'], new: false }]);
    useEditorTabsStore().openFile('/w/app', '/w/app/specs/a.md');
    await settle();
    await press('Send 1 comment');
    expect(server.sent('POST /comments/send')[1]).toEqual({ threads: ['c3'], new: false });
  });
});

it('is written at the foot of a phone, under the name of its line', async () => {
  windowIs(390);
  await open('cart.go', onPhone);
  await commentOn(3);
  expect(fieldAtFoot()).toBe(field('Comment on line 3'));
  await fill(field('Comment on line 3'), 'Give it a name.');
  await forLater();
  await press('Comment', atFoot()[0]);
  expect(server.sent('POST /comments')).toMatchObject([{ from: 3, text: 'Give it a name.' }]);
  await commentOn(4);
  await press('Cancel');
  expect(fieldAtFoot()!.getAttribute('aria-label')).toBe('Ask about this file');
});

it('has what is written about a file sent from the foot of a phone, and shows the line above it', async () => {
  windowIs(390);
  const shown = vi.spyOn(Element.prototype, 'scrollIntoView');
  await open('cart.go', onPhone);
  await commentOn(3);
  expect(shown.mock.contexts.some((el) => (el as Element).closest('.cm-editor'))).toBe(true);
  await fill(field('Comment on line 3'), 'Give it a name.');
  await forLater();
  await press('Comment', atFoot()[0]);
  threads[0].receiver = { kind: 'task', id: '', name: '' };
  await changed();
  const [step] = atFoot().filter((el) => !el.contains(fieldAtFoot()));
  await press('Send 1 comment', step);
  expect(server.sent('POST /comments/send')).toHaveLength(1);
});
