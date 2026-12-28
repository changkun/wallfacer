// Draws diagrams. It runs in the frame that frames.ts makes, not in the page.
import mermaid from 'mermaid';
import type { Drawn, DrawingWindow, Look } from './frames';

function luminance(hex: string): number {
  let h = hex.replace('#', '');
  if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
  if (h.length < 6) return -1;
  const [r, g, b] = [0, 2, 4].map((at) => Number.parseInt(h.slice(at, at + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** A diagram may color its own nodes. Their words take the one of the two colors that can be read on it. */
function fixNodeContrast(svg: Element, { ink, ground }: Look) {
  const [darker, lighter] = luminance(ink) < luminance(ground) ? [ink, ground] : [ground, ink];
  for (const shape of svg.querySelectorAll('.node :is(rect, polygon, circle)')) {
    const fill = /fill:\s*(#[0-9a-f]{3,8})/i.exec(shape.getAttribute('style') ?? '')?.[1];
    const light = fill ? luminance(fill) : -1;
    if (light < 0) continue;
    for (const label of shape.closest('.node')!.querySelectorAll<HTMLElement>('.nodeLabel, foreignObject span')) {
      label.style.color = light > 0.5 ? darker : lighter;
    }
  }
}

function sizeOf(svg: Element): { width: number; height: number } {
  const [, , width, height] = (svg.getAttribute('viewBox') ?? '').split(/[\s,]+/).map(Number);
  return width > 0 && height > 0 ? { width, height } : svg.getBoundingClientRect();
}

function linksIn(svg: Element): Drawn['links'] {
  return [...svg.querySelectorAll('a')].flatMap((a) => {
    const href = a.getAttribute('xlink:href') ?? a.getAttribute('href') ?? '';
    return /^https?:/i.test(href) ? [{ name: a.textContent.trim() || href, href }] : [];
  });
}

async function draw(code: string, look: Look): Promise<Drawn | null> {
  mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', ...look.theme });
  // For a text that is no diagram, render() draws a picture of an error.
  if (!(await mermaid.parse(code, { suppressErrors: true }))) return null;
  try {
    const { svg } = await mermaid.render('diagram', code);
    document.body.innerHTML = svg;
    const drawn = document.body.querySelector('svg')!;
    fixNodeContrast(drawn, look);
    const { width, height } = sizeOf(drawn);
    return { svg: drawn.outerHTML, width, height, links: linksIn(drawn) };
  } finally {
    document.body.replaceChildren();
  }
}

// The words are measured, so their typeface has to be there. Without it they are drawn in the next one.
const typeface = document.fonts.load(getComputedStyle(document.body).font).catch(() => {});
// Mermaid has one configuration for all it draws, so it draws one diagram after the other.
let last: Promise<unknown> = typeface;

(window as DrawingWindow).draw = (code, look) => {
  const drawn = last.then(() => draw(code, look));
  last = drawn.catch(() => {});
  return drawn;
};
