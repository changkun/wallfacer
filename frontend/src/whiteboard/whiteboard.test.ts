import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { alerts, connection, gone, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import { useUiStore } from '../stores/ui';
import { hasOther, versionsOf, withoutDeleted, type Shape } from './merge';
import WhiteboardPage from './WhiteboardPage.vue';

// Stands in for Excalidraw, which needs a real browser: it holds shapes, counts
// their versions, and reconciles by the version as the real one does.
type Props = {
  initialData: { elements: Shape[]; appState?: object; libraryItems?: unknown }; theme: string;
  excalidrawAPI: (api: unknown) => void; onChange: () => void; onLibraryChange: (items: unknown) => void;
};
class Board {
  static last: Board;
  shapes: Shape[] = [];
  color = 'white';
  library: unknown;
  closed = false;
  props!: Props;
  constructor() { Board.last = this; }
  open(props: Props) {
    const first = !this.props;
    this.props = props;
    if (!first) return;
    props.excalidrawAPI({
      getSceneElementsIncludingDeleted: () => this.shapes,
      getSceneElements: () => this.shapes.filter((s) => !s.isDeleted),
      getAppState: () => ({ viewBackgroundColor: this.color }),
      getFiles: () => ({}),
      addFiles: () => {},
      updateLibrary: ({ libraryItems }: { libraryItems: unknown }) => { this.library = libraryItems; },
      updateScene: ({ elements, appState }: { elements: Shape[]; appState?: { viewBackgroundColor: string } }) => {
        this.shapes = elements;
        if (appState) this.color = appState.viewBackgroundColor;
        props.onChange();
      },
    });
    queueMicrotask(() => { this.shapes = props.initialData.elements; props.onChange(); });
  }
  draw(id: string) {
    const before = this.shapes.find((s) => s.id === id);
    this.shapes = [...this.shapes.filter((s) => s !== before), shape(id, (before?.version ?? 0) + 1)];
    this.props.onChange();
  }
  erase(id: string) {
    this.shapes = this.shapes.map((s) => (s.id === id ? { ...s, version: s.version + 1, isDeleted: true } : s));
    this.props.onChange();
  }
  ids() { return this.shapes.filter((s) => !s.isDeleted).map((s) => s.id).sort(); }
}
const shape = (id: string, version = 1): Shape => ({ id, version, versionNonce: version * 7 });

vi.mock('react', () => ({ createElement: (type: unknown, props: unknown) => ({ type, props }) }));
vi.mock('react-dom/client', () => ({
  createRoot: () => {
    const board = new Board();
    return { render: (el: { props: Props }) => board.open(el.props), unmount: () => { board.closed = true; } };
  },
}));
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', () => {
  const part = Object.assign(() => null, { DefaultItems: {}, Hints: {}, Center: { Heading: null } });
  return {
    Excalidraw: part, MainMenu: part, WelcomeScreen: part, CaptureUpdateAction: { NEVER: 0 },
    restoreElements: (shapes: Shape[]) => shapes,
    reconcileElements: (mine: Shape[], theirs: Shape[]) => {
      const all = new Map(theirs.map((s) => [s.id, s]));
      for (const s of mine) if (!all.has(s.id) || s.version > all.get(s.id)!.version) all.set(s.id, s);
      return [...all.values()];
    },
    serializeAsJSON: (elements: Shape[], state: { viewBackgroundColor: string }) => JSON.stringify({ elements, appState: state }),
  };
});

let pinia: ReturnType<typeof stores>;
let boards: Record<string, string>;
let open: string;
let refusal: Refusal | Error | null;
let server: ReturnType<typeof serve>;
const version = (text: string) => `"${text.length}:${text}"`;
const workspace = (id: string) => {
  open = id;
  openWorkspace(id, [`/w/${id}`]);
};
const stored = (id = open) => (JSON.parse(boards[id] || '{"elements":[]}') as { elements: Shape[] }).elements.map((s) => s.id).sort();
const elsewhere = (...shapes: Shape[]) => { boards[open] = JSON.stringify({ elements: shapes, appState: { viewBackgroundColor: 'white' } }); };

/** The drawing of a workspace, at the address where the server has it. */
const board = (at: string, id: () => string) => ({
  [`GET ${at}/whiteboard`]: () => new Response(boards[id()] ?? '', { headers: { ETag: version(boards[id()] ?? '') } }),
  [`PUT ${at}/whiteboard`]: (body: unknown) => {
    if (refusal instanceof Error) throw refusal;
    if (refusal) return refusal;
    const { headers } = server.calls.at(-1)!;
    if (headers['If-Match'] && headers['If-Match'] !== version(boards[id()] ?? '')) return new Refusal(409, 'It was changed.', 'whiteboard_changed');
    boards[id()] = JSON.stringify(body);
    return Response.json({ status: 'ok' }, { headers: { ETag: version(boards[id()]) } });
  },
});

