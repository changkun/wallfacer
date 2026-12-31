// How the page around the window speaks to the demo, see README.md. The page is of the same
// website, and nobody else is heard.
import { keep } from './storage';

const THEMES = ['light', 'dark'] as const;
export type Theme = typeof THEMES[number];
export const isTheme = (name: unknown): name is Theme => THEMES.includes(name as Theme);

/** What the page can say. A film is held and goes on, or ends because the visitor uses the console. */
export type ToDemo = { demo: 'theme'; theme: Theme } | { demo: 'hold' | 'go' | 'leave' };
/** What the demo says: it can be used, which part of a film begins and how long that takes, and that a film is over. `missed` is what it did not find. */
export type FromDemo = { demo: 'ready' } | { demo: 'part'; part: number; seconds: number } | { demo: 'over'; missed?: string };

export const tell = (message: FromDemo) => { if (window.parent !== window) window.parent.postMessage(message, location.origin); };

export function hear(film?: { hold: (on: boolean) => void; leave: () => void }) {
  window.addEventListener('message', ({ origin, source, data }: MessageEvent<ToDemo | null>) => {
    if (origin !== location.origin || source !== window.parent) return;
    if (data?.demo === 'theme' && isTheme(data.theme)) keep('wallfacer-theme', data.theme);
    if (data?.demo === 'hold' || data?.demo === 'go') film?.hold(data.demo === 'hold');
    if (data?.demo === 'leave') film?.leave();
  });
}
