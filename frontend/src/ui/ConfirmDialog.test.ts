// A question: the forward button is the ink button, or the danger ghost when the
// action destroys something, and a prompt adds a field.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { createApp, h, nextTick, type App } from 'vue';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import AppDialog from './AppDialog.vue';
import ConfirmDialog from './ConfirmDialog.vue';
import { useDialogStore } from './dialog';

let pinia: Pinia;
let app: App | null = null;

beforeEach(() => {
  pinia = createPinia();
  setActivePinia(pinia);
  document.body.innerHTML = '';
  app = createApp(ConfirmDialog);
  app.use(pinia);
  app.mount(document.body.appendChild(document.createElement('div')));
});
afterEach(() => { app?.unmount(); app = null; document.body.innerHTML = ''; });

function buttons(): HTMLButtonElement[] {
  return Array.from(document.querySelectorAll<HTMLButtonElement>('[role="alertdialog"] .btn'));
}

describe('ConfirmDialog', () => {
  it('renders a danger request with a ghost danger confirm', async () => {
    const dialog = useDialogStore();
    const p = dialog.confirm({ title: 'Delete workspace', message: 'Gone for good.', confirmLabel: 'Delete', danger: true });
    await nextTick();
    const card = document.querySelector('.dialog');
    expect(card).not.toBeNull();
    expect(document.querySelector('.dialog-title')?.textContent).toBe('Delete workspace');
    const [cancel, confirm] = buttons();
    expect(cancel.classList.contains('ghost')).toBe(true);
    expect(cancel.classList.contains('danger')).toBe(false);
    expect(confirm.classList.contains('ghost')).toBe(true);
    expect(confirm.classList.contains('danger')).toBe(true);
    confirm.click();
    await expect(p).resolves.toBe(true);
  });

  it('renders a plain request with the ink confirm and no title when untitled', async () => {
    const dialog = useDialogStore();
    const p = dialog.confirm({ message: 'Proceed?' });
    await nextTick();
    expect(document.querySelector('.dialog-title')).toBeNull();
    const [cancel, confirm] = buttons();
    expect(confirm.classList.contains('ghost')).toBe(false);
    expect(confirm.classList.contains('danger')).toBe(false);
    cancel.click();
    await expect(p).resolves.toBe(false);
  });

  it('renders a prompt request with a field and resolves its value', async () => {
    const dialog = useDialogStore();
    const p = dialog.prompt({ title: 'Rename', message: 'New name:', initial: 'old' });
    await nextTick();
    const input = document.querySelector<HTMLInputElement>('input.field');
    expect(input).not.toBeNull();
    input!.value = 'fresh';
    input!.dispatchEvent(new Event('input'));
    buttons()[1].click();
    await expect(p).resolves.toBe('fresh');
  });

  // Enter belongs to the control that has the focus: on Cancel it cancels.
  it('does not accept when Enter is pressed on Cancel', async () => {
    const dialog = useDialogStore();
    const p = dialog.confirm({ message: 'Delete it?', danger: true });
    await nextTick();
    const [cancel] = buttons();
    cancel.focus();
    const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true });
    cancel.dispatchEvent(enter);
    await nextTick();
    expect(dialog.active).not.toBeNull();
    expect(enter.defaultPrevented).toBe(false);
    cancel.click();
    await expect(p).resolves.toBe(false);
  });

  it('starts on the forward button when nothing is destroyed', async () => {
    void useDialogStore().confirm({ message: 'Proceed?' });
    await nextTick();
    await nextTick();
    expect(document.activeElement).toBe(buttons()[1]);
  });

  it('accepts a prompt with Enter in its field', async () => {
    const p = useDialogStore().prompt({ message: 'Name', initial: 'a' });
    await nextTick();
    document.querySelector('input')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await expect(p).resolves.toBe('a');
  });

  it('asks in the dialog that is open, and over the page when that goes', async () => {
    app!.unmount();
    let closed = 0;
    app = createApp({ render: () => [h(AppDialog, { open: useDialogStore().active?.title !== 'Gone', title: 'New task', onClose: () => { closed++; } }), h(ConfirmDialog)] });
    app.use(pinia);
    app.mount(document.body.appendChild(document.createElement('div')));
    const settle = async () => { await nextTick(); await nextTick(); };
    const question = () => document.querySelector<HTMLElement>('[role="alertdialog"]');
    const within = () => !!question()?.closest('[role="dialog"]');
    await settle();
    const p = useDialogStore().confirm({ message: 'Leave it?' });
    await settle();
    expect(within()).toBe(true);
    expect(document.querySelectorAll('.modal-overlay').length).toBe(1);
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    await settle();
    await expect(p).resolves.toBe(false);
    expect([question(), closed]).toEqual([null, 0]);
    void useDialogStore().confirm({ title: 'Gone', message: 'The dialog closed below it.' });
    await settle();
    expect(question()?.textContent).toContain('The dialog closed below it.');
    expect(within()).toBe(false);
  });
});
