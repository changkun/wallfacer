// The chats of the open workspace. All that is said in one belongs to the chat,
// not to the page that shows it: it goes on when the page is left, and two
// pages show the same.
import { defineStore } from 'pinia';
import { computed, markRaw, onScopeDispose, reactive, ref, watch } from 'vue';
import { ApiError } from '../api/client';
import type { ChatChange, ChatSession } from '../api/types';
import { fromServer, t } from '../i18n';
import { instant } from '../lib/format';
import { getStored, removeStored, setStored } from '../lib/storage';
import { inProject, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useResource } from '../ui/resource';
import { useToastStore } from '../ui/toast';
import { isUnnamed, newestFirst, titleFrom } from './chatList';
import { useSending } from './sending';
import { isNew, NEW, taskOfNew, useTalks, type Message } from './talks';

/** Set while the person is in a new chat, for the next visit. */
const AT_NEW = 'wallfacer-chat-at-new';
const POLL_MS = 3000;
/** Every how many of these the list is asked for while no chat is on the screen. */
const FAR_POLLS = 10;
/** Whoever comes back later than this after the last message begins with what waits, and not where they left off. */
const RESUMED_MS = 60 * 60_000;

export const useChatStore = defineStore('chats', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  const toasts = useToastStore();
  const projects = useProjectsStore();
  const talks = useTalks(() => workspace.id, () => projects.forNew, (key) => find(key)?.updated ?? '');
  const { talk, kept, keep } = talks;

  // --- The list -------------------------------------------------------------

  // Numbers what happens, to tell whether an answer is older than a change here.
  let last = 0;
  const tick = () => ++last;

  const list = useResource(async (signal) => {
    const asked = tick();
    if (!workspace.id) return { chats: [], active: '', busy: '', asked };
    const answer = await call('GET /agent/sessions', { query: { includeArchived: true }, signal });
    return { chats: answer.threads, active: answer.active_id, busy: answer.busy_thread_id, asked };
  });
  const all = computed(() => list.data.value?.chats ?? []);
  const chats = computed(() => all.value.filter((c) => !c.archived));
  /** Those of the project whose work is shown. */
  const shown = computed(() => chats.value.filter((c) => projects.shows(c.project)));
  const archived = computed(() => all.value.filter((c) => c.archived && projects.shows(c.project)));
  const find = (id: string) => all.value.find((c) => c.id === id);

  function nameOf(key: string): string {
    const chat = find(key);
    if (!chat) return t('New chat');
    if (!isUnnamed(chat)) return chat.name;
    return kept(key).title || t('Chat {0}', chat.name.split(' ')[1]);
  }

  /** Shows a chat as the server has just answered it. */
  function put(chat: ChatSession) {
    const now = list.data.value;
    if (now) list.data.value = { ...now, chats: [...now.chats.filter((c) => c.id !== chat.id), chat] };
  }

  // --- Which chat is on screen --------------------------------------------------

  /** The one of the page of its project and of the window. */
  const open = ref(NEW);

  const onScreen = reactive(new Map<symbol, string>());
  const isShown = (key: string) => [...onScreen.values()].includes(key);
  /** Says which chat a part of the console shows now; null when it is out of sight. */
  function shows(part: symbol, key: string | null) {
    if (key === null) { onScreen.delete(part); return; }
    onScreen.set(part, key);
    see(key);
    void sending.catchUp(key);
  }

  const isUnread = (id: string) => !!find(id)?.unread && !isShown(id);
  /** Tells the server that somebody has the last answer before them, so that no other screen says it is new. */
  function see(id: string) {
    const chat = find(id);
    if (!chat?.unread || document.hidden) return;
    put({ ...chat, unread: false });
    // The list says it again when this was lost.
    call('PATCH /agent/sessions/{id}', { id, body: { state: 'read' } }).catch(() => {});
  }

  function choose(key: string) {
    open.value = key;
    if (isNew(key)) { setStored(AT_NEW, workspace.id); return; }
    removeStored(AT_NEW);
    // Another tab may have gone on with it.
    if (talks.known(key)) void talk(key).history.reload();
    // Only remembers it for the next visit, so a failure is of no concern.
    call('PATCH /agent/sessions/{id}', { id: key, body: { state: 'active' } }).catch(() => {});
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

  /** The new chat whose first message was just sent, until the server has made it. */
  let making = '';
  async function create(key: string, message: Message): Promise<string> {
    const name = talks.nameIn(key);
    const id = taskOfNew(key);
    const task = id && tasks.find(id);
    making = key;
    const chat = await call('POST /agent/sessions', { body: id
      ? { focused_task: id, ...(task && { name: titleFrom(t('Task: {0}', taskName(task))) }) }
      : inProject(projectFor(message)) }).finally(() => { making = ''; });
    put(chat);
    talks.title(chat.id, message);
    // What was typed while the chat was made goes with it.
    const { text, files, writtenFor } = kept(name);
    keep(chat.id, { text, files, writtenFor, spec: message.spec });
    keep(name, { text: '', files: [] });
    if (open.value === key && talks.nameIn(key) === name) choose(chat.id);
    return chat.id;
  }

  const sending = useSending({
    talks, create, tick,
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
        if (!quiet && !isShown(chat.id)) toasts.push(t('A message in “{0}” was not sent. {1}', nameOf(chat.id), fromServer(refused)), { kind: 'error' });
      }
    }
  }

  /** Does what the agent of a chat has written for the board. A new task can start with it. */
  async function apply(id: string, change: ChatChange, start: boolean) {
    const done = await call('POST /agent/sessions/{id}/changes/{change}', { id, change: change.id, body: start ? { start } : undefined });
    if (done.task) tasks.put(done.task);
    talks.settle(id, done.change);
  }

  // --- What a person does with a chat ----------------------------------------------

  async function rename(id: string, name: string) {
    put(await call('PATCH /agent/sessions/{id}', { id, body: { name } }));
  }

  async function setArchived(id: string, on: boolean) {
    put(await call('PATCH /agent/sessions/{id}', { id, body: { state: on ? 'archived' : 'visible' } }));
    if (!on) return;
    if (open.value === id) choose(newestFirst(shown.value)[0]?.id ?? NEW);
  }

  async function remove(id: string) {
    await call('DELETE /agent/sessions/{id}', { id });
    talks.forget(id);
    await list.reload();
  }

  async function clear(id: string) {
    await call('DELETE /agent/messages', { query: { thread: id } });
    talks.forget(id);
    await list.reload();
  }

  /** Takes back the last of the changes that a chat has made, and says what it was. */
  async function undo(id: string, rounds: number[]): Promise<string> {
    const taken = (from: number) => keep(id, { undone: [...new Set([...kept(id).undone, ...rounds.filter((r) => r >= from)])] });
    try {
      const done = await call('POST /agent/undo', { query: { thread: id } });
      const prompt = 'reverted_round' in done;
      taken(prompt ? done.reverted_round : done.round);
      return prompt ? t('The earlier text was restored.') : t('Changes undone.');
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
      const before = shown.value.find((c) => c.id === now.active);
      const goesOn = before && (before.id === now.busy || Date.now() - instant(before.updated) < RESUMED_MS);
      if (goesOn && making !== open.value && getStored(AT_NEW) !== workspace.id) open.value = before.id;
    }
    sending.learn(now.busy, now.asked);
    for (const key of new Set(onScreen.values())) {
      see(key);
      void sending.catchUp(key);
    }
  }, { flush: 'sync', immediate: true });

  watch([() => workspace.id, () => workspace.foldersKey], () => {
    sending.reset();
    talks.reset();
    open.value = NEW;
    begun = false;
    list.data.value = undefined;
    void list.reload();
  }, { flush: 'sync' });

  // Another tab may begin an answer, the server names a chat after its first one, and what waits is
  // answered in its turn. With no chat on the screen the list only says which one has a new answer.
  const waits = () => chats.value.some((c) => c.waiting?.some((m) => !m.refused));
  let polls = 0;
  const poll = setInterval(() => { if ((onScreen.size || waits() || ++polls % FAR_POLLS === 0) && !document.hidden) void list.reload(); }, POLL_MS);
  onScopeDispose(() => clearInterval(poll));

  return {
    list: markRaw(list), chats, shown, archived, find, nameOf,
    open, choose, shows, isUnread,
    talk, kept, keep, known: talks.known,
    running: sending.running, busy: sending.busy, isAnswering: sending.isAnswering,
    send: sending.send, giveBack: sending.giveBack, stop: sending.stop, apply,
    waiting: sending.waiting, takeBack: sending.takeBack,
    rename, setArchived, remove, clear, undo,
  };
});
