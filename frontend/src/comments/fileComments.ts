// Keeps the comments on files of the workspace in step with the server.
import { useSse } from '../lib/useSse';
import { inWorkspace } from '../stores/openWorkspace';
import { useThreadStore } from './threads';

/** For as long as the caller lives. What changed before the server began to listen is asked for. */
export function useFileComments() {
  const threads = useThreadStore();
  const load = () => { void threads.load(''); };
  useSse({ url: () => inWorkspace('/comments/stream'), listeners: { comments: load }, onOpen: load });
}
