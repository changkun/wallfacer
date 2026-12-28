// AppSelect is the app-native replacement for the browser <select>. These pin
// the contract callers rely on: the trigger shows the selected option's label
// (or the placeholder when nothing matches), opening reveals a listbox, picking
// an option emits the option's value with its original type (number stays a
// number, not a stringified one), and disabled options can't be selected.

import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { nextTick, ref, h, createApp, type App } from 'vue';
import AppSelect from './AppSelect.vue';

let app: App | null = null;
let host: HTMLElement;

function mount<T extends string | number>(props: {
  modelValue: T;
  options: { value: T; label: string; disabled?: boolean; group?: string }[];
  placeholder?: string;
}, tag = 'div') {
  host = document.createElement(tag);
  document.body.appendChild(host);
  const model = ref<T>(props.modelValue);
  const emitted: T[] = [];
  app = createApp({
    render: () =>
      h(AppSelect, {
        modelValue: model.value,
        options: props.options,
        placeholder: props.placeholder,
        // AppSelect is generic, so via h() the emit handler is typed to the
        // constraint (string | number), not the narrower T; cast back to T.
        'onUpdate:modelValue': (v: string | number) => {
          emitted.push(v as T);
          model.value = v as T;
        },
      }),
  });
  app.mount(host);
  return { model, emitted };
}

beforeEach(() => {
  app = null;
});

afterEach(() => {
  app?.unmount();
  host?.remove();
});

describe('AppSelect', () => {
  it('shows the selected option label on the trigger', async () => {
    mount({ modelValue: 'b', options: [
      { value: 'a', label: 'Apple' },
      { value: 'b', label: 'Banana' },
    ] });
    await nextTick();
    const trigger = host.querySelector('.select-button') as HTMLElement;
    expect(trigger.textContent).toContain('Banana');
  });

  it('shows the placeholder when nothing matches', async () => {
    mount({ modelValue: '', placeholder: '(pick one)', options: [
      { value: 'a', label: 'Apple' },
    ] });
    await nextTick();
    const trigger = host.querySelector('.select-button') as HTMLElement;
    expect(trigger.textContent).toContain('(pick one)');
  });

  it('opens the listbox on trigger click and closes after a pick', async () => {
    mount({ modelValue: 'a', options: [
      { value: 'a', label: 'Apple' },
      { value: 'b', label: 'Banana' },
    ] });
    await nextTick();
    expect(document.querySelector('[role="listbox"]')).toBeNull();

    (host.querySelector('.select-button') as HTMLElement).click();
    await nextTick();
    expect(document.querySelector('[role="listbox"]')).not.toBeNull();

    const opts = document.querySelectorAll('.app-select__opt');
    (opts[1] as HTMLElement).click();
    await nextTick();
    expect(document.querySelector('[role="listbox"]')).toBeNull();
  });

  it('emits the picked value preserving its number type', async () => {
    const { emitted } = mount<number>({ modelValue: 5, options: [
      { value: 5, label: '5 min' },
      { value: 60, label: '60 min' },
    ] });
    await nextTick();
    (host.querySelector('.select-button') as HTMLElement).click();
    await nextTick();
    const opts = document.querySelectorAll('.app-select__opt');
    (opts[1] as HTMLElement).click();
    await nextTick();
    expect(emitted).toEqual([60]);
    expect(typeof emitted[0]).toBe('number');
  });

  it('does not emit when a disabled option is clicked', async () => {
    const { emitted } = mount({ modelValue: 'a', options: [
      { value: 'a', label: 'Apple' },
      { value: 'b', label: 'Banana', disabled: true },
    ] });
    await nextTick();
    (host.querySelector('.select-button') as HTMLElement).click();
    await nextTick();
    const opts = document.querySelectorAll('.app-select__opt');
    (opts[1] as HTMLElement).click();
    await nextTick();
    expect(emitted).toEqual([]);
  });

  const FRUIT = [
    { value: 'a', label: 'Apple' },
    { value: 'b', label: 'Banana', disabled: true },
    { value: 'c', label: 'Cherry' },
    { value: 'd', label: 'Date' },
  ];
  const press = (key: string) => {
    const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    document.activeElement!.dispatchEvent(e);
    return e;
  };
  const active = () => document.querySelector('.app-select__opt.is-active')?.textContent?.trim();
  const settle = async () => { await nextTick(); await nextTick(); };

  it('works with the keyboard alone and gives the focus back', async () => {
    const { emitted } = mount({ modelValue: 'a', options: FRUIT });
    const trigger = host.querySelector<HTMLElement>('.select-button')!;
    trigger.focus();
    press('ArrowDown');
    await settle();
    expect(document.activeElement).toBe(document.querySelector('[role="listbox"]'));
    press('ArrowDown'); // over Banana, which cannot be chosen
    await settle();
    expect(active()).toBe('Cherry');
    press('d');
    await settle();
    expect(active()).toBe('Date');
    press('Home');
    press('ArrowUp');
    await settle();
    expect(active()).toBe('Date');
    press('Enter');
    await settle();
    expect(emitted).toEqual(['d']);
    expect(document.activeElement).toBe(trigger);
  });

  it('says once what a group of options is, and a heading is no option', async () => {
    const { emitted } = mount<string>({ modelValue: 'a', options: [{ value: 'a', label: 'A', group: 'First' }, { value: 'b', label: 'B', group: 'First' }, { value: 'c', label: 'C', group: 'Second' }] });
    host.querySelector<HTMLElement>('.select-button')!.focus();
    press('ArrowDown');
    await settle();
    const list = document.querySelector('[role="listbox"]')!;
    expect([...list.children].map((li) => li.textContent!.trim())).toEqual(['First', 'A', 'B', 'Second', 'C']);
    expect(list.querySelectorAll('[role="option"]')).toHaveLength(3);
    for (const key of ['ArrowDown', 'ArrowDown', 'Enter']) press(key);
    await settle();
    expect(emitted).toEqual(['c']);
  });

  it('closes on Escape and on a press elsewhere without a choice', async () => {
    const { emitted } = mount({ modelValue: 'a', options: FRUIT });
    const trigger = host.querySelector<HTMLElement>('.select-button')!;
    for (const leave of [() => press('Escape'), () => document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))]) {
      trigger.click();
      await settle();
      expect(document.querySelector('[role="listbox"]')).not.toBeNull();
      leave();
      await settle();
      expect(document.querySelector('[role="listbox"]')).toBeNull();
    }
    expect(emitted).toEqual([]);
  });

  // A press inside a <label> is passed on to the control it labels, which
  // opened the list again right after a choice.
  it('stays closed after a choice when it stands in a label', async () => {
    const { emitted } = mount({ modelValue: 'a', options: FRUIT }, 'label');
    host.querySelector<HTMLElement>('.select-button')!.click();
    await settle();
    document.querySelectorAll<HTMLElement>('.app-select__opt')[2].click();
    await settle();
    expect(emitted).toEqual(['c']);
    expect(document.querySelector('[role="listbox"]')).toBeNull();
  });
});
