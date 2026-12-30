// The text of a file of a workspace folder, kept in step with the file.
import { ApiError } from '../api/client';
import { readFile } from '../files/file';
import { t } from '../i18n';
import { useSse } from '../lib/useSse';
import { inWorkspace } from '../stores/openWorkspace';
import { useResource } from '../ui/resource';

/** For a component that shows one file for as long as it is mounted. */
export function useSpecFile(folder: string, path: string) {
  const query = { spec: path, workspace: folder };
  const file = useResource(async (signal) => {
    try {
      const content = await readFile(query, signal);
      if (content.kind === 'binary') throw new Error(t('This is not a text file.'));
      return content.text;
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) throw new Error(t('File not found. It may have been moved or deleted.'));
      throw e;
    }
  });
  // The stream says "connected" each time it has begun to watch, and what
  // changed before that was missed.
  const reload = () => { void file.reload(); };
  useSse({ url: () => inWorkspace(`/explorer/file/stream?${new URLSearchParams(query)}`), listeners: { connected: reload, changed: reload } });
  return file;
}
