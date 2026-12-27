import { expect, it, vi } from 'vitest';
import { h } from 'vue';
import { control, key, press, settle, show, stores } from '../../tests/page';
import PageTabs from './PageTabs.vue';

const tabs = [{ id: 'one', label: 'One' }, { id: 'two', label: 'Two', also: ['zwei'] }, { id: 'three', label: 'Three' }];
const Page = () => h(PageTabs, { label: 'Page', tabs }, { default: ({ tab }: { tab: string }) => `open: ${tab}` });
const panel = () => document.querySelector('[role="tabpanel"]')!.textContent;

it('opens the tab the address names, by its name or an earlier one, and the first otherwise', async () => {
  await show(Page, { pinia: stores(), at: '/page?tab=three' });
  expect(panel()).toBe('open: three');
  document.body.innerHTML = '';
  await show(Page, { pinia: stores(), at: '/page?tab=zwei' });
  expect(panel()).toBe('open: two');
  document.body.innerHTML = '';
  await show(Page, { pinia: stores(), at: '/page?tab=nothing' });
  expect(panel()).toBe('open: one');
});

it('keeps the open tab in the address beside what else is there', async () => {
  const { router } = await show(Page, { pinia: stores(), at: '/page?days=7' });
  await press('Two');
  expect(router.currentRoute.value.query).toEqual({ days: '7', tab: 'two' });
  expect(panel()).toBe('open: two');
});

it('moves with the arrow keys and is one stop for the Tab key', async () => {
  await show(Page, { pinia: stores(), at: '/page' });
  await key(control('One'), 'ArrowLeft');
  expect(document.activeElement).toBe(control('Three'));
  await key(control('Three'), 'Home');
  expect(panel()).toBe('open: one');
  expect(['One', 'Two', 'Three'].map((n) => control(n).tabIndex)).toEqual([0, -1, -1]);
});

it('brings the open tab into sight, also one that a link leads to', async () => {
  const seen: string[] = [];
  vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function (this: Element) { seen.push(this.textContent!); });
  const { router } = await show(Page, { pinia: stores(), at: '/page?tab=three' });
  expect(seen).toEqual(['Three']);
  await router.push('/page?tab=two');
  await settle();
  expect(seen).toEqual(['Three', 'Two']);
});
