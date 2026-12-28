import { beforeEach, expect, it, vi } from 'vitest';
import { drawWith, policyOf } from '../../../tests/diagrams';
import { show, stores } from '../../../tests/page';
import type { Drawn, Look } from './frames';

const SOURCE = 'flowchart LR\n  A["<img src=\'https://elsewhere.example/a.png\'>"] --> B';
const TEXT = `\`\`\`mermaid\n${SOURCE}\n\`\`\``;
const drawn: Drawn = { svg: '<svg viewBox="0 0 320 80"><text>A to B</text></svg>', width: 320, height: 80 };
const frames = () => [...document.querySelectorAll('iframe')];
const shown = () => [...document.querySelectorAll<HTMLIFrameElement>('iframe[title="Diagram"]')];

// The frame that draws is made once for the page, so each test has modules of its own.
beforeEach(() => { vi.resetModules(); });

async function say(text: string) {
  const { default: MarkdownText } = await import('../MarkdownText.vue');
  const { host } = await show(MarkdownText, { pinia: stores(), props: { text } });
  await vi.waitFor(() => expect(host.querySelector('.mermaid-rendered, .mermaid-error')).not.toBeNull());
  return host;
}
/** The page of a file; lib/markdown.test.ts says how a diagram stands in it. */
async function openFile() {
  const { enhanceMermaid } = await import('./diagrams');
  const page = document.createElement('article');
  page.innerHTML = '<div class="mermaid-block" data-pictures="any"><pre class="mermaid-src"></pre></div>';
  page.querySelector('pre')!.textContent = SOURCE;
  document.body.append(page);
  await enhanceMermaid(page);
}

it('asks no other website for the pictures in a diagram that somebody wrote', async () => {
  drawWith(() => Promise.resolve(drawn));
  await say(TEXT);
  expect(shown()).toHaveLength(1);
  expect(frames()).toHaveLength(2); // the other one drew it
  for (const frame of frames()) {
    expect(policyOf(frame, 'default-src')).toBe("'none'");
    expect(policyOf(frame, 'img-src')).toBe('data:');
  }
  // In the page itself its pictures would be loaded.
  expect(document.querySelector('svg, img')).toBeNull();
});

it('shows the pictures in a diagram of a file, as the rest of the file does', async () => {
  drawWith(() => Promise.resolve(drawn));
  await openFile();
  expect(frames().map((frame) => policyOf(frame, 'img-src'))).toEqual([`data: ${location.origin} https:`, `data: ${location.origin} https:`]);
});

it('runs no script in the frame that shows a diagram', async () => {
  drawWith(() => Promise.resolve(drawn));
  await openFile();
  expect(shown()[0].getAttribute('sandbox')).toBe('allow-same-origin');
  expect(policyOf(shown()[0], 'script-src')).toBeUndefined();
});

it('gives a diagram its room before its frame has loaded', async () => {
  drawWith(() => Promise.resolve(drawn));
  await say(TEXT);
  expect(shown()[0].style.width).toBe('320px');
  expect(shown()[0].style.aspectRatio.replaceAll(' ', '')).toBe('320/80');
});

it('leaves the source of what is no diagram', async () => {
  drawWith(() => Promise.resolve(null));
  const said = await say(TEXT);
  expect(shown()).toEqual([]);
  expect(said.textContent).toContain('flowchart LR');
  expect(said.querySelector('.mermaid-error')).not.toBeNull();
});

it('draws a diagram again in the colors of a new theme', async () => {
  const looks: Look[] = [];
  drawWith((_code, look) => { looks.push(look); return Promise.resolve({ ...drawn, svg: `<svg><text>${look.ink}</text></svg>` }); });
  const { style } = document.documentElement;
  style.setProperty('--ink', '#111111');
  await say(TEXT);
  const { reinitMermaidTheme } = await import('./diagrams');
  style.setProperty('--ink', '#eeeeee');
  await reinitMermaidTheme();
  style.removeProperty('--ink');
  expect(looks.map((look) => look.ink)).toEqual(['#111111', '#eeeeee']);
  expect(shown()).toHaveLength(1);
  expect(shown()[0].srcdoc).toContain('#eeeeee');
});

it('tries again when the code that draws was not loaded', async () => {
  const log = vi.spyOn(console, 'error').mockImplementation(() => {});
  const first = await say(TEXT);
  expect(first.textContent).toContain('flowchart LR');
  expect(frames()).toEqual([]);
  expect(log).toHaveBeenCalledOnce();
  drawWith(() => Promise.resolve(drawn));
  await say(TEXT);
  expect(shown()).toHaveLength(1);
  log.mockRestore();
});
