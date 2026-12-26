// What only the server can find: archived tasks, the summaries of the work, text
// inside the docs, notes and events. Of the last two the browser has none.
import { ref, shallowRef, watch, type Ref } from 'vue';
import { api } from '../api/client';
import type { CalendarEvent, DocSearchHit, Task, TaskSearchResult } from '../api/types.gen';
import { listNotes } from '../notes/server';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { reason } from '../ui/action';

export type FoundTask = Task & Partial<Pick<TaskSearchResult, 'snippet' | 'matched_field'>>;

/** The search for tasks and for docs answers nothing to a shorter text. */
const SHORTEST = 2;
const WAIT_MS = 200;

export interface Answer<T> {
  found: Ref<T[]>;
  state: Ref<'idle' | 'asking' | 'failed'>;
  /** What the server said when it failed. */
  error: Ref<string>;
}

/** Asks for each text that is wanted. */
function useAnswer<T>(query: Ref<string>, wanted: (text: string) => boolean, ask: (text: string, signal: AbortSignal) => Promise<T[] | null>): Answer<T> {
  const found = shallowRef<T[]>([]);
  const state = ref<'idle' | 'asking' | 'failed'>('idle');
  const error = ref('');
  watch(() => (wanted(query.value) ? query.value : undefined), (text, _, onCleanup) => {
    found.value = [];
    error.value = '';
    state.value = text === undefined ? 'idle' : 'asking';
    if (text === undefined) return;
    const asking = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const answer = await ask(text, asking.signal);
        if (asking.signal.aborted) return;
        found.value = answer ?? [];
        state.value = 'idle';
      } catch (e) {
        // The panel says what was not searched.
        if (asking.signal.aborted) return;
        error.value = reason(e);
        state.value = 'failed';
      }
    }, text ? WAIT_MS : 0);
    onCleanup(() => { clearTimeout(timer); asking.abort(); });
  }, { immediate: true });
  return { found, state, error };
}

const search = <T>(address: () => string) => (q: string, signal: AbortSignal) => api<T[] | null>('GET', `${address()}?${new URLSearchParams({ q })}`, undefined, signal);

/** `type` is the only type that is looked at, or "all". */
export function useServerSearch(query: Ref<string>, type: Ref<string>) {
  const workspace = useOpenWorkspaceStore();
  const long = (text: string) => [...text].length >= SHORTEST;
  /** The list of all of them is only shown under their own type. */
  const looked = (id: string) => (text: string) => !!workspace.id && (type.value === id || (type.value === 'all' && !!text));
  return {
    tasks: useAnswer(query, (text) => !!workspace.id && long(text), search<FoundTask>(() => inWorkspace('/tasks/search'))),
    docs: useAnswer(query, long, search<DocSearchHit>(() => '/api/docs-search')),
    notes: useAnswer(query, looked('notes'), listNotes),
    events: useAnswer(query, looked('events'), search<CalendarEvent>(() => '/api/schedule/search')),
  };
}
