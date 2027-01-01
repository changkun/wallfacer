import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { defineComponent, effectScope, ref } from 'vue';
import { aWorkspace, control, FakeStream, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { useInboxStore } from '../inbox/inbox';
import { askToNotify, readPermission } from '../lib/notifications';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import Toaster from '../ui/Toaster.vue';
import { useOtherTabs } from './otherTabs';
import { useNotices } from './useNotices';

const Page = defineComponent({ components: { Toaster }, setup() { useNotices(); }, template: '<Toaster />' });
interface Shown { title: string; options: NotificationOptions; onclick?: () => void; closed: boolean }
const shown: Shown[] = [];

/** A browser in which the person has given this answer, or gives it when they are asked. */
async function browser(permission: NotificationPermission, asked = permission) {
  const requestPermission = vi.fn(async () => (Notice.permission = asked));
  class Notice implements Shown {
    static permission = permission;
    static requestPermission = requestPermission;
    onclick?: () => void;
    closed = false;
    constructor(public title: string, public options: NotificationOptions) { shown.push(this); }
    close() { this.closed = true; }
  }
  vi.stubGlobal('Notification', Notice);
  if (permission === 'default') readPermission();
  else await askToNotify();
  return requestPermission;
}

/** What tabs of one browser have in common. */
function shareTheBrowser() {
  const held = new Set<string>();
  Object.defineProperty(navigator, 'locks', { configurable: true, value: {
    request: async (name: string, work: () => Promise<void>) => { held.add(name); await work(); held.delete(name); },
    query: async () => ({ held: [...held].map((name) => ({ name })) }),
  } });
  const channels = new Set<{ onmessage?: (e: { data: unknown }) => void }>();
  vi.stubGlobal('BroadcastChannel', class {
    onmessage?: (e: { data: unknown }) => void;
    constructor() { channels.add(this); }
    postMessage(data: unknown) { for (const other of channels) if (other !== this) other.onmessage?.({ data }); }
    close() { channels.delete(this); }
  });
}

/** Another tab, at which the person looks from now on. */
function anotherTab() {
  const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  const seenHere: string[][] = [];
  const scope = effectScope();
  const tab = scope.run(() => useOtherTabs({ onLook: () => {}, onSeen: (ids) => seenHere.push(ids) }))!;
  focus.mockReturnValue(false);
  return { ...tab, seenHere, close: () => { scope.stop(); } };
}

const said = () => wordsOf(document.querySelector('.toaster')!);

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); shown.length = 0; serve({}); });
afterEach(async () => {
  vi.restoreAllMocks();
  await browser('denied');
  Reflect.deleteProperty(navigator, 'locks');
});

const NOTICE = { id: 'n1', title: 'Review', text: 'In 10 minutes, 10:00', path: '/schedule?event=e1', at: '2027-01-04T09:50:00Z' };
async function say(notice: object) {
  FakeStream.of('/api/notices/stream').send('notice', notice);
  await settle();
}

test('what the person should know is in the page and leads to what it is about', async () => {
  const { router } = await show(Page, { pinia });
  await say(NOTICE);
  expect(said()).toMatch(/^Review ?In 10 minutes, 10:00 ?Open$/);
  await press('Open');
  expect(router.currentRoute.value.fullPath).toBe('/schedule?event=e1');
  expect(shown).toEqual([]);
});

test('a call is joined from it', async () => {
  const opened = vi.spyOn(window, 'open').mockReturnValue(null);
  await show(Page, { pinia });
  await say({ ...NOTICE, call: 'https://meet.example/x' });
  await press('Join');
  expect(opened).toHaveBeenCalledWith('https://meet.example/x', '_blank', 'noopener');
  opened.mockRestore();
});

test('the browser shows it while the person looks at something else, and the server knows that it can', async () => {
  await show(Page, { pinia });
  expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/notices/stream?shows=false']);
  await browser('granted');
  await settle();
  expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/notices/stream?shows=true']);
  const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  await say(NOTICE);
  expect(shown.map((n) => [n.title, n.options])).toEqual([['Review', { body: 'In 10 minutes, 10:00', tag: 'n1', icon: '/static/app-icon.png' }]]);
  focus.mockReturnValue(true);
  await say({ ...NOTICE, id: 'n2' });
  expect(shown).toHaveLength(1);
  expect(control('Open')).toBeTruthy();
  focus.mockRestore();
});

