// The colors of the terminal: the console's own for the ground, the text and
// the cursor, and a set of the sixteen named ones that can be read on it.
import type { ITheme } from '@xterm/xterm';

const DARK: ITheme = {
  black: '#3c3c3c', red: '#f14c4c', green: '#23d18b', yellow: '#f5f543',
  blue: '#3b8eea', magenta: '#d670d6', cyan: '#29b8db', white: '#cccccc',
  brightBlack: '#666666', brightRed: '#f14c4c', brightGreen: '#23d18b', brightYellow: '#f5f543',
  brightBlue: '#3b8eea', brightMagenta: '#d670d6', brightCyan: '#29b8db', brightWhite: '#e5e5e5',
  selectionBackground: 'rgba(244, 241, 234, 0.18)',
};
const LIGHT: ITheme = {
  black: '#000000', red: '#cd3131', green: '#00a000', yellow: '#949800',
  blue: '#0451a5', magenta: '#bc05bc', cyan: '#0598bc', white: '#555555',
  brightBlack: '#71717a', brightRed: '#cd3131', brightGreen: '#14ce14', brightYellow: '#b5ba00',
  brightBlue: '#0451a5', brightMagenta: '#bc05bc', brightCyan: '#0598bc', brightWhite: '#26262c',
  selectionBackground: 'rgba(27, 25, 22, 0.16)',
};

export function terminalTheme(): ITheme {
  const root = document.documentElement;
  const css = getComputedStyle(root);
  const token = (name: string) => css.getPropertyValue(name).trim();
  return {
    ...(root.dataset.theme === 'dark' ? DARK : LIGHT),
    background: token('--terminal-bg'),
    foreground: token('--terminal-fg'),
    cursor: token('--accent'),
  };
}
