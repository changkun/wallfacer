import { expect, it } from 'vitest';
import { ref } from 'vue';
import { control, field, fill, key, press, show, stores } from '../../tests/page';
import { settingsWith } from '../../tests/models';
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
  const model = await open('gpt-5');
  expect([button().textContent, button().title]).toEqual(['', 'Model: GPT-5']);
  model.value = '';
  await key(document, 'Shift');
  expect(button().title).toBe('Model: Sonnet, the default');
});

it('names an account once, and what the default is at its row', async () => {
  await open();
  await press(/^Model:/);
  const names = list().textContent!.match(/Claude/g);
  expect(names).toHaveLength(1);
  expect(control(/^Default/).textContent).toContain('Sonnet');
  expect(control(/^Default/).getAttribute('aria-selected')).toBe('true');
  expect(document.querySelector('input')).toBeNull();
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