const FAILED = { ...NOTICE, title: 'add a parser', text: 'The task failed · parser', path: '/board?task=t1', workspace: 'w2' };

test('work of another workspace is opened there', async () => {
  const server = serve({ 'POST /api/workspaces/w2/open': new Refusal(500, 'The folder is gone.') });
  useOpenWorkspaceStore().state = aWorkspace('w1', ['/src/site']);
  const { router } = await show(Page, { pinia, at: '/board' });
  await say(FAILED);
  await press('Open');
  expect(document.body.textContent).toContain('The page was not opened. The folder is gone.');
  expect(router.currentRoute.value.fullPath).toBe('/board');

  server.answers({ 'POST /api/workspaces/w2/open': aWorkspace('w2', ['/src/parser']) });
  await say({ ...FAILED, id: 'n2' });
  await press('Open');
  expect(useOpenWorkspaceStore().id).toBe('w2');
  expect(router.currentRoute.value.fullPath).toBe('/board?task=t1');
  expect(server.sent('POST /api/workspaces/w2/open')).toHaveLength(2);
});

test('nobody is told what happens on the page that they look at', async () => {
  const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  useOpenWorkspaceStore().state = aWorkspace('w2', ['/src/parser']);
  const { router } = await show(Page, { pinia, at: '/board' });
  await say(FAILED);
  expect(document.body.textContent).not.toContain('add a parser');
  focus.mockReturnValue(false);
  await say(FAILED);
  expect(document.body.textContent).toContain('add a parser');
  await press('Dismiss');
  focus.mockReturnValue(true);
  await router.push('/plan');
  await say(FAILED);
  expect(document.body.textContent).toContain('add a parser');
  focus.mockRestore();
});

test('the server hears that somebody is there when they use the page, and not from an open page alone', async () => {
  const clock = vi.spyOn(performance, 'now').mockReturnValue(0);
  const passes = (ms: number) => clock.mockReturnValue(performance.now() + ms);
  const server = serve({ 'POST /api/notices/used': new Refusal(503, 'The server is stopping.') });
  const said = () => server.sent('POST /api/notices/used').length;
  const use = async (kind: string) => { document.body.dispatchEvent(new Event(kind, { bubbles: true })); await settle(); };
  const open = ref(true);
  await show(defineComponent({ components: { Page }, setup: () => ({ open }), template: '<Page v-if="open" />' }), { pinia });
  passes(10 * 60_000);
  await say(NOTICE);
  expect(said()).toBe(0);

  await use('pointermove');
  expect(said()).toBe(1);
  // It did not arrive, so the next one says it again.
  server.answers({ 'POST /api/notices/used': null });
  await use('input');
  expect(said()).toBe(2);
  await use('wheel');
  expect(said()).toBe(2);
  passes(60_000);
  await use('wheel');
  expect(said()).toBe(3);
  // What comes while they are there is seen with the next use.
  await say({ ...NOTICE, id: 'n2' });
  expect(said()).toBe(3);
  await use('pointerdown');
  expect(said()).toBe(4);

  open.value = false;
  await settle();
  passes(60_000);
  await use('pointerdown');
  expect(said()).toBe(4);
  clock.mockRestore();
});

test('a press on the notification opens what it is about, and nothing is left of it', async () => {
  vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  const focus = vi.spyOn(window, 'focus').mockReturnValue();
  await browser('granted');
  const { router } = await show(Page, { pinia });
  await say(NOTICE);
  shown[0].onclick!();
  await settle();
  expect(focus).toHaveBeenCalledOnce();
  expect(router.currentRoute.value.fullPath).toBe('/schedule?event=e1');
  expect(shown[0].closed).toBe(true);
  expect(said()).toBe('');
});

test('the task that is open says by itself how it stands, and another one does not', async () => {
  useOpenWorkspaceStore().state = aWorkspace('w2', ['/src/parser']);
  const { router } = await show(Page, { pinia, at: '/board?task=t1' });
  await say(FAILED);
  expect(said()).toBe('');
  await router.push('/board?task=t2');
  await say(FAILED);
  expect(said()).toContain('add a parser');
  await say({ ...FAILED, title: '2 tasks wait for you', path: '/board' });
  expect(said()).toContain('2 tasks wait for you');
});

const WAITS = { ...FAILED, text: 'Waiting for you. Read the agent\'s answer · parser', waits: true };

