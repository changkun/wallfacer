import { afterEach, describe, expect, it } from 'vitest';
import { createApp, h, nextTick, ref, type App } from 'vue';
import AppDialog from './AppDialog.vue';
import AppSwitch from './AppSwitch.vue';

let app: App | undefined;
afterEach(() => { app?.unmount(); document.body.innerHTML = ''; });
const settle = async () => { await nextTick(); await nextTick(); };

describe('AppDialog', () => {
  it('asks before every way out, and leaves only on a yes', async () => {
    const open = ref(true);
    let asked = 0;
    let answer = false;
    app = createApp({
      render: () => h(AppDialog, {
        open: open.value, title: 'New task', onClose: () => { open.value = false; }, beforeClose: () => { asked++; return answer; },
      }, { default: () => h('textarea'), foot: () => h('button', 'Save') }),
    });
    app.mount(document.body.appendChild(document.createElement('div')));
    await settle();
    const dialog = document.querySelector('[role="dialog"]')!;
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe('New task');
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    document.querySelector<HTMLElement>('[aria-label="Close"]')!.click();
    dialog.dispatchEvent(new MouseEvent('mousedown', { bubbles: true })); // inside: no way out
    await settle();
    expect(asked).toBe(2);
    expect(open.value).toBe(true);
    answer = true;
    document.querySelector('.modal-overlay')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    await settle();
    expect(open.value).toBe(false);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });
});

describe('AppSwitch', () => {
  it('shows what is stored and asks for the other', async () => {
    const asked: boolean[] = [];
    app = createApp({ render: () => h(AppSwitch, { on: true, label: 'Tips', onChange: (v: boolean) => asked.push(v) }) });
    app.mount(document.body.appendChild(document.createElement('div')));
    const control = document.querySelector<HTMLElement>('[role="switch"]')!;
    control.click();
    await settle();
    expect(asked).toEqual([false]);
    expect(control.getAttribute('aria-checked')).toBe('true');
  });
});
