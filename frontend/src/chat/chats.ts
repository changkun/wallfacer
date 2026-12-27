// The chats of the open workspace. All that is said in one belongs to the chat,
// not to the page that shows it: it goes on when the page is left, and two
// pages show the same.
import { defineStore } from 'pinia';
import { computed, markRaw, onScopeDispose, reactive, ref, watch } from 'vue';
import { api, ApiError } from '../api/client';
import type { ChatAcknowledgement, ChatPromptUndoResult, ChatSession, ChatSessionList, ChatUndoResult } from '../api/types';
import { getStored, removeStored, setStored } from '../lib/storage';
import { inProject, useProjectsStore } from '../projects/projects';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { reason } from '../ui/action';
import { useResource } from '../ui/resource';
import { useToastStore } from '../ui/toast';
import { isUnnamed, newestFirst, titleFrom } from './chatList';
import { useSending } from './sending';
import { readKept } from './kept';
import { isNew, messagesUrl, NEW, taskOfNew, useTalks, type Message } from './talks';

/** Set while the person is in a new chat, for the next visit. */
const AT_NEW = 'wallfacer-chat-at-new';
const POLL_MS = 3000;
const chatUrl = (id: string) => inWorkspace(`/agent/sessions/${encodeURIComponent(id)}`);