test('what waits for the person has its number in the navigation, and no pop-up, also when they come back', async () => {
  const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  await browser('granted');
  const server = serve({ 'GET /api/inbox': { items: [], unread: [] } });
  await show(Page, { pinia });
  useInboxStore();
  await settle();
  const before = server.sent('GET /api/inbox').length;
  await say(WAITS);
  expect([said(), shown]).toEqual(['', []]);
  await expect.poll(() => server.sent('GET /api/inbox').length).toBeGreaterThan(before);

  focus.mockReturnValue(false);
  await say({ ...WAITS, id: 'n2' });
  expect(shown.map((n) => n.title)).toEqual(['add a parser']);
  expect(said()).toBe('');
  focus.mockReturnValue(true);
  window.dispatchEvent(new Event('focus'));
  await settle();
  expect(shown[0].closed).toBe(true);
  expect(said()).toBe('');
});

test('a press on the notification of what waits opens it', async () => {
  vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  vi.spyOn(window, 'focus').mockReturnValue();
  await browser('granted');
  useOpenWorkspaceStore().state = aWorkspace('w2', ['/src/parser']);
  const { router } = await show(Page, { pinia, at: '/plan' });
  await say(WAITS);
  shown[0].onclick!();
  await settle();
  expect(router.currentRoute.value.fullPath).toBe('/board?task=t1');
  expect(shown[0].closed).toBe(true);
});

test('nobody is asked about notifications because something waits', async () => {
  await browser('default');
  await show(Page, { pinia });
  await say(WAITS);
  expect(said()).toBe('');
});

test('the tab at which the person looks tells it alone', async () => {
  shareTheBrowser();
  vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  await browser('granted');
  await show(Page, { pinia });
  const other = anotherTab();
  await say(NOTICE);
  expect([said(), shown]).toEqual(['', []]);
  other.close();
  await settle();
  await say({ ...NOTICE, id: 'n2' });
  expect(said()).toContain('Review');
  expect(shown).toHaveLength(1);
});

test('what the person has seen in one tab goes from the others', async () => {
  shareTheBrowser();
  const focus = vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  await browser('granted');
  await show(Page, { pinia });
  await say(NOTICE);
  await say({ ...NOTICE, id: 'n2', title: 'Lunch' });
  const other = anotherTab();
  other.seen(['n1']);
  await settle();
  expect(said()).toMatch(/^Lunch/);
  expect(shown.map((n) => n.closed)).toEqual([true, false]);

  // They come to this tab, where it stays until they have read it.
  focus.mockReturnValue(true);
  window.dispatchEvent(new Event('focus'));
  expect(shown[1].closed).toBe(true);
  expect(other.seenHere).toEqual([['n2']]);
  expect(said()).toMatch(/^Lunch/);
});

test('whoever was not asked yet can allow notifications when the first notice comes', async () => {
  const asks = await browser('default', 'granted');
  await show(Page, { pinia });
  expect(said()).toBe('');
  await say(NOTICE);
  expect(said()).toContain('Get notifications in this browser?');
  await say({ ...NOTICE, id: 'n2' });
  expect(said().match(/Get notifications/g)).toHaveLength(1);
  await press('Allow');
  expect(asks).toHaveBeenCalledOnce();
  expect(said()).not.toContain('Get notifications');
  expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/notices/stream?shows=true']);
});

test('nobody is asked again after they have closed the question or said no', async () => {
  await browser('default');
  await show(Page, { pinia });
  await say({ ...NOTICE, path: '' });
  const question = [...document.querySelectorAll('.toast')].find((t) => t.textContent!.includes('Get notifications'))!;
  await press('Dismiss', question);
  await say({ ...NOTICE, id: 'n2' });
  expect(said()).not.toContain('Get notifications');
  await browser('denied');
  await show(Page, { pinia });
  await say({ ...NOTICE, id: 'n3' });
  expect(said()).not.toContain('Get notifications');
});

// It holds for as long as the page is open, so this test is the last.
test('a browser that shows none for a page has it in the page, and the server hears so', async () => {
  vi.spyOn(document, 'hasFocus').mockReturnValue(false);
  await browser('granted');
  vi.stubGlobal('Notification', class { static permission = 'granted'; constructor() { throw new TypeError('Illegal constructor'); } });
  await show(Page, { pinia });
  await say(NOTICE);
  expect(said()).toContain('Review');
  expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/notices/stream?shows=false']);
});
