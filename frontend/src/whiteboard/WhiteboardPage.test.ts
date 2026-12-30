// The drawings of a workspace, the shapes to put into them, and what an agent gets.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, nextTick, ref } from 'vue';
import { attach, serveChats } from '../../tests/chat';
import { Board, Drag, shape, Transfer, type Drawn } from '../../tests/excalidraw';
import { settingsWith } from '../../tests/models';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, windowIs, WithHeaders, wordsOf } from '../../tests/page';
import ChatWindow from '../chat/ChatWindow.vue';
import { useChatWindowStore } from '../chat/chatWindow';
import Topbar from '../shell/Topbar.vue';
import { useConfigStore } from '../stores/config';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import WhiteboardPage from './WhiteboardPage.vue';

vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
vi.mock('react-dom/client', async () => (await import('../../tests/excalidraw')).reactDom);
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', async () => (await import('../../tests/excalidraw')).excalidraw);

interface Kept { id: string; name: string; changed?: string; beside?: string; text: string }
let pinia: ReturnType<typeof stores>;
let router: Awaited<ReturnType<typeof show>>['router'];
let kept: Kept[];
let server: Pick<ReturnType<typeof serve>, 'sent' | 'answers' | 'calls'>;

/** A drawing, as the server holds it. */
const has = (id: string, name: string, ...elements: Drawn[]): Kept => ({ id, name, changed: '2026-01-05T09:00:00Z', text: elements.length ? JSON.stringify({ type: 'excalidraw', elements }) : '' });
const missing = new Refusal(404, 'This drawing is not there any more.', 'drawing_not_found');
/** What the lists and the answers say of a drawing: all but what is drawn. */
const named = ({ id, name, changed, beside }: Kept) => ({ id, name, changed, beside });
const asked = (url: URL) => kept.find((d) => d.id === url.pathname.split('/').at(-1));

const answers = {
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
};

beforeEach(() => {
  vi.stubGlobal('DataTransfer', Transfer);
  vi.stubGlobal('DragEvent', Drag);
  localStorage.clear();
  pinia = stores();
  openWorkspace('one', ['/w/one']);
  kept = [has('b', 'Sign-in', shape('box', 1, { type: 'rectangle', width: 100, height: 50 }), shape('word', 1, { type: 'text', text: 'Browser', containerId: 'box' })), has('a', 'Billing')];
  server = serve(answers);
});

const shown = ref(true);
afterEach(async () => {
  shown.value = false; // the last save goes to this test's server
  await quiet();
});

const Page = withFoot(WhiteboardPage);
const quiet = async () => { for (let i = 0; i < 8; i++) await settle(); };
async function start(at = '/whiteboard') {
  shown.value = true;
  ({ router } = await show({ render: () => [h(Topbar), shown.value ? h(Page) : null, useChatWindowStore().open ? h(ChatWindow) : null, h(ConfirmDialog), h(Toaster)] }, { pinia, at }));
  await quiet();
  await vi.waitFor(() => { if (!Board.last || document.querySelector('.whiteboard__loading')) throw new Error('not ready'); });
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
    expect(items()).toEqual(['New', 'Sign-in', 'Billing']);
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
    await press('New');
    await quiet();
    expect(opened()).toBe('new-2');

    await more('Drawing 1');
    await press('Rename');
    const name = field('Drawing name');
    await fill(name, 'Search');
    await key(name, 'Enter');
    await quiet();
    expect(kept[0].name).toBe('Search');
    expect(control('Search')).toBeTruthy();

    await more('Search');
    await press('Delete');
    expect(kept).toHaveLength(3);
    await press('Delete');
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
    await press('Delete');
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
    expect(alerts()).toEqual(['The drawing could not be loaded. This drawing is not there any more.Retry']);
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
    expect(document.body.textContent).toContain('“notes.json” is not an Excalidraw file.');

    const link = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    let saved: Blob | undefined;
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: (blob: Blob) => { saved = blob; return 'blob:1'; }, revokeObjectURL: () => {} }));
    await more('Plan');
    await press(/^Download/);
    expect((link.mock.contexts[0] as HTMLAnchorElement).download).toBe('Plan.excalidraw');
    expect(await saved!.text()).toContain('from-file');
    link.mockRestore();
  });
});

