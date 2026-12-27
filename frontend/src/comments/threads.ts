// The comments on lines of files and what agents answer, as the server has them: those on the
// changes of a task and those on the files of the workspace. Every change of one is answered
// with all of them, since a line can have moved meanwhile.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { CommentList, CommentThread, ThreadComment } from '../api/types.gen';
import { COMMENT_STATE, TASK_STATUS } from '../lib/labels';
import { inProject, useProjectsStore } from '../projects/projects';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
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

type Listed = Full<CommentList> & { failed: string };
const NOTHING: Listed = { threads: [], failed: '' };

export const useThreadStore = defineStore('commentThreads', () => {
  const lists = ref<Record<string, Listed>>({});
  const address = (about: string) => inWorkspace(`${about}/comments`);

  let asked = 0;
  const shown: Record<string, number> = {};
  /** An answer that a later one has overtaken says what was, and is dropped. */
  function put(at: string, turn: number, list: Listed) {
    if (turn < (shown[at] ?? 0)) return;
    shown[at] = turn;
    lists.value = { ...lists.value, [at]: list };
  }
  async function ask(about: string, method: 'GET' | 'POST' | 'PATCH', path = '', body?: unknown) {
    const at = address(about);
    const turn = ++asked;
    put(at, turn, { ...await api<Full<CommentList>>(method, at + path, body), failed: '' });
  }
  const list = (about: string) => lists.value[address(about)] ?? NOTHING;

  /** The comments on something: "/tasks/ID" for the changes of a task, "" for files of the workspace. */
  const of = (about: string) => list(about).threads;
  /** Why they could not be loaded, or ''. */
  const failed = (about: string) => list(about).failed;
  async function load(about: string) {
    const turn = asked + 1;
    try {
      await ask(about, 'GET');
    } catch (e) {
      put(address(about), turn, { ...list(about), failed: reason(e) });
    }
  }

  // An older server of a team names nobody, and an ID says nothing to a person.
  const nameless = computed(() => {
    const { threads, people } = list('');
    const said = threads.flatMap((t) => t.said).sort((a, b) => a.at.localeCompare(b.at));
    return [...new Set(said.map((c) => c.person ?? ''))].filter((id) => id && !people?.[id]?.name);
  });
  /** Whoever wrote a comment, as the person who reads it calls them. */
  function authorOf({ person, agent }: ThreadComment): string {
    if (!person) return agent ? 'Agent' : 'You';
    const name = list('').people?.[person]?.name || `Person ${nameless.value.indexOf(person) + 1}`;
    return agent ? `${name}’s agent` : name;
  }

  /** How far a comment is. Without room for one more task, the one that got it has not begun. */
  function stateOf({ state, receiver }: Thread): string {
    const task = receiver?.kind === 'task' ? useTaskStore().find(receiver.id) : null;
    return state === 'given' && task?.status === 'backlog' ? `In the ${TASK_STATUS.backlog.label.toLowerCase()}` : COMMENT_STATE[state];
  }

  return {
    of, failed, load, authorOf, stateOf,
    /** The repositories here whose comments do not come, because the person cannot read them at their host. */
    unreadable: computed(() => list('').unreadable ?? []),
    begin: (about: string, comment: NewComment) => ask(about, 'POST', '', comment),
    say: (about: string, thread: string, text: string) => ask(about, 'POST', `/${thread}`, { text }),
    /** Gives a comment that no agent has yet another text. Without one, it is removed. */
    rewrite: (about: string, thread: string, comment: string, text: string) => ask(about, 'PATCH', `/${thread}`, { comment, text }),
    resolve: (about: string, thread: string, resolved: boolean) => ask(about, 'PATCH', `/${thread}`, { resolved }),
    /** Gives comments on files to their agents, or each kind of them to a new one. */
    send: (threads: string[], toNew = false) => ask('', 'POST', '/send', { threads, new: toNew, ...inProject(useProjectsStore().forNew) }),
  };
});

/** Those that go with what is sent next. */
export const unsent = (threads: Thread[]) => threads.filter((t) => t.state === 'open');

/**
 * Of those, the ones in which the person has said something that no agent has. What others of a
 * team say is often meant for people, and goes to an agent one by one.
 */
export const ownUnsent = (threads: Thread[]) => unsent(threads).filter((t) => t.said.slice(t.sent).some((c) => !c.agent && !c.person));
