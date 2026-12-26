// The message to an agent while it is being written: a text, files, and comments on
// lines of the changes. All stay here until they are sent together, also when
// the task is closed or the page is loaded again. From then on it is on the task,
// until the agent reads it.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api } from '../../api/client';
import type { AttachedFile, Task } from '../../api/types';
import { idsOf } from '../../attachments/files';
import { getStored, removeStored, setStored } from '../../lib/storage';
import type { DiffFile, DiffLine } from './diff';
import { inWorkspace } from '../../stores/openWorkspace';

export interface LineComment {
  /** Where it belongs: the repository, the file, the side and the line. */
  at: string;
  repository: string;
  path: string;
  /** The line in the new file, or in the old one for a line that was removed. */
  line: number;
  removed: boolean;
  code: string;
  text: string;
}

export interface Reply {
  text: string;
  files: AttachedFile[];
  comments: LineComment[];
  /** When it was last written on. */
  at: number;
}

const KEY = 'wallfacer-replies';
const KEPT_MS = 60 * 24 * 60 * 60 * 1000;
const EMPTY: Reply = { text: '', files: [], comments: [], at: 0 };

export function placeOf(file: Pick<DiffFile, 'repository' | 'path'>, line: Pick<DiffLine, 'kind' | 'oldLine' | 'newLine'>): string {
  return [file.repository, file.path, line.kind === 'del' ? 'old' : 'new', line.newLine ?? line.oldLine].join('\n');
}

function stored(): Record<string, Reply> {
  try {
    const kept = JSON.parse(getStored(KEY) ?? '{}') as Record<string, Reply>;
    const recent = Object.entries(kept).filter(([, r]) => Array.isArray(r.comments) && r.at > Date.now() - KEPT_MS);
    return Object.fromEntries(recent.map(([task, r]) => [task, { ...EMPTY, ...r }]));
  } catch {
    return {};
  }
}

/** Code in a sentence, whatever backticks it holds. */
function quoted(code: string): string {
  const longest = Math.max(0, ...(code.match(/`+/g) ?? []).map((run) => run.length));
  const fence = '`'.repeat(longest + 1);
  return longest ? `${fence} ${code} ${fence}` : `${fence}${code}${fence}`;
}

/** What the agent is sent: the text, then the comments file by file. */
export function messageOf({ text, comments }: Pick<Reply, 'text' | 'comments'>): string {
  const written = comments.filter((c) => c.text.trim());
  const parts = text.trim() ? [text.trim()] : [];
  if (written.length) parts.push('## Comments on the changes');
  const several = new Set(written.map((c) => c.repository)).size > 1;
  for (const place of new Set(written.map((c) => `${c.repository}\n${c.path}`))) {
    const [repository, path] = place.split('\n');
    parts.push(`### ${several ? `${repository}: ` : ''}${path}`);
    for (const c of written.filter((o) => o.repository === repository && o.path === path).sort((a, b) => a.line - b.line)) {
      parts.push(`Line ${c.line}${c.removed ? ' (removed)' : ''}${c.code.trim() ? `, ${quoted(c.code.trim())}` : ''}:\n${c.text.trim()}`);
    }
  }
  return parts.join('\n\n');
}

export const useReplyStore = defineStore('replies', () => {
  const replies = ref(stored());

  const of = (taskId: string): Reply => replies.value[taskId] ?? EMPTY;
  function keep(taskId: string, change: Partial<Reply>) {
    const next = { ...of(taskId), ...change, at: Date.now() };
    const all = { ...replies.value };
    if (next.text.trim() || next.files.length || next.comments.length) all[taskId] = next;
    else delete all[taskId];
    replies.value = all;
    if (Object.keys(all).length) setStored(KEY, JSON.stringify(all));
    else removeStored(KEY);
  }

  const write = (taskId: string, text: string) => keep(taskId, { text });
  const attach = (taskId: string, files: AttachedFile[]) => keep(taskId, { files });

  /** Writes the comment on a line; an empty one goes away when it is left. */
  function comment(taskId: string, file: DiffFile, line: DiffLine, text: string) {
    const at = placeOf(file, line);
    const others = of(taskId).comments.filter((c) => c.at !== at);
    const number = line.newLine ?? line.oldLine ?? 0;
    keep(taskId, {
      comments: [...others, { at, repository: file.repository, path: file.path, line: number, removed: line.kind === 'del', code: line.text, text }],
    });
  }
  const remove = (taskId: string, at: string) => keep(taskId, { comments: of(taskId).comments.filter((c) => c.at !== at) });
  const clear = (taskId: string) => keep(taskId, { text: '', files: [], comments: [] });

  /** Takes a message back before the agent reads it; with `edit` into the field. */
  async function takeBack({ id, inbox }: Pick<Task, 'id' | 'inbox'>, message: string, edit: boolean) {
    await api('DELETE', inWorkspace(`/tasks/${id}/messages/${message}`));
    const taken = edit && inbox?.find((m) => m.id === message);
    if (!taken) return;
    const { text, files } = of(id);
    keep(id, { text: [taken.text, text].filter(Boolean).join('\n\n'), files: [...taken.files ?? [], ...files] });
  }
  const stopTurn = (taskId: string) => api('POST', inWorkspace(`/tasks/${taskId}/stop`));

  /** Sends it; it is kept when that fails, and what was written meanwhile too. */
  async function send(taskId: string) {
    const sent = of(taskId);
    await api('POST', inWorkspace(`/tasks/${taskId}/feedback`), { message: messageOf(sent), ...(sent.files.length && { files: idsOf(sent.files) }) });
    if (of(taskId) === sent) clear(taskId);
  }

  return { of, write, attach, comment, remove, clear, send, takeBack, stopTurn };
});
