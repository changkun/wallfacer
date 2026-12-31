import { expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import { seen } from '../../tests/seenSize';
import LogoMark from './LogoMark.vue';
import { LOGOS, type LogoName } from './logos';

it.each(Object.entries(LOGOS))('the logo %s is well-formed', (_name, { art }) => {
  const doc = new DOMParser().parseFromString(`<svg xmlns="http://www.w3.org/2000/svg">${art}</svg>`, 'image/svg+xml');
  expect(doc.querySelector('parsererror')).toBeNull();
  expect(doc.querySelector('path, circle, image')).not.toBeNull();
});

const drawn = Object.entries(LOGOS).filter(([, { art }]) => !art.includes('<image'));
it.each(drawn)('the logo %s looks as large as the others and stands in the middle', (name, { art, box }) => {
  // Its lines are thin and it is wide, so it leaves its box at both sides, and is a little larger.
  const isBand = name === 'latere';
  const [left, top, side, height] = box.split(' ').map(Number);
  const { size, width, height: tall, middle } = seen(art);
  expect(height).toBe(side);
  expect(Math.max(width, tall)).toBeLessThanOrEqual(side + (isBand ? 3.6 : 0.05)); // nothing else is cut off
  const fills = !isBand && Math.max(width, tall) > side - 0.1; // it cannot grow further
  expect((24 * size) / side).toBeGreaterThan(fills ? 16.4 : 18.4);
  expect((24 * size) / side).toBeLessThan(isBand ? 19.8 : 18.8);
  expect(left + side / 2).toBeCloseTo(middle[0], 1);
  expect(top + side / 2).toBeCloseTo(middle[1], 1);
});

it('is named by what it stands for, and silent beside a name', async () => {
  const mark = async (props: { name: LogoName; label?: string; plain?: boolean }) => (await show(LogoMark, { pinia: stores(), props })).host.querySelector('svg')!;
  expect((await mark({ name: 'github' })).getAttribute('aria-label')).toBe('GitHub');
  expect((await mark({ name: 'several' })).getAttribute('aria-label')).toBe('Other providers');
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
