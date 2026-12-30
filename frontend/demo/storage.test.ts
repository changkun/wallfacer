import { afterEach, expect, it } from 'vitest';
import { PageStorage, replaceStorage } from './storage';

const own = { local: window.localStorage, session: window.sessionStorage };
afterEach(() => {
  Object.defineProperty(window, 'localStorage', { value: own.local, configurable: true });
  Object.defineProperty(window, 'sessionStorage', { value: own.session, configurable: true });
  history.replaceState(null, '', '/');
});

it('keeps nothing but the language, which stands in the address for the next load', () => {
  history.replaceState(null, '', '/demo/?story=ask&lang=en#/inbox');
  replaceStorage();
  expect(localStorage).toBeInstanceOf(PageStorage);
  localStorage.setItem('wallfacer-theme', 'dark');
  expect(location.search).toBe('?story=ask&lang=en');
  localStorage.setItem('wallfacer-language', 'zh');
  expect(`${location.search}${location.hash}`).toBe('?story=ask&lang=zh#/inbox');
  localStorage.removeItem('wallfacer-language');
  expect(`${location.search}${location.hash}`).toBe('?story=ask#/inbox');
});
