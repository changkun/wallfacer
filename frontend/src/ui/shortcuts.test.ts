import { describe, expect, it } from 'vitest';
import { isTyping } from './composing';
import { SHORTCUTS, hint, keysOf, matches, type ShortcutId } from './shortcuts';

const key = (k: string, init: KeyboardEventInit = {}) => new KeyboardEvent('keydown', { key: k, ...init });

describe('shortcuts', () => {
  it('uses ⌘ on a Mac and Ctrl elsewhere', () => {
    expect(matches('palette', key('k', { metaKey: true }), true)).toBe(true);
    expect(matches('palette', key('k', { ctrlKey: true }), true)).toBe(false);
    expect(matches('palette', key('k', { ctrlKey: true }), false)).toBe(true);
    expect(hint('palette', true)).toBe('⌘K');
    expect(hint('palette', false)).toBe('Ctrl+K');
    expect(keysOf('submit', false)).toEqual(['Ctrl', 'Enter']);
  });

  // ⌘P prints and ⌘E searches; the letters alone are ours.
  it('leaves the browser\'s own keys alone', () => {
    for (const [id, k] of [['plan', 'p'], ['files', 'e'], ['newTask', 'n']] as [ShortcutId, string][]) {
      expect(matches(id, key(k), true)).toBe(true);
      for (const held of ['metaKey', 'ctrlKey', 'altKey'] as const) expect(matches(id, key(k, { [held]: true }), true)).toBe(false);
    }
  });

  it('tells Alt from the key without it', () => {
    expect(matches('searchActions', key('Enter', { altKey: true }), true)).toBe(true);
    expect(matches('searchActions', key('Enter'), true)).toBe(false);
    expect([keysOf('searchActions', true), keysOf('searchActions', false)]).toEqual([['⌥', '↩'], ['Alt', 'Enter']]);
    expect(keysOf('searchType')).toEqual(['←', '→']);
  });

  // ⌘O is the browser's.
  it('asks for Shift where a key names it, and leaves it open where none does', () => {
    expect(matches('newChat', key('O', { metaKey: true, shiftKey: true }), true)).toBe(true);
    expect(matches('newChat', key('o', { metaKey: true }), true)).toBe(false);
    expect(matches('help', key('?', { shiftKey: true }), true)).toBe(true);
  });

  it('finds the terminal key where it is a dead key', () => {
    expect(matches('terminal', key('Dead', { code: 'Backquote', ctrlKey: true }), true)).toBe(true);
  });

  it('knows a field from a button', () => {
    expect(isTyping(document.createElement('textarea'))).toBe(true);
    expect(isTyping(document.createElement('button'))).toBe(false);
    expect(isTyping(null)).toBe(false);
  });

  it('gives no two actions of one place the same keys', () => {
    const seen = new Set<string>();
    for (const [id, s] of Object.entries(SHORTCUTS)) {
      expect(seen.has(`${s.where} ${s.keys}`)).toBe(false);
      // On a card the key for the Plan page opens that page with the task.
      expect(id !== 'cardPlan' && s.where !== 'Everywhere' && seen.has(`Everywhere ${s.keys}`)).toBe(false);
      seen.add(`${s.where} ${s.keys}`);
    }
  });
});
