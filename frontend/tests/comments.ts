import type { CommentList, CommentState, CommentThread, ThreadComment } from '../src/api/types.gen';
import type { NewComment } from '../src/comments/threads';
import { Refusal } from './page';

export const said = (id: string, text: string, over: Partial<ThreadComment> = {}): ThreadComment => ({ id, text, at: new Date().toISOString(), ...over });

export const aThread = (id: string, state: CommentState, over: Partial<CommentThread> = {}): CommentThread => ({
  id, folder: '', path: 'greeting.go', from: 2, to: 2, lines: 'new', state, said: [said(`${id}-1`, `Words of ${id}`)], sent: state === 'open' ? 0 : 1, ...over,
});

/** The comments that the server has on something, and its answers to every change of them. */
export function keepingComments(about: string, threads: CommentThread[] = [], more: () => Omit<CommentList, 'threads'> = () => ({})) {
  const at = `${about}/comments`;
  const list = () => ({ threads: threads.map((t) => ({ ...t })), ...more() });
  const change = (id: string, to: (t: CommentThread) => unknown) => {
    const thread = threads.find((t) => t.id === id);
    if (!thread) return new Refusal(404, 'This comment does not exist any more.', 'comment_not_found');
    to(thread);
    threads = threads.filter((t) => t.said?.length);
    return list();
  };
  const each = Object.fromEntries(['c1', 'c2', 'c3'].flatMap((id) => [
    [`POST ${at}/${id}`, ({ text }: { text: string }) => change(id, (t) => { t.said = [...t.said!, said(`${id}-${t.said!.length + 1}`, text)]; t.state = 'open'; })],
    [`PATCH ${at}/${id}`, (b: { resolved?: boolean; comment?: string; text?: string }) => change(id, (t) => {
      if (b.resolved !== undefined) t.state = b.resolved ? 'resolved' : 'answered';
      else t.said = t.said!.flatMap((c) => (c.id !== b.comment ? [c] : b.text ? [{ ...c, text: b.text }] : []));
    })],
  ]));
  return {
    [`GET ${at}`]: list,
    [`POST ${at}`]: ({ text, ...lines }: NewComment) => {
      const id = `c${threads.length + 1}`;
      threads.push(aThread(id, 'open', { ...lines, said: [said(`${id}-1`, text)] }));
      return list();
    },
    [`POST ${at}/send`]: (sent: { threads: string[] }) => {
      for (const t of threads) if (sent.threads.includes(t.id)) Object.assign(t, { state: 'given', sent: t.said!.length, receiver: { id: 'made', name: 'Made', ...t.receiver } });
      return list();
    },
    ...each,
  };
}
