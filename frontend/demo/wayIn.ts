// How the page around the window speaks to the demo, see README.md. The page is of the same
// website, and nobody else is heard.
import { isStory, type Story } from './stories';
import { keep } from './storage';

const THEMES = ['light', 'dark'] as const;
export type Theme = typeof THEMES[number];
export const isTheme = (name: unknown): name is Theme => THEMES.includes(name as Theme);

/** What the page can say. */
export type ToDemo = { demo: 'open'; story?: Story } | { demo: 'again' } | { demo: 'theme'; theme: Theme };
/** What the demo says. */
export type FromDemo = { demo: 'ready'; story: Story | null };

export const tell = (message: FromDemo) => { if (window.parent !== window) window.parent.postMessage(message, location.origin); };

/** Opens the demo anew, which puts everything back. */
function open(story: Story | undefined) {
  const url = new URL(location.href);
  url.hash = '';
  url.searchParams.set('theme', document.documentElement.dataset.theme ?? 'light');
  if (story) url.searchParams.set('story', story);
  else url.searchParams.delete('story');
  if (url.href === location.href) location.reload();
  else location.replace(url);
}

export function hear() {
  window.addEventListener('message', ({ origin, source, data }: MessageEvent<Partial<ToDemo> | null>) => {
    if (origin !== location.origin || source !== window.parent || !data) return;
    if (data.demo === 'open') open('story' in data && isStory(data.story) ? data.story : undefined);
    if (data.demo === 'again') location.reload();
    if (data.demo === 'theme' && 'theme' in data && isTheme(data.theme)) keep('wallfacer-theme', data.theme);
  });
}
