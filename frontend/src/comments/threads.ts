// The comments on lines of files and what agents answer, as the server has them: those on the
// changes of a task and those on the files of the workspace. Every change of one is answered
// with all of them, since a line can have moved meanwhile.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { CommentList, CommentThread } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';
import { reason } from '../ui/action';

export type Thread = Full<CommentThread>;

export interface NewComment {
  /** The repository, or nothing when there is one. */
  folder: string;
  path: string;
  /** The lines are in the file as it was. */
  removed?: boolean;
  from: number;
  to: number;
  /** What they say on the screen. */
  lines: string;
  text: string;
}

const NONE: Thread[] = [];

export const useThreadStore = defineStore('commentThreads', () => {
  const lists = ref<Record<string, { threads: Thread[]; failed: string }>>({});
  const address = (about: string) => inWorkspace(`${about}/comments`);

  let asked = 0;
  const shown: Record<string, number> = {};
  /** An answer that a later one has overtaken says what was, and is dropped. */
  function put(at: string, turn: number, list: { threads: Thread[]; failed: string }) {
    if (turn < (shown[at] ?? 0)) return;
    shown[at] = turn;
    lists.value = { ...lists.value, [at]: list };
  }
  async function ask(about: string, method: 'GET' | 'POST' | 'PATCH', path = '', body?: unknown) {
    const at = address(about);
    const turn = ++asked;
    put(at, turn, { failed: '', threads: (await api<Full<CommentList>>(method, at + path, body)).threads });
  }

  /** The comments on something: "/tasks/ID" for the changes of a task, "" for files of the workspace. */
  const of = (about: string) => lists.value[address(about)]?.threads ?? NONE;
  /** Why they could not be loaded, or ''. */
  const failed = (about: string) => lists.value[address(about)]?.failed ?? '';
  async function load(about: string) {
    const turn = asked + 1;
    try {
      await ask(about, 'GET');
    } catch (e) {
      put(address(about), turn, { threads: of(about), failed: reason(e) });
    }
  }

  return {
    of, failed, load,
    begin: (about: string, comment: NewComment) => ask(about, 'POST', '', comment),
    say: (about: string, thread: string, text: string) => ask(about, 'POST', `/${thread}`, { text }),
    /** Gives a comment that no agent has yet another text. Without one, it is removed. */
    rewrite: (about: string, thread: string, comment: string, text: string) => ask(about, 'PATCH', `/${thread}`, { comment, text }),
    resolve: (about: string, thread: string, resolved: boolean) => ask(about, 'PATCH', `/${thread}`, { resolved }),
  };
});

/** Those that go with what is sent next. */
export const unsent = (threads: Thread[]) => threads.filter((t) => t.state === 'open');
