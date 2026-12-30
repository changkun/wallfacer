import { expect, it, vi } from 'vitest';
import type { DocEntry } from '../api/types.gen';
import { speak } from '../i18n';

vi.mock('../ui/diagram/diagrams', () => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));
await speak('zh');
const { serve, show, stores } = await import('../../tests/page');
const { default: LocalDocsPage } = await import('./LocalDocsPage.vue');

const LIST: DocEntry[] = [
  { slug: 'guide/board', title: '看板', category: 'guide', section: '使用', order: 1 },
  { slug: 'internals/internals', title: 'Internals', category: 'internals', order: 0 },
];
const PAGES: Record<string, string> = {
  'guide/board': '# Board\n\nText.\n\n## The Filter\n\n## Columns\n',
  'guide/board?lang=zh': '# 看板\n\n正文。\n\n## 筛选\n\n## 列\n',
  'internals/internals': '# Internals\n\nOne part.\n',
  'internals/internals?lang=zh': '# Internals\n\nOne part.\n',
};
const start = () => serve({
  'GET /api/docs': (_: unknown, url: URL) => (url.search === '?lang=zh' ? LIST : []),
  'GET /api/docs/{slug...}': (_: unknown, url: URL) => new Response(PAGES[url.pathname.replace('/api/docs/', '') + url.search]),
});

it('come in the language of the console, and a link to a section finds the same one', async () => {
  const scrolledTo: string[] = [];
  Element.prototype.scrollIntoView = function (this: Element) { scrolledTo.push(this.id); };
  start();
  await show(LocalDocsPage, { pinia: stores(), at: '/docs/guide/board#columns' });
  expect(document.querySelector('h1')!.textContent).toBe('看板');
  expect(scrolledTo).toContain('columns');
  expect([...document.querySelectorAll('.docs__text h2')].map((h) => `${h.id} ${h.textContent}`)).toEqual(['the-filter 筛选', 'columns 列']);
});

it('come in English where there is no other page', async () => {
  start();
  await show(LocalDocsPage, { pinia: stores(), at: '/docs/internals/internals' });
  expect(document.querySelector('h1')!.textContent).toBe('Internals');
  expect(document.querySelector('.docs__text')!.textContent).toContain('One part.');
});
