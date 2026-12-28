// Something a screen loads from the server. LoadState.vue draws it.
import { onScopeDispose, ref, shallowRef, watch, type Ref, type WatchSource } from 'vue';
import { ApiError } from '../api/client';
import { onReturn } from '../lib/connection';
import { reason } from './action';

export interface Resource<T> {
  data: Ref<T | undefined>;
  /** The reason the last load failed, or ''. Earlier data stays in place. */
  error: Ref<string>;
  loading: Ref<boolean>;
  reload: () => Promise<void>;
}

/**
 * Loads at once, and again when one of the sources in reloadOn changes. load gets what is there
 * already, so that it can ask for the rest of something that only grows. The
 * answer to a load that a later one has overtaken is dropped. forgetOn names
 * what the data belongs to: when it changes, the old data is not shown again.
 * What the server did not answer is asked again when it is back.
 */
export function useResource<T>(
  load: (signal: AbortSignal, have: T | undefined) => Promise<T>,
  options: { reloadOn?: WatchSource<unknown>[]; forgetOn?: WatchSource<unknown>[] } = {},
): Resource<T> {
  const data = shallowRef<T | undefined>();
  const error = ref('');
  const loading = ref(false);
  let current: AbortController | null = null;
  let unanswered = false;

  async function reload() {
    current?.abort();
    const mine = new AbortController();
    current = mine;
    loading.value = true;
    try {
      const value = await load(mine.signal, data.value);
      if (current !== mine) return;
      data.value = value;
      error.value = '';
      unanswered = false;
    } catch (e) {
      if (current !== mine) return;
      error.value = reason(e);
      unanswered = e instanceof ApiError && e.code === 'unreachable';
    }
    loading.value = false;
  }

  if (options.forgetOn?.length) watch(options.forgetOn, () => { data.value = undefined; void reload(); });
  if (options.reloadOn?.length) watch(options.reloadOn, () => { void reload(); });
  onReturn(() => { if (unanswered) void reload(); });
  onScopeDispose(() => { current?.abort(); current = null; });
  void reload();
  return { data, error, loading, reload };
}
