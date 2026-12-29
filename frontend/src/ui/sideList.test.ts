// The bar over a page with a list at its side: the name of the page stands above the list, and
// the ground of the bar begins where the list ends.
import { afterEach, expect, test, vi } from 'vitest';
import { nextTick, ref } from 'vue';
import { show, stores } from '../../tests/page';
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
