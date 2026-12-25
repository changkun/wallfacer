// A menu under the hands: while a word that begins with a certain character is
// typed into a text field, it offers what the word can become. The field keeps
// the focus; the arrow keys, Enter, Tab and Escape work on the menu.
import { computed, nextTick, ref, shallowRef } from 'vue';
import { reason } from '../ui/action';

export interface Suggestion {
  /** What takes the place of the word. */
  insert: string;
  label: string;
  hint: string;
}

export interface Source {
  /** The word at the cursor, without its first character, and where it begins. */
  at: (text: string, caret: number) => { query: string; from: number } | null;
  load: () => Promise<Suggestion[]>;
  match: (all: Suggestion[], query: string) => Suggestion[];
  /** What could not be loaded. */
  failed: string;
}

/** An input method uses Enter, Escape and the arrows for itself. Safari says so only by the key code. */
export const isComposing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229;

export function useSuggestions(sources: Source[], setValue: (text: string) => void) {
  const items = shallowRef<Suggestion[]>([]);
  const activeIndex = ref(0);
  const error = ref('');
  const shown = ref(false);
  const open = computed(() => shown.value && (items.value.length > 0 || !!error.value));

  let from = 0;
  let caret = 0;
  let begun = ''; // the word for which the list was loaded
  let list: Suggestion[] | null = null;
  let last = 0;

  function close() {
    last++;
    shown.value = false;
    begun = '';
  }

  async function onInput(el: HTMLTextAreaElement) {
    const at = el.selectionStart ?? el.value.length;
    const source = sources.find((s) => s.at(el.value, at));
    const word = source?.at(el.value, at);
    if (!source || !word) return close();
    const mine = ++last;
    const here = `${sources.indexOf(source)}:${word.from}`;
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
    if (list) items.value = source.match(list, word.query);
    [from, caret] = [word.from, at];
    activeIndex.value = 0;
    shown.value = true;
  }

  function choose(el: HTMLTextAreaElement, item: Suggestion) {
    setValue(el.value.slice(0, from) + item.insert + el.value.slice(caret));
    const at = from + item.insert.length;
    close();
    void nextTick(() => { el.focus(); el.setSelectionRange(at, at); });
  }

  /** Whether the menu has used the key. */
  function onKeydown(e: KeyboardEvent, el: HTMLTextAreaElement): boolean {
    if (!open.value || isComposing(e)) return false;
    const n = items.value.length;
    if (e.key === 'Escape') close();
    else if (!n) return false;
    else if (e.key === 'ArrowDown') activeIndex.value = (activeIndex.value + 1) % n;
    else if (e.key === 'ArrowUp') activeIndex.value = (activeIndex.value - 1 + n) % n;
    else if (e.key === 'Enter' || e.key === 'Tab') {
      const item = items.value[activeIndex.value];
      // Nothing is left to complete, so that Enter means what it means in the field.
      if (e.key === 'Enter' && el.value.slice(from, caret) === item.insert.trim()) { close(); return false; }
      choose(el, item);
    }
    else return false;
    e.preventDefault();
    return true;
  }

  return { open, items, activeIndex, error, onInput, onKeydown, choose, close };
}
