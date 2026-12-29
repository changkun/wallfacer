import { afterEach, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { show, stores } from '../../tests/page';
import { useKeptEnd } from './keptEnd';

afterEach(() => { vi.unstubAllGlobals(); });

/** A pane of 100 in which 300 are written, and a foot of 40 that lies over its end. */
async function open() {
  let resized = () => {};
  vi.stubGlobal('ResizeObserver', class {
    constructor(tell: () => void) { resized = tell; }
    observe() { resized(); } // a browser tells of the first size as well
    disconnect() {}
  });
  let foot = 40;
  let pane!: HTMLElement;
  await show(defineComponent(() => {
    const [frame, bar] = [ref<HTMLElement | null>(null), ref<HTMLElement | null>(null)];
    useKeptEnd(bar, () => [frame.value]);
    const sized = (el: unknown) => {
      if (!(el instanceof HTMLElement)) return;
      pane = el;
      Object.defineProperties(el, { scrollHeight: { get: () => 260 + foot }, clientHeight: { get: () => 100 } });
      frame.value = el;
    };
    const lies = (el: unknown) => {
      if (!(el instanceof HTMLElement)) return;
      Object.defineProperty(el, 'offsetHeight', { get: () => foot });
      bar.value = el;
    };
    return () => h('div', { ref: sized }, h('div', { ref: lies }));
  }), { pinia: stores() });
  return { pane, becomes: (height: number) => { foot = height; resized(); } };
}

it('goes along with the end of the pane when the foot grows', async () => {
  const { pane, becomes } = await open();
  expect(pane.scrollTop).toBe(0);
  pane.scrollTop = 200;
  becomes(120);
  expect(pane.scrollTop).toBeGreaterThanOrEqual(280);
});

it('moves nothing for whoever reads further up', async () => {
  const { pane, becomes } = await open();
  pane.scrollTop = 150;
  becomes(120);
  expect(pane.scrollTop).toBe(150);
  becomes(40);
  expect(pane.scrollTop).toBe(150);
});
