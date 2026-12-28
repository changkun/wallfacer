// What runs in the frame that draws. Mermaid needs the measures of a real browser, so it is stood in for.
import { beforeAll, beforeEach, expect, it, vi } from 'vitest';
import type { Draw, DrawingWindow } from './frames';

const mermaid = vi.hoisted(() => ({ initialize: vi.fn(), parse: vi.fn(), render: vi.fn() }));
vi.mock('mermaid', () => ({ default: mermaid }));

const look = { theme: { theme: 'base' }, ink: '#eeeeee', ground: '#111111' };
let draw: Draw;

beforeAll(async () => {
  Object.defineProperty(document, 'fonts', { configurable: true, value: { load: () => Promise.reject(new Error('not there')) } });
  await import('./inside');
  draw = (window as DrawingWindow).draw!;
});
beforeEach(() => {
  vi.clearAllMocks();
  mermaid.parse.mockResolvedValue({ diagramType: 'flowchart-v2' });
  mermaid.render.mockResolvedValue({ svg: '<svg viewBox="-8 -8 320 80"></svg>' });
});

it('gives the diagram and the size that it has by itself', async () => {
  expect(await draw('flowchart LR\n A --> B', look)).toEqual({ svg: '<svg viewBox="-8 -8 320 80"></svg>', width: 320, height: 80, links: [] });
  expect(document.body.innerHTML).toBe('');
});

it('never draws the picture of an error', async () => {
  mermaid.parse.mockResolvedValue(false);
  expect(await draw('flowchart LR\n A[/unfinished', look)).toBeNull();
  expect(mermaid.render).not.toHaveBeenCalled();
});

it('lets no diagram run scripts', async () => {
  await draw('flowchart LR\n A --> B', look);
  expect(mermaid.initialize).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ securityLevel: 'strict', theme: 'base' }));
});

it('leaves nothing of a diagram that failed, and draws the next one', async () => {
  mermaid.render.mockImplementationOnce(() => {
    document.body.innerHTML = '<div id="ddiagram"></div>';
    return Promise.reject(new Error('The source image cannot be decoded.'));
  });
  const [failed, next] = [draw('flowchart LR\n A', look), draw('flowchart LR\n B', look)];
  await expect(failed).rejects.toThrow('cannot be decoded');
  expect(await next).not.toBeNull();
  expect(document.body.innerHTML).toBe('');
});

it('draws one diagram after the other, because mermaid has one configuration for all', async () => {
  let finish = (_: { svg: string }) => {};
  mermaid.render.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  const both = [draw('flowchart LR\n A', look), draw('flowchart LR\n B', { ...look, theme: { theme: 'dark' } })];
  await vi.waitFor(() => expect(mermaid.render).toHaveBeenCalledOnce());
  expect(mermaid.initialize).toHaveBeenCalledOnce();
  finish({ svg: '<svg viewBox="0 0 10 10"></svg>' });
  await Promise.all(both);
  expect(mermaid.initialize).toHaveBeenCalledTimes(2);
});

it('writes the words in a colored node in the color that can be read on it', async () => {
  const node = (fill: string) => `<g class="node"><rect style="fill:${fill} !important"></rect><foreignObject><span class="nodeLabel">x</span></foreignObject></g>`;
  mermaid.render.mockResolvedValue({ svg: `<svg viewBox="0 0 10 10">${node('#ffe')}${node('#200020')}</svg>` });
  const { svg } = (await draw('flowchart LR\n A --> B', look))!;
  const page = document.createElement('div');
  page.innerHTML = svg;
  expect([...page.querySelectorAll<HTMLElement>('.nodeLabel')].map((word) => word.style.color)).toEqual(['#111111', '#eeeeee']);
});

it('names the links to other websites', async () => {
  mermaid.render.mockResolvedValue({
    svg: '<svg viewBox="0 0 10 10"><a xlink:href="https://plans.example/one"><g><text>The plan</text></g></a><a xlink:href="about:blank"><text>Nothing</text></a></svg>',
  });
  expect((await draw('flowchart LR\n A', look))!.links).toEqual([{ name: 'The plan', href: 'https://plans.example/one' }]);
});
