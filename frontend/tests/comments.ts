import type { CommentList, CommentState, CommentThread, ThreadComment } from '../src/api/types.gen';
import type { NewComment } from '../src/comments/threads';
import { field, Refusal, settle } from './page';

/** Takes the tick away with which a comment goes to its agent at once. */
export async function forLater() {
  field('Send to agent').click();
  await settle();
}

export const said = (id: string, text: string, over: Partial<ThreadComment> = {}): ThreadComment => ({ id, text, at: new Date().toISOString(), ...over });

export const aThread = (id: string, state: CommentState, over: Partial<CommentThread> = {}): CommentThread => ({
  id, folder: '', path: 'greeting.go', from: 2, to: 2, lines: 'new', state, said: [said(`${id}-1`, `Words of ${id}`)], sent: state === 'open' ? 0 : 1, ...over,
});

/** A server that has these comments on something, by what it is asked to do with them. */
function keeper(threads: CommentThread[], more: () => Omit<CommentList, 'threads'>) {
  const list = (): CommentList => ({ threads: threads.map((t) => ({ ...t })), ...more() });
  const change = (url: URL, to: (t: CommentThread) => void) => {
    const thread = threads.find((t) => t.id === url.pathname.split('/').at(-1));
    if (!thread) return new Refusal(404, 'This comment does not exist any more.', 'comment_not_found');
    to(thread);
    threads = threads.filter((t) => t.said.length);
    return list();
  };
  return {
    list,
    begin: ({ text, ...lines }: NewComment) => {
      const id = `c${threads.length + 1}`;
      threads.push(aThread(id, 'open', { ...lines, said: [said(`${id}-1`, text)] }));
      return list();
    },
    send: (sent: { threads: string[] }) => {
      for (const t of threads) if (sent.threads.includes(t.id)) Object.assign(t, { state: 'given', sent: t.said.length, receiver: { id: 'made', name: 'Made', ...t.receiver } });
      return list();
    },
    say: ({ text }: { text: string }, url: URL) => change(url, (t) => { t.said = [...t.said, said(`${t.id}-${t.said.length + 1}`, text)]; t.state = 'open'; }),
    change: (b: { resolved?: boolean; comment?: string; text?: string }, url: URL) => change(url, (t) => {
      if (b.resolved !== undefined) t.state = b.resolved ? 'resolved' : 'answered';
      else t.said = t.said.flatMap((c) => (c.id !== b.comment ? [c] : b.text ? [{ ...c, text: b.text }] : []));
    }),
  };
}

/** The comments that the server has on files of the workspace, and its answers to every change of them. */
export function commentsOnFiles(threads: CommentThread[] = [], more: () => Omit<CommentList, 'threads'> = () => ({})) {
  const { list, begin, send, say, change } = keeper(threads, more);
  return { 'GET /comments': list, 'POST /comments': begin, 'POST /comments/send': send, 'POST /comments/{thread}': say, 'PATCH /comments/{thread}': change };
}

/** The same on the changes of the task t1. */
export function commentsOnTask(threads: CommentThread[] = []) {
  const { list, begin, say, change } = keeper(threads, () => ({}));
  return { 'GET /tasks/t1/comments': list, 'POST /tasks/t1/comments': begin, 'POST /tasks/t1/comments/{thread}': say, 'PATCH /tasks/t1/comments/{thread}': change };
}
