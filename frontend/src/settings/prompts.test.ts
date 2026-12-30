import { expect, it } from 'vitest';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { alerts, control, fill, press, Refusal, serve, settle, show, stores, textIn, textsIn, wordsOf, type Answers } from '../../tests/page';
import SettingsPage from './SettingsPage.vue';

const SAVED = { status: 'ok' };

async function open<Call extends string>(answers?: Answers<Call>) {
  const prompts = [
    { name: 'commit_message', has_override: false, content: 'Write a message for {{.Prompt}}.' },
    { name: 'title', has_override: true, content: 'My title' },
  ];
  const server = serve({
    'GET /api/system-prompts': () => prompts.map((p) => ({ ...p })),
    'PUT /api/system-prompts/commit_message': (body: { content: string }) => { Object.assign(prompts[0], body, { has_override: true }); return SAVED; },
    'DELETE /api/system-prompts/title': () => { Object.assign(prompts[1], { has_override: false, content: 'The original' }); return SAVED; },
  }, answers);
  const pinia = stores();
  useConfigStore().server = { prompts_dir: '/home/me/.wallfacer/prompts' } as ServerConfig;
  const { router } = await show(SettingsPage, { pinia, at: '/settings?tab=prompts' });
  return { server, router };
}
const row = (name: string) => document.querySelector<HTMLElement>(`section[aria-label="${name}"]`)!;
const area = (name: string) => row(name).querySelector('[role="textbox"]')!;
const write = (name: string, text: string) => fill(area(name), text);
const isOff = (name: string) => (control(name) as HTMLButtonElement).disabled;

it('lists each prompt by what it is for, and which are changed', async () => {
  await open();
  expect([...document.querySelectorAll('.open-row')].map((r) => textsIn(r as HTMLElement))).toEqual(['Title Changed', 'Commit']);
  expect(document.body.textContent).toContain('/home/me/.wallfacer/prompts');
  expect(document.querySelector('[role="dialog"], [role="textbox"]')).toBeNull();
  await press('Commit');
  expect(textIn(area('Commit'))).toBe('Write a message for {{.Prompt}}.');
});

it('saves a changed prompt', async () => {
  const { server } = await open();
  await press('Commit');
  expect(isOff('Save Commit')).toBe(true);
  await write('Commit', 'Shorter.');
  await press('Save Commit');
  expect(server.sent('PUT /api/system-prompts/commit_message')).toEqual([{ content: 'Shorter.' }]);
  expect(control('Reset Commit')).toBeTruthy();
  expect(isOff('Save Commit')).toBe(true);
});

it('keeps what is typed while the prompt is saved', async () => {
  let answer = () => {};
  await open({ 'PUT /api/system-prompts/title': () => new Promise<typeof SAVED>((done) => { answer = () => done(SAVED); }) });
  await press('Title');
  await write('Title', 'Shorter.');
  await press('Save Title');
  await write('Title', 'Shorter. And in English.');
  answer();
  await settle();
  expect(textIn(area('Title'))).toBe('Shorter. And in English.');
});

it('says what is wrong with a prompt that cannot be used, and keeps the text', async () => {
  await open({ 'PUT /api/system-prompts/title': new Refusal(422, 'Line 1: a "}}" is missing.') });
  await press('Title');
  await write('Title', '{{.Prompt');
  await press('Save Title');
  expect(alerts()).toEqual(['The instructions were not saved. Line 1: a "}}" is missing.']);
  expect(textIn(area('Title'))).toBe('{{.Prompt');
});

it('restores the original after asking', async () => {
  const { server } = await open();
  await press('Title');
  await press('Reset Title');
  expect(server.sent('DELETE /api/system-prompts/title')).toEqual([]);
  useDialogStore().accept();
  await settle();
  expect(textIn(area('Title'))).toBe('The original');
  expect(wordsOf(row('Title'))).not.toContain('Changed');
});

it('keeps what is typed in each of them, and on another page of the settings, and asks before it is lost', async () => {
  const { router } = await open();
  await press('Title');
  await write('Title', 'Half a sentence');
  await press('Title');
  await press('Commit');
  expect(wordsOf(row('Title'))).toContain('Not saved');
  await router.push('/settings?tab=appearance');
  await router.push('/settings?tab=prompts');
  await settle();
  expect(useDialogStore().active).toBeNull();
  expect(textIn(area('Title'))).toBe('Half a sentence');

  const leaving = router.push('/schedule');
  await settle();
  useDialogStore().dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/settings');
  await press('Title');
  await press('Discard the changes to Title');
  expect(textIn(area('Title'))).toBe('My title');
  await router.push('/schedule');
  expect(router.currentRoute.value.path).toBe('/schedule');
});

it('says so when the prompts cannot be loaded', async () => {
  await open({ 'GET /api/system-prompts': new Refusal(500, 'The folder cannot be read.') });
  expect(alerts()[0]).toContain('The instructions could not be loaded. The folder cannot be read.');
});

it('shows a prompt as it reads, and its tags as text', async () => {
  await open();
  await press('Title');
  await write('Title', '# Goal\n\n<task_context>\n\n<img src=x onerror=alert(1)>');
  const lines = [...area('Title').querySelectorAll('.cm-line')].map((l) => l.textContent);
  expect(lines[0]).toBe('Goal');
  expect(lines[2]).toBe('<task_context>');
  expect(area('Title').querySelector('img[src="x"]')).toBeNull();
});
