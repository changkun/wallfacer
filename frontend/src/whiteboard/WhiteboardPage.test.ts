// The drawings of a workspace, the shapes to put into them, and what an agent gets.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, nextTick, ref } from 'vue';
import { Board, Drag, shape, Transfer, type Drawn } from '../../tests/excalidraw';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, WithHeaders, wordsOf } from '../../tests/page';
import { useChatWindowStore } from '../chat/chatWindow';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import WhiteboardPage from './WhiteboardPage.vue';

vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
vi.mock('react-dom/client', async () => (await import('../../tests/excalidraw')).reactDom);
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', async () => (await import('../../tests/excalidraw')).excalidraw);

interface Kept { id: string; name: string; changed?: string; text: string }
let pinia: ReturnType<typeof stores>;
let router: Awaited<ReturnType<typeof show>>['router'];
let kept: Kept[];
let server: ReturnType<typeof serve>;

/** A drawing, as the server holds it. */
const has = (id: string, name: string, ...elements: Drawn[]): Kept => ({ id, name, changed: '2026-01-05T09:00:00Z', text: elements.length ? JSON.stringify({ type: 'excalidraw', elements }) : '' });
const missing = new Refusal(404, 'This drawing is not there any more.', 'drawing_not_found');
/** What the lists and the answers say of a drawing: all but what is drawn. */
const named = ({ id, name, changed }: Kept) => ({ id, name, changed });
const asked = (url: URL) => kept.find((d) => d.id === url.pathname.split('/').at(-1));

beforeEach(() => {
  vi.stubGlobal('DataTransfer', Transfer);
  vi.stubGlobal('DragEvent', Drag);
  localStorage.clear();
  pinia = stores();
  openWorkspace('one', ['/w/one']);
  kept = [has('b', 'Sign-in', shape('box', 1, { type: 'rectangle', width: 100, height: 50 }), shape('word', 1, { type: 'text', text: 'Browser', containerId: 'box' })), has('a', 'Billing')];
  server = serve({
    'GET /whiteboards': () => ({ drawings: kept.map(named) }),
    'POST /whiteboards': ({ name }: { name: string }) => {
      const made = has(`new-${kept.length}`, name || 'Drawing 1');
      kept.unshift(made);
      return named(made);
    },
    'GET /whiteboards/{id}': (_: unknown, url: URL) => {
      const drawing = asked(url);
      return drawing ? new Response(drawing.text, { headers: { ETag: '"1"' } }) : missing;
    },
    'PUT /whiteboards/{id}': (body: unknown, url: URL) => {
      asked(url)!.text = JSON.stringify(body);
      return new WithHeaders({ status: 'ok' }, { ETag: '"2"' });
    },
    'PATCH /whiteboards/{id}': ({ name }: { name: string }, url: URL) => named(Object.assign(asked(url)!, { name })),
    'DELETE /whiteboards/{id}': (_: unknown, url: URL) => {
      kept = kept.filter((d) => d !== asked(url));
      if (!kept.length) kept = [has('first', 'Drawing 1')];
    },
    'POST /attachments': (file: File, url: URL) => {
      const name = url.searchParams.get('name')!;
      return { id: name, name, size: file.size, type: file.type };
    },
  });
});

const shown = ref(true);
afterEach(async () => {
  shown.value = false; // the last save goes to this test's server
  await quiet();
});

const quiet = async () => { for (let i = 0; i < 8; i++) await settle(); };
async function start(at = '/whiteboard') {
  shown.value = true;
  ({ router } = await show({ render: () => [shown.value ? h(WhiteboardPage) : null, h(ConfirmDialog), h(Toaster)] }, { pinia, at }));
  await quiet();
  await vi.waitFor(() => { if ((control('Shapes') as HTMLButtonElement).disabled) throw new Error('not ready'); });
  return Board.last;
}
const opened = () => router.currentRoute.value.query.drawing;
const items = () => [...document.querySelectorAll('[role^="menuitem"]')].map((el) => wordsOf(el));
const more = (name: string) => press(`More for “${name}”`);
/** Gives a file to the field behind a command, as the window of the system does. */
async function choose(accepts: string, text: string, name: string) {
  const input = document.querySelector<HTMLInputElement>(`input[type="file"][accept^="${accepts}"]`)!;
  Object.defineProperty(input, 'files', { value: [new File([text], name)], configurable: true });
  input.dispatchEvent(new Event('change'));
  await quiet();
}