export const useChatStore = defineStore('chats', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const toasts = useToastStore();
  const projects = useProjectsStore();
  const talks = useTalks(() => workspace.id);
  const { talk, kept, keep } = talks;

  // --- The list -------------------------------------------------------------

  // Numbers what happens, to tell whether an answer is older than a change here.
  let last = 0;
  const tick = () => ++last;

  const list = useResource(async (signal) => {
    const asked = tick();
    if (!workspace.id) return { chats: [], active: '', busy: '', asked };
    const answer = await api<ChatSessionList>('GET', inWorkspace('/agent/sessions?includeArchived=true'), undefined, signal);
    return { chats: answer.threads ?? [], active: answer.active_id, busy: answer.busy_thread_id, asked };
  });
  const all = computed(() => list.data.value?.chats ?? []);
  const chats = computed(() => all.value.filter((c) => !c.archived));
  /** Those of the project whose work is shown. */
  const shown = computed(() => chats.value.filter((c) => projects.shows(c.project)));
  const archived = computed(() => all.value.filter((c) => c.archived && projects.shows(c.project)));
  const find = (id: string) => all.value.find((c) => c.id === id);

  function nameOf(key: string): string {
    const chat = find(key);
    if (!chat) return 'New chat';
    return (isUnnamed(chat) && kept(key).title) || chat.name;
  }

  /** Shows a chat as the server has just answered it. */
  function put(chat: ChatSession) {
    const now = list.data.value;
    if (now) list.data.value = { ...now, chats: [...now.chats.filter((c) => c.id !== chat.id), chat] };
  }

  // --- Which chat is on screen --------------------------------------------------

  /** The one of the Chat page and of the window. */
  const open = ref(NEW);
  /** The one of the start page of Plan, which begins with a new one. */
  const planning = ref(NEW);

  const onScreen = reactive(new Map<symbol, string>());
  const isShown = (key: string) => [...onScreen.values()].includes(key);
  /** Says which chat a part of the console shows now; null when it is out of sight. */
  function shows(part: symbol, key: string | null) {
    if (key === null) { onScreen.delete(part); return; }
    onScreen.set(part, key);
    const known = talks.known(key);
    if (known) known.unread = false;
  }

  function choose(key: string) {
    open.value = key;
    if (isNew(key)) { setStored(AT_NEW, workspace.id); return; }
    removeStored(AT_NEW);
    // Another tab may have gone on with it.
    if (talks.known(key)) void talk(key).history.reload();
    // Only remembers it for the next visit, so a failure is of no concern.
    api('PATCH', chatUrl(key), { state: 'active' }).catch(() => {});
  }

  // The person looks at other work now. A chat that is opened by a link stays, whatever it is of.
  watch(() => projects.choices, () => {
    if (find(open.value) && !shown.value.some((c) => c.id === open.value)) choose(NEW);
  });

  // --- Messages and answers -------------------------------------------------------

  /** The project of the chat that begins with a message. */
  function projectFor({ spec }: Message): string {
    const about = spec && useSpecStore().find(spec);
    const of = about && projects.find(about.project);
    return of && !of.closed ? of.id : projects.forNew;
  }

  async function create(key: string, message: Message): Promise<string> {
    const id = taskOfNew(key);
    const task = id && tasks.find(id);
    const chat = await api<ChatSession>('POST', inWorkspace('/agent/sessions'), id
      ? { focused_task: id, ...(task && { name: titleFrom(`Prompt of ${taskName(task)}`) }) }
      : inProject(projectFor(message)));
    put(chat);
    talks.title(chat.id, message);
    // What was typed while the chat was made goes with it.
    keep(chat.id, { text: kept(key).text, files: kept(key).files, spec: message.spec });
    keep(key, { text: '', files: [] });
    if (planning.value === key) planning.value = chat.id;
    if (open.value === key) choose(chat.id);
    return chat.id;
  }

  const sending = useSending({
    talks, create, isShown, tick,
    chats: () => chats.value,
    ask: () => list.reload(),
  });

  /** Says once that a message which had waited was refused, where the chat does not show it. */
  const told = new Set<string>();
  function tellRefused(quiet: boolean) {
    for (const chat of chats.value) {
      for (const { id, refused } of chat.waiting ?? []) {
        if (!refused || told.has(id)) continue;
        told.add(id);
        if (!quiet && !isShown(chat.id)) toasts.push(`A message in “${nameOf(chat.id)}” was not sent. ${refused}`, { kind: 'error' });
      }
    }
  }

  /** Hands the server what an earlier version of the console let wait in the browser. */
  async function handOver() {
    const old = chats.value.filter((c) => kept(c.id).waiting?.length).flatMap(({ id }) => {
      // Another tab may have done it.
      const { waiting = [] } = readKept(id);
      keep(id, { waiting: undefined });
      return waiting.map((message) => ({ id, message }));
    }).sort((a, b) => a.message.at - b.message.at);
    for (const { id, message: { text, spec } } of old) {
      try {
        await sending.send(id, { text, spec, model: '' });
      } catch (e) {
        toasts.push(`A message in “${nameOf(id)}” was not sent. ${reason(e)}`, { kind: 'error' });
      }
    }
  }

  // --- What a person does with a chat ----------------------------------------------

  async function rename(id: string, name: string) {
    put(await api<ChatSession>('PATCH', chatUrl(id), { name }));
  }

  async function setArchived(id: string, on: boolean) {
    put(await api<ChatSession>('PATCH', chatUrl(id), { state: on ? 'archived' : 'visible' }));
    if (!on) return;
    if (open.value === id) choose(newestFirst(shown.value)[0]?.id ?? NEW);
    if (planning.value === id) planning.value = NEW;
  }

  async function remove(id: string) {
    await api('DELETE', chatUrl(id));
    talks.forget(id);
    await list.reload();
  }

  async function clear(id: string) {
    await api<ChatAcknowledgement>('DELETE', messagesUrl(id));
    talks.forget(id);
    await list.reload();
  }

  /** Takes back the last of the changes that a chat has made, and says what it was. */
  async function undo(id: string, rounds: number[]): Promise<string> {
    const taken = (from: number) => keep(id, { undone: [...new Set([...kept(id).undone, ...rounds.filter((r) => r >= from)])] });
    try {
      const done = await api<ChatUndoResult | ChatPromptUndoResult>('POST', inWorkspace(`/agent/undo?thread=${encodeURIComponent(id)}`));
      const prompt = 'reverted_round' in done;
      taken(prompt ? done.reverted_round : done.round);
      return prompt ? 'The task has its earlier prompt again.' : 'What this answer changed is as it was before.';
    } catch (e) {
      const code = e instanceof ApiError ? e.code : '';
      if (code === 'chat_nothing_to_undo') taken(0);
      if (code !== 'chat_undo_edits_stashed') throw e;
      // The change is undone; what the server adds is where the person's own edits went.
      taken(Number((e as ApiError).details.round) || Math.max(...rounds));
      return (e as ApiError).message;
    }
  }

  // --- Keeping up ---------------------------------------------------------------------

  let begun = false;
  watch(list.data, (now) => {
    if (!now) return;
    tellRefused(!begun);
    if (!begun) {
      begun = true;
      const known = shown.value.some((c) => c.id === now.active);
      if (known && getStored(AT_NEW) !== workspace.id) open.value = now.active;
      if (now.busy) planning.value = now.busy;
    }
    sending.learn(now.busy, now.asked);
    void handOver();
  }, { flush: 'sync', immediate: true });

  watch([() => workspace.id, () => workspace.foldersKey], () => {
    sending.reset();
    talks.reset();
    open.value = NEW;
    planning.value = NEW;
    begun = false;
    list.data.value = undefined;
    void list.reload();
  }, { flush: 'sync' });

  // Another tab may begin an answer, the server names a chat after its first one, and what waits is answered in its turn.
  const waits = () => chats.value.some((c) => c.waiting?.some((m) => !m.refused));
  const poll = setInterval(() => { if ((onScreen.size || waits()) && !document.hidden) void list.reload(); }, POLL_MS);
  onScopeDispose(() => clearInterval(poll));

  return {
    list: markRaw(list), chats, shown, archived, find, nameOf,
    open, planning, choose, shows,
    talk, kept, keep, known: talks.known,
    running: sending.running, busy: sending.busy, isAnswering: sending.isAnswering,
    send: sending.send, stop: sending.stop,
    waiting: sending.waiting, takeBack: sending.takeBack,
    rename, setArchived, remove, clear, undo,
  };
});
