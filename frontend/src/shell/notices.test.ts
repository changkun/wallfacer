import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { defineComponent, ref } from 'vue';
import { aWorkspace, control, FakeStream, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import { askToNotify } from '../lib/notifications';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import Toaster from '../ui/Toaster.vue';
import { useNotices } from './useNotices';

const Page = defineComponent({ components: { Toaster }, setup() { useNotices(); }, template: '<Toaster />' });
const shown: { title: string; tag?: string; onclick?: () => void }[] = [];

/** A browser in which the person has given this answer. */
async function browser(permission: NotificationPermission) {
  vi.stubGlobal('Notification', class {
    static permission = permission;
    onclick?: () => void;
    tag?: string;
    constructor(public title: string, options: NotificationOptions) { this.tag = options.tag; shown.push(this); }
    close() {}
  });
  await askToNotify();
}

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); shown.length = 0; serve({}); });
afterEach(async () => { await browser('denied'); });

const NOTICE = { id: 'n1', title: 'Review', text: 'In 10 minutes, 10:00', path: '/schedule?event=e1', at: '2027-01-04T09:50:00Z' };
async function say(notice: object) {
  FakeStream.of('/api/notices/stream').send('notice', notice);
  await settle();
}

test('what the person should know is in the page and leads to what it is about', async () => {
  const { router } = await show(Page, { pinia });
  await say(NOTICE);
  expect(document.body.textContent).toContain('Review: In 10 minutes, 10:00');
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
  expect(shown.map((n) => [n.title, n.tag])).toEqual([['Review', 'n1']]);
  focus.mockReturnValue(true);
  await say({ ...NOTICE, id: 'n2' });
  expect(shown).toHaveLength(1);
  expect(control('Open')).toBeTruthy();
  focus.mockRestore();
});

const FAILED = { ...NOTICE, title: 'add a parser', text: 'The task failed · parser', path: '/board?task=t1', workspace: 'w2' };

test('work of another workspace is opened there', async () => {
  const answers: Record<string, unknown> = { 'POST /api/workspaces/w2/open': new Refusal(500, 'The folder is gone.') };
  const server = serve(answers);
  useOpenWorkspaceStore().state = aWorkspace('w1', ['/src/site']);
  const { router } = await show(Page, { pinia, at: '/board' });
  await say(FAILED);
  await press('Open');
  expect(document.body.textContent).toContain('The page was not opened. The folder is gone.');
  expect(router.currentRoute.value.fullPath).toBe('/board');

  answers['POST /api/workspaces/w2/open'] = aWorkspace('w2', ['/src/parser']);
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
  const answers: Record<string, unknown> = { 'POST /api/notices/used': new Refusal(503, 'The server is stopping.') };
  const server = serve(answers);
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
  answers['POST /api/notices/used'] = {};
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
