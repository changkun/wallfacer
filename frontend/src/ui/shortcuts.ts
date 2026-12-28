// The console's keyboard shortcuts, in one table. The listener, the list the
// person can open and the hints beside the controls all read it.
//
// A shortcut without ⌘ or Ctrl rests while the person types, and all of them
// rest while a dialog or a menu is open.
import { onBeforeUnmount, onMounted } from 'vue';
import { layerOpen } from './layers';

export interface Shortcut {
  /** "mod" is ⌘ on a Mac and Ctrl elsewhere; "ctrl" is Ctrl everywhere, "alt" is ⌥ or Alt, "shift" is ⇧ or Shift. */
  keys: string;
  label: string;
  /** Where it works. */
  where: 'Everywhere' | 'Search' | 'Board' | 'Files' | 'Whiteboard' | 'A card with the focus' | 'Plan' | 'Writing';
}

export const SHORTCUTS = {
  palette: { keys: 'mod+k', label: 'Search and run commands', where: 'Everywhere' },
  newTask: { keys: 'n', label: 'New task', where: 'Everywhere' },
  terminal: { keys: 'ctrl+`', label: 'Open or close the terminal', where: 'Everywhere' },
  files: { keys: 'e', label: 'Files', where: 'Everywhere' },
  plan: { keys: 'p', label: 'Switch between Board and Plan', where: 'Everywhere' },
  chat: { keys: 'c', label: 'Open or close the chat', where: 'Everywhere' },
  settings: { keys: 'mod+,', label: 'Settings', where: 'Everywhere' },
  help: { keys: '?', label: 'This list', where: 'Everywhere' },
  close: { keys: 'escape', label: 'Close what is on top', where: 'Everywhere' },
  searchType: { keys: 'sideways', label: 'Change the type', where: 'Search' },
  searchActions: { keys: 'alt+enter', label: 'What else can be done with the row', where: 'Search' },
  save: { keys: 'mod+s', label: 'Save the open file', where: 'Files' },
  saveDrawing: { keys: 'mod+s', label: 'Save the drawing now', where: 'Whiteboard' },
  filter: { keys: '/', label: 'Filter the tasks', where: 'Board' },
  cardOpen: { keys: 'enter', label: 'Open the task', where: 'A card with the focus' },
  cardMove: { keys: 'arrows', label: 'Go to the next card', where: 'A card with the focus' },
  cardUp: { keys: 'alt+arrowup', label: 'Move it up in the backlog', where: 'A card with the focus' },
  cardDown: { keys: 'alt+arrowdown', label: 'Move it down in the backlog', where: 'A card with the focus' },
  cardPlan: { keys: 'p', label: 'Plan', where: 'A card with the focus' },
  cardStart: { keys: 's', label: 'Start', where: 'A card with the focus' },
  cardDone: { keys: 'd', label: 'Mark as done', where: 'A card with the focus' },
  cardRetry: { keys: 'r', label: 'Resume or retry', where: 'A card with the focus' },
  cardTest: { keys: 't', label: 'Test', where: 'A card with the focus' },
  dispatch: { keys: 'd', label: 'Dispatch the open spec', where: 'Plan' },
  breakdown: { keys: 'b', label: 'Break the open spec down', where: 'Plan' },
  submit: { keys: 'mod+enter', label: 'Save or send', where: 'Writing' },
  strong: { keys: 'mod+b', label: 'Bold', where: 'Writing' },
  em: { keys: 'mod+i', label: 'Italic', where: 'Writing' },
  strike: { keys: 'mod+shift+x', label: 'Strikethrough', where: 'Writing' },
  code: { keys: 'mod+e', label: 'Code', where: 'Writing' },
  link: { keys: 'mod+shift+u', label: 'Link', where: 'Writing' },
  numbers: { keys: 'mod+shift+7', label: 'Numbered list', where: 'Writing' },
  bullets: { keys: 'mod+shift+8', label: 'Bullets', where: 'Writing' },
  quote: { keys: 'mod+shift+9', label: 'Quote', where: 'Writing' },
  nest: { keys: 'tab', label: 'Put a list item below the one before it', where: 'Writing' },
} as const satisfies Record<string, Shortcut>;

export type ShortcutId = keyof typeof SHORTCUTS;

export function isMac(): boolean {
  return typeof navigator !== 'undefined' && /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent);
}

/** The keys as they are printed on the keyboard: ["⌘", "K"]. */
export function keysOf(id: ShortcutId, mac = isMac()): string[] {
  const names: Record<string, string | string[]> = {
    mod: mac ? '⌘' : 'Ctrl', ctrl: mac ? '⌃' : 'Ctrl', alt: mac ? '⌥' : 'Alt', shift: mac ? '⇧' : 'Shift', tab: 'Tab', enter: mac ? '↩' : 'Enter', escape: 'Esc',
    arrows: 'Arrow keys', arrowup: '↑', arrowdown: '↓', sideways: ['←', '→'],
  };
  return SHORTCUTS[id].keys.split('+').flatMap((k) => names[k] ?? k.toUpperCase());
}

/** The keys in one word, for a tooltip: "⌘K", "Ctrl+K". */
export function hint(id: ShortcutId, mac = isMac()): string {
  return keysOf(id, mac).join(mac ? '' : '+');
}

export function matches(id: ShortcutId, e: KeyboardEvent, mac = isMac()): boolean {
  const parts: string[] = SHORTCUTS[id].keys.split('+');
  const key = parts.at(-1)!;
  const wantMeta = parts.includes('mod') && mac;
  const wantCtrl = parts.includes('ctrl') || (parts.includes('mod') && !mac);
  if (e.metaKey !== wantMeta || e.ctrlKey !== wantCtrl || e.altKey !== parts.includes('alt')) return false;
  // On many keyboards "`" is a dead key, which only its position tells.
  return e.key.toLowerCase() === key || (key === '`' && e.code === 'Backquote');
}

export function isTyping(target: EventTarget | null): boolean {
  return target instanceof HTMLElement
    && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
}

/** Runs the handlers while the component that calls this is mounted. */
export function useShortcuts(handlers: Partial<Record<ShortcutId, () => void>>) {
  function onKeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || e.repeat || layerOpen()) return;
    const typing = isTyping(e.target);
    for (const id of Object.keys(handlers) as ShortcutId[]) {
      if (!matches(id, e) || (typing && !(e.metaKey || e.ctrlKey))) continue;
      e.preventDefault();
      handlers[id]!();
      return;
    }
  }
  onMounted(() => document.addEventListener('keydown', onKeydown));
  onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown));
}
