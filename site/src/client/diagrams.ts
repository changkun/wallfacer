// Draws the diagrams of the documents, in the colors of the theme, and again
// when it changes. Only pages with a diagram load this.
import mermaid from 'mermaid';

const figures = [...document.querySelectorAll<HTMLElement>('.diagram')].map((figure) => ({ figure, source: figure.querySelector('pre')!.textContent! }));

async function draw(): Promise<void> {
  const style = getComputedStyle(document.documentElement);
  const color = (name: string) => style.getPropertyValue(name).trim();
  mermaid.initialize({
    startOnLoad: false, theme: 'base', securityLevel: 'strict', fontFamily: 'Inter, sans-serif',
    themeVariables: {
      fontSize: '14px', background: color('--bg-card'), primaryColor: color('--bg-sunk'), primaryTextColor: color('--ink'), primaryBorderColor: color('--ink-3'),
      lineColor: color('--ink-3'), textColor: color('--ink'), secondaryColor: color('--bg-sunk'), tertiaryColor: color('--bg-card'), edgeLabelBackground: color('--bg-card'),
      noteBkgColor: color('--bg-sunk'), noteTextColor: color('--ink'), noteBorderColor: color('--rule-2'),
    },
  });
  for (const [i, { figure, source }] of figures.entries()) {
    const { svg } = await mermaid.render(`diagram-${i}`, source);
    figure.innerHTML = svg;
  }
}

await document.fonts.ready;
await draw();
addEventListener('themechange', () => void draw());
