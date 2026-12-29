import { expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { fill, press, show, stores } from '../../tests/page';
import MinutesField from './MinutesField.vue';

const presets = [{ value: 30, label: '30 minutes' }, { value: 60, label: '1 hour' }];

async function field(modelValue: number | null) {
  const update = vi.fn();
  const { host } = await show(MinutesField, { pinia: stores(), props: { modelValue, presets, label: 'Interval', 'onUpdate:modelValue': update } });
  return { host, update };
}

it('offers the presets, and the value it has when that is another', async () => {
  await field(45);
  await press('Interval');
  expect([...document.querySelectorAll('[role="option"]')].map((o) => o.textContent!.trim())).toEqual(['30 minutes', '45m', '1 hour', 'Other…']);
});

it('takes a value that is typed, and is the list again when the field is left', async () => {
  const { host, update } = await field(30);
  await press('Interval');
  await press('Other…');
  await fill(host.querySelector('input')!, '90');
  expect(update).toHaveBeenLastCalledWith(90);
  host.querySelector('input')!.dispatchEvent(new Event('blur'));
  await nextTick();
  expect(host.querySelector('input')).toBeNull();
});

it('refuses what is no length of time', async () => {
  const { host, update } = await field(30);
  await press('Interval');
  await press('Other…');
  await fill(host.querySelector('input')!, '-5');
  expect(update).toHaveBeenLastCalledWith(null);
});
