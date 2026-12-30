import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocEntry } from '../api/types.gen';
import { alerts, control, press, Refusal, serve, settle, show, stores, windowIs, type Answers } from '../../tests/page';
import { wayBack } from '../ui/bar';
import LocalDocsPage from './LocalDocsPage.vue';
import { docPage, headingRead } from './page';

const { enhanceMermaid, watchThemeReinit } = vi.hoisted(() => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));
vi.mock('../ui/diagram/diagrams', () => ({ enhanceMermaid, watchThemeReinit }));

const LIST: DocEntry[] = [
  { slug: 'guide/getting-started', title: 'Getting Started', category: 'guide', section: 'Get Started', order: 1 },
  { slug: 'guide/board', title: 'Board', category: 'guide', section: 'Use Wallfacer', order: 3 },
  { slug: 'internals/internals', title: 'Internals', category: 'internals', order: 0 },
];
const PAGES: Record<string, string> = {
  'guide/getting-started': '# Getting Started\n\nSee [the filter](board.md#the-filter), [the parts](../internals/internals.md) and [the end](#end).\n\n## Start\n\nx\n\n## End\n',
  'guide/board': '# Board\n\nText.\n\n## Columns\n\n### The Filter\n\n```mermaid\ngraph TD; A-->B;\n```\n',
  'internals/internals': '# Internals\n\nOne part.\n',
};
let pinia: ReturnType<typeof stores>;
let scrolledTo: string[];
beforeEach(() => {
  pinia = stores();
  enhanceMermaid.mockClear();
  scrolledTo = [];
  Element.prototype.scrollIntoView = function (this: Element) { scrolledTo.push(this.id); };
});
const start = <Call extends string>(more?: Answers<Call>) => serve({
  'GET /api/docs': LIST,
  'GET /api/docs/{slug...}': (_: unknown, url: URL) => new Response(PAGES[url.pathname.replace('/api/docs/', '')]),
}, more);
const heading = () => document.querySelector('h1')!.textContent;
const list = () => document.querySelector<HTMLElement>('nav[aria-label="Docs"]')!;
const marked = () => document.querySelector('nav[aria-label="Contents"] [aria-current]')?.textContent;

