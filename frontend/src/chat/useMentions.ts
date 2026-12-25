// The files of the workspace, offered while a word with "@" in front is typed.
import { computed } from 'vue';
import { api } from '../api/client';
import { basename } from '../lib/paths';
import { filterMentionFiles, mentionQueryAt } from './mentions';
import { useSuggestions, type Source, type Suggestion } from './useSuggestions';

const suggest = (file: string): Suggestion => ({ insert: `@${file} `, label: basename(file), hint: file });

export const fileSource: Source = {
  at(text, caret) {
    const word = mentionQueryAt(text, caret);
    return word && { query: word.query, from: word.atIdx };
  },
  load: async () => ((await api<{ files: string[] | null }>('GET', '/api/files')).files ?? []).map(suggest),
  match: (all, query) => filterMentionFiles(all.map((s) => s.hint), query).map(suggest),
  failed: 'The files could not be loaded.',
};

/** The menu for a field that takes files only. */
export function useMentions(opts: { setValue: (v: string) => void }) {
  const menu = useSuggestions([fileSource], opts.setValue);
  // Such a field has no place for a failure, so that the menu is not there then.
  const open = computed(() => menu.open.value && menu.items.value.length > 0);
  return {
    open,
    items: computed(() => menu.items.value.map((s) => s.hint)),
    activeIndex: menu.activeIndex,
    onInput: menu.onInput,
    onKeydown: (e: KeyboardEvent, el: HTMLTextAreaElement) => open.value && menu.onKeydown(e, el),
    choose: (el: HTMLTextAreaElement, file: string) => menu.choose(el, suggest(file)),
    close: menu.close,
  };
}
