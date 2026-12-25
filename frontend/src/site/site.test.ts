// The pages of the website, in both languages.
import { readFileSync } from 'node:fs';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { createApp, h, type App, type Component } from 'vue';
import { createHead } from '@unhead/vue/client';
import { createPinia, setActivePinia } from 'pinia';
import { createMemoryHistory, createRouter } from 'vue-router';
import InstallPage from './InstallPage.vue';
import NotFoundPage from './NotFoundPage.vue';
import ProductPage from './ProductPage.vue';
import { INSTALL_COMMAND } from './platform';
import { usePrefsStore } from '../stores/prefs';
import { press, serve, settle } from '../../tests/page';

const README = readFileSync('../README.md', 'utf8');
const CONFIGURATION = readFileSync('../docs/guide/configuration.md', 'utf8');

let app: App;

async function open(page: Component) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: page }] });
  await router.push('/');
  app = createApp({ render: () => h(page) });
  app.use(createHead()).use(router);
  app.mount(document.body.appendChild(document.createElement('div')));
  await settle();
}

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  serve({});
});

// The components take the store of the test, so that it can change the language.
async function show(page: Component, locale: 'en' | 'zh') {
  usePrefsStore().setLocale(locale);
  await open(page);
}

afterEach(() => {
  app.unmount();
  document.body.innerHTML = '';
  document.head.innerHTML = '';
  vi.unstubAllGlobals();
});

const text = () => document.body.textContent!.replace(/\s+/g, ' ');
const description = () => document.querySelector('meta[name="description"]')?.getAttribute('content');

it('names and describes a page in the language it is read in', async () => {
  await show(InstallPage, 'en');
  expect(document.title).toBe('Download Wallfacer');
  usePrefsStore().setLocale('zh');
  await vi.waitFor(() => expect(document.title).toBe('下载 Wallfacer'));
  expect(description()).toMatch(/下载适用于/);
});

it('says in Chinese that a page is missing, and keeps it out of search engines', async () => {
  await show(NotFoundPage, 'zh');
  expect(text()).toContain('找不到页面');
  expect(text()).not.toContain('Page not found');
  await vi.waitFor(() => expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex'));
});

it('offers the command of the README on both pages', async () => {
  expect(README).toContain(INSTALL_COMMAND);
  for (const page of [ProductPage, InstallPage]) {
    await show(page, 'en');
    expect(text()).toContain(INSTALL_COMMAND);
    app.unmount();
  }
});

it('lists every option of wallfacer run that the guide lists', async () => {
  const section = CONFIGURATION.split('### wallfacer run')[1].split('\n### ')[0];
  const options = [...section.matchAll(/^\| `(-[\w-]+)`/gm)].map((m) => m[1]);
  expect(options.length).toBeGreaterThan(3);
  await show(InstallPage, 'en');
  const listed = [...document.querySelectorAll('td:first-child')].map((td) => td.textContent);
  expect(listed).toEqual(expect.arrayContaining(options));
});

it('selects the command when the browser refuses the clipboard', async () => {
  vi.stubGlobal('navigator', { ...navigator, userAgent: '', language: 'en', clipboard: { writeText: () => Promise.reject(new Error('no')) } });
  const select = vi.spyOn(Selection.prototype, 'selectAllChildren').mockImplementation(() => {});
  await show(InstallPage, 'en');
  await press('Copy');
  expect(text()).toContain('Selected, copy it now');
  expect(text()).not.toContain('Copied');
  expect(select).toHaveBeenCalledOnce();
});
