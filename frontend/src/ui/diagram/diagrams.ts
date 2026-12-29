// The diagrams in a text. The renderer in lib/markdown.ts puts the source of each into
// `.mermaid-block > .mermaid-src`. It is drawn beside it, in the colors of the console, in place
// of the source, which is only seen when it cannot be drawn.
import { h, render } from 'vue';
import DiagramInText from './DiagramInText.vue';
import { draw, type Drawn, type Look } from './frames';

const cssVar = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

function themeConfig() {
  // Every diagram color is a console token: boxes with a rule stroke, text in ink,
  // lines in the quiet ink, clusters on the card.
  const ink = cssVar('--ink');
  const ink3 = cssVar('--ink-3');
  const rule = cssVar('--rule');
  const card = cssVar('--bg-card');
  const box = cssVar('--diagram-box');
  return {
    theme: 'base' as const,
    themeVariables: {
      primaryColor: box,
      primaryTextColor: ink,
      primaryBorderColor: rule,
      lineColor: ink3,
      secondaryColor: card,
      tertiaryColor: box,
      background: card,
      mainBkg: box,
      nodeBorder: rule,
      clusterBkg: card,
      clusterBorder: rule,
      titleColor: ink,
      edgeLabelBackground: card,
      nodeTextColor: ink,
      actorTextColor: ink,
      actorBkg: box,
      actorBorder: rule,
      signalColor: ink,
      signalTextColor: ink,
      labelBoxBkgColor: box,
      labelBoxBorderColor: rule,
      labelTextColor: ink,
      loopTextColor: ink,
      noteBkgColor: box,
      noteTextColor: ink,
      noteBorderColor: rule,
      activationBkgColor: box,
      activationBorderColor: rule,
      sequenceNumberColor: ink,
      fontFamily: 'inherit',
      fontSize: '13px',
    },
  };
}

/** How large each diagram was by its source, so that it has its room before it is drawn again. */
const sizes = new Map<string, Pick<Drawn, 'width' | 'height'>>();
const sourceIn = (block: HTMLElement) => block.querySelector<HTMLElement>('.mermaid-src');
function placeIn(block: HTMLElement): Element {
  const there = block.querySelector('.mermaid-diagram');
  if (there) return there;
  const place = document.createElement('div');
  place.className = 'mermaid-diagram';
  block.append(place);
  return place;
}

/** Puts a quiet box where the diagram will be. Mermaid takes a second to load, and the text below it stays where it is. */
function keepRoom(block: HTMLElement) {
  const source = sourceIn(block);
  if (!source?.textContent) return;
  source.hidden = true;
  block.classList.add('mermaid-drawing');
  block.setAttribute('aria-busy', 'true');
  const size = sizes.get(source.textContent);
  render(h('div', { class: 'mermaid-room', style: size && { width: `${size.width}px`, height: 'auto', aspectRatio: `${size.width} / ${size.height}` } }), placeIn(block));
}

async function drawIn(block: HTMLElement, canEnlarge: boolean): Promise<void> {
  const source = sourceIn(block);
  const code = source?.textContent;
  if (!code) return;
  const pictures = block.dataset.pictures === 'any' ? 'any' : 'own';
  const look: Look = { theme: themeConfig(), ink: cssVar('--ink'), ground: cssVar('--bg') };
  let drawn: Drawn | null = null;
  try {
    drawn = await draw(code, pictures, look);
  } catch (err) {
    console.error('a diagram was not drawn:', err);
  }
  if (drawn) sizes.set(code, drawn);
  source.hidden = !!drawn;
  block.classList.remove('mermaid-drawing');
  block.removeAttribute('aria-busy');
  block.classList.toggle('mermaid-rendered', !!drawn);
  block.classList.toggle('mermaid-error', !drawn);
  render(drawn && h(DiagramInText, { shown: { drawn, pictures }, canEnlarge }), placeIn(block));
}

/** Draws the diagrams in a text that is on the page. */
export async function enhanceMermaid(container: HTMLElement | null, { canEnlarge = true } = {}): Promise<void> {
  const blocks = [...container?.querySelectorAll<HTMLElement>('.mermaid-block:not(.mermaid-rendered, .mermaid-drawing)') ?? []];
  blocks.forEach(keepRoom);
  for (const block of blocks) await drawIn(block, canEnlarge);
}

/** Draws every diagram on the page again, in the colors that it has now. */
export async function reinitMermaidTheme(): Promise<void> {
  for (const block of document.querySelectorAll<HTMLElement>('.mermaid-block.mermaid-rendered')) await drawIn(block, !!block.querySelector('button'));
}

let themeObserver: MutationObserver | null = null;
export function watchThemeReinit() {
  if (themeObserver || typeof document === 'undefined') return;
  themeObserver = new MutationObserver(() => {
    void reinitMermaidTheme();
  });
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-theme', 'data-palette'],
  });
}
