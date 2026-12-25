// What only the server can find: archived tasks, the summaries of the work, and
// text inside the docs.
import { ref, shallowRef, watch, type Ref } from 'vue';
import { api } from '../api/client';
import type { DocSearchHit, Task, TaskSearchResult } from '../api/types.gen';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';

export type FoundTask = Task & Partial<Pick<TaskSearchResult, 'snippet' | 'matched_field'>>;

/** The server answers nothing to a shorter text. */
const SHORTEST = 2;
const WAIT_MS = 200;

interface Answer<T> {
  found: Ref<T[]>;
  state: Ref<'idle' | 'asking' | 'failed'>;
}

/** Without an address nothing is asked. */
function useAnswer<T>(at: () => string, query: Ref<string>): Answer<T> {
  const found = shallowRef<T[]>([]);
  const state = ref<'idle' | 'asking' | 'failed'>('idle');
  watch(query, (text, _, onCleanup) => {
    const q = text.trim();
    const address = at();
    found.value = [];
    state.value = !address || [...q].length < SHORTEST ? 'idle' : 'asking';
    if (state.value === 'idle') return;
    const asking = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const answer = await api<T[] | null>('GET', `${address}?${new URLSearchParams({ q })}`, undefined, asking.signal);
        if (asking.signal.aborted) return;
        found.value = answer ?? [];
        state.value = 'idle';
      } catch {
        // The panel says what was not searched.
        if (!asking.signal.aborted) state.value = 'failed';
      }
    }, WAIT_MS);
    onCleanup(() => { clearTimeout(timer); asking.abort(); });
  }, { immediate: true });
  return { found, state };
}

export function useServerSearch(query: Ref<string>) {
  const workspace = useOpenWorkspaceStore();
  return {
    tasks: useAnswer<FoundTask>(() => workspace.id && inWorkspace('/tasks/search'), query),
    docs: useAnswer<DocSearchHit>(() => '/api/docs-search', query),
  };
}
