import { expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { useRoute } from 'vue-router';
import { control, press, settle, show, stores, windowIs } from '../../tests/page';
import { useOneThing, wayBack } from './bar';
import PageList from './PageList.vue';

const to = (id: string) => ({ path: '/book', query: { page: id } });
const GROUPS = [
  { name: 'Begin', entries: [{ id: 'one', label: 'One', to: to('one') }, { id: 'two', label: 'Two', to: to('two') }] },
  { name: 'Go on', entries: [{ id: 'three', label: 'Three', to: to('three') }] },
];
const Book = defineComponent(() => {
  const route = useRoute();
  return () => h(PageList, { label: 'Book', home: '/book', groups: GROUPS, open: String(route.query.page ?? 'one'), chosen: !!route.query.page }, {
    default: ({ listed }: { listed: boolean }) => (listed ? '' : [`open: ${route.query.page ?? 'one'}`]),
  });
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
  const { host } = await show({ render: () => h(PageList, { label: 'Book', home: '/book', open: 'three', chosen: true, groups }, { default: () => '' }) }, { pinia: stores() });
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

it('opens the first part beside the names while none is chosen', async () => {
  const { host } = await show(Book, { pinia: stores(), at: '/book' });
  expect(host.textContent).toContain('open: one');
  expect(current()).toEqual(['One']);
});

it('has the names first on a narrow page, then what is chosen with a way back', async () => {
  windowIs(390);
  const { host, router } = await show(Book, { pinia: stores(), at: '/book' });
  expect(current()).toEqual([]);
  expect(host.textContent).not.toContain('open:');
  await press('Three', list());
  expect(host.textContent).toContain('open: three');
  expect(list()).toBeNull();
  expect(wayBack.value).toEqual({ label: 'Book', to: '/book' });
  await router.push('/book');
  await settle();
  expect(list()).toBeTruthy();
  expect(wayBack.value).toBeUndefined();
});

it('has the way back itself where only the page is narrow and not the window', async () => {
  windowIs(390);
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  const { host } = await show(Book, { pinia: stores(), at: '/book?page=two' });
  await press('Book', host);
  expect(list()).toBeTruthy();
});

it('leaves the way back to a part that has opened something in its own place', async () => {
  windowIs(390);
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }));
  const Opened = defineComponent(() => { useOneThing(() => ({ label: 'Two', to: '/book?page=two', over: true })); return () => 'the thing'; });
  await show({ render: () => h(PageList, { label: 'Book', home: '/book', groups: GROUPS, open: 'two', chosen: true }, { default: () => h(Opened) }) }, { pinia: stores(), at: '/book?page=two' });
  expect(wayBack.value).toMatchObject({ label: 'Two' });
  expect(() => control('Book')).toThrow();
});
