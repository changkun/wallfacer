import { afterEach, expect, it, vi } from 'vitest';
import { createApp, h, ref, type App, type VNode } from 'vue';
import { keepFocus } from './keptFocus';

keepFocus();

let app: App;
afterEach(() => { app.unmount(); document.body.replaceChildren(); });

/** Shows what `draw` gives, with the focus on the control with this name. */
async function focused(name: string, draw: () => VNode, how: 'keys' | 'mouse' = 'keys') {
  app = createApp({ render: draw });
  app.mount(document.body.appendChild(document.createElement('div')));
  const control = named(name);
  if (how === 'mouse') control.dispatchEvent(new Event('pointerdown', { bubbles: true }));
  vi.spyOn(control, 'matches').mockImplementation((what) => (what === ':focus-visible' ? how === 'keys' : Element.prototype.matches.call(control, what)));
  control.focus();
  await seen();
  return control;
}
const named = (name: string) => [...document.querySelectorAll<HTMLElement>('a, button')].find((el) => el.textContent === name)!;
/** A browser takes the focus from a control that is disabled; the DOM of the tests does not. */
const taken = () => (document.activeElement as HTMLElement).blur();
const seen = () => new Promise((done) => { setTimeout(done); });

it.each(['keys', 'mouse'] as const)('gives a button that was disabled the focus again, for whoever used the %s', async (how) => {
  const busy = ref(false);
  const button = await focused('Start', () => h('button', { disabled: busy.value }, 'Start'), how);
  taken();
  busy.value = true;
  await seen();
  expect(document.activeElement).toBe(document.body);
  busy.value = false;
  await seen();
  expect(document.activeElement).toBe(how === 'keys' ? button : document.body);
});

it('follows a thing to its new place, and takes the focus from nobody', async () => {
  const at = ref('left');
  const card = (key: string) => h('article', { key, 'data-keeps-focus': 't1' }, [h('a', { href: '#' }, `Task ${key}`), h('button', 'Start')]);
  await focused('Start', () => h('div', [h('p', [h('button', 'Other')]), card(at.value)]));
  at.value = 'right';
  await seen();
  expect(document.activeElement!.textContent).toBe('Task right');

  named('Other').focus();
  at.value = 'left';
  await seen();
  expect(document.activeElement!.textContent).toBe('Other');
});

// The browser says nothing when a page inside the page gets the focus.
it('leaves the focus in a page that is shown on the page', async () => {
  const button = await focused('Start', () => h('div', [h('button', 'Start'), h('iframe')]));
  const inside = vi.spyOn(document, 'activeElement', 'get').mockReturnValue(document.querySelector('iframe'));
  const focus = vi.spyOn(button, 'focus');
  document.body.append(document.createElement('p'));
  await seen();
  inside.mockRestore();
  expect(focus).not.toHaveBeenCalled();
});
