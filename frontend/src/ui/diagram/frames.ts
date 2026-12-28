// The frames in which a diagram is drawn and shown.
//
// A diagram can name pictures: in a node, in the HTML of a label, and in the styles that it
// brings with it. The browser asks for them while the diagram is drawn, so it is too late to
// clean what comes out. In what people and agents say no other website may be asked, because the
// address would tell it what an agent has read; see lib/markdown.ts. So mermaid runs in a frame
// of its own, whose policy lets no such request out, and what it has drawn is shown in another
// one, which has the same policy and no scripts. The policy of the page holds in both as well.
import faces from '../../styles/fonts.css?raw';
import script from './inside?worker&url';

/** From where the pictures in a diagram may come: from the diagram itself, or as in a file from any website. */
export type Pictures = 'own' | 'any';

/** How mermaid draws, and the two colors that words in a node with a color of its own can have. */
export interface Look { theme: object; ink: string; ground: string }

export interface Drawn { svg: string; width: number; height: number }

/** Draws a diagram, or gives null for a text that is none. */
export type Draw = (code: string, look: Look) => Promise<Drawn | null>;

/** The window of the frame that draws, once inside.ts runs in it. */
export type DrawingWindow = Window & { draw?: Draw };

function pageWith(pictures: Pictures, scripts: string, body: string): string {
  const { origin } = location;
  const policy = [
    "default-src 'none'",
    `img-src data:${pictures === 'any' ? ` ${origin} https:` : ''}`,
    "style-src 'unsafe-inline'",
    `font-src ${origin}`,
    ...(scripts ? [`script-src ${origin}`] : []),
  ].join('; ');
  const { font, color } = getComputedStyle(document.body);
  const look = `margin: 0; overflow: hidden; font: ${font}; color: ${color}`.replaceAll('"', "'");
  return `<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${policy}">`
    + `<style>${faces} body > svg { display: block; width: 100%; height: 100vh; max-width: none !important; }</style>`
    + `${scripts}<body style="${look}">${body}`;
}

/** A frame that shows a diagram. The rest of the page gets the presses on it. */
export function frameOf({ svg }: Drawn, pictures: Pictures): HTMLIFrameElement {
  const frame = document.createElement('iframe');
  frame.className = 'diagram';
  frame.title = 'Diagram';
  frame.tabIndex = -1;
  // The typeface is only given to a page of the same origin.
  frame.setAttribute('sandbox', 'allow-same-origin');
  frame.srcdoc = pageWith(pictures, '', svg);
  return frame;
}

/** Mermaid takes a moment to load, so one frame draws all diagrams with the same policy. */
const drawing = new Map<Pictures, Promise<Draw>>();

function drawingFrame(pictures: Pictures): Promise<Draw> {
  const frame = document.createElement('iframe');
  frame.className = 'diagram-drawing';
  frame.tabIndex = -1;
  frame.setAttribute('aria-hidden', 'true');
  frame.srcdoc = pageWith(pictures, `<script type="module" src="${script}"></script>`, '');
  return new Promise((resolve, reject) => {
    frame.addEventListener('load', () => {
      const { draw } = frame.contentWindow as DrawingWindow;
      if (draw) {
        resolve(draw);
        return;
      }
      // The next diagram tries again, for instance when the server is back.
      frame.remove();
      drawing.delete(pictures);
      reject(new Error('the code that draws diagrams was not loaded'));
    });
    document.body.append(frame);
  });
}

/** Draws a diagram in the frame with the policy for its pictures. */
export async function draw(code: string, pictures: Pictures, look: Look): Promise<Drawn | null> {
  if (!drawing.has(pictures)) drawing.set(pictures, drawingFrame(pictures));
  return (await drawing.get(pictures)!)(code, look);
}
