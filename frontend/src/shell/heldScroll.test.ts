import { expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { settle, show, stores } from '../../tests/page';
import { useHeldScroll } from './heldScroll';

const CLIENT = 300;
/** A pane with rows of this height in all, laid out as a browser does it. */
async function aPane(height: number) {
  const rows = ref(height);
  const Pane = {
    setup() { const pane = ref<HTMLElement | null>(null); return { pane, rows, room: useHeldScroll(pane, () => rows.value) }; },
    template: '<div ref="pane" :data-room="room"><p>{{ rows }}</p></div>',
  };
  const { host } = await show(Pane, { pinia: stores() });
  const pane = host.querySelector<HTMLElement>('div')!;
  let at = 0;
  const most = () => Math.max(0, Number(pane.textContent) + Number(pane.dataset.room) - CLIENT);
  Object.defineProperties(pane, {
    clientHeight: { value: CLIENT },
    scrollTop: { get: () => (at = Math.min(at, most())), set: (to: number) => { at = Math.min(to, most()); } },
  });
  pane.getBoundingClientRect = () => ({ top: 50 }) as DOMRect;
  pane.firstElementChild!.getBoundingClientRect = () => ({ bottom: 50 + Number(pane.textContent) - pane.scrollTop }) as DOMRect;
  return { pane, become: async (to: number) => { rows.value = to; await nextTick(); await settle(); } };
}

it('leaves what is on screen in its place when the rows below go, also when what is left would fit', async () => {
  const { pane, become } = await aPane(700);
  pane.scrollTop = 120;
  await become(250);
  expect([pane.scrollTop, pane.dataset.room]).toEqual([120, '170']);
  await become(700);
  expect([pane.scrollTop, pane.dataset.room]).toEqual([120, '0']);
});

it('makes no room where none is needed', async () => {
  const { pane, become } = await aPane(700);
  pane.scrollTop = 100;
  await become(450);
  expect([pane.scrollTop, pane.dataset.room]).toEqual([100, '0']);
});
