// The console's keyboard shortcuts, in one table. The listener, the list the
// person can open and the hints beside the controls all read it.
//
// A shortcut without ⌘ or Ctrl rests while the person types, and all of them
// rest while a dialog or a menu is open.
import { onBeforeUnmount, onMounted } from 'vue';
import { t } from '../i18n';
import { isTyping } from './composing';
import { layerOpen } from './layers';

export interface Shortcut {
  /** "mod" is ⌘ on a Mac and Ctrl elsewhere; "ctrl" is Ctrl everywhere, "alt" is ⌥ or Alt, "shift" is ⇧ or Shift. */
  keys: string;
  label: string;
  where: Where;
}

/** Where a shortcut works. */
export const PLACES = {
  everywhere: t('Everywhere'), search: t('Search', { as: 'place' }), board: t('Board'), files: t('Files'), whiteboard: t('Whiteboard'), card: t('Card'), plan: t('Plan'), writing: t('Writing', { as: 'place' }),
};
type Where = keyof typeof PLACES;

export const SHORTCUTS = {
  palette: { keys: 'mod+k', label: t('Search'), where: 'everywhere' },
  newChat: { keys: 'mod+shift+o', label: t('New chat'), where: 'everywhere' },
  newTask: { keys: 'n', label: t('New task'), where: 'everywhere' },
  terminal: { keys: 'ctrl+`', label: t('Terminal'), where: 'everywhere' },
  files: { keys: 'e', label: t('Files'), where: 'everywhere' },
  plan: { keys: 'p', label: t('Plan'), where: 'everywhere' },
  chat: { keys: 'c', label: t('Chat'), where: 'everywhere' },
  settings: { keys: 'mod+,', label: t('Settings'), where: 'everywhere' },
  help: { keys: '?', label: t('Shortcuts'), where: 'everywhere' },
  close: { keys: 'escape', label: t('Close'), where: 'everywhere' },
  searchType: { keys: 'sideways', label: t('Type'), where: 'search' },
  searchActions: { keys: 'alt+enter', label: t('Actions'), where: 'search' },
  save: { keys: 'mod+s', label: t('Save'), where: 'files' },
  saveDrawing: { keys: 'mod+s', label: t('Save'), where: 'whiteboard' },
  filter: { keys: '/', label: t('Filter'), where: 'board' },
  cardOpen: { keys: 'enter', label: t('Open'), where: 'card' },
  cardMove: { keys: 'arrows', label: t('Next card'), where: 'card' },
  cardUp: { keys: 'alt+arrowup', label: t('Move up'), where: 'card' },
  cardDown: { keys: 'alt+arrowdown', label: t('Move down'), where: 'card' },
  cardPlan: { keys: 'p', label: t('Plan'), where: 'card' },
  cardStart: { keys: 's', label: t('Start'), where: 'card' },
  cardDone: { keys: 'd', label: t('Merge'), where: 'card' },
  cardRetry: { keys: 'r', label: t('Retry'), where: 'card' },
  dispatch: { keys: 'd', label: t('Dispatch'), where: 'plan' },
  breakdown: { keys: 'b', label: t('Break down'), where: 'plan' },
  submit: { keys: 'mod+enter', label: t('Submit'), where: 'writing' },
  strong: { keys: 'mod+b', label: t('Bold'), where: 'writing' },
  em: { keys: 'mod+i', label: t('Italic'), where: 'writing' },
  strike: { keys: 'mod+shift+x', label: t('Strikethrough'), where: 'writing' },
  code: { keys: 'mod+e', label: t('Code'), where: 'writing' },
  link: { keys: 'mod+shift+u', label: t('Link'), where: 'writing' },
  numbers: { keys: 'mod+shift+7', label: t('Numbered list'), where: 'writing' },
  bullets: { keys: 'mod+shift+8', label: t('Bullets'), where: 'writing' },
  quote: { keys: 'mod+shift+9', label: t('Quote'), where: 'writing' },
  nest: { keys: 'tab', label: t('Indent'), where: 'writing' },
} as const satisfies Record<string, Shortcut>;

export type ShortcutId = keyof typeof SHORTCUTS;

export function isMac(): boolean {
  return typeof navigator !== 'undefined' && /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent);
}

/** The keys as they are printed on the keyboard: ["⌘", "K"]. */
export function keysOf(id: ShortcutId, mac = isMac()): string[] {
  const names: Record<string, string | string[]> = {
    mod: mac ? '⌘' : 'Ctrl', ctrl: mac ? '⌃' : 'Ctrl', alt: mac ? '⌥' : 'Alt', shift: mac ? '⇧' : 'Shift', tab: 'Tab', enter: mac ? '↩' : 'Enter', escape: 'Esc',
    arrows: t('Arrow keys'), arrowup: '↑', arrowdown: '↓', sideways: ['←', '→'],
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
  // Where none is named, a character such as "?" can need it.
  if (parts.includes('shift') && !e.shiftKey) return false;
  // On many keyboards "`" is a dead key, which only its position tells.
  return e.key.toLowerCase() === key || (key === '`' && e.code === 'Backquote');
}

/** Whether a key in a form sends it. Both keys do on every system. */
export const isSubmit = (e: KeyboardEvent) => e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.defaultPrevented;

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
