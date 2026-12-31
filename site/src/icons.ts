import { ICONS } from '../../frontend/src/ui/icons.ts';
import { LOGOS } from '../../frontend/src/ui/logos.ts';

// The drawings that stand in the text or on a button. Each takes the color of
// the text around it and says nothing to a screen reader, because the button or
// the word beside it has a name.
const line = (body: string) => `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
const mark = (box: string, body: string) => `<svg class="mark" viewBox="${box}" fill="currentColor" aria-hidden="true">${body}</svg>`;

export const icons = {
  sun: line('<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>'),
  moon: line('<path d="M20.5 14.2A8.5 8.5 0 0 1 9.8 3.5a8.5 8.5 0 1 0 10.7 10.7Z"/>'),
  back: line('<path d="M19 12H5M11 6l-6 6 6 6"/>'),
  arrow: line('<path d="M5 12h14M13 6l6 6-6 6"/>'),
  play: line('<path d="M8 5.5v13l10.5-6.5Z" fill="currentColor"/>'),
  pause: line('<path d="M9 6v12M15 6v12" stroke-width="3"/>'),
  enlarge: line('<path d="M15 4h5v5M9 20H4v-5M20 4l-6.5 6.5M4 20l6.5-6.5"/>'),
  github: mark('0 0 24 24', '<path d="M12 .5a11.5 11.5 0 0 0-3.64 22.41c.58.1.79-.25.79-.55v-2.17c-3.2.7-3.88-1.36-3.88-1.36-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.56-.29-5.25-1.28-5.25-5.69 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.78 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.42-2.7 5.4-5.27 5.68.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.55A11.5 11.5 0 0 0 12 .5Z"/>'),
};

/** One that the console has, too. */
export const ofConsole = (name: keyof typeof ICONS) => line(ICONS[name]);

const logo = (name: 'latere' | 'claude' | 'openai' | 'grok' | 'opencode' | 'pi') => ({ name: LOGOS[name].label, mark: mark(LOGOS[name].box, LOGOS[name].art) });

/** Through whom the models of agents come, with the marks that the console has for them. */
export const accounts = [logo('latere'), logo('claude'), logo('openai'), { ...logo('grok'), name: 'Grok Build' }, logo('opencode'), logo('pi')];