describe('the drawings', () => {
  it('open with the one that was changed last, and are changed under the name', async () => {
    const board = await start();
    expect(opened()).toBe('b');
    expect(board.ids()).toEqual(['box', 'word']);

    await press('Sign-in');
    expect(items()).toEqual(['New drawing', 'Sign-in', 'Billing']);
    await press('Billing');
    await quiet();
    expect(opened()).toBe('a');
    expect(board.closed).toBe(true);
    expect(Board.last.ids()).toEqual([]);
  });

  it('begin with one that a link names', async () => {
    await start('/whiteboard?drawing=a');
    expect(control('Billing')).toBeTruthy();
  });

  it('can be added to, renamed and deleted', async () => {
    await start();
    await press('Sign-in');
    await press('New drawing');
    await quiet();
    expect(opened()).toBe('new-2');

    await more('Drawing 1');
    await press('Rename');
    const name = field('Name of the drawing');
    await fill(name, 'Search');
    await key(name, 'Enter');
    await quiet();
    expect(kept[0].name).toBe('Search');
    expect(control('Search')).toBeTruthy();

    await more('Search');
    await press('Delete');
    expect(kept).toHaveLength(3);
    await press('Delete the drawing');
    await quiet();
    expect(kept.map((d) => d.id)).toEqual(['b', 'a']);
    expect(opened()).toBe('b');
  });

  it('are saved again after the last one was deleted, which leaves an empty one', async () => {
    kept = [has('first', 'Drawing 1', shape('old'))];
    const board = await start();
    board.draw('unsaved');
    await more('Drawing 1');
    await press('Delete');
    await press('Delete the drawing');
    await quiet();
    expect(Board.last).not.toBe(board);
    expect(Board.last.ids()).toEqual([]);
    expect(server.sent('PUT /whiteboards/first')).toHaveLength(0);

    Board.last.draw('new');
    await key(document.body, 's', { ctrlKey: true });
    await quiet();
    expect(kept[0].text).toContain('"new"');
  });

  it('say when the one of a link is gone, and still lead to the others', async () => {
    ({ router } = await show(WhiteboardPage, { pinia, at: '/whiteboard?drawing=gone' }));
    await quiet();
    expect(alerts()).toEqual(['The drawing could not be loaded. This drawing is not there any more.Try again']);
    await press('Drawings');
    await press('Billing');
    await quiet();
    expect(opened()).toBe('a');
  });

  it('are those of the open workspace', async () => {
    await start('/whiteboard?drawing=a');
    kept = [has('first', 'Drawing 1')];
    openWorkspace('two', ['/w/two']);
    await quiet();
    expect(opened()).toBe('first');
  });

  it('are made of a file of Excalidraw, and go into one', async () => {
    await start();
    await choose('.excalidraw,', JSON.stringify({ type: 'excalidraw', elements: [shape('from-file')] }), 'Plan.excalidraw');
    expect(kept[0]).toMatchObject({ name: 'Plan' });
    expect(Board.last.ids()).toEqual(['from-file']);

    await choose('.excalidraw,', '{"type":"other"}', 'notes.json');
    expect(kept).toHaveLength(3);
    expect(document.body.textContent).toContain('“notes.json” is not a file of Excalidraw.');

    const link = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    let saved: Blob | undefined;
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: (blob: Blob) => { saved = blob; return 'blob:1'; }, revokeObjectURL: () => {} }));
    await more('Plan');
    await press(/^Download as a file/);
    expect((link.mock.contexts[0] as HTMLAnchorElement).download).toBe('Plan.excalidraw');
    expect(await saved!.text()).toContain('from-file');
    link.mockRestore();
  });
});

