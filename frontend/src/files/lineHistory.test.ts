import { undo } from '@codemirror/commands';
import { EditorView } from '@codemirror/view';
import { beforeEach, describe, expect, it } from 'vitest';
import type { LineHistory } from '../api/types.gen';
import { alerts, control, FakeStream, later, openWorkspace, press, Refusal, serve, settle, show, stores, windowIs, WithHeaders, type Said } from '../../tests/page';
import { useEditorTabsStore } from './editorTabs';
import FilesPage from './FilesPage.vue';

const DAY = 86_400_000;
const at = (days: number) => new Date(Date.now() - days * DAY - 1000).toISOString();
const COMMITS: LineHistory['commits'] = [
  { hash: 'a'.repeat(40), author: 'Ada', is_you: true, at: at(3), subject: 'cart: begin' },
  { hash: 'b'.repeat(40), author: 'Bob', is_you: false, at: at(1), subject: 'cart: add the tax' },
];
const [ADA, BOB, NEW] = ['You, 3d ago · cart: begin', 'Bob, 1d ago · cart: add the tax', 'Not committed yet'];
const version = (text: string) => `"${text.length}"`;

let disk: Record<string, string>;
let history: (text: string) => Said<'GET /explorer/blame'> | Promise<LineHistory>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  disk = { '/w/app/cart.go': 'one\ntwo\nthree\nfour\n' };
  history = (text) => ({ version: version(text), commits: COMMITS, lines: [{ from: 1, to: 1, commit: 0 }, { from: 2, to: 2, commit: 1 }, { from: 3, to: 3, commit: 0 }, { from: 4, to: 4, commit: -1 }] });
});

async function open(name = 'cart.go') {
  const pinia = stores();
  openWorkspace('one', ['/w/app']);
  const textAt = (url: URL) => disk[url.searchParams.get('path')!];
  server = serve({
    'GET /explorer/tree': Object.keys(disk).map((path) => ({ name: path.slice('/w/app/'.length), type: 'file', modified: '' })),
    'GET /explorer/file': (_: never, url: URL) => new Response(textAt(url), { headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: version(textAt(url)) } }),
    'GET /explorer/blame': (_: never, url: URL) => history(textAt(url)),
    'PUT /explorer/file': ({ path, content }: { path: string; content: string }) => {
      disk[path] = content;
      return new WithHeaders({ status: 'ok', size: content.length }, { ETag: version(content) });
    },
    'GET /git/status': [], 'GET /pages': { pages: [] }, 'GET /files/touched': [], 'GET /comments': { threads: [] },
  });
  await show(FilesPage, { pinia, at: `/files?file=/w/app/${name}` });
}
const editor = () => EditorView.findFromDOM(document.querySelector('.code-editor .cm-editor')!)!;
const note = () => document.querySelector<HTMLElement>('.cm-line-history');
const asked = () => server.calls.filter((c) => c.call === 'GET /explorer/blame').length;
/** What stands at the end of a line once the cursor is on it. */
function on(line: number) {
  editor().dispatch({ selection: { anchor: editor().state.doc.line(line).to } });
  const notes = document.querySelectorAll('.cm-line-history');
  expect(notes.length).toBeLessThan(2);
  if (notes.length) expect(notes[0].closest('.cm-line')).toBe(document.querySelectorAll('.cm-line')[line - 1]);
  return notes[0]?.textContent;
}
const all = () => Array.from({ length: editor().state.doc.lines }, (_, i) => on(i + 1));
/** Writes at a place, in a line that is counted from 1. */
const write = (line: number, column: number, insert: string, remove = 0) => {
  const from = editor().state.doc.line(line).from + column;
  editor().dispatch({ changes: { from, to: from + remove, insert }, userEvent: 'input.type' });
};

