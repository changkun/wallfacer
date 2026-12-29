import { expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import { GLYPH, type Glyph } from '../lib/labels';
import StateGlyph from './StateGlyph.vue';

const drawn = async (props: { glyph: Glyph; label?: string; share?: number }) => (await show(StateGlyph, { pinia: stores(), props })).host.querySelector('svg')!;

it('says each state by its shape and by its name', async () => {
  const shapes = new Set<string>();
  for (const glyph of Object.keys(GLYPH) as Glyph[]) {
    const svg = await drawn({ glyph });
    expect(svg.getAttribute('aria-label')).toBe(GLYPH[glyph]);
    svg.querySelector('title')!.remove();
    shapes.add(svg.innerHTML.replace(/v-\d+/g, ''));
  }
  expect(shapes.size).toBe(Object.keys(GLYPH).length);
});

it('has the word of its place, or none where that stands beside it', async () => {
  expect((await drawn({ glyph: 'done', label: 'Merged' })).querySelector('title')!.textContent).toBe('Merged');
  const silent = await drawn({ glyph: 'done', label: '' });
  expect([silent.getAttribute('aria-hidden'), silent.getAttribute('role'), silent.querySelector('title')]).toEqual(['true', null, null]);
});

it('fills the brick as far as the work has come', async () => {
  const width = async (share: number) => Number((await drawn({ glyph: 'part', share })).querySelector('g rect')!.getAttribute('width'));
  expect(await width(0)).toBe(0);
  expect(await width(0.5)).toBe(await width(1) / 2);
  expect(await width(3)).toBe(await width(1));
});

it('is a brick, wider than it is high, at every size', async () => {
  const svg = (await show(StateGlyph, { pinia: stores(), props: { glyph: 'done', size: 12 } })).host.querySelector('svg')!;
  expect([svg.getAttribute('width'), svg.getAttribute('height')]).toEqual(['19.5', '10.5']);
});
