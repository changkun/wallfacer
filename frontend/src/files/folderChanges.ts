// Says when a folder has changed on disk: a file in it was written, added or
// removed. One stream serves everything on the page that asks. A page that is
// out of sight has none; it asks again when it comes back.
import { onScopeDispose, watch } from 'vue';
import type { FoldersChanged } from '../api/types';
import { openEvents } from '../lib/useSse';
import { inWorkspace } from '../stores/openWorkspace';

/** Takes the folders that have changed, or null when any of them may have. */
type Heard = (folders: string[] | null) => void;

const askers = new Map<Heard, () => string[]>();
let watched = new Set<string>();
/** The workspace that the stream belongs to; two can have a folder in common. */
let of = '';
let close: (() => void) | undefined;

const tell = (folders: string[] | null) => { for (const heard of askers.keys()) heard(folders); };

function open(folders: Set<string>) {
  close?.();
  watched = folders;
  of = inWorkspace('');
  close = openEvents(inWorkspace(`/explorer/stream?paths=${encodeURIComponent([...folders].join(','))}`), {
    listeners: {
      // What changed before the server began to look is not reported.
      connected: () => tell(null),
      refresh: (data) => {
        const { paths } = data as FoldersChanged;
        // The server names a folder behind a link by its real path.
        tell(paths?.every((path) => folders.has(path)) ? paths : null);
      },
    },
  });
}

function follow() {
  const folders = new Set([...askers.values()].flatMap((asked) => asked()));
  if (!folders.size || document.visibilityState === 'hidden') {
    close?.();
    close = undefined;
  } else if (!close || of !== inWorkspace('') || [...folders].some((f) => !watched.has(f))) {
    open(folders);
  }
}

/** Calls heard for changes in the folders for as long as the caller lives. */
export function useFolderChanges(folders: () => string[], heard: Heard) {
  if (!askers.size) document.addEventListener('visibilitychange', follow);
  askers.set(heard, folders);
  watch([folders, () => inWorkspace('')], follow, { immediate: true });
  onScopeDispose(() => {
    askers.delete(heard);
    if (!askers.size) document.removeEventListener('visibilitychange', follow);
    follow();
  });
}
