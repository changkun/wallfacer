import { expect, it } from 'vitest';
import { press, show, stores, wordsOf } from '../../tests/page';
import { hueOf } from '../lib/hue';
import ChangeSize from './ChangeSize.vue';
import EmptyPage from './EmptyPage.vue';
import MarkTile from './MarkTile.vue';
import RunStrip from './RunStrip.vue';

const draw = async (component: Parameters<typeof show>[0], props: Record<string, unknown>) => (await show(component, { pinia: stores(), props })).host.firstElementChild as HTMLElement;

it('a tile has the color of its name, and an icon or its first letter', async () => {
  const letter = await draw(MarkTile, { name: ' écrans' });
  expect(letter.textContent).toBe('É');
  expect(letter.style.background).toBe(hueOf('écrans'));
  const icon = await draw(MarkTile, { name: 'Reviewer', icon: 'eye' });
  expect([icon.textContent, !!icon.querySelector('svg')]).toEqual(['', true]);
  // What is nobody's name has no color of its own.
  expect((await draw(MarkTile, { name: 'Blank', icon: 'add', quiet: true })).style.background).toBe('');
});

it('the size of a change is a bar and its numbers', async () => {
  const bar = async (added: number, removed: number) => {
    const el = await draw(ChangeSize, { added, removed });
    return { widths: [...el.querySelectorAll<HTMLElement>('[style]')].map((part) => parseFloat(part.style.width)), words: wordsOf(el), says: el.getAttribute('aria-label') };
  };
  const [small, large, onlyAdded, almost] = [await bar(3, 1), await bar(300, 100), await bar(5, 0), await bar(4000, 1)];
  const sum = (widths: number[]) => widths.reduce((a, b) => a + b, 0);
  expect(sum(large.widths)).toBeGreaterThan(sum(small.widths));
  expect(onlyAdded.widths).toHaveLength(1);
  expect(almost.widths[1]).toBeGreaterThanOrEqual(2);
  expect([small.words, small.says]).toEqual(['+3−1', '3 lines added, 1 removed']);
});

it('the last runs are counted by how they ended', async () => {
  const strip = await draw(RunStrip, { runs: ['failed', 'done', 'wait', 'done', 'done', 'done', 'done'] });
  expect(strip.getAttribute('aria-label')).toBe('The last 6 runs: 5 done, 1 waiting');
  expect(strip.children).toHaveLength(6);
});

it('an empty page has a line and what to do', async () => {
  let pressed = 0;
  const { host } = await show({ components: { EmptyPage }, setup: () => ({ add: () => pressed++ }), template: '<EmptyPage line="No tasks yet"><button @click="add">New task</button></EmptyPage>' }, { pinia: stores() });
  expect(wordsOf(host)).toBe('No tasks yetNew task');
  await press('New task');
  expect(pressed).toBe(1);
});
