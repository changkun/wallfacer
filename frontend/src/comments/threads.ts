// The comments on lines of files and what agents answer, as the server has them: those on the
// changes of a task and those on the files of the workspace. Every change of one is answered
// with all of them, since a line can have moved meanwhile.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import type { CommentList, CommentThread, TaskRecord, ThreadComment } from '../api/types.gen';
import { t } from '../i18n';
import { instant } from '../lib/format';
import { COMMENT_STATE } from '../lib/labels';
import { inProject, useProjectsStore } from '../projects/projects';
import { call, type BodyOf } from '../stores/call';
import { here } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { startOf } from '../task/state';
import { reason } from '../ui/action';

export type Thread = CommentThread;

export type NewComment = BodyOf<'POST /comments'>;
type Change = BodyOf<'PATCH /comments/{thread}'>;

/** The task whose changes the comments are on, or none for files of the workspace. */
const taskOf = (what: string) => /^\/tasks\/(.+)$/.exec(what)?.[1];

/** The requests about the comments on something, which is named as the store does it. */
function about(what: string) {
  const id = taskOf(what);
  if (!id) {
    return {
      list: () => call('GET /comments'),
      begin: (body: NewComment) => call('POST /comments', { body }),
      say: (thread: string, text: string) => call('POST /comments/{thread}', { thread, body: { text } }),
      change: (thread: string, body: Change) => call('PATCH /comments/{thread}', { thread, body }),
    };
  }
  return {
    list: () => call('GET /tasks/{id}/comments', { id }),
    begin: (body: NewComment) => call('POST /tasks/{id}/comments', { id, body }),
    say: (thread: string, text: string) => call('POST /tasks/{id}/comments/{thread}', { id, thread, body: { text } }),
    change: (thread: string, body: Change) => call('PATCH /tasks/{id}/comments/{thread}', { id, thread, body }),
  };
}

type Listed = CommentList & { failed: string };
const NOTHING: Listed = { threads: [], failed: '' };

export const useThreadStore = defineStore('commentThreads', () => {
  const lists = ref<Record<string, Listed>>({});
  /** Each workspace has files of its own. */
  const keyOf = (what: string) => here() + what;

  let asked = 0;
  const shown: Record<string, number> = {};
  /** An answer that a later one has overtaken says what was, and is dropped. */
  function put(at: string, turn: number, list: Listed) {
    if (turn < (shown[at] ?? 0)) return;
    shown[at] = turn;
    lists.value = { ...lists.value, [at]: list };
  }
  async function answered(what: string, answer: Promise<CommentList>) {
    const at = keyOf(what);
    const turn = ++asked;
    put(at, turn, { ...await answer, failed: '' });
  }
  const list = (what: string) => lists.value[keyOf(what)] ?? NOTHING;

  /** The comments on something: "/tasks/ID" for the changes of a task, "" for files of the workspace. */
  const of = (what: string) => list(what).threads;
  /** Why they could not be loaded, or ''. */
  const failed = (what: string) => list(what).failed;
  async function load(what: string) {
    const [at, turn] = [keyOf(what), asked + 1]; // Another workspace may be open when it fails.
    try {
      await answered(what, about(what).list());
    } catch (e) {
      put(at, turn, { ...lists.value[at] ?? NOTHING, failed: reason(e) });
    }
  }

  /** Begins one, and says which it is. */
  async function begin(what: string, comment: NewComment): Promise<string> {
    const known = new Set(of(what).map((t) => t.id));
    await answered(what, about(what).begin(comment));
    return of(what).find((t) => !known.has(t.id) && t.said[0]?.text === comment.text)?.id ?? '';
  }
  /** Gives comments on files to their agents, or each kind of them to a new one. */
  const send = (threads: string[], toNew = false) => answered('', call('POST /comments/send', { body: { threads, new: toNew, ...inProject(useProjectsStore().forNew) } }));
  /** Gives one comment to its agent. That of a task begins with it, or reads it after what it does now. */
  async function give(what: string, thread: string) {
    const id = taskOf(what);
    if (!id) return send([thread]);
    await call('POST /tasks/{id}/feedback', { id, body: { message: '', comments: [thread] } });
    await load(what);
  }

  // An older server of a team names nobody, and an ID says nothing to a person.
  const nameless = computed(() => {
    const { threads, people } = list('');
    const said = threads.flatMap((t) => t.said).sort((a, b) => a.at.localeCompare(b.at));
    return [...new Set(said.map((c) => c.person ?? ''))].filter((id) => id && !people?.[id]?.name);
  });
  /** Whoever wrote a comment, as the person who reads it calls them. */
  function authorOf({ person, agent }: ThreadComment): string {
    if (!person) return agent ? t('Agent') : t('You');
    const name = list('').people?.[person]?.name || t('Person {0}', nameless.value.indexOf(person) + 1);
    return agent ? t('{0}’s agent', name) : name;
  }

  /** How far a comment is. Without room for one more task, the one that got it has not begun. */
  function stateOf({ state, receiver }: Thread): string {
    const task = receiver?.kind === 'task' ? useTaskStore().find(receiver.id) : null;
    if (state !== 'given' || task?.status !== 'backlog') return COMMENT_STATE[state];
    return startOf(task) || t('In the backlog');
  }

  /** The task in which an agent did what a comment asks for, while its work is not in the file yet. */
  function unmergedOf({ state, task: id, said }: Thread): TaskRecord | null {
    const task = state === 'answered' && id ? useTaskStore().find(id) : null;
    const answered = instant(said.at(-1)?.at);
    return task && task.status !== 'done' && !task.merges?.some((m) => instant(m.at) > answered) ? task : null;
  }

  return {
    of, failed, load, begin, send, give, authorOf, stateOf, unmergedOf,
    /** The repositories here whose comments do not come, because the person cannot read them at their host. */
    unreadable: computed(() => list('').unreadable ?? []),
    say: (what: string, thread: string, text: string) => answered(what, about(what).say(thread, text)),
    /** Gives a comment that no agent has yet another text. Without one, it is removed. */
    rewrite: (what: string, thread: string, comment: string, text: string) => answered(what, about(what).change(thread, { comment, text })),
    resolve: (what: string, thread: string, resolved: boolean) => answered(what, about(what).change(thread, { resolved })),
  };
});

/** Those that go with what is sent next. */
export const unsent = (threads: Thread[]) => threads.filter((t) => t.state === 'open');

/**
 * Of those, the ones in which the person has said something that no agent has. What others of a
 * team say is often meant for people, and goes to an agent one by one.
 */
export const ownUnsent = (threads: Thread[]) => unsent(threads).filter((t) => t.said.slice(t.sent).some((c) => !c.agent && !c.person));
