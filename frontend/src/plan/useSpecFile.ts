// The text of a file of a workspace folder, kept in step with the file.
import { api, ApiError } from '../api/client';
import { useSse } from '../lib/useSse';
import { useResource } from '../ui/resource';
import { inWorkspace } from '../stores/openWorkspace';

/** For a component that shows one file for as long as it is mounted. */
export function useSpecFile(folder: string, path: string) {
  const query = new URLSearchParams({ path: `${folder}/${path}`, workspace: folder });
  const file = useResource(async (signal) => {
    try {
      return String(await api('GET', inWorkspace(`/explorer/file?${query}`), undefined, signal) ?? '');
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) throw new Error('There is no file at this path. It may have been moved, renamed or deleted.');
      throw e;
    }
  });
  // The stream says "connected" each time it has begun to watch, and what
  // changed before that was missed.
  const reload = () => { void file.reload(); };
  useSse({ url: () => inWorkspace(`/explorer/file/stream?${query}`), listeners: { connected: reload, changed: reload } });
  return file;
}
