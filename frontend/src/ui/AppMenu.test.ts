import { afterEach, describe, expect, it } from 'vitest';
import { createApp, h, nextTick, ref, type App } from 'vue';
import AppMenu, { type MenuItem } from './AppMenu.vue';

const items: MenuItem[] = [
  { id: 'edit', label: 'Edit' },
  { id: 'test', label: 'Test', hint: 'Only while the task waits.', disabled: true },
  { id: 'delete', label: 'Delete', danger: true, separated: true },
];
let app: App;
let chosen: string[];
function mount() {
  chosen = [];
  app = createApp({ render: () => h(AppMenu, { items, label: 'More', onSelect: (id: string) => chosen.push(id) }) });
  app.mount(document.body.appendChild(document.createElement('div')));
  return document.querySelector<HTMLButtonElement>('[aria-haspopup]')!;
}
afterEach(() => { app.unmount(); document.body.innerHTML = ''; });
const settle = async () => { await nextTick(); await nextTick(); };
const press = (key: string) => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
const focused = () => document.activeElement?.textContent?.trim();

describe('AppMenu', () => {
  it('names its button, and says whether it is open', async () => {
    const button = mount();
    expect(button.getAttribute('aria-label')).toBe('More');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    button.click();
    await settle();
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(focused()).toBe('Edit');
  });

  it('goes over what cannot be used', async () => {
    const button = mount();
    button.click();
    await settle();
    press('ArrowDown');
    expect(focused()).toBe('Delete');
    press('ArrowDown');
    expect(focused()).toBe('Edit');
    press('d');
    expect(focused()).toBe('Delete');
    [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')][1].click();
    expect(chosen).toEqual([]);
  });

  it('runs the command, closes and gives the focus back', async () => {
    const button = mount();
    button.focus();
    button.click();
    await settle();
    (document.activeElement as HTMLElement).click();
    await settle();
    expect(chosen).toEqual(['edit']);
    expect(document.querySelector('[role="menu"]')).toBeNull();
    expect(document.activeElement).toBe(button);
  });

  it('can be opened by its screen, and says when it closes', async () => {
    const open = ref(false);
    app = createApp({ render: () => h(AppMenu, { items, label: 'More', open: open.value, 'onUpdate:open': (on: boolean) => { open.value = on; } }) });
    app.mount(document.body.appendChild(document.createElement('div')));
    open.value = true;
    await settle();
    expect(focused()).toBe('Edit');
    press('Escape');
    await settle();
    expect(open.value).toBe(false);
    expect(document.querySelector('[role="menu"]')).toBeNull();
  });
});