describe('the shapes', () => {
  const panel = () => document.querySelector<HTMLElement>('[aria-label="Shapes"][class]')!;
  const names = () => [...panel().querySelectorAll('li > button:first-child')].map((el) => wordsOf(el));
  const heads = () => [...panel().querySelectorAll('h2')].map((el) => wordsOf(el));
  const openShapes = async () => { await more('Billing'); await press('Shapes', document.querySelector('[role="menu"]')!); await quiet(); };
  async function openPanel() {
    const board = await start('/whiteboard?drawing=a');
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, width: 1000, height: 600 } as DOMRect);
    await openShapes();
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
    expect(panel().textContent).toContain('No shapes match “zebra”.');
  });

  it('leave the page after one was put, where they cover the drawing', async () => {
    windowIs(700);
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
    await press('Custom shapes');
    await press(/^Save selection/);
    expect(heads()).not.toContain('Custom'); // nothing is selected
    await key(document.body, 'Escape');

    board.draw('logo', { type: 'text', text: 'Our logo' });
    board.select('logo');
    await nextTick();
    await press('Custom shapes');
    await press(/^Save selection/);
    await quiet();
    expect(heads()[0]).toBe('Custom');
    expect(names()[0]).toBe('Our logo');
    expect(localStorage.getItem('wallfacer-whiteboard-library')).toContain('Our logo');

    await press('Remove “Our logo”');
    await quiet();
    expect(heads()).not.toContain('Custom');
    expect(localStorage.getItem('wallfacer-whiteboard-library')).toBe('[]');
  });

  it('come from a library of Excalidraw', async () => {
    await openPanel();
    await choose('.excalidrawlib', JSON.stringify({ libraryItems: [{ id: 'x', name: 'Lambda', elements: [shape('l')] }] }), 'aws.excalidrawlib');
    expect(names()[0]).toBe('Lambda');
    await choose('.excalidrawlib', 'no', 'wrong.txt');
    expect(document.body.textContent).toContain('“wrong.txt” is not an Excalidraw library.');
    expect(names()[0]).toBe('Lambda');
  });

  it('are there again when the page is opened again', async () => {
    await openPanel();
    document.body.replaceChildren();
    await start('/whiteboard?drawing=a');
    await quiet();
    expect(names()).toContain('Database');
    await press('Close shapes');
    expect(panel()).toBeNull();
  });
});

describe('the menu', () => {
  const menu = () => document.querySelector('[role="menu"]')!;
  const inMenu = async (what: string) => { await more('Sign-in'); await press(what, menu()); };

  it('has what the menu of Excalidraw has', async () => {
    const board = await start();
    await inMenu('Find');
    await inMenu('Save picture');
    await inMenu('Shortcuts');
    expect(board.opened).toEqual(['search', 'imageExport', 'help']);
    await inMenu('Background');
    expect((field('White') as HTMLInputElement).checked).toBe(false); // the board of the test has a color of its own
    field('Yellow').dispatchEvent(new Event('change'));
    await settle();
    expect([board.color, (field('Yellow') as HTMLInputElement).checked]).toEqual(['#fffce8', true]);
  });

  it('clears the drawing when the person is sure, and that can be undone', async () => {
    const board = await start();
    await inMenu('Clear');
    expect(board.ids()).toEqual(['box', 'word']);
    await press('Clear', document.querySelector('[role="alertdialog"]')!);
    expect([board.ids(), board.undoable]).toEqual([[], true]);
  });
});

