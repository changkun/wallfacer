import { expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import { GLYPH, type Glyph } from '../lib/labels';
import GroupHead from './GroupHead.vue';
import StateGlyph from './StateGlyph.vue';

const drawn = async (props: { glyph: Glyph; label?: string; share?: number }) => (await show(StateGlyph, { pinia: stores(), props })).host.querySelector('svg')!;

it('says each state by its shape and by its name', async () => {
  const shapes = new Set<string>();
  for (const glyph of Object.keys(GLYPH) as Glyph[]) {
    const svg = await drawn({ glyph });
    expect(svg.getAttribute('aria-label')).toBe(GLYPH[glyph]);
    shapes.add([...svg.querySelectorAll('circle, path')].map((part) => part.outerHTML).join());
  }
  expect(shapes.size).toBe(Object.keys(GLYPH).length);
});

it('has the word of its place, or none where that stands beside it', async () => {
  expect((await drawn({ glyph: 'done', label: 'Merged' })).querySelector('title')!.textContent).toBe('Merged');
  const silent = await drawn({ glyph: 'done', label: '' });
  expect([silent.getAttribute('aria-hidden'), silent.getAttribute('role'), silent.querySelector('title')]).toEqual(['true', null, null]);
});

it('turns while something is in the state, and is still at the head of a group with nothing in it', async () => {
  const still = async (all: string[]) => {
    const group = { id: 'progress', name: 'In progress', glyph: 'run' as const, all, shown: [] };
    return !!(await show(GroupHead, { pinia: stores(), props: { of: group, filtered: true } })).host.querySelector('.glyph__turn--still');
  };
  expect([await still([]), await still(['a task that the filter leaves out'])]).toEqual([true, false]);
  expect((await drawn({ glyph: 'run' })).querySelector('.glyph__turn--still')).toBeNull();
});

it('closes the ring as far as the work has come', async () => {
  const length = async (share: number) => parseFloat((await drawn({ glyph: 'part', share })).querySelector('[stroke-dasharray]')!.getAttribute('stroke-dasharray')!);
  expect(await length(0)).toBe(0);
  expect(await length(0.5)).toBeCloseTo(await length(1) / 2);
  expect(await length(3)).toBe(await length(1));
});
