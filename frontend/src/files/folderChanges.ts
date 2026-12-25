// Says when a folder has changed on disk: a file in it was written, added or
// removed. One stream serves everything on the page that asks, because a
// browser keeps only six connections to a server and a stream holds one for as
// long as it is open. A page that is out of sight has none; it asks again when
// it comes back.
import { onScopeDispose, watch } from 'vue';
import type { FoldersChanged } from '../api/types';
import { withAuthToken } from '../api/client';

/** Takes the folders that have changed, or null when any of them may have. */
type Heard = (folders: string[] | null) => void;

const askers = new Map<Heard, () => string[]>();
let stream: EventSource | null = null;
let watched = new Set<string>();
let again: ReturnType<typeof setTimeout> | undefined;

function close() {
  clearTimeout(again);
  stream?.close();
  stream = null;
}

const tell = (folders: string[] | null) => { for (const heard of askers.keys()) heard(folders); };

function open(folders: Set<string>) {
  close();
  watched = folders;
  const mine = new EventSource(withAuthToken(`/api/explorer/stream?paths=${encodeURIComponent([...folders].join(','))}`));
  stream = mine;
  // What changed before the server began to look is not reported.
  mine.addEventListener('connected', () => tell(null));
  mine.addEventListener('refresh', (e) => {
    const { paths } = JSON.parse((e as MessageEvent).data) as FoldersChanged;
    // The server names a folder behind a link by its real path.
    tell(paths?.every((path) => watched.has(path)) ? paths : null);
  });
  mine.onerror = () => {
    // The browser tries again by itself unless the server has refused.
    if (stream === mine && mine.readyState === EventSource.CLOSED) again = setTimeout(() => open(watched), 5000);
  };
}

function follow() {
  const folders = new Set([...askers.values()].flatMap((asked) => asked()));
  if (!folders.size || document.visibilityState === 'hidden') close();
  else if (!stream || [...folders].some((f) => !watched.has(f))) open(folders);
}

/** Calls heard for changes in the folders for as long as the caller lives. */
export function useFolderChanges(folders: () => string[], heard: Heard) {
  if (!askers.size) document.addEventListener('visibilitychange', follow);
  askers.set(heard, folders);
  watch(folders, follow, { immediate: true });
  onScopeDispose(() => {
    askers.delete(heard);
    if (!askers.size) document.removeEventListener('visibilitychange', follow);
    follow();
  });
}
