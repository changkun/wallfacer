import { beforeEach, expect, it, vi } from 'vitest';
import { aDrawing, drawWith, policyOf } from '../../../tests/diagrams';
import { show, stores } from '../../../tests/page';
import type { Look } from './frames';

const SOURCE = 'flowchart LR\n  A["<img src=\'https://elsewhere.example/a.png\'>"] --> B';
const TEXT = `\`\`\`mermaid\n${SOURCE}\n\`\`\``;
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
  drawWith(() => Promise.resolve(aDrawing));
  await say(TEXT);
  expect(shown()).toHaveLength(1);
  expect(frames()).toHaveLength(2); // the other one drew it
  for (const frame of frames()) {
    expect(policyOf(frame, 'default-src')).toBe("'none'");
    expect(policyOf(frame, 'img-src')).toBe('data:');
  }
  // In the page itself its pictures would be loaded.
  expect(document.querySelector('svg:not(.app-icon), img')).toBeNull();
});

it('shows the pictures in a diagram of a file, as the rest of the file does', async () => {
  drawWith(() => Promise.resolve(aDrawing));
  await openFile();
  expect(frames().map((frame) => policyOf(frame, 'img-src'))).toEqual([`data: ${location.origin} https:`, `data: ${location.origin} https:`]);
});

it('runs no script in the frame that shows a diagram', async () => {
  drawWith(() => Promise.resolve(aDrawing));
  await openFile();
  expect(shown()[0].getAttribute('sandbox')).toBe('allow-same-origin');
  expect(policyOf(shown()[0], 'script-src')).toBeUndefined();
});

it('gives a diagram its room before its frame has loaded', async () => {
  drawWith(() => Promise.resolve(aDrawing));
  await say(TEXT);
  expect(shown()[0].style.width).toBe('300px');
  expect(shown()[0].style.aspectRatio.replaceAll(' ', '')).toBe('300/100');
});

it('has a quiet box in place of a diagram until it is drawn, which is as large as the diagram the next time', async () => {
  let finish = () => {};
  drawWith(() => new Promise((resolve) => { finish = () => resolve(aDrawing); }));
  const { enhanceMermaid } = await import('./diagrams');
  const text = () => {
    const page = document.createElement('article');
    page.innerHTML = '<div class="mermaid-block"><pre class="mermaid-src"></pre></div>';
    page.querySelector('pre')!.textContent = SOURCE;
    document.body.append(page);
    return { page, room: () => page.querySelector<HTMLElement>('.mermaid-room'), source: page.querySelector('pre')!, drawing: enhanceMermaid(page) };
  };
  const first = text();
  expect([first.source.hidden, !!first.room(), first.room()?.style.width]).toEqual([true, true, '']);
  await vi.waitFor(() => { finish(); expect(first.page.querySelector('.mermaid-rendered')).not.toBeNull(); });
  expect([first.source.hidden, first.room()]).toEqual([true, null]);

  const again = text();
  expect([again.room()?.style.width, again.room()?.style.aspectRatio.replaceAll(' ', '')]).toEqual(['300px', '300/100']);
  await vi.waitFor(() => { finish(); expect(again.room()).toBeNull(); });
});

it('leaves the source of what is no diagram', async () => {
  drawWith(() => Promise.resolve(null));
  const said = await say(TEXT);
  expect(shown()).toEqual([]);
  expect(said.textContent).toContain('flowchart LR');
  expect(said.querySelector('.mermaid-error')).not.toBeNull();
  expect(said.querySelector<HTMLElement>('.mermaid-src')!.hidden).toBe(false);
});

it('draws a diagram again in the colors of a new theme', async () => {
  const looks: Look[] = [];
  drawWith((_code, look) => { looks.push(look); return Promise.resolve({ ...aDrawing, svg: `<svg><text>${look.ink}</text></svg>` }); });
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
  drawWith(() => Promise.resolve(aDrawing));
  await say(TEXT);
  expect(shown()).toHaveLength(1);
  log.mockRestore();
});