describe('the shapes', () => {
  const panel = () => document.querySelector<HTMLElement>('[aria-label="Shapes"][class]')!;
  const names = () => [...panel().querySelectorAll('li > button:first-child')].map((el) => wordsOf(el));
  const heads = () => [...panel().querySelectorAll('h2')].map((el) => wordsOf(el));
  async function openPanel() {
    const board = await start('/whiteboard?drawing=a');
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, width: 1000, height: 600 } as DOMRect);
    await press('Shapes');
    await quiet();
    return board;
  }

  it('are found by their name and by other words, and put where there is room', async () => {
    const board = await openPanel();
    expect(heads()).toEqual(['Systems', 'People and things', 'Steps', 'Screens']);
    await fill(field('Find a shape'), 'sql');
    expect(names()).toEqual(['Database']);
    await press('Database', panel());
    await press('Database', panel());
    expect(board.shapes.length).toBeGreaterThan(1);
    const [first, second] = board.drops;
    expect(first).toEqual({ x: 500, y: 300 });
    expect(second.x).toBeGreaterThan(first.x);
    expect(second.y).toBe(first.y);

    await fill(field('Find a shape'), 'zebra');
    expect(panel().textContent).toContain('No shape is called “zebra”.');
  });

  it('leave the page after one was put, where they cover the drawing', async () => {
    vi.stubGlobal('matchMedia', (query: string) => ({ matches: query === '(max-width: 720px)', addEventListener: () => {}, removeEventListener: () => {} }));
    const board = await openPanel();
    const search = field('Find a shape');
    await fill(search, 'server');
    await key(search, 'Enter');
    await quiet();
    expect(board.drops).toHaveLength(1);
    expect(panel()).toBeNull();
  });

  it('can be drawn to their place', async () => {
    await openPanel();
    const dataTransfer = new Transfer();
    control('Server', panel()).dispatchEvent(new Drag('dragstart', { bubbles: true, dataTransfer }));
    expect(JSON.parse(dataTransfer.getData('library')).libraryItems[0].elements.length).toBeGreaterThan(1);
  });

  it('are kept from the drawing, in this browser, and removed again', async () => {
    const board = await openPanel();
    await press('Your own shapes');
    await press(/^Keep what is selected/);
    expect(heads()).not.toContain('Your own'); // nothing is selected
    await key(document.body, 'Escape');

    board.draw('logo', { type: 'text', text: 'Our logo' });
    board.select('logo');
    await nextTick();
    await press('Your own shapes');
    await press(/^Keep what is selected/);
    await quiet();
    expect(heads()[0]).toBe('Your own');
    expect(names()[0]).toBe('Our logo');
    expect(localStorage.getItem('wallfacer-whiteboard-library')).toContain('Our logo');

    await press('Remove “Our logo”');
    await quiet();
    expect(heads()).not.toContain('Your own');
    expect(localStorage.getItem('wallfacer-whiteboard-library')).toBe('[]');
  });

  it('come from a library of Excalidraw', async () => {
    await openPanel();
    await choose('.excalidrawlib', JSON.stringify({ libraryItems: [{ id: 'x', name: 'Lambda', elements: [shape('l')] }] }), 'aws.excalidrawlib');
    expect(names()[0]).toBe('Lambda');
    await choose('.excalidrawlib', 'no', 'wrong.txt');
    expect(document.body.textContent).toContain('“wrong.txt” is not a library of Excalidraw.');
    expect(names()[0]).toBe('Lambda');
  });

  it('are there again when the page is opened again', async () => {
    await openPanel();
    document.body.replaceChildren();
    await start('/whiteboard?drawing=a');
    await quiet();
    expect(names()).toContain('Database');
    await press('Close the shapes');
    expect(panel()).toBeNull();
  });
});

describe('an agent', () => {
  const sent = async () => Promise.all((server.sent('POST /attachments') as File[]).map(async (f) => [f.name, await f.text()]));

  it('gets the drawing as a picture and in words, with a message that the person sends', async () => {
    await start();
    await press('Ask an agent');
    expect(items()[0]).toBe('Write a spec About the whole drawing');
    await press(/^Write a spec/);
    await quiet();
    const chat = useChatWindowStore();
    expect(chat.open).toBe(true);
    expect(chat.begun).toMatchObject({ text: 'Write a spec for what is in the drawing “Sign-in”. ', files: [{ name: 'Sign-in.png' }, { name: 'Sign-in.md' }] });
    const [picture, words] = await sent();
    expect(picture).toEqual(['Sign-in.png', 'box,word']);
    expect(words[1]).toContain('Browser');
  });

  it('gets only what is selected, with the words in it', async () => {
    const board = await start();
    board.draw('other', { type: 'text', text: 'Not this' });
    board.select('box');
    await nextTick();
    await press('Ask an agent');
    expect(items()[0]).toBe('Write a spec About what is selected');
    await press(/^Propose tasks/);
    await quiet();
    const [picture, words] = await sent();
    expect(picture[1]).toBe('box,word');
    expect(words[1]).not.toContain('Not this');
  });

  it('is not asked about an empty drawing', async () => {
    await start('/whiteboard?drawing=a');
    await press('Ask an agent');
    expect(items()[0]).toBe('Write a spec Draw something first');
    await press(/^Write a spec/);
    await quiet();
    expect(server.sent('POST /attachments')).toHaveLength(0);
  });

  it('is not asked when the picture could not be kept, and the person is told', async () => {
    server.answers({ 'POST /attachments': new Refusal(500, 'The disk is full.') });
    await start();
    await press('Ask an agent');
    await press(/^Write a spec/);
    await quiet();
    expect(useChatWindowStore().begun).toBeNull();
    expect(document.body.textContent).toContain('The disk is full.');
  });
});
