import { afterEach, expect, it, vi } from 'vitest';
import { ref } from 'vue';
import { settle, show, stores } from '../../tests/page';
import TabLine, { type Tab } from './TabLine.vue';

afterEach(() => { vi.restoreAllMocks(); });

it('shows at which edge a row of tabs goes on, also when the row gets longer', async () => {
  const tabs = ref<Tab[]>([{ id: 'a', label: 'Overview' }, { id: 'b', label: 'Activity' }]);
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(250);
  vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(() => tabs.value.length * 100);
  const Page = { components: { TabLine }, setup: () => ({ tabs }), template: '<TabLine label="Parts" :tabs="tabs" model-value="a" />' };
  const { host } = await show(Page, { pinia: stores() });
  const row = host.querySelector<HTMLElement>('[role="tablist"]')!;
  expect(row.dataset.goesOn).toBeUndefined();
  tabs.value = [...tabs.value, { id: 'c', label: 'Changes' }];
  await settle();
  expect(row.dataset.goesOn).toBe('right');
  row.scrollLeft = 50;
  row.dispatchEvent(new Event('scroll'));
  expect(row.dataset.goesOn).toBe('left');
});
