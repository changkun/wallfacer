// How the page around the window speaks to the demo, see README.md. The page is of the same
// website, and nobody else is heard.
import { keep } from './storage';

const THEMES = ['light', 'dark'] as const;
export type Theme = typeof THEMES[number];
export const isTheme = (name: unknown): name is Theme => THEMES.includes(name as Theme);

/** What the page can say. */
export type ToDemo = { demo: 'theme'; theme: Theme };
/** What the demo says: it can be used. */
export type FromDemo = { demo: 'ready' };

export const tell = (message: FromDemo) => { if (window.parent !== window) window.parent.postMessage(message, location.origin); };

export function hear() {
  window.addEventListener('message', ({ origin, source, data }: MessageEvent<Partial<ToDemo> | null>) => {
    if (origin !== location.origin || source !== window.parent || data?.demo !== 'theme') return;
    if (isTheme(data.theme)) keep('wallfacer-theme', data.theme);
  });
}
