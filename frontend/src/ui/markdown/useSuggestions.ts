// A menu under the hands: while a word that begins with a certain character is
// typed into a text, it offers what the word can become. The text keeps the focus;
// the arrow keys, Enter, Tab and Escape work on the menu.
import { computed, ref, shallowRef } from 'vue';
import { reason } from '../action';
import { isComposing } from '../composing';
import type { IconName } from '../icons';
import type { Mark } from '../ThingMark.vue';

export interface Suggestion {
  /** What takes the place of the word. */
  insert: string;
  label: string;
  hint: string;
  /** The part of it that is selected afterwards, for the person to fill in. */
  select?: string;
  mark?: Mark;
  /** The heading that it stands under. Those of a group come one after another. */
  group?: string;
}

export interface Source {
  /** The character that a word begins with, and the button that puts it there. */
  sign: string;
  icon: IconName;
  name: string;
  /** Works only as the first word of the text. */
  first?: boolean;
  /** The word at the cursor, without its first character, and where it begins. */
  at: (text: string, caret: number) => { query: string; from: number } | null;
  load: () => Promise<Suggestion[]>;
  match: (all: Suggestion[], query: string) => Suggestion[];
  /** What could not be loaded. */
  failed: string;
}

/** What is the same for each list that "/" opens: it works only as the first word. */
export const firstWord: Pick<Source, 'sign' | 'icon' | 'first' | 'at' | 'match'> = {
  sign: '/',
  icon: 'slash',
  first: true,
  at(text, caret) {
    const word = /^\s*\/([\w-]*)$/.exec(text.slice(0, caret));
    return word && { query: word[1], from: caret - word[1].length - 1 };
  },
  match: (all, query) => all.filter((s) => s.label.slice(1).startsWith(query.toLowerCase())),
};

export function useSuggestions(sources: () => Source[], replace: (from: number, to: number, by: Suggestion) => void) {
  const items = shallowRef<Suggestion[]>([]);
  const activeIndex = ref(0);
  const error = ref('');
  const shown = ref(false);
  const open = computed(() => shown.value && (items.value.length > 0 || !!error.value));

  let word = { from: 0, to: 0, text: '' };
  let begun = ''; // the word for which the list was loaded
  let list: Suggestion[] | null = null;
  let last = 0;

  function close() {
    last++;
    shown.value = false;
    begun = '';
  }

  /** Reads the word at the cursor, after each change of the text. */
  async function look(text: string, caret: number) {
    const source = sources().find((s) => s.at(text, caret));
    const found = source?.at(text, caret);
    if (!source || !found) return close();
    const mine = ++last;
    const here = `${source.sign}${found.from}`;
    if (here !== begun) { begun = here; list = null; error.value = ''; items.value = []; }
    if (!list) {
      try {
        const loaded = await source.load();
        if (mine !== last) return;
        list = loaded;
      } catch (e) {
        if (mine !== last) return;
        error.value = `${source.failed} ${reason(e)}`;
        begun = ''; // the next key asks again
      }
    }
    if (list) items.value = source.match(list, found.query);
    word = { from: found.from, to: caret, text: text.slice(found.from, caret) };
    activeIndex.value = 0;
    shown.value = true;
  }

  function choose(item: Suggestion) {
    const { from, to } = word;
    close();
    replace(from, to, item);
  }

  /** Whether the menu has used the key. */
  function onKeydown(e: KeyboardEvent): boolean {
    if (!open.value || isComposing(e)) return false;
    const n = items.value.length;
    if (e.key === 'Escape') close();
    else if (!n) return false;
    else if (e.key === 'ArrowDown') activeIndex.value = (activeIndex.value + 1) % n;
    else if (e.key === 'ArrowUp') activeIndex.value = (activeIndex.value - 1 + n) % n;
    else if (e.key === 'Enter' || e.key === 'Tab') {
      const item = items.value[activeIndex.value];
      // Nothing is left to complete, so that Enter means what it means in the field.
      if (e.key === 'Enter' && word.text === item.insert.trim()) { close(); return false; }
      choose(item);
    }
    else return false;
    e.preventDefault();
    return true;
  }

  return { open, items, activeIndex, error, look, onKeydown, choose, close };
}
