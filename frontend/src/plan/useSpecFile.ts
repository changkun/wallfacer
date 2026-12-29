// The text of a file of a workspace folder, kept in step with the file.
import { ApiError } from '../api/client';
import { useSse } from '../lib/useSse';
import { call } from '../stores/call';
import { inWorkspace } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** For a component that shows one file for as long as it is mounted. */
export function useSpecFile(folder: string, path: string) {
  const query = { path: `${folder}/${path}`, workspace: folder };
  const file = useResource(async (signal) => {
    try {
      const answer = await call('GET /explorer/file', { query, signal }) ?? '';
      if (typeof answer === 'object' && answer.binary) throw new Error('The file is not text in UTF-8.');
      return String(answer);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) throw new Error('There is no file at this path. It may have been moved, renamed or deleted.');
      throw e;
    }
  });
  // The stream says "connected" each time it has begun to watch, and what
  // changed before that was missed.
  const reload = () => { void file.reload(); };
  useSse({ url: () => inWorkspace(`/explorer/file/stream?${new URLSearchParams(query)}`), listeners: { connected: reload, changed: reload } });
  return file;
}
