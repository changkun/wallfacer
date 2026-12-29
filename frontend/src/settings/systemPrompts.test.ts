import { expect, it } from 'vitest';
import { h, ref } from 'vue';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import { alerts, control, fill, press, Refusal, serve, settle, show, stores, textIn, type Answers } from '../../tests/page';
import SystemPromptsManager from './SystemPromptsManager.vue';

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
  const shown = ref(false);
  const { router } = await show({ render: () => h(SystemPromptsManager, { modelValue: shown.value, 'onUpdate:modelValue': (v: boolean) => { shown.value = v; } }) }, { pinia });
  expect(server.calls).toEqual([]);
  shown.value = true;
  await settle();
  return { server, shown, router };
}
const area = () => document.querySelector('[role="textbox"]')!;
const write = (text: string) => fill(area(), text);
async function choose(label: string) {
  await press('System prompt');
  await press(new RegExp(`^${label}`));
}

it('shows each prompt by what it is for, and which are changed', async () => {
  await open();
  expect(textIn(area())).toBe('My title');
  expect(control('System prompt').textContent).toContain('Write a title');
  expect(document.body.textContent).not.toContain('commit_message');
  await choose('Write a commit message');
  expect(textIn(area())).toBe('Write a message for {{.Prompt}}.');
});

it('saves a changed prompt', async () => {
  const { server } = await open();
  await choose('Write a commit message');
  expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
  await write('Shorter.');
  await press('Save');
  expect(server.sent('PUT /api/system-prompts/commit_message')).toEqual([{ content: 'Shorter.' }]);
  expect(control('Restore the original')).toBeTruthy();
  expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
});

it('keeps what is typed while the prompt is saved', async () => {
  let answer = () => {};
  await open({ 'PUT /api/system-prompts/title': () => new Promise<typeof SAVED>((done) => { answer = () => done(SAVED); }) });
  await write('Shorter.');
  await press('Save');
  await write('Shorter. And in English.');
  answer();
  await settle();
  expect(textIn(area())).toBe('Shorter. And in English.');
});

it('asks before the page is left with unsaved text', async () => {
  const { router } = await open();
  await write('Half a sentence');
  const leaving = router.push('/agents');
  await settle();
  useDialogStore().dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/board');
});

it('says what is wrong with a prompt that cannot be used, and keeps the text', async () => {
  await open({ 'PUT /api/system-prompts/title': new Refusal(422, 'Line 1: a "}}" is missing.') });
  await write('{{.Prompt');
  await press('Save');
  expect(alerts()).toEqual(['The prompt was not saved. Line 1: a "}}" is missing.']);
  expect(textIn(area())).toBe('{{.Prompt');
});

it('restores the original after asking', async () => {
  const { server } = await open();
  await press('Restore the original');
  expect(server.sent('DELETE /api/system-prompts/title')).toEqual([]);
  useDialogStore().accept();
  await settle();
  expect(textIn(area())).toBe('The original');
});

it('asks before unsaved text is lost, on closing and on choosing another prompt', async () => {
  const { shown } = await open();
  const dialog = useDialogStore();
  await write('Half a sentence');
  await press('Close');
  dialog.dismiss();
  await settle();
  expect(shown.value).toBe(true);
  await choose('Write a commit message');
  expect(dialog.active).not.toBeNull();
  dialog.dismiss();
  await settle();
  expect(textIn(area())).toBe('Half a sentence');
  await press('Close');
  dialog.accept();
  await settle();
  expect(shown.value).toBe(false);
});

it('says so when the prompts cannot be loaded', async () => {
  await open({ 'GET /api/system-prompts': new Refusal(500, 'The folder cannot be read.') });
  expect(alerts()[0]).toContain('The system prompts could not be loaded. The folder cannot be read.');
});

it('shows a prompt as it reads, and its tags as text', async () => {
  await open();
  await write('# Goal\n\n<task_context>\n\n<img src=x onerror=alert(1)>');
  const lines = [...area().querySelectorAll('.cm-line')].map((l) => l.textContent);
  expect(lines[0]).toBe('Goal');
  expect(lines[2]).toBe('<task_context>');
  expect(area().querySelector('img[src="x"]')).toBeNull();
});
