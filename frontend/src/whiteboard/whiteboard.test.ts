// How a drawing is loaded and saved, also from several windows at once.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { Board, shape } from '../../tests/excalidraw';
import { alerts, connection, control, gone, key, openWorkspace, press, Refusal, serve, settle, show, stores, WithHeaders } from '../../tests/page';
import { hasOther, ofBoth, versionsOf, type Shape } from './merge';
import Toaster from '../ui/Toaster.vue';
import WhiteboardPage from './WhiteboardPage.vue';

vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
vi.mock('react-dom/client', async () => (await import('../../tests/excalidraw')).reactDom);
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', async () => (await import('../../tests/excalidraw')).excalidraw);

let pinia: ReturnType<typeof stores>;
let boards: Record<string, string>;
let open: string;
let refusal: Refusal | Error | null;
/** What was saved beside the drawing, as "Drawing 1 2" and so on. */
let besides: { elements: Shape[] }[];
let server: ReturnType<typeof serve>;
const version = (text: string) => `"${text.length}:${text}"`;
const workspace = (id: string) => {
  open = id;
  openWorkspace(id, [`/w/${id}`]);
};
const stored = (id = open) => (JSON.parse(boards[id] || '{"elements":[]}') as { elements: Shape[] }).elements.map((s) => s.id).sort();
const elsewhere = (...shapes: Shape[]) => { boards[open] = JSON.stringify({ elements: shapes, appState: { viewBackgroundColor: 'white' } }); };

const other = (i: number) => ({ id: `other-${i}`, name: `Drawing 1 ${i + 2}`, beside: 'first' });
const DRAWINGS = '/api/o/local/w/{workspace}/whiteboards';
/** The drawing of each workspace, whichever is open. */
const board = {
  [`GET ${DRAWINGS}`]: () => ({ drawings: [{ id: 'first', name: 'Drawing 1' }, ...besides.map((_, i) => other(i))] }),
  [`POST ${DRAWINGS}/first/beside`]: (body: { elements: Shape[] }) => {
    if (refusal instanceof Error) throw refusal;
    if (refusal) return refusal;
    besides.push(body);
    return other(besides.length - 1);
  },
  [`GET ${DRAWINGS}/first`]: (_: unknown, url: URL) => {
    const text = boards[url.pathname.split('/')[5]] ?? '';
    return new Response(text, { headers: { ETag: version(text) } });
  },
  [`PUT ${DRAWINGS}/first`]: (body: unknown, url: URL) => {
    if (refusal instanceof Error) throw refusal;
    if (refusal) return refusal;
    const id = url.pathname.split('/')[5];
    const { headers } = server.calls.at(-1)!;
    if (headers['If-Match'] && headers['If-Match'] !== version(boards[id] ?? '')) return new Refusal(409, 'It was changed.', 'drawing_changed');
    boards[id] = JSON.stringify(body);
    return new WithHeaders({ status: 'ok' }, { ETag: version(boards[id]) });
  },
};

beforeEach(() => {
  pinia = stores();
  localStorage.clear();
  boards = {};
  besides = [];
  refusal = null;
  workspace('one');
  elsewhere(shape('a'), shape('b'));
  server = serve(board);
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'], shouldAdvanceTime: true, advanceTimeDelta: 1 });
});
const shown = ref(true);
afterEach(async () => {
  shown.value = false; // the last save goes to this test's server
  await quiet();
  vi.useRealTimers();
});

const Page = defineComponent(() => () => [shown.value ? h(WhiteboardPage) : null, h(Toaster)]);
// The page loads the canvas in several steps, each a promise of its own.
const quiet = async () => { for (let i = 0; i < 6; i++) await settle(); };
async function start() {
  shown.value = true;
  await show(Page, { pinia, at: '/whiteboard' });
  await vi.waitFor(() => { if ((control(/^More for/) as HTMLButtonElement).disabled) throw new Error('not ready'); });
  await quiet();
  return Board.last;
}
const wait = async (ms: number) => { vi.advanceTimersByTime(ms); await quiet(); };
const saves = () => server.sent('PUT /whiteboards/first').length;
const says = () => document.querySelector('[role="status"]')?.textContent;
const event = (name: string) => {
  const e = new Event(name, { cancelable: true });
  window.dispatchEvent(e);
  return e;
};

