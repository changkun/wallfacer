import { afterEach, expect, it, vi } from 'vitest';
import { h } from 'vue';
import { control, key, press, settle, show, stores } from '../../tests/page';
import PageTabs from './PageTabs.vue';

afterEach(() => { vi.unstubAllGlobals(); });

const tabs = [{ id: 'one', label: 'One' }, { id: 'two', label: 'Two' }, { id: 'three', label: 'Three' }];
const Page = () => h(PageTabs, { label: 'Page', tabs }, { default: ({ tab }: { tab: string }) => `open: ${tab}` });
const panel = () => document.querySelector('[role="tabpanel"]')!.textContent;

it('opens the tab the address names, and the first otherwise', async () => {
  await show(Page, { pinia: stores(), at: '/page?tab=three' });
  expect(panel()).toBe('open: three');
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

it('brings the open tab into sight, also one that a link leads to, and leaves the page where it is', async () => {
  const page = vi.spyOn(Element.prototype, 'scrollIntoView');
  // Three tabs as wide as the window that shows them.
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const bar = this.closest('[role="tablist"]')!;
    return new DOMRect(this === bar ? 0 : [...bar.children].indexOf(this) * 100 - bar.scrollLeft, 0, 100, 28);
  });
  const { router } = await show(Page, { pinia: stores(), at: '/page?tab=three' });
  const bar = control('Three').parentElement!;
  expect(bar.scrollLeft).toBe(200);
  await router.push('/page?tab=two');
  await settle();
  expect(bar.scrollLeft).toBe(100);
  expect(page).not.toHaveBeenCalled();
});

it('has the open tab in sight also when the line of tabs gets narrower after that', async () => {
  let measured = () => {};
  vi.stubGlobal('ResizeObserver', class {
    constructor(on: () => void) { measured = on; }
    observe() {}
    disconnect() {}
  });
  let tab = 60;
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => tab * 2);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const bar = this.closest('[role="tablist"]')!;
    return new DOMRect(this === bar ? 0 : [...bar.children].indexOf(this) * tab - bar.scrollLeft, 0, tab, 28);
  });
  await show(Page, { pinia: stores(), at: '/page?tab=three' });
  const bar = control('Three').parentElement!;
  expect(bar.scrollLeft).toBe(120);
  tab = 40;
  bar.scrollLeft = 0;
  measured();
  await settle();
  expect(bar.scrollLeft).toBe(80);
});
