import { expect, it } from 'vitest';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { control, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../tests/page';
import type { Storage } from '../api/types';
import SettingsPage from './SettingsPage.vue';

const GB = 1024 ** 3;
const card = () => textsIn(document.querySelector('section[aria-label="Storage"]')!);
const toasts = () => useToastStore().toasts.map((t) => t.message);

async function open<Call extends string>(first: Storage, answers?: Answers<Call>) {
  const state = { is: first };
  const server = serve({ 'GET /api/storage': () => state.is }, answers);
  await show(SettingsPage, { pinia: stores(), at: '/settings?tab=storage' });
  return { server, state };
}

it('has one total and frees it all, once the person has read what is lost', async () => {
  const { state, server } = await open({ bytes: 5 * GB, tasks: 3 }, {
    'DELETE /api/storage': () => { state.is = { bytes: GB, tasks: 0 }; return { freed: 2, kept: 1 }; },
  });
  expect(card()).toBe('Storage Working copies Files are deleted after 7 days without use. Changes are kept. 5 GB Free space');

  await press('Free space');
  expect(useDialogStore().active?.message).toMatch(/Changes are kept.*Files that Git ignores.*are not\./);
  useDialogStore().dismiss();
  await settle();
  expect(server.sent('DELETE /api/storage')).toHaveLength(0);

  await press('Free space');
  useDialogStore().accept();
  await expect.poll(card).toContain('1 GB');
  expect(server.sent('DELETE /api/storage')).toHaveLength(1);
  expect(toasts()).toEqual(['Files of 2 tasks deleted, 1 skipped']);
  expect(control('Free space').hasAttribute('disabled'), 'nothing is left to free').toBe(true);
});

it('tells why nothing was freed', async () => {
  await open({ bytes: GB, tasks: 1 }, { 'DELETE /api/storage': new Refusal(500, 'Not all files could be deleted. See the server log.', 'storage_not_freed') });
  await press('Free space');
  useDialogStore().accept();
  await expect.poll(toasts).toEqual(['Freeing space failed. Not all files could be deleted. See the server log.']);
  expect(card()).toContain('1 GB');
});

it('counts again when the person comes back to the page', async () => {
  const { state } = await open({ bytes: GB, tasks: 0 });
  await press('Notifications');
  state.is = { bytes: 2 * GB, tasks: 1 };
  await press('This computer');
  await expect.poll(card).toContain('2 GB');
});