describe('the docs', () => {
  it('open with the first page and list the others by section, without numbers', async () => {
    start();
    await show(LocalDocsPage, { pinia, at: '/docs' });
    expect(heading()).toBe('Getting Started');
    expect([...list().querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['Get Started', 'Use Wallfacer', 'Technical reference']);
    expect([...list().querySelectorAll('a')].map((a) => a.textContent)).toEqual(['Getting Started', 'Board', 'Internals']);
    expect(list().querySelector('[aria-current="page"]')!.textContent).toBe('Getting Started');
  });

  it('follow a link to a section of another page', async () => {
    start();
    const { router } = await show(LocalDocsPage, { pinia, at: '/docs/guide/getting-started' });
    await press('the filter');
    expect(router.currentRoute.value.fullPath).toBe('/docs/guide/board#the-filter');
    expect(heading()).toBe('Board');
    expect(scrolledTo).toContain('the-filter');
    expect(marked()).toBe('The Filter');
  });

  it('go to the section that the address names', async () => {
    start();
    await show(LocalDocsPage, { pinia, at: '/docs/guide/board#the-filter' });
    expect(scrolledTo).toContain('the-filter');
  });

  it('go to a section of the same page, from the text and from the contents', async () => {
    start();
    const { router } = await show(LocalDocsPage, { pinia, at: '/docs/guide/getting-started' });
    await press('the end');
    expect(router.currentRoute.value.hash).toBe('#end');
    expect(marked()).toBe('End');
    await press('Start', document.querySelector('nav[aria-label="Contents"]')!);
    expect(scrolledTo.at(-1)).toBe('start');
    expect(marked()).toBe('Start');
  });

  it('say that a page does not exist, with a way to the first one', async () => {
    start({ 'GET /api/docs/guide/nothing': new Refusal(404, 'No such page.', 'doc_not_found') });
    await show(LocalDocsPage, { pinia, at: '/docs/guide/nothing' });
    expect(heading()).toBe('Page not found');
    expect(alerts()).toEqual([]);
    await press('Open guide');
    expect(heading()).toBe('Getting Started');
  });

  it('say why a page cannot be loaded, and try again', async () => {
    let fails = true;
    start({ 'GET /api/docs/guide/board': () => (fails ? new Refusal(500, 'The disk is gone.') : new Response(PAGES['guide/board'])) });
    await show(LocalDocsPage, { pinia, at: '/docs/guide/board' });
    expect(alerts()[0]).toContain('The page could not be loaded. The disk is gone.');
    fails = false;
    await press('Retry');
    expect(alerts()).toEqual([]);
    expect(document.querySelector('article')!.textContent).toContain('Text.');
  });

  it('show the page that was asked for last', async () => {
    let answer = () => {};
    start({ 'GET /api/docs/guide/board': () => new Promise((done) => { answer = () => done(new Response(PAGES['guide/board'])); }) });
    const { router } = await show(LocalDocsPage, { pinia, at: '/docs/guide/board' });
    await router.push('/docs/internals/internals');
    await settle();
    answer();
    await settle();
    expect(document.querySelector('article')!.textContent).toContain('One part.');
  });

  it('lead to the pages before and after', async () => {
    start();
    await show(LocalDocsPage, { pinia, at: '/docs/guide/board' });
    const next = document.querySelector<HTMLElement>('nav[aria-label="Next pages"]')!;
    expect([...next.querySelectorAll('a')].map((a) => a.textContent)).toEqual(['Getting Started', 'Internals']);
    await press('Internals', next);
    expect(heading()).toBe('Internals');
  });

  it('draw the diagrams of a page', async () => {
    start();
    await show(LocalDocsPage, { pinia, at: '/docs/guide/board' });
    expect((enhanceMermaid.mock.calls.at(-1)![0] as HTMLElement).querySelector('.mermaid-block')).not.toBeNull();
    expect(watchThemeReinit).toHaveBeenCalled();
  });

  it('begin with the list of the pages on a phone, and a page has the way back to it', async () => {
    windowIs(390);
    start();
    const { router } = await show(LocalDocsPage, { pinia, at: '/docs' });
    expect(document.querySelector('h1'), 'the bar has the name').toBeNull();
    expect(() => control('Contents')).toThrow();
    await press('Board', list());
    expect(heading()).toBe('Board');
    expect(list()).toBeNull();
    expect(wayBack.value).toEqual({ label: 'Docs', to: '/docs' });
    await press('Contents');
    await press('The Filter', document.querySelector('[role="menu"]')!);
    expect(scrolledTo.at(-1)).toBe('the-filter');
    await router.push('/docs');
    await settle();
    expect(list()).toBeTruthy();
  });
});

describe('a page', () => {
  const links = (text: string, slug = 'guide/usage') => [...docPage(text, slug).html.matchAll(/href="([^"]*)"/g)].map((m) => m[1]);
  it('has the console’s address for each other page, and leaves the other links', () => {
    expect(links('[a](board.md) [b](./board.md#x) [c](../internals/y.md) [d](#z) [e](https://x.org/a.md) [f](mailto:a@b.c) [g](../../README.md)'))
      .toEqual(['/docs/guide/board', '/docs/guide/board#x', '/docs/internals/y', '#z', 'https://x.org/a.md', 'mailto:a@b.c', '../../README.md']);
  });
  it('has in another language the sections of the English one, the links to the same pages and its own pictures', () => {
    const english = '# Board\n\n## Columns\n\n### The Filter\n\n## Columns\n\n## Late\n';
    const { title, html, contents } = docPage('# 看板\n\n[计划](plan.md#states) [自己](#columns) [参考](../../internals/y.md) ![图](images/board.png)\n\n## 列\n\n### 筛选\n\n## 列\n\n## 后来\n\n## More\n', 'guide/board', { language: 'zh', english });
    expect(title).toBe('看板');
    expect(contents.map((h) => `${h.id} ${h.text}`)).toEqual(['columns 列', 'the-filter 筛选', 'columns-1 列', 'late 后来', 'more More']);
    expect([...html.matchAll(/href="([^"]*)"/g)].map((m) => m[1])).toEqual(['/docs/guide/plan#states', '#columns', '/docs/internals/y']);
    expect(html).toContain('/api/docs-asset/guide/zh/images/board.png');
  });
  it('takes its title from the first line', () => {
    expect(docPage('# One\n\nText', 'a/b')).toMatchObject({ title: 'One', contents: [] });
    expect(docPage('Text', 'a/b').html).toContain('Text');
  });
});

describe('the section that is read', () => {
  // A page of 3000 px in a window of 1000 px, so it scrolls by 2000 px at most.
  const read = (scrolled: number, tops = [100, 600, 1500, 2700, 2900]) => headingRead(tops, scrolled, 1000, 3000);
  it('is the last that has passed the top, or the first', () => {
    expect(read(0)).toBe(0);
    expect(read(400)).toBe(0);
    expect(read(530)).toBe(1);
  });
  it('is the last one at the end of the page', () => expect(read(2000)).toBe(4));
  it('gives every section its turn', () => {
    expect(new Set(Array.from({ length: 2001 }, (_, y) => read(y)))).toEqual(new Set([0, 1, 2, 3, 4]));
  });
  it('is the first on a page that does not scroll', () => expect(headingRead([100, 200], 0, 1000, 900)).toBe(0));
});
