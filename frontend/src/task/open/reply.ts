// The message to an agent while it is being written: a text and files, and the comments on
// lines whose field is still open. All stay here when the task is closed or the page is loaded
// again. From then on the message is on the task until the agent reads it, and a comment is
// with the others on the changes.
import { defineStore } from 'pinia';
import type { AttachedFile, Task } from '../../api/types';
import { idsOf } from '../../attachments/files';
import { unsent, useThreadStore } from '../../comments/threads';
import { keptDrafts } from '../../lib/drafts';
import type { LineComment } from './diff';
import { call } from '../../stores/call';

export interface Reply {
  text: string;
  files: AttachedFile[];
  comments: LineComment[];
  /** When it was last written on. */
  at: number;
}

/** How the store of the comments names those on the changes of a task. */
export const aboutTask = (taskId: string) => `/tasks/${taskId}`;

export const useReplyStore = defineStore('replies', () => {
  const { of, keep } = keptDrafts<Omit<Reply, 'at'>>('wallfacer-replies', { text: '', files: [], comments: [] }, (r) => !r.text.trim() && !r.files.length && !r.comments.length);

  const write = (taskId: string, text: string) => keep(taskId, { text });
  /** Puts words after those that are there. */
  const add = (taskId: string, words: string) => write(taskId, [of(taskId).text.trim(), words].filter(Boolean).join('\n\n'));
  const attach = (taskId: string, files: AttachedFile[]) => keep(taskId, { files });

  /** Writes the comment on a line, in place of the one that is there. */
  const comment = (taskId: string, written: LineComment) => keep(taskId, { comments: [...of(taskId).comments.filter((c) => c.at !== written.at), written] });
  const remove = (taskId: string, at: string) => keep(taskId, { comments: of(taskId).comments.filter((c) => c.at !== at) });

  const threads = useThreadStore();
  const written = (taskId: string) => of(taskId).comments.filter((c) => c.text.trim());
  /** Whether there is something to send. */
  const isBegun = (taskId: string) => !!of(taskId).text.trim() || !!of(taskId).files.length || !!written(taskId).length || !!unsent(threads.of(aboutTask(taskId))).length;
  /** Hands a comment to the server, and says which one it is there. It is no draft any more then. */
  async function post(taskId: string, c: LineComment) {
    const thread = await threads.begin(aboutTask(taskId), { folder: c.repository, path: c.path, removed: c.removed, from: c.line, to: c.line, lines: c.code, text: c.text.trim() });
    remove(taskId, c.at);
    return thread;
  }

  /** Takes a message back before the agent reads it; with `edit` into the field. */
  async function takeBack({ id, inbox }: Pick<Task, 'id' | 'inbox'>, message: string, edit: boolean) {
    await call('DELETE /tasks/{id}/messages/{message}', { id, message });
    const taken = edit && inbox?.find((m) => m.id === message);
    if (!taken) return;
    const { text, files } = of(id);
    keep(id, { text: [taken.text, text].filter(Boolean).join('\n\n'), files: [...taken.files ?? [], ...files] });
  }
  const stopTurn = (taskId: string) => call('POST /tasks/{id}/stop', { id: taskId });

  /** Sends it with all comments that the agent does not have. What fails is kept, and what was written meanwhile too. */
  async function send(taskId: string) {
    const { text, files } = of(taskId);
    for (const c of written(taskId)) await post(taskId, c);
    const comments = unsent(threads.of(aboutTask(taskId))).map((t) => t.id);
    await call('POST /tasks/{id}/feedback', { id: taskId, body: { message: text.trim(), ...(files.length && { files: idsOf(files) }), ...(comments.length && { comments }) } });
    const now = of(taskId);
    keep(taskId, { comments: written(taskId), ...(now.text === text && { text: '' }), ...(now.files === files && { files: [] }) });
    if (comments.length) await threads.load(aboutTask(taskId));
  }

  return { of, write, add, attach, comment, remove, written, isBegun, post, send, takeBack, stopTurn };
});