describe('a phone', () => {
  let chat: ReturnType<typeof serveChats>;
  beforeEach(() => {
    windowIs(390);
    chat = serveChats([], answers);
    server = chat;
    useConfigStore().server = settingsWith();
  });
  const menu = () => document.querySelector('[role="menu"]')!;

  it('shows the whole drawing, and has its tools after Edit', async () => {
    const board = await start();
    expect(board.props.viewModeEnabled).toBe(true);
    expect(board.fits).toBeGreaterThan(0);
    await press('Edit');
    expect(board.props.viewModeEnabled).toBe(false);
    expect(fieldAtFoot()).toBeNull(); // the tools are there
    const before = board.fits;
    await press('Done');
    expect([board.props.viewModeEnabled, board.fits > before]).toEqual([true, true]);
  });

  it('gets the tools with the shapes', async () => {
    const board = await start();
    await press('More actions');
    await press('Shapes', menu());
    expect(document.querySelector('[aria-label="Shapes"]')).not.toBeNull();
    expect(board.props.viewModeEnabled).toBe(false);
  });

  it('has an agent change the drawing, and shows what it drew', async () => {
    const board = await start();
    await fill(fieldAtFoot()!, 'Put a queue between them');
    await press('Send', atFoot()[0]);
    await quiet();
    expect(chat.posted()).toMatchObject([{ message: 'Change the drawing “Sign-in”: Put a queue between them', files: ['Sign-in.png', 'Sign-in.md'] }]);
    kept[0].text = JSON.stringify({ type: 'excalidraw', elements: [shape('box', 0, { type: 'rectangle', width: 300 }), shape('queue')] });
    server.answers({ 'GET /whiteboards/{id}': () => new Response(kept[0].text, { headers: { ETag: '"2"' } }) });
    const before = board.fits;
    await chat.finish();
    await quiet();
    expect(board.ids()).toEqual(['box', 'queue']);
    expect(board.shapes.find((s) => s.id === 'box')!.width).toBe(300); // though the agent has counted its version anew
    expect([board.undoable, board.fits > before]).toEqual([true, true]);
    expect(server.sent('PUT /whiteboards/b')).toEqual([]);
  });

  it('puts the drawing back when its file was damaged', async () => {
    const board = await start();
    await fill(fieldAtFoot()!, 'Put a queue between them');
    await press('Send', atFoot()[0]);
    await quiet();
    server.answers({ 'GET /whiteboards/{id}': () => new Response('{"elements": [', { headers: { ETag: '"2"' } }) });
    await chat.finish();
    await quiet();
    expect(board.ids()).toEqual(['box', 'word']);
    await vi.waitFor(() => { expect(server.sent('PUT /whiteboards/b')).toMatchObject([{ elements: [{ id: 'box' }, { id: 'word' }] }]); }, 3000);
  });

  describe('while a person draws in the same drawing', () => {
    const notice = 'Your changes to “Sign-in” are in “Sign-in 2”.';
    const theirs = JSON.stringify({ type: 'excalidraw', elements: [shape('box', 2, { width: 300 }), shape('queue')] });
    /** The agent has written the drawing, and the person drawn since it began. */
    async function both() {
      const board = await start();
      await fill(fieldAtFoot()!, 'Put a queue between them');
      await press('Send', atFoot()[0]);
      await quiet();
      server.answers({ 'GET /whiteboards/{id}': () => new Response(theirs, { headers: { ETag: '"2"' } }) });
      return board;
    }

    it('has the drawing of the agent, and beside it that of the person', async () => {
      const board = await both();
      board.draw('mine');
      server.answers({ 'POST /whiteboards/{id}/beside': () => {
        kept.push({ ...has('c', 'Sign-in 2'), beside: 'b' });
        return named(kept.at(-1)!);
      } });
      await chat.finish();
      await quiet();
      expect(server.sent('POST /whiteboards/b/beside')).toMatchObject([{ elements: [{ id: 'box', width: 100 }, { id: 'word' }, { id: 'mine' }] }]);
      expect(board.ids()).toEqual(['box', 'queue']);
      expect(server.sent('PUT /whiteboards/b')).toEqual([]);
      expect(server.calls.find((c) => c.call.endsWith('/beside'))!.headers['If-Match']).toBe('"1"');
      expect(document.body.textContent!.split(notice).length).toBe(2);
      await press('Open');
      expect(opened()).toBe('c');
    });

    it('names the other drawing once when the server has kept a part of it before', async () => {
      const board = await both();
      board.draw('mine');
      useChatWindowStore().open = false;
      const second = { ...has('c', 'Sign-in 2'), beside: 'b' };
      kept.push(second);
      server.answers({ 'POST /whiteboards/{id}/beside': () => named(second) });
      await chat.finish();
      await quiet();
      expect(server.sent('POST /whiteboards/b/beside')).toHaveLength(1);
      expect(document.body.textContent!.split(notice).length).toBe(2);
    });

    it('says where the server has put that of the person, unless the chat is there to say it', async () => {
      await both();
      for (const [open, id] of [[true, 'c'], [false, 'd']] as const) {
        useChatWindowStore().open = open;
        kept.push({ ...has(id, `Sign-in ${id}`), beside: 'b' });
        if (id === 'd') {
          await fill(fieldAtFoot()!, 'And one more');
          await press('Send', atFoot()[0]);
          await quiet();
          useChatWindowStore().open = open;
        }
        await chat.finish();
        await quiet();
        expect(document.body.textContent!.includes(`Your changes to “Sign-in” are in “Sign-in ${id}”.`)).toBe(!open);
      }
    });
  });

  it('has an agent begin an empty one', async () => {
    await start('/whiteboard?drawing=a');
    expect(document.body.textContent).toContain('Nothing drawn yet.');
    expect(fieldAtFoot()!.getAttribute('aria-label')).toBe('Describe a drawing');
    expect((control('Spec', atFoot()[0]) as HTMLButtonElement).disabled).toBe(true);
    await fill(fieldAtFoot()!, 'The parts of a shop');
    await press('Send', atFoot()[0]);
    await quiet();
    expect(chat.posted()).toMatchObject([{ message: 'Draw this in the drawing “Billing”: The parts of a shop' }]);
  });

  it('has a spec and tasks beside the line to an agent', async () => {
    await start();
    await press('Tasks', atFoot()[0]);
    await quiet();
    expect(useChatWindowStore().open).toBe(true);
    expect(textIn(field('Message'))).toBe('Propose tasks to build what is in the drawing “Sign-in”. ');
  });
});

