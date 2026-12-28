// The diagrams in a text. The renderer in lib/markdown.ts puts the source of each into
// `.mermaid-block > .mermaid-src`. It is drawn beside it, in the colors of the console, and the
// stylesheet then hides the source. What cannot be drawn stays as its source.
import { draw, frameOf, type Drawn, type Look } from './frames';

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

async function drawIn(block: HTMLElement): Promise<void> {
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
  block.querySelector('.mermaid-diagram')?.remove();
  block.classList.toggle('mermaid-rendered', !!drawn);
  block.classList.toggle('mermaid-error', !drawn);
  if (!drawn) return;
  const div = document.createElement('div');
  div.className = 'mermaid-diagram';
  div.title = 'Click to expand';
  const frame = frameOf(drawn, pictures);
  // It has its room before the frame has loaded.
  frame.style.width = `${drawn.width}px`;
  frame.style.aspectRatio = `${drawn.width} / ${drawn.height}`;
  div.append(frame);
  div.addEventListener('click', () => expandDiagram(frame, drawn));
  block.append(div);
}

export async function enhanceMermaid(container: HTMLElement | null): Promise<void> {
  for (const block of container?.querySelectorAll<HTMLElement>('.mermaid-block:not(.mermaid-rendered)') ?? []) await drawIn(block);
}

/** Draws every diagram on the page again, in the colors that it has now. */
export async function reinitMermaidTheme(): Promise<void> {
  for (const block of document.querySelectorAll<HTMLElement>('.mermaid-block.mermaid-rendered')) await drawIn(block);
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

// ── Click-to-expand overlay ────────────────────────────────────────

function expandDiagram(frame: HTMLIFrameElement, { width, height }: Drawn) {
  const overlay = document.createElement('div');
  overlay.className = 'diagram-overlay';

  const viewport = document.createElement('div');
  viewport.className = 'diagram-overlay__viewport';

  const surface = document.createElement('div');
  surface.className = 'diagram-overlay__surface';
  const clone = frame.cloneNode() as HTMLIFrameElement;
  clone.style.width = `${width}px`;
  clone.style.height = `${height}px`;
  surface.appendChild(clone);
  viewport.appendChild(surface);

  const toolbar = document.createElement('div');
  toolbar.className = 'diagram-overlay__toolbar';
  toolbar.innerHTML =
    '<button type="button" title="Zoom in">+</button>' +
    '<button type="button" title="Zoom out">&minus;</button>' +
    '<button type="button" title="Reset view">Fit</button>' +
    '<span class="diagram-overlay__hint">Scroll to zoom · drag to pan · Esc to close</span>' +
    '<button type="button" title="Close">&times;</button>';

  overlay.appendChild(viewport);
  overlay.appendChild(toolbar);

  let scale = 1;
  let tx = 0;
  let ty = 0;
  let dragging = false;
  let dragStartX = 0;
  let dragStartY = 0;
  let txStart = 0;
  let tyStart = 0;

  function applyTransform() {
    surface.style.transform = `translate(${tx}px,${ty}px) scale(${scale})`;
  }

  function zoomTo(newScale: number, cx: number, cy: number) {
    const ratio = newScale / scale;
    tx = cx - ratio * (cx - tx);
    ty = cy - ratio * (cy - ty);
    scale = newScale;
    applyTransform();
  }

  function resetView() {
    scale = 1;
    tx = 0;
    ty = 0;
    applyTransform();
  }

  const btns = toolbar.querySelectorAll('button');
  btns[0].addEventListener('click', () => zoomTo(scale * 1.3, viewport.clientWidth / 2, viewport.clientHeight / 2));
  btns[1].addEventListener('click', () => zoomTo(scale / 1.3, viewport.clientWidth / 2, viewport.clientHeight / 2));
  btns[2].addEventListener('click', resetView);
  btns[3].addEventListener('click', removeOverlay);

  viewport.addEventListener('wheel', (e) => {
    e.preventDefault();
    const rect = viewport.getBoundingClientRect();
    const cx = e.clientX - rect.left;
    const cy = e.clientY - rect.top;
    const factor = e.deltaY < 0 ? 1.15 : 1 / 1.15;
    zoomTo(Math.max(0.1, Math.min(10, scale * factor)), cx, cy);
  }, { passive: false });

  viewport.addEventListener('mousedown', (e) => {
    if (e.button !== 0) return;
    dragging = true;
    dragStartX = e.clientX;
    dragStartY = e.clientY;
    txStart = tx;
    tyStart = ty;
    viewport.style.cursor = 'grabbing';
    e.preventDefault();
  });

  function onMouseMove(e: MouseEvent) {
    if (!dragging) return;
    tx = txStart + (e.clientX - dragStartX);
    ty = tyStart + (e.clientY - dragStartY);
    applyTransform();
  }
  function onMouseUp() {
    if (!dragging) return;
    dragging = false;
    viewport.style.cursor = '';
  }
  window.addEventListener('mousemove', onMouseMove);
  window.addEventListener('mouseup', onMouseUp);

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.stopImmediatePropagation();
      removeOverlay();
      return;
    }
    const cx = viewport.clientWidth / 2;
    const cy = viewport.clientHeight / 2;
    if (e.key === '=' || e.key === '+') { zoomTo(scale * 1.3, cx, cy); e.preventDefault(); }
    else if (e.key === '-') { zoomTo(scale / 1.3, cx, cy); e.preventDefault(); }
    else if (e.key === '0') { resetView(); e.preventDefault(); }
    else if (e.key === 'ArrowLeft') { tx += 50; applyTransform(); e.preventDefault(); }
    else if (e.key === 'ArrowRight') { tx -= 50; applyTransform(); e.preventDefault(); }
    else if (e.key === 'ArrowUp') { ty += 50; applyTransform(); e.preventDefault(); }
    else if (e.key === 'ArrowDown') { ty -= 50; applyTransform(); e.preventDefault(); }
  }

  function removeOverlay() {
    overlay.remove();
    document.removeEventListener('keydown', onKey, true);
    window.removeEventListener('mousemove', onMouseMove);
    window.removeEventListener('mouseup', onMouseUp);
  }

  document.addEventListener('keydown', onKey, true);
  document.body.appendChild(overlay);

  requestAnimationFrame(() => {
    const svgRect = clone.getBoundingClientRect();
    const vpRect = viewport.getBoundingClientRect();
    if (svgRect.width > 0 && svgRect.height > 0) {
      const fit =
        Math.min(vpRect.width / svgRect.width, vpRect.height / svgRect.height, 2) * 0.9;
      scale = fit;
      tx = (vpRect.width - svgRect.width * fit) / 2;
      ty = (vpRect.height - svgRect.height * fit) / 2;
      applyTransform();
    }
  });
}
