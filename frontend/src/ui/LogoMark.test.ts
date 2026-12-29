import { expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import LogoMark from './LogoMark.vue';
import { LOGOS, type LogoName } from './logos';

it.each(Object.entries(LOGOS))('the logo %s is well-formed', (_name, { art }) => {
  const doc = new DOMParser().parseFromString(`<svg xmlns="http://www.w3.org/2000/svg">${art}</svg>`, 'image/svg+xml');
  expect(doc.querySelector('parsererror')).toBeNull();
  expect(doc.querySelector('path, circle, image')).not.toBeNull();
});

it('is named by what it stands for, and silent beside a name', async () => {
  const mark = async (props: { name: LogoName; label?: string; plain?: boolean }) => (await show(LogoMark, { pinia: stores(), props })).host.querySelector('svg')!;
  expect((await mark({ name: 'github' })).getAttribute('aria-label')).toBe('GitHub');
  const model = await mark({ name: 'claude', label: 'Opus <5> & more' });
  expect([model.getAttribute('aria-label'), model.querySelector('title')!.textContent]).toEqual(['Opus <5> & more', 'Opus <5> & more']);
  const plain = await mark({ name: 'claude', plain: true });
  expect([plain.getAttribute('aria-hidden'), plain.querySelector('title')]).toEqual(['true', null]);
});

it('can stand twice on a page without an ID that both have', async () => {
  const { host } = await show({ components: { LogoMark }, template: '<p><LogoMark name="gemini" /><LogoMark name="gemini" /></p>' }, { pinia: stores() });
  const ids = [...host.querySelectorAll('[id]')].map((el) => el.id);
  expect(new Set(ids).size).toBe(ids.length);
  expect(ids.length).toBeGreaterThan(2);
  for (const used of host.innerHTML.matchAll(/url\(#([^)]+)\)/g)) expect(ids).toContain(used[1]);
});
