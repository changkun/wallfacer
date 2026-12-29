// The bar over a page with a list at its side: the name of the page stands above the list, and
// the ground of the bar begins where the list ends.
import { afterEach, expect, test, vi } from 'vitest';
import { nextTick, ref } from 'vue';
import { control, show, stores, windowIs } from '../../tests/page';
import { useBarCommands } from './bar';
import PageBar from './PageBar.vue';
import { vSideList } from './sideList';

const rect = (left: number, width: number) => ({ left, width, right: left + width, top: 0, bottom: 900, height: 900, x: left, y: 0 }) as DOMRect;
afterEach(() => { vi.restoreAllMocks(); });

test('the bar begins beside a list, and goes over the whole page where there is none', async () => {
  const width = ref(280);
  const beside = ref(true);
  const listed = ref(true);
  // The rail before the page is 252px wide.
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    return this.tagName === 'NAV' ? rect(252, width.value) : rect(252, 1000);
  });
  await show({
    components: { PageBar }, directives: { sideList: vSideList }, setup: () => ({ width, beside, listed }),
    template: '<PageBar name="Plan" /><div class="dock-ws"><nav v-if="listed" v-side-list="beside" :data-width="width" /></div>',
  }, { pinia: stores() });
  const side = () => document.querySelector<HTMLElement>('.topbar')!.style.getPropertyValue('--side');
  expect(side()).toBe('280px');
  width.value = 320;
  await nextTick();
  await nextTick();
  expect(side()).toBe('320px');
  // The list has the page alone, and the bar lies over it.
  beside.value = false;
  await nextTick();
  await nextTick();
  expect(side()).toBe('0px');
  beside.value = true;
  await nextTick();
  listed.value = false;
  await nextTick();
  await nextTick();
  expect(side()).toBe('0px');
});

test('the bar has the commands in its menu where the room beside the list is too narrow for their buttons', async () => {
  const listed = ref(true);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    return this.tagName === 'NAV' ? rect(252, 280) : rect(252, 772);
  });
  windowIs(772);
  await show({
    components: { PageBar }, directives: { sideList: vSideList },
    setup: () => { useBarCommands(() => [{ id: 'next', label: 'Next comment', run: () => {} }]); return { listed }; },
    template: '<PageBar name="Plan" /><div class="dock-ws"><nav v-if="listed" v-side-list="true" /></div>',
  }, { pinia: stores() });
  await nextTick();
  expect(control('More actions')).toBeTruthy();
  listed.value = false;
  await nextTick();
  await nextTick();
  expect(() => control('More actions')).toThrow();
});
