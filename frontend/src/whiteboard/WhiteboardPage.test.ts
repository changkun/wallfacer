// The drawings of a workspace.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, ref } from 'vue';
import { Board, shape, type Drawn } from '../../tests/excalidraw';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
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
let answers: Parameters<typeof serve>[0];
let server: ReturnType<typeof serve>;

/** A drawing, as the server holds it. */
const has = (id: string, name: string, ...elements: Drawn[]): Kept => ({ id, name, changed: '2026-01-05T09:00:00Z', text: elements.length ? JSON.stringify({ type: 'excalidraw', elements }) : '' });
function addresses(id: string) {
  const find = () => kept.find((d) => d.id === id);
  const missing = new Refusal(404, 'This drawing is not there any more.', 'drawing_not_found');
  answers[`GET /whiteboards/${id}`] = () => (find() ? new Response(find()!.text, { headers: { ETag: '"1"' } }) : missing);
  answers[`PUT /whiteboards/${id}`] = (body: unknown) => {
    find()!.text = JSON.stringify(body);
    return Response.json({ status: 'ok' }, { headers: { ETag: '"2"' } });
  };
  answers[`PATCH /whiteboards/${id}`] = ({ name }: { name: string }) => Object.assign(find()!, { name });
  answers[`DELETE /whiteboards/${id}`] = () => {
    kept = kept.filter((d) => d.id !== id);
    if (!kept.length) kept = [has('first', 'Drawing 1')];
    return { status: 'ok' };
  };
}

beforeEach(() => {
  localStorage.clear();
  pinia = stores();
  openWorkspace('one', ['/w/one']);
  kept = [has('b', 'Sign-in', shape('box', 1, { type: 'rectangle', width: 100, height: 50 }), shape('word', 1, { type: 'text', text: 'Browser', containerId: 'box' })), has('a', 'Billing')];
  answers = {
    'GET /whiteboards': () => ({ drawings: kept }),
    'POST /whiteboards': ({ name }: { name: string }) => {
      const made = has(`new-${kept.length}`, name || 'Drawing 1');
      kept.unshift(made);
      return made;
    },
  };
  for (const id of ['a', 'b', 'first', 'gone', 'new-2']) addresses(id);
  server = serve(answers);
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
  await vi.waitFor(() => { if ((control(/^More for/) as HTMLButtonElement).disabled) throw new Error('not ready'); });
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