describe('a drawing', () => {
  it('is shown, and saves nothing until something is drawn', async () => {
    const board = await start();
    expect(board.ids()).toEqual(['a', 'b']);
    board.props.onChange(); // the view was moved
    await wait(20_000);
    expect(saves()).toBe(0);
    expect(says()).toBe('');
  });

  it('saves a second after the last change, once', async () => {
    const board = await start();
    board.draw('c');
    await quiet();
    expect(says()).toBe('Saving…');
    await wait(800);
    board.draw('c');
    await wait(800);
    expect(saves()).toBe(0);
    await wait(300);
    expect(saves()).toBe(1);
    expect(stored()).toEqual(['a', 'b', 'c']);
    expect(says()).toBe('Saved just now');
  });

  it('saves during long work', async () => {
    const board = await start();
    for (let i = 0; i < 24; i++) { board.draw('c'); await wait(500); }
    expect(saves()).toBe(1);
  });

  it('puts what is on the screen in place of a file that was broken meanwhile', async () => {
    const board = await start();
    boards.one = '{"elements": [';
    board.draw('c');
    await wait(1000);
    expect(stored()).toEqual(['a', 'b', 'c']);
    expect(alerts()).toEqual([]);
  });

  it('says so when its file was broken before it was opened', async () => {
    boards.one = '{"elements": [';
    shown.value = true;
    await show(Page, { pinia, at: '/whiteboard' });
    await vi.waitFor(() => { if (!alerts().length) throw new Error('not yet'); });
    expect(alerts()).toEqual(['The drawing could not be loaded. Its file is damaged.Retry']);
    expect(saves()).toBe(0);
  });

  it('keeps what two windows have drawn, and what each has erased', async () => {
    const board = await start();
    elsewhere(shape('b'), shape('theirs'));
    board.erase('b');
    board.draw('mine');
    await wait(1000);
    // They erased "a", and "b" was erased here.
    expect(stored()).toEqual(['mine', 'theirs']);
    expect(board.ids()).toEqual(['mine', 'theirs']);
    expect(alerts()).toEqual([]);
  });

  it('keeps a shape that was changed elsewhere and erased here', async () => {
    const board = await start();
    elsewhere(shape('a', 2), shape('b'));
    board.erase('a');
    await wait(1000);
    expect([stored(), besides]).toEqual([['a', 'b'], []]);
  });

  describe('of which two windows have changed the same shape', () => {
    const notice = 'Your changes to “Drawing 1” are in “Drawing 1 2”.';
    const placeOf = (shapes: Shape[], id: string) => (shapes.find((s) => s.id === id) as Shape & { x?: number }).x;

    it('is there twice: theirs under its name, and that of this window beside it', async () => {
      const board = await start();
      elsewhere(shape('a', 4, { x: 50 }), shape('b'));
      board.draw('a', { x: 10 });
      board.draw('mine');
      await wait(1000);
      expect(placeOf(besides[0].elements, 'a')).toBe(10);
      expect(besides[0].elements.map((s) => s.id).sort()).toEqual(['a', 'b', 'mine']);
      expect([board.ids(), placeOf(board.shapes, 'a')]).toEqual([['a', 'b'], 50]);
      expect(placeOf(JSON.parse(boards.one).elements, 'a')).toBe(50);
      expect([besides.length, says(), document.body.textContent!.includes(notice)]).toEqual([1, 'Saved just now', true]);

      // What is drawn next is in the one that is on the screen.
      board.draw('next');
      await wait(1000);
      expect([stored(), besides.length]).toEqual([['a', 'b', 'next'], 1]);
    });

    it('is there once when both have changed it alike', async () => {
      const board = await start();
      elsewhere(shape('a', 4, { x: 10 }), shape('b'));
      board.draw('a', { x: 10 });
      await wait(1000);
      expect([stored(), besides]).toEqual([['a', 'b'], []]);
    });

    it('keeps what this window has while the server does not take it', async () => {
      const board = await start();
      elsewhere(shape('a', 4, { x: 50 }), shape('b'));
      board.draw('a', { x: 10 });
      refusal = new Refusal(500, 'The disk is full.');
      await wait(1000);
      expect([says(), placeOf(board.shapes, 'a')]).toEqual(['Not saved', 10]);
      refusal = null;
      await press('Retry');
      await quiet();
      expect([besides.length, placeOf(board.shapes, 'a'), says()]).toEqual([1, 50, 'Saved just now']);
    });

    it('is there twice when the changes of one were still in the browser', async () => {
      const board = await start();
      refusal = new TypeError('Failed to fetch');
      board.draw('a', { x: 10 });
      await wait(1000);
      shown.value = false;
      await quiet();
      refusal = null;
      elsewhere(shape('a', 4, { x: 50 }), shape('b'));
      const again = await start();
      expect([placeOf(besides[0].elements, 'a'), placeOf(again.shapes, 'a'), document.body.textContent!.includes(notice)]).toEqual([10, 50, true]);
      shown.value = false;
      await quiet();
      await start();
      expect(besides.length).toBe(1);
    });
  });

  it('shows what another window has saved when it is looked at again', async () => {
    const board = await start();
    elsewhere(shape('a'), shape('b'), shape('theirs'));
    document.dispatchEvent(new Event('visibilitychange'));
    await quiet();
    expect(board.ids()).toEqual(['a', 'b', 'theirs']);
    await wait(2000);
    expect(saves()).toBe(0);
  });

  it('says that a save has failed and why, tries again, and says when it is saved', async () => {
    const board = await start();
    refusal = new Refusal(500, 'The disk is full.');
    board.draw('c');
    await wait(1000);
    expect(alerts()[0]).toContain('The drawing was not saved. The disk is full. Your changes are kept in this browser.');
    expect(says()).toBe('Not saved');
    refusal = null;
    await wait(2000);
    expect(stored()).toContain('c');
    expect(alerts()).toEqual([]);
    expect(says()).toBe('Saved just now');
  });

  it('can be told to try again', async () => {
    const board = await start();
    refusal = new Refusal(413, 'It is too large.', 'too_large');
    board.draw('c');
    await wait(60_000);
    expect(saves()).toBe(1);
    refusal = null;
    await press('Retry');
    await quiet();
    expect(stored()).toContain('c');
  });

  it('saves what was drawn just before another page is opened', async () => {
    const board = await start();
    board.draw('c');
    shown.value = false;
    await quiet();
    expect(board.closed).toBe(true);
    expect(stored()).toEqual(['a', 'b', 'c']);
    expect(localStorage).toHaveLength(0);
  });

  it('keeps what could not be saved, and adds it when the page is opened again', async () => {
    const board = await start();
    refusal = new TypeError('Failed to fetch');
    board.draw('c');
    board.erase('b');
    shown.value = false;
    await quiet();
    expect(stored()).toEqual(['a', 'b']);
    refusal = null;
    elsewhere(shape('a'), shape('b'), shape('theirs'));
    const next = await start();
    expect(next.ids()).toEqual(['a', 'c', 'theirs']);
    expect(stored()).toEqual(['a', 'c', 'theirs']);
    expect(localStorage).toHaveLength(0);
  });

  it('keeps what was drawn just before the window is closed', async () => {
    const board = await start();
    refusal = new TypeError('Failed to fetch');
    board.draw('c');
    expect(event('beforeunload').defaultPrevented).toBe(false);
    event('pagehide');
    await quiet();
    refusal = null;
    shown.value = false;
    await quiet();
    expect((await start()).ids()).toEqual(['a', 'b', 'c']);
  });

  it('asks before the window is closed when the browser has no room for the drawing', async () => {
    const board = await start();
    board.draw('c');
    const full = vi.spyOn(localStorage, 'setItem').mockImplementation(() => { throw new Error('full'); });
    expect(event('beforeunload').defaultPrevented).toBe(true);
    full.mockRestore();
  });

  it('saves a drawing in its own workspace, also when the tab goes to another one', async () => {
    boards.two = JSON.stringify({ elements: [shape('z')] });
    const board = await start();
    board.draw('c');
    workspace('two');
    await vi.waitFor(() => { if (Board.last === board) throw new Error('not opened'); });
    await quiet();
    expect(Board.last.ids()).toEqual(['z']);
    expect(stored('two')).toEqual(['z']);
    expect(stored('one')).toEqual(['a', 'b', 'c']);
    expect(saves()).toBe(0);
    workspace('one');
    await vi.waitFor(() => { if (!Board.last.ids().includes('c')) throw new Error('not opened'); });
    await quiet();
    expect(stored('one')).toEqual(['a', 'b', 'c']);
  });

  it('says why it cannot be loaded, and shows no empty canvas', async () => {
    server.answers({ 'GET /whiteboards/first': new Refusal(500, 'The file cannot be read.') });
    shown.value = true;
    const before = Board.last;
    await show(Page, { pinia, at: '/whiteboard' });
    await quiet();
    expect(alerts()[0]).toContain('The drawing could not be loaded. The file cannot be read.');
    expect(Board.last).toBe(before);
    server.answers({ 'GET /whiteboards/first': () => new Response('') });
    await press('Retry');
    await vi.waitFor(() => { if (Board.last === before) throw new Error('not opened'); });
  });

  it('opens by itself when the server is back', async () => {
    server.answers({ 'GET /whiteboards/first': gone });
    shown.value = true;
    const before = Board.last;
    await show(Page, { pinia, at: '/whiteboard' });
    await connection('away');
    await quiet();
    expect(document.body.textContent).toContain('The drawing could not be loaded.');
    expect(alerts()).toEqual([]);
    server.answers({ 'GET /whiteboards/first': () => new Response('') });
    await connection('back');
    await vi.waitFor(() => { if (Board.last === before) throw new Error('not opened'); });
  });

  it('follows the theme of the console', async () => {
    document.documentElement.dataset.theme = 'dark';
    const board = await start();
    expect(board.props.theme).toBe('dark');
    document.documentElement.dataset.theme = 'light';
    await vi.waitFor(() => { if (board.props.theme !== 'light') throw new Error('dark'); });
  });

  it('is saved at once with the key for it', async () => {
    const board = await start();
    board.draw('c');
    await key(document.body, 's', { ctrlKey: true });
    await quiet();
    expect(stored()).toContain('c');
  });

  it('closes a dialog of Excalidraw with Escape, and leaves the key alone without one', async () => {
    await start();
    const press = () => { const e = new KeyboardEvent('keydown', { key: 'Escape', cancelable: true, bubbles: true }); document.dispatchEvent(e); return e.defaultPrevented; };
    expect(press()).toBe(false);
    document.body.insertAdjacentHTML('beforeend', '<div class="excalidraw-modal-container"><button class="Dialog__close"></button></div>');
    let closed = false;
    document.querySelector('.Dialog__close')!.addEventListener('click', () => { closed = true; });
    expect(press()).toBe(true);
    expect(closed).toBe(true);
  });
});

describe('two versions of a drawing', () => {
  const common = versionsOf([shape('a'), shape('b'), shape('c')]);
  const ids = (shapes: Shape[]) => shapes.map((s) => s.id);
  it('lose what either side has deleted, and keep what is new or was changed', () => {
    const left = ofBoth(common, [shape('a'), shape('b', 2), shape('mine')], [shape('c'), shape('theirs')]);
    expect(ids(left.mine)).toEqual(['b', 'mine']);
    expect(ids(left.theirs)).toEqual(['theirs']);
  });
  it('differ by a new, a changed and a deleted shape', () => {
    const all = [shape('a'), shape('b'), shape('c')];
    expect(hasOther(all, common)).toBe(false);
    expect(hasOther([...all, shape('d')], common)).toBe(true);
    expect(hasOther([shape('a'), shape('b'), shape('c', 2)], common)).toBe(true);
    expect(hasOther([shape('a'), shape('b'), { ...shape('c', 2), isDeleted: true }], common)).toBe(true);
  });
});
