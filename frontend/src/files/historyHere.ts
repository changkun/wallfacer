// Who changed the lines of the file that is open in the editor.
import { shallowRef, watch, type Ref } from 'vue';
import { call } from '../stores/call';
import type { FileTab } from './editorTabs';
import type { History } from './lineHistory';

/** Asks once for each version of the file, as soon as its lines are seen. Nobody has asked for it, so nobody is told when there is no answer. */
export function useHistoryHere(tab: Ref<FileTab | undefined>, seen: () => boolean) {
  const history = shallowRef<History>();
  let known = '';
  watch(() => (seen() && tab.value?.state === 'text' ? tab.value.version : ''), async (version, _before, onCleanup) => {
    if (!version || version === known) return;
    const { workspace, path, saved } = tab.value!;
    const asking = new AbortController();
    onCleanup(() => asking.abort());
    try {
      const { version: of, commits, lines } = await call('GET /explorer/blame', { query: { workspace, path }, signal: asking.signal });
      // Of a newer version the lines are elsewhere. The file is read again then, and this asked again.
      if (asking.signal.aborted || of !== version) return;
      known = version;
      history.value = { commits, lines, text: saved };
    } catch {
      if (!asking.signal.aborted) history.value = undefined;
    }
  }, { immediate: true });
  return history;
}
