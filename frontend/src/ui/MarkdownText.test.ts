import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, expect, it, vi } from 'vitest';
import { show, stores } from '../../tests/page';
import MarkdownText from './MarkdownText.vue';

const style = document.createElement('style');
afterEach(() => { style.remove(); vi.restoreAllMocks(); });

it('scrolls a wide table in its own frame, and breaks no word in it', async () => {
  style.textContent = readFileSync(resolve(process.cwd(), 'src/styles/prose.css'), 'utf8');
  document.head.append(style);
  const { host } = await show(MarkdownText, { pinia: stores(), props: { text: '| Function | Does |\n|---|---|\n| `parse_entries_of_week` | reads a week |' } });
  const [table, code, head] = ['table', 'td code', 'th'].map((of) => getComputedStyle(host.querySelector(of)!));
  expect([table.display, table.maxWidth, table.overflowX, table.overflowWrap]).toEqual(['block', '100%', 'auto', 'normal']);
  expect([head.whiteSpace, code.whiteSpace]).toEqual(['nowrap', 'nowrap']);
});

it('shows that a wide table goes on until it is scrolled to its end', async () => {
  let width = 300;
  vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(() => 500);
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => width);
  const text = '| Function | Does |\n|---|---|\n| parse | reads a week |';
  const { host } = await show(MarkdownText, { pinia: stores(), props: { text } });
  const table = host.querySelector('table')!;
  const goesOn = () => table.hasAttribute('data-goes-on');
  expect(goesOn()).toBe(true);
  table.scrollLeft = 200;
  table.dispatchEvent(new Event('scroll'));
  expect(goesOn()).toBe(false);
  width = 500;
  await show(MarkdownText, { pinia: stores(), props: { text } });
  expect(document.querySelector('[data-goes-on]')).toBeNull();
});
