import { expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { useRoute } from 'vue-router';
import { control, press, show, stores, windowIs } from '../../tests/page';
import PageList from './PageList.vue';

const to = (id: string) => ({ path: '/book', query: { page: id } });
const GROUPS = [
  { name: 'Begin', entries: [{ id: 'one', label: 'One', to: to('one') }, { id: 'two', label: 'Two', to: to('two') }] },
  { name: 'Go on', entries: [{ id: 'three', label: 'Three', to: to('three') }] },
];
const Book = defineComponent(() => {
  const route = useRoute();
  return () => h(PageList, { label: 'Book', choice: 'Page of the book', groups: GROUPS, open: String(route.query.page) }, { default: () => `open: ${route.query.page}` });
});
const list = () => document.querySelector<HTMLElement>('nav[aria-label="Book"]')!;
const current = () => [...list().querySelectorAll('[aria-current="page"]')].map((a) => a.textContent);

it('has the names in groups and says which one is open', async () => {
  await show(Book, { pinia: stores(), at: '/book?page=two' });
  expect([...list().querySelectorAll('section')].map((s) => [s.getAttribute('aria-label'), ...[...s.querySelectorAll('a')].map((a) => a.textContent)]))
    .toEqual([['Begin', 'One', 'Two'], ['Go on', 'Three']]);
  expect(current()).toEqual(['Two']);
});

it('marks a group that is about something with a name of its own, which may be that of another group', async () => {
  const entries = GROUPS[1].entries;
  const groups = [{ name: 'Begin', entries: [] }, { name: 'Begin', mark: 'Begin', entries }];
  const { host } = await show({ render: () => h(PageList, { label: 'Book', choice: 'Page of the book', open: 'three', groups }, { default: () => '' }) }, { pinia: stores() });
  expect([...host.querySelectorAll('section')].map((s) => !!s.querySelector('.mark-tile'))).toEqual([false, true]);
});

it('opens another part at its top, and the way back leads to the last one', async () => {
  const scrolled = vi.fn();
  Element.prototype.scrollTo = scrolled as typeof Element.prototype.scrollTo;
  const { host, router } = await show(Book, { pinia: stores(), at: '/book?page=one' });
  expect(control('Three', list()).getAttribute('href')).toBe('/book?page=three');
  await press('Three', list());
  expect(host.textContent).toContain('open: three');
  expect(scrolled).toHaveBeenCalledWith({ top: 0 });
  router.back();
  await vi.waitFor(() => expect(current()).toEqual(['One']));
});

it('has the same names in a choice for a narrow page', async () => {
  windowIs(390);
  const { host } = await show(Book, { pinia: stores(), at: '/book?page=one' });
  expect(list()).toBeNull();
  await press('Page of the book');
  const options = document.querySelector('[role="listbox"]')!;
  await press(/^Three/, options);
  expect(host.textContent).toContain('open: three');
  await press('Page of the book');
  expect(control(/^Three/, document.querySelector('[role="listbox"]')!).getAttribute('aria-selected')).toBe('true');
});
