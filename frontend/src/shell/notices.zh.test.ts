import { beforeEach, expect, it, vi } from 'vitest';
import { defineComponent } from 'vue';
import { speak } from '../i18n';

await speak('zh');
const { FakeStream, serve, settle, show, stores, textsIn } = await import('../../tests/page');
const { readPermission } = await import('../lib/notifications');
const { default: Toaster } = await import('../ui/Toaster.vue');
const { useNotices } = await import('./useNotices');

const Page = defineComponent({ components: { Toaster }, setup() { useNotices(); }, template: '<Toaster />' });
const shown: { title: string; body?: string }[] = [];

beforeEach(() => {
  shown.length = 0;
  serve({});
  vi.stubGlobal('Notification', class {
    static permission = 'granted';
    constructor(title: string, { body }: NotificationOptions) { shown.push({ title, body }); }
    close() {}
  });
  readPermission();
  // Somebody who looks at something else gets both: the pop-up stays until they are back.
  vi.spyOn(document, 'hasFocus').mockReturnValue(false);
});

it.each([
  ['a sentence of the server', { title: 'Daily summary', text: '3 events, the next at 14:00 · 2 things wait for you', path: '/schedule' }, '每日摘要', '3 个日程，下一个 14:00 开始 · 2 个事项等待处理'],
  ['the name of a task, which stays', { title: 'Daily backup', text: 'The task failed. See why, then retry it · tally', path: '/board?task=t1', workspace: 'w1' }, 'Daily backup', '任务失败。请查看原因，然后重试 · tally'],
  ['a notice without a text', { title: 'The daily backup failed', path: '/settings?tab=backup' }, '每日备份失败', undefined],
])('the pop-up and the notification of the browser are in the language of the console: %s', async (_, notice, title, text) => {
  await show(Page, { pinia: stores() });
  FakeStream.of('/api/notices/stream').send('notice', { id: 'n1', at: '2027-01-04T09:50:00Z', ...notice });
  await settle();
  expect(shown).toEqual([{ title, body: text }]);
  expect(textsIn(document.querySelector('.toast')!)).toBe([title, text, '打开'].filter(Boolean).join(' '));
});
