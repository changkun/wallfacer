// The notes of the workspace that have the words of a search, which the server looks for in the transcripts too.
import { onScopeDispose, ref, watch, type Ref } from 'vue';
import { useResource } from '../ui/resource';
import { useKeptUp } from './keptUp';
import { listNotes } from './server';

/** A search waits until the person rests. */
const PAUSE_MS = 200;

export function useNoteList(search: Ref<string>) {
  /** What the notes that are here were asked for. */
  const asked = ref(search.value.trim());
  let timer: ReturnType<typeof setTimeout> | undefined;
  watch(search, (text) => {
    clearTimeout(timer);
    timer = setTimeout(() => { asked.value = text.trim(); }, text.trim() ? PAUSE_MS : 0);
  });
  onScopeDispose(() => clearTimeout(timer));

  const list = useResource((signal) => listNotes(asked.value, signal), { reloadOn: [asked] });
  useKeptUp(list.reload, () => !!list.data.value?.some((n) => n.state === 'writing'));
  return { list, asked };
}
