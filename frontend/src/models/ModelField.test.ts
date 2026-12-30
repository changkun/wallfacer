import { expect, it } from 'vitest';
import { ref } from 'vue';
import { control, field, fill, key, press, show, stores } from '../../tests/page';
import { allReady, settingsWith } from '../../tests/models';
import { useConfigStore } from '../stores/config';
import ModelField from './ModelField.vue';

async function open(first = '', none?: string) {
  const pinia = stores();
  useConfigStore().server = settingsWith({ model: 'sonnet' });
  const model = ref(first);
  await show({ components: { ModelField }, setup: () => ({ model, none }), template: '<ModelField v-model="model" label="Model" :none="none" />' }, { pinia });
  return model;
}
const button = () => control(/^Model:/);
const list = () => document.querySelector<HTMLElement>('[role="listbox"]')!;
const marked = () => document.getElementById(document.activeElement!.getAttribute('aria-activedescendant')!)!.textContent!.trim();

it('is a logo whose name is the model', async () => {
  await open('gpt-5');
  expect([button().textContent, button().title]).toEqual(['', 'Model: GPT-5']);
});

it('is the word Auto without a choice, which keeps the focus when it becomes a logo', async () => {
  const model = await open();
  expect([button().textContent!.trim(), button().title, button().querySelector('.logo-mark')]).toEqual(['Auto', 'Model: Auto (Sonnet)', null]);
  button().focus();
  await press(/^Model:/);
  await press('Opus');
  expect([model.value, button().textContent, button().title]).toEqual(['opus', '', 'Model: Opus']);
  expect(document.activeElement).toBe(button());
  await press(/^Model:/);
  await press(/^Auto/);
  expect([model.value, button().textContent!.trim()]).toEqual(['', 'Auto']);
});

it('names a program once, and at the row of no choice the model that it means', async () => {
  await open();
  await press(/^Model:/);
  const names = list().textContent!.match(/Claude/g);
  expect(names).toHaveLength(1);
  expect(list().textContent).toContain('Claude Code');
  expect(control(/^Auto/).textContent).toContain('Sonnet');
  expect(control(/^Auto/).getAttribute('aria-selected')).toBe('true');
  expect(document.querySelector('input')).toBeNull();
});

it('has the page of a program, where its default model or any by its name is chosen', async () => {
  const model = await open();
  useConfigStore().server = allReady();
  await press(/^Model:/);
  await press('Pi');
  await press('Default model');
  expect([model.value, button().title, list()]).toEqual(['pi:', 'Model: Pi', null]);
  await press(/^Model:/);
  await press(/^OpenCode/);
  await fill(field('Search or enter a model'), 'openrouter/kimi-k3');
  await press(/openrouter\/kimi-k3/);
  expect([model.value, button().title]).toEqual(['opencode:openrouter/kimi-k3', 'Model: openrouter/kimi-k3']);
  await press(/^Model:/);
  expect(marked()).toMatch(/^OpenCode\s*openrouter\/kimi-k3$/);
  expect(control(/^OpenCode/).getAttribute('aria-selected')).toBe('true');
  await press(/^OpenCode/);
  expect(control('openrouter/kimi-k3').getAttribute('aria-selected')).toBe('true');
  await press('OpenCode');
  expect(control(/^Auto/)).toBeTruthy();
});

it('is gone through with the keys from what is chosen, and Enter chooses', async () => {
  const model = await open('opus');
  await press(/^Model:/);
  expect(document.activeElement).toBe(list());
  expect(marked()).toBe('Opus');
  await key(list(), 'ArrowDown');
  expect(marked()).toBe('Sonnet');
  await key(list(), 'Enter');
  expect(model.value).toBe('sonnet');
  expect(list()).toBeNull();
});

it('has older versions behind a row, where one is found by its name, and a way back', async () => {
  const model = await open();
  await press(/^Model:/);
  await press('Older');
  const find = field('Search or enter a model');
  expect(document.activeElement).toBe(find);
  await press('Older');
  expect(control('Opus')).toBeTruthy();
  await press('Older');
  await fill(field('Search or enter a model'), '4.6');
  await press('Opus 4.6');
  expect(model.value).toBe('claude-opus-4-6');
  await press(/^Model:/);
  expect(control('Opus 4.6').getAttribute('aria-selected')).toBe('true');
});

it('calls no choice what it means in its place', async () => {
  const model = await open('opus', 'The model of the task');
  await press(/^Model:/);
  await press('The model of the task');
  expect([model.value, button().title]).toEqual(['', 'Model: The model of the task']);
});

it('has no logo where nothing of an account is chosen', async () => {
  const pinia = stores();
  useConfigStore().server = settingsWith({ model: 'sonnet' });
  const model = ref('');
  await show({ components: { ModelField }, setup: () => ({ model }), template: '<ModelField v-model="model" framed label="Model" none="Same as the task" />' }, { pinia });
  expect(button().textContent).toBe('Same as the task');
  expect(button().querySelector('.logo-mark')).toBeNull();
  model.value = 'opus';
  await key(document, 'Shift');
  expect(button().querySelector('.logo-mark')).not.toBeNull();
});
