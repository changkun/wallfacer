import { expect, it, vi } from 'vitest';
import { control, fill, press, show, stores } from '../../tests/page';
import MinutesField from './MinutesField.vue';

const presets = [{ value: 30, label: '30 minutes' }, { value: 60, label: '1 hour' }];

async function field(modelValue: number | null, none?: string) {
  const change = vi.fn();
  const update = vi.fn();
  const { host } = await show(MinutesField, {
    pinia: stores(), props: { modelValue, presets, none, label: 'Interval', onChange: change, 'onUpdate:modelValue': update },
  });
  return { host, change, update };
}

it('offers the presets, and the value it has when that is another', async () => {
  await field(45);
  await press('Interval');
  expect([...document.querySelectorAll('[role="option"]')].map((o) => o.textContent!.trim())).toEqual(['30 minutes', '45m', '1 hour', 'Other…']);
});

it('gives null for none', async () => {
  const { update, change } = await field(30, 'No limit');
  await press('Interval');
  control('No limit').click();
  expect(update).toHaveBeenCalledWith(null);
  expect(change).not.toHaveBeenCalled();
});

it('takes a typed value once it is whole', async () => {
  const { host, update, change } = await field(30);
  await press('Interval');
  await press('Other…');
  const input = host.querySelector('input')!;
  input.value = '90';
  input.dispatchEvent(new Event('input'));
  expect(update).toHaveBeenLastCalledWith(90);
  expect(change).not.toHaveBeenCalled();
  input.dispatchEvent(new Event('blur'));
  expect(change).toHaveBeenCalledWith(90);
});

it('refuses what is no length of time', async () => {
  const { host, update, change } = await field(30);
  await press('Interval');
  await press('Other…');
  await fill(host.querySelector('input')!, '-5');
  host.querySelector('input')!.dispatchEvent(new Event('blur'));
  expect(update).toHaveBeenLastCalledWith(null);
  expect(change).not.toHaveBeenCalled();
});
