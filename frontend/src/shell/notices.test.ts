import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { defineComponent } from 'vue';
import { control, FakeStream, press, serve, settle, show, stores } from '../../tests/page';
import { askToNotify } from '../lib/notifications';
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
