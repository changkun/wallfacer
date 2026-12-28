// The diagrams in a text. The renderer in lib/markdown.ts puts the source of each into
// `.mermaid-block > .mermaid-src`. It is drawn beside it, in the colors of the console, and the
// stylesheet then hides the source. What cannot be drawn stays as its source.
import { h, render } from 'vue';
import DiagramInText from './DiagramInText.vue';
import { draw, type Drawn, type Look } from './frames';

const cssVar = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

function themeConfig() {
  // Every diagram color is a console token: nodes on the sunk surface with a
  // rule stroke, text in ink, lines in the quiet ink, clusters on the card.
  const ink = cssVar('--ink');
  const ink3 = cssVar('--ink-3');
  const rule = cssVar('--rule');
  const card = cssVar('--bg-card');
  const sunk = cssVar('--bg-sunk');
  return {
    theme: 'base' as const,
    themeVariables: {
      primaryColor: sunk,
      primaryTextColor: ink,
      primaryBorderColor: rule,
      lineColor: ink3,
      secondaryColor: card,
      tertiaryColor: sunk,
      background: card,
      mainBkg: sunk,
      nodeBorder: rule,
      clusterBkg: card,
      clusterBorder: rule,
      titleColor: ink,
      edgeLabelBackground: card,
      nodeTextColor: ink,
      actorTextColor: ink,
      actorBkg: sunk,
      actorBorder: rule,
      signalColor: ink,
      signalTextColor: ink,
      labelBoxBkgColor: sunk,
      labelBoxBorderColor: rule,
      labelTextColor: ink,
      loopTextColor: ink,
      noteBkgColor: sunk,
      noteTextColor: ink,
      noteBorderColor: rule,
      activationBkgColor: sunk,
      activationBorderColor: rule,
      sequenceNumberColor: ink,
      fontFamily: 'inherit',
      fontSize: '13px',
    },
  };
}

async function drawIn(block: HTMLElement, canEnlarge: boolean): Promise<void> {
  const code = block.querySelector('.mermaid-src')?.textContent;
  if (!code) return;
  const pictures = block.dataset.pictures === 'any' ? 'any' : 'own';
  const look: Look = { theme: themeConfig(), ink: cssVar('--ink'), ground: cssVar('--bg') };
  let drawn: Drawn | null = null;
  try {
    drawn = await draw(code, pictures, look);
  } catch (err) {
    console.error('a diagram was not drawn:', err);
  }
  block.classList.toggle('mermaid-rendered', !!drawn);
  block.classList.toggle('mermaid-error', !drawn);
  let place = block.querySelector('.mermaid-diagram');
  if (!place) {
    place = document.createElement('div');
    place.className = 'mermaid-diagram';
    block.append(place);
  }
  render(drawn && h(DiagramInText, { shown: { drawn, pictures }, canEnlarge }), place);
}

/** Draws the diagrams in a text that is on the page. */
export async function enhanceMermaid(container: HTMLElement | null, { canEnlarge = true } = {}): Promise<void> {
  for (const block of container?.querySelectorAll<HTMLElement>('.mermaid-block:not(.mermaid-rendered)') ?? []) await drawIn(block, canEnlarge);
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