describe('who changed the line of the cursor', () => {
  it('stands at the end of this line alone, and is asked for once', async () => {
    await open();
    expect(note()!.textContent).toBe(ADA);
    expect(all()).toEqual([ADA, BOB, ADA, NEW, undefined]);
    expect(asked()).toBe(1);
    expect(server.calls.find((c) => c.call === 'GET /explorer/blame')!.query).toEqual({ workspace: '/w/app', path: '/w/app/cart.go' });
  });
  it('says more in its tooltip, and is no part of the text', async () => {
    await open();
    on(2);
    expect(note()!.title).toMatch(/^Bob, \w+ \d+, .+ · bbbbbbb · cart: add the tax$/);
    expect(note()!.getAttribute('aria-hidden')).toBe('true');
    expect(editor().state.sliceDoc()).toBe(disk['/w/app/cart.go']);
    expect(useEditorTabsStore().isDirty('/w/app/cart.go')).toBe(false);
  });
  it('goes with its line when lines are written above it', async () => {
    await open();
    write(1, 3, '\nnew\nnew too');
    expect(all()).toEqual([ADA, NEW, NEW, BOB, ADA, NEW, undefined]);
    write(4, 0, '\n');
    expect(all()).toEqual([ADA, NEW, NEW, NEW, BOB, ADA, NEW, undefined]);
    write(5, 0, '', 4);
    expect(all()).toEqual([ADA, NEW, NEW, NEW, ADA, NEW, undefined]);
  });
  it('knows a line that was edited, joined or broken, until that is undone', async () => {
    await open();
    write(2, 0, 'x');
    expect(all().slice(0, 3)).toEqual([ADA, NEW, ADA]);
    write(2, 0, '', 1);
    expect(on(2)).toBe(BOB);
    write(1, 3, '', 1);
    expect(all().slice(0, 2)).toEqual([NEW, ADA]);
    undo(editor());
    expect(all().slice(0, 3)).toEqual([ADA, BOB, ADA]);
    write(3, 2, '\n');
    expect(all().slice(1, 5)).toEqual([BOB, NEW, NEW, NEW]);
    undo(editor());
    editor().dispatch({ changes: { from: 0, to: editor().state.doc.length }, userEvent: 'delete' });
    undo(editor());
    expect(all()).toEqual([ADA, BOB, ADA, NEW, undefined]);
  });
  it('fits a text that was changed before the answer came', async () => {
    const { answer, give } = later<LineHistory>();
    const usual = history(disk['/w/app/cart.go']) as LineHistory;
    history = () => answer;
    await open();
    expect(note()).toBeNull();
    write(1, 0, 'new\n');
    write(3, 0, 'x');
    write(6, 0, 'last');
    give(usual);
    await settle();
    expect(all()).toEqual([NEW, ADA, NEW, ADA, NEW, NEW]);
  });
  it('fits a text with lines behind the last one, and one without them', async () => {
    disk['/w/app/cart.go'] = 'one\ntwo\nthree\nfour';
    const { answer, give } = later<LineHistory>();
    const usual = history(disk['/w/app/cart.go']) as LineHistory;
    history = () => answer;
    await open();
    write(4, 4, '\nfive');
    write(1, 0, '', 4);
    give(usual);
    await settle();
    expect(all()).toEqual([BOB, ADA, NEW, NEW]);
  });
  it('is asked for anew after a save', async () => {
    await open();
    write(1, 0, 'new\n');
    await settle();
    history = (text) => ({ version: version(text), commits: COMMITS, lines: [{ from: 1, to: 5, commit: 1 }] });
    await press('Save');
    expect(asked()).toBe(2);
    expect(all()).toEqual([BOB, BOB, BOB, BOB, BOB, undefined]);
  });
  it('is asked for anew when the file has changed on disk', async () => {
    await open();
    disk['/w/app/cart.go'] = 'all\nnew\n';
    history = (text) => ({ version: version(text), commits: COMMITS, lines: [{ from: 1, to: 2, commit: 1 }] });
    FakeStream.of('/explorer/stream').send('refresh', { paths: ['/w/app'] });
    await settle();
    expect(asked()).toBe(2);
    expect(all()).toEqual([BOB, BOB, undefined]);
  });
  it('is not told of another version of the file', async () => {
    history = () => ({ version: '"other"', commits: COMMITS, lines: [{ from: 1, to: 4, commit: 0 }] });
    await open();
    expect(all()).toEqual([undefined, undefined, undefined, undefined, undefined]);
  });
  it('is absent for a file that git does not track', async () => {
    history = (text) => ({ version: version(text), commits: [], lines: [] });
    await open();
    write(1, 0, 'x');
    expect(on(1)).toBeUndefined();
  });
  it('is absent without a word when it cannot be known', async () => {
    history = () => new Refusal(500, 'git is gone.');
    await open();
    expect(asked()).toBe(1);
    expect(editor().state.sliceDoc()).toBe(disk['/w/app/cart.go']);
    expect(all()).toEqual([undefined, undefined, undefined, undefined, undefined]);
    expect(alerts()).toEqual([]);
    expect(document.body.textContent).not.toContain('git is gone.');
  });
  it('is not asked for while a Markdown file is shown as a page', async () => {
    disk['/w/app/a.md'] = 'one\ntwo\nthree\nfour\n';
    await open('a.md');
    expect(asked()).toBe(0);
    control('Source').click();
    await settle();
    expect(on(2)).toBe(BOB);
  });
  it('is not there on a phone', async () => {
    windowIs(390);
    await open();
    expect(editor().state.sliceDoc()).toBe(disk['/w/app/cart.go']);
    expect([asked(), note()]).toEqual([0, null]);
  });
});
