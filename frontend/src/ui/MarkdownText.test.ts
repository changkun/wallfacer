import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { afterEach, expect, it } from 'vitest';
import { show, stores } from '../../tests/page';
import MarkdownText from './MarkdownText.vue';

const style = document.createElement('style');
afterEach(() => style.remove());

it('scrolls a wide table in its own frame, and breaks no word in it', async () => {
  style.textContent = readFileSync(resolve(process.cwd(), 'src/styles/prose.css'), 'utf8');
  document.head.append(style);
  const { host } = await show(MarkdownText, { pinia: stores(), props: { text: '| Function | Does |\n|---|---|\n| `parse_entries_of_week` | reads a week |' } });
  const [table, code, head] = ['table', 'td code', 'th'].map((of) => getComputedStyle(host.querySelector(of)!));
  expect([table.display, table.maxWidth, table.overflowX, table.overflowWrap]).toEqual(['block', '100%', 'auto', 'normal']);
  expect([head.whiteSpace, code.whiteSpace]).toEqual(['nowrap', 'nowrap']);
});
