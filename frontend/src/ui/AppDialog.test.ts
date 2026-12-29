import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createApp, h, nextTick, ref, type App } from 'vue';
import AppDialog from './AppDialog.vue';
import AppSwitch from './AppSwitch.vue';

let app: App | undefined;
afterEach(() => { app?.unmount(); document.body.innerHTML = ''; vi.unstubAllGlobals(); });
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

  it.each([['full', 'Back', 'Close'], ['wide', 'Close', 'Back']] as const)('is left on a phone, as a %s one, with %s', async (size, has, lacks) => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
    let left = 0;
    app = createApp({ render: () => h(AppDialog, { open: true, title: 'Fix the login', size, onClose: () => { left++; } }) });
    app.mount(document.body.appendChild(document.createElement('div')));
    await settle();
    expect(document.querySelector(`[aria-label="${lacks}"]`)).toBeNull();
    document.querySelector<HTMLElement>(`[aria-label="${has}"]`)!.click();
    await settle();
    expect(left).toBe(1);
  });

  it('has all buttons of its head in one line with the title', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
    const lines = (size: 'wide' | 'full') => h(AppDialog, { open: true, title: 'New task', size }, { 'head-actions': () => h('button', 'Clear') });
    app = createApp({ render: () => [lines('wide'), lines('full')] });
    app.mount(document.body.appendChild(document.createElement('div')));
    await settle();
    const sides = [...document.querySelectorAll('.dialog-head > .dialog-head__side')];
    expect(sides.map((s) => [...s.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? b.textContent))).toEqual([['Clear', 'Close'], ['Back'], ['Clear']]);
    expect(document.querySelectorAll('.dialog-head button')).toHaveLength(4);
  });

  it('takes the place of the dialog that opened it, and gives it back', async () => {
    const second = ref(false);
    app = createApp({ render: () => [
      h(AppDialog, { open: true, title: 'Task' }, { default: () => h('button', { id: 'opener' }) }),
      h(AppDialog, { open: second.value, title: 'Edit the task', onClose: () => { second.value = false; } }),
    ] });
    app.mount(document.body.appendChild(document.createElement('div')));
    await settle();
    const seen = () => [...document.querySelectorAll('.modal-overlay:not(.is-replaced) .dialog-title')].map((t) => t.textContent);
    document.getElementById('opener')!.focus();
    second.value = true;
    await settle();
    expect(seen()).toEqual(['Edit the task']);
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await settle();
    expect(seen()).toEqual(['Task']);
    expect(document.activeElement?.id).toBe('opener');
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

  it('has when it happens in grey behind its name, and is pale only when it cannot be pressed', async () => {
    const style = document.head.appendChild(document.createElement('style'));
    // The test has no tokens, so that each one has a value here.
    style.textContent = /<style scoped>([\s\S]*)<\/style>/.exec(readFileSync(resolve(process.cwd(), 'src/ui/AppSwitch.vue'), 'utf8'))![1]
      .replaceAll('var(--fs-base)', '14px').replaceAll('var(--fs-sm)', '12px').replaceAll('var(--ink)', 'rgb(1, 1, 1)').replaceAll('var(--ink-3)', 'rgb(3, 3, 3)');
    app = createApp({ render: () => [false, true].map((disabled) => h(AppSwitch, { on: true, label: 'Brief', note: 'Before', disabled })) });
    app.mount(document.body.appendChild(document.createElement('div')));
    const [note, track, , off] = [...document.querySelectorAll('.app-switch__note, .app-switch__track')].map((e) => getComputedStyle(e));
    expect([note.fontSize, note.color]).toEqual(['12px', 'rgb(3, 3, 3)']);
    expect([track.opacity || '1', off.opacity]).toEqual(['1', '0.55']);
    style.remove();
  });
});
