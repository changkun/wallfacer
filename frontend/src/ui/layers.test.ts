import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { createApp, defineComponent, h, nextTick, reactive, ref, type App } from 'vue';
import { layerOpen, useLayer } from './layers';
import { useShortcuts } from './shortcuts';

// Two dialogs and a menu over a page with a shortcut, as on the board: the
// task, a question about it, and a list opened from the task.
const open = reactive({ task: false, question: false, menu: false });
const refuse = ref(false);
let pressedN = 0;
let app: App;

const Panel = defineComponent({
  props: { name: { type: String, required: true }, modal: { type: Boolean, required: true } },
  setup(props) {
    const panel = ref<HTMLElement | null>(null);
    const key = props.name as keyof typeof open;
    useLayer(panel, () => open[key], { modal: props.modal, close: () => { if (!refuse.value) open[key] = false; } });
    return () => open[key]
      ? h('div', { ref: panel, id: props.name, tabindex: -1 }, [h('button', { id: `${props.name}-1` }), h('button', { id: `${props.name}-2` })])
      : null;
  },
});
const Page = defineComponent({
  setup() {
    useShortcuts({ newTask: () => { pressedN++; } });
    return () => [
      h('button', { id: 'opener' }),
      h(Panel, { name: 'task', modal: true }),
      h(Panel, { name: 'question', modal: true }),
      h(Panel, { name: 'menu', modal: false }),
    ];
  },
});

const el = (id: string) => document.getElementById(id)!;
const settle = async () => { await nextTick(); await nextTick(); };
function press(key: string, init: KeyboardEventInit = {}) {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });
  (document.activeElement ?? document.body).dispatchEvent(e);
  return e;
}

beforeEach(async () => {
  Object.assign(open, { task: false, question: false, menu: false });
  refuse.value = false;
  pressedN = 0;
  app = createApp(Page);
  app.mount(document.body.appendChild(document.createElement('div')));
  el('opener').focus();
});
afterEach(() => { app.unmount(); document.body.innerHTML = ''; });

describe('layers', () => {
  it('leaves Escape to an input method that is composing a word', async () => {
    open.task = true;
    await settle();
    press('Escape', { isComposing: true });
    await settle();
    expect(open.task).toBe(true);
  });

  it('closes only the topmost on Escape', async () => {
    open.task = true;
    await settle();
    open.question = true;
    await settle();
    press('Escape');
    await settle();
    expect(open).toMatchObject({ task: true, question: false });
    press('Escape');
    await settle();
    expect(open.task).toBe(false);
    expect(layerOpen()).toBe(false);
  });

  it('leaves Escape to a control that used it', async () => {
    open.task = true;
    await settle();
    el('task-1').addEventListener('keydown', (e) => e.preventDefault());
    press('Escape');
    expect(open.task).toBe(true);
  });

  it('stays when its owner refuses to close', async () => {
    refuse.value = true;
    open.task = true;
    await settle();
    press('Escape');
    await settle();
    expect(open.task).toBe(true);
    expect(layerOpen()).toBe(true);
  });

  it('moves the focus in, keeps Tab inside, and gives the focus back', async () => {
    open.task = true;
    await settle();
    expect(document.activeElement?.id).toBe('task-1');
    press('Tab', { shiftKey: true });
    expect(document.activeElement?.id).toBe('task-2');
    press('Tab');
    expect(document.activeElement?.id).toBe('task-1');
    expect(press('Tab').defaultPrevented).toBe(false); // the browser goes to the next one
    press('Escape');
    await settle();
    expect(document.activeElement?.id).toBe('opener');
  });

  it('gives the focus back to where a menu got it when an entry of the menu opened the dialog', async () => {
    open.menu = true;
    await settle();
    expect(document.activeElement?.id).toBe('menu-1');
    Object.assign(open, { menu: false, question: true });
    await settle();
    expect(document.activeElement?.id).toBe('question-1');
    press('Escape');
    await settle();
    expect(document.activeElement?.id).toBe('opener');
  });

  it('closes a menu on a press outside it, and not the dialog under it', async () => {
    open.task = true;
    await settle();
    open.menu = true;
    await settle();
    el('menu-1').dispatchEvent(new Event('pointerdown', { bubbles: true }));
    expect(open.menu).toBe(true);
    el('task-1').dispatchEvent(new Event('pointerdown', { bubbles: true }));
    await settle();
    expect(open).toMatchObject({ task: true, menu: false });
  });

  it('lets the page\'s shortcuts rest while one is open', async () => {
    press('n');
    expect(pressedN).toBe(1);
    open.task = true;
    await settle();
    press('n');
    expect(pressedN).toBe(1);
    open.task = false;
    await settle();
    press('n');
    expect(pressedN).toBe(2);
  });

  it('is gone when its component goes', async () => {
    open.task = true;
    await settle();
    app.unmount();
    expect(layerOpen()).toBe(false);
    app = createApp(Page);
    app.mount(document.body.appendChild(document.createElement('div')));
  });
});