beforeEach(() => {
  pinia = stores();
  localStorage.clear();
  boards = {};
  refusal = null;
  workspace('one');
  elsewhere(shape('a'), shape('b'));
  server = serve({ ...board('', () => open), ...board('/api/o/local/w/one', () => 'one'), ...board('/api/o/local/w/two', () => 'two') });
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'], shouldAdvanceTime: true, advanceTimeDelta: 1 });
});
const shown = ref(true);
afterEach(async () => {
  shown.value = false; // the last save goes to this test's server
  await quiet();
  vi.useRealTimers();
});

const Page = defineComponent(() => {
  const ui = useUiStore();
  return () => [ui.topbarActions ? h(ui.topbarActions) : null, shown.value ? h(WhiteboardPage) : null];
});
// The page loads the canvas in several steps, each a promise of its own.
const quiet = async () => { for (let i = 0; i < 6; i++) await settle(); };
async function start() {
  shown.value = true;
  await show(Page, { pinia });
  await vi.waitFor(() => { if (!document.querySelector('.whiteboard-status')) throw new Error('not ready'); });
  await quiet();
  return Board.last;
}
const wait = async (ms: number) => { vi.advanceTimersByTime(ms); await quiet(); };
const saves = () => server.sent('PUT /whiteboard').length;
const says = () => document.querySelector('.whiteboard-status')?.textContent;
const event = (name: string) => {
  const e = new Event(name, { cancelable: true });
  window.dispatchEvent(e);
  return e;
};

describe('the whiteboard', () => {
  it('shows the drawing of the workspace, and saves nothing until something is drawn', async () => {
    const board = await start();
    expect(board.ids()).toEqual(['a', 'b']);
    board.props.onChange(); // the view was moved
    await wait(20_000);
    expect(saves()).toBe(0);
    expect(says()).toBe('Saved');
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
    expect(says()).toBe('Saved');
  });

  it('saves during long work', async () => {
    const board = await start();
    for (let i = 0; i < 24; i++) { board.draw('c'); await wait(500); }
    expect(saves()).toBe(1);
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
    expect(alerts()[0]).toContain('The drawing was not saved. The disk is full. What you drew is kept in this browser.');
    expect(says()).toBe('Not saved');
    refusal = null;
    await wait(2000);
    expect(stored()).toContain('c');
    expect(alerts()).toEqual([]);
    expect(says()).toBe('Saved');
  });

  it('can be told to try again', async () => {
    const board = await start();
    refusal = new Refusal(413, 'It is too large.', 'too_large');
    board.draw('c');
    await wait(60_000);
    expect(saves()).toBe(1);
    refusal = null;
    await press('Try again');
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
    const answers = { 'GET /whiteboard': (): unknown => new Refusal(500, 'The file cannot be read.') };
    serve(answers);
    shown.value = true;
    const before = Board.last;
    await show(Page, { pinia });
    await quiet();
    expect(alerts()[0]).toContain('The whiteboard could not be loaded. The file cannot be read.');
    expect(Board.last).toBe(before);
    answers['GET /whiteboard'] = () => new Response('');
    await press('Try again');
    await vi.waitFor(() => { if (Board.last === before) throw new Error('not opened'); });
  });

  it('opens by itself when the server is back', async () => {
    const answers = { 'GET /whiteboard': (): unknown => gone() };
    serve(answers);
    shown.value = true;
    const before = Board.last;
    await show(Page, { pinia });
    await connection('away');
    await quiet();
    expect(document.body.textContent).toContain('The whiteboard could not be loaded.');
    expect(alerts()).toEqual([]);
    answers['GET /whiteboard'] = () => new Response('');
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

  it('keeps the library in the browser and takes it from another window', async () => {
    localStorage.setItem('wallfacer-whiteboard-library', '[{"id":"one"}]');
    const board = await start();
    expect(board.props.initialData.libraryItems).toEqual([{ id: 'one' }]);
    board.props.onLibraryChange([{ id: 'two' }]);
    expect(localStorage.getItem('wallfacer-whiteboard-library')).toBe('[{"id":"two"}]');
    window.dispatchEvent(new StorageEvent('storage', { key: 'wallfacer-whiteboard-library' }));
    expect(board.library).toEqual([{ id: 'two' }]);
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
    const left = withoutDeleted(common, [shape('a'), shape('b', 2), shape('mine')], [shape('c'), shape('theirs')]);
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