describe('an agent', () => {
  let chat: ReturnType<typeof serveChats>;
  beforeEach(() => {
    chat = serveChats([], answers);
    server = chat;
    useConfigStore().server = settingsWith();
  });
  const sent = async () => Promise.all((server.sent('POST /attachments') as File[]).map(async (f) => [f.name, await f.text()]));
  const attached = () => document.querySelector('[aria-label="Attached"]');
  const more = () => press(/^More for “/, document.querySelector('header')!);
  async function send() {
    await press('Send');
    await quiet();
  }

  it('gets the drawing with the message that the person writes, when the chat is opened over it', async () => {
    await start();
    await press('Chat');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in');
    expect(server.sent('POST /attachments')).toHaveLength(0);
    await fill(field('Message'), 'What is missing?');
    await send();
    const [picture, words] = await sent();
    expect(picture).toEqual(['Sign-in.png', 'box,word']);
    expect([words[0], words[1]]).toEqual(['Sign-in.md', expect.stringContaining('Browser')]);
    expect(chat.posted()).toMatchObject([{ message: 'What is missing?', files: ['Sign-in.png', 'Sign-in.md'] }]);
    // The next message goes without it, unless the person says so.
    expect(attached()).toBeNull();
    await attach('This drawing');
    expect(attached()).not.toBeNull();
  });

  it('gets the drawing also when the chat was opened before it was there', async () => {
    let arrive = () => {};
    const there = new Promise<void>((r) => { arrive = r; });
    chat.answers({ 'GET /whiteboards/{id}': async (_: unknown, url: URL) => { await there; return answers['GET /whiteboards/{id}'](_, url); } });
    const opening = start();
    await vi.waitFor(() => control('Chat'));
    await quiet();
    await press('Chat');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in');
    await fill(field('Message'), 'What is missing?');
    await press('Send');
    arrive();
    await opening;
    await quiet();
    expect(chat.posted()).toMatchObject([{ message: 'What is missing?', files: ['Sign-in.png', 'Sign-in.md'] }]);
  });

  it('is asked a plain question once the drawing is removed', async () => {
    await start();
    await press('Chat');
    await press('Remove Sign-in');
    await fill(field('Message'), 'What is a rebase?');
    await send();
    expect(server.sent('POST /attachments')).toHaveLength(0);
    expect(chat.posted()[0].files ?? []).toEqual([]);
  });

  it('writes a spec of it, with a message that the person sends', async () => {
    await start();
    await press('Spec');
    await quiet();
    expect(useChatWindowStore().open).toBe(true);
    expect(textIn(field('Message'))).toBe('Write a spec for what is in the drawing “Sign-in”. ');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in');
    expect(chat.posted()).toEqual([]);
  });

  it('gets the whole drawing though a shape is selected, as one is after it was drawn', async () => {
    const board = await start();
    board.draw('other', { type: 'text', text: 'This too' });
    board.select('box');
    await nextTick();
    await press('Tasks');
    await quiet();
    expect(textIn(field('Message'))).toBe('Propose tasks to build what is in the drawing “Sign-in”. ');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in');
    await send();
    const [picture, words] = await sent();
    expect(picture[1]).toBe('box,word,other');
    expect(words[1]).toContain('This too');
  });

  it('gets only the selected shapes when the person asks for that, with the words in them', async () => {
    const board = await start();
    board.draw('other', { type: 'text', text: 'Not this' });
    await more();
    expect(items().filter((i) => i.includes('selection'))).toEqual([]);
    await more();
    board.select('box');
    await nextTick();
    await more();
    await press('Tasks from selection');
    await quiet();
    expect(textIn(field('Message'))).toBe('Propose tasks to build the selected shapes of the drawing “Sign-in”. ');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in 1 shape of it');
    board.select('other'); // what was asked about stays
    await nextTick();
    await send();
    const [picture, words] = await sent();
    expect(picture[1]).toBe('box,word');
    expect(words[1]).toContain('# Selected shapes of Sign-in');
    expect(words[1]).not.toContain('Not this');
    await attach('This drawing');
    expect(wordsOf(attached()!)).toBe('Drawing: Sign-in');
  });

  it('is not asked about selected shapes that are gone', async () => {
    const board = await start();
    board.draw('other', { type: 'text', text: 'Not this' });
    board.select('box');
    await nextTick();
    await more();
    await press('Spec from selection');
    for (const id of ['box', 'word']) board.erase(id);
    await send();
    expect(alerts()).toEqual(['The message was not sent. The selected shapes were deleted.']);
    expect(chat.posted()).toEqual([]);
  });

  it('is not asked about an empty drawing', async () => {
    await start('/whiteboard?drawing=a');
    expect((control('Spec') as HTMLButtonElement).disabled).toBe(true);
    await press('Chat');
    expect(attached()).toBeNull();
    await press('Insert');
    expect(control('Files…')).toBeTruthy();
    expect(() => control('This drawing')).toThrow();
  });

  it('is not asked when the picture could not be kept, and the message is there again', async () => {
    server.answers({ 'POST /attachments': new Refusal(500, 'The disk is full.') });
    await start();
    await press('Chat');
    await fill(field('Message'), 'What is missing?');
    await send();
    expect(alerts()).toEqual(['The message was not sent. The disk is full.']);
    expect(chat.posted()).toEqual([]);
    expect(textIn(field('Message'))).toBe('What is missing?');
    expect(attached()).not.toBeNull();
  });

  it('has the drawing with a message that was begun, also when the page shows something else', async () => {
    await start();
    await press('Chat');
    await fill(field('Message'), 'What is missing?');
    shown.value = false;
    await quiet();
    expect((await sent())[0]).toEqual(['Sign-in.png', 'box,word']);
    expect(attached()).toBeNull();
    await send();
    expect(chat.posted()).toMatchObject([{ message: 'What is missing?', files: ['Sign-in.png', 'Sign-in.md'] }]);
  });
});
