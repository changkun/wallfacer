// Sends the messages and follows the answers. An agent answers one message at a
// time in each chat; the server keeps what is sent there meanwhile until its turn
// comes. One reader follows the answer of a chat for the whole console, whichever
// page shows it.
import { computed, onScopeDispose, ref, shallowReactive } from 'vue';
import { ApiError } from '../api/client';
import type { ChatAcknowledgement, ChatSession, WaitingChatMessage } from '../api/types';
import { idsOf } from '../attachments/files';
import { call } from '../stores/call';
import { followTurn } from './follow';
import { isNew, type Message, type Talk, type Talks } from './talks';
import { nothingYet } from './turn';

interface Around {
  talks: Talks;
  /** The chats that are not archived. */
  chats: () => ChatSession[];
  /** Asks the server for the list again; learn() is told what it says. */
  ask: () => Promise<void>;
  /** Makes the chat that a first message begins, and gives its ID. */
  create: (key: string, message: Message) => Promise<string>;
  isShown: (key: string) => boolean;
  /** The number of the next thing that happens. */
  tick: () => number;
}

const pause = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

export function useSending({ talks, chats, ask, create, isShown, tick }: Around) {
  const { talk, kept, keep, title } = talks;

  /** The chats in which an agent answers, each with what stops following it. */
  const followed = shallowReactive(new Map<string, () => void>());
  const running = computed(() => [...followed.keys()]);
  /** The chats with a message that is on its way to the server. */
  const posting = shallowReactive(new Set<string>());
  const isAnswering = (key: string) => followed.has(key) || posting.has(key);
  /** How many answers have ended here. After each of them the files can be others. */
  const ended = ref(0);
  const find = (id: string) => chats().find((c) => c.id === id);
  const waiting = (id: string) => find(id)?.waiting ?? [];

  const endedAt = new Map<string, number>();

  /**
   * Follows the answers that the server knows of, except in a chat whose answer has ended here since
   * it was asked. That one has ended is known from following it.
   */
  function learn(ids: string[], asked: number) {
    for (const id of ids) if (asked >= (endedAt.get(id) ?? 0)) join(id);
  }

  // --- The answer ---------------------------------------------------------------

  function begin(id: string) {
    if (followed.has(id)) return;
    const mine = talk(id);
    mine.answer = { turn: nothingYet(), since: Date.now(), asked: 0 };
    followed.set(id, followTurn(id, {
      onTurn(turn) {
        const { answer } = mine;
        if (!answer) return;
        answer.turn = turn;
      },
      onEnd: () => void end(id),
    }));
  }

  /** Loads the messages, of which the last one that a person sent is the one being answered. */
  async function showAsked(id: string) {
    const mine = talk(id);
    await mine.history.reload();
    const { answer } = mine;
    const { value: messages } = mine.history.data;
    if (!messages) return;
    const at = messages.findLastIndex((m) => m.role === 'user');
    if (answer && !answer.asked) answer.asked = at + 1;
    // One that asks for a new spec is about that spec from here on.
    keep(id, { spec: messages[at]?.focused_spec ?? '' });
  }

  /** Follows an answer that did not begin here: one that waited, or one of another tab. */
  function join(id: string) {
    if (followed.has(id)) return;
    begin(id);
    void showAsked(id);
  }

  /** Loads what was said in a chat without this tab, as in another one or on a phone. */
  async function catchUp(id: string) {
    const mine = talks.known(id);
    // The messages are loaded anyway when an answer is complete, and a load that is slow is not begun again.
    if (!mine?.isBehind() || isAnswering(id) || mine.history.loading.value) return;
    await mine.history.reload();
    if (mine.answer && !isAnswering(id) && isStored(mine, mine.answer.asked)) mine.answer = null;
  }

  async function end(id: string) {
    const mine = talk(id);
    const there = await settled(id);
    if (!talks.holds(id, mine)) return; // another workspace is open
    // What has arrived stays on the page when the server has not stored it.
    if (there) mine.answer = null;
    mine.stopping = false;
    if (!isShown(id)) mine.unread = true;
    followed.delete(id);
    endedAt.set(id, tick());
    ended.value++;
    void ask(); // what waited may be answered now
  }

  /** Whether the answer to the message `asked` is among the messages. The next message may be there already. */
  function isStored({ history, stopping }: Talk, asked: number): boolean {
    const after = (history.data.value ?? []).slice(asked);
    return !history.error.value && after.some((m) => m.role === 'system' || (m.role !== 'user' && !stopping));
  }

  /** Waits until the answer is among the messages. One that was stopped is stored a moment later. */
  async function settled(id: string): Promise<boolean> {
    const mine = talk(id);
    const asked = mine.answer?.asked ?? 0;
    for (let tries = 1; ; tries++) {
      await mine.history.reload();
      const there = isStored(mine, asked);
      if (there || tries === 5) return there;
      await pause(300);
    }
  }

  async function stop(id: string) {
    const mine = talk(id);
    mine.stopping = true;
    try {
      await call('POST /agent/messages/interrupt', { query: { thread: id } });
    } catch (e) {
      mine.stopping = false;
      // Without a running answer there is nothing to stop: it was complete already.
      if (!(e instanceof ApiError && e.code === 'chat_not_running')) throw e;
    }
  }

  // --- Sending --------------------------------------------------------------------

  /** Hands a message to the server, which has it answered at once or lets it wait. */
  async function post(id: string, message: Message) {
    const { text, files = [], model, spec } = message;
    const mine = talk(id);
    const task = find(id)?.task_id;
    // One that will wait is not shown as said.
    if (!isAnswering(id) && !waiting(id).length) Object.assign(mine, { sent: message, answer: null });
    posting.add(id);
    let status: ChatAcknowledgement['status'];
    try {
      ({ status } = await call('POST /agent/messages', { body: {
        thread: id,
        message: text,
        ...(files.length && { files: idsOf(files) }),
        ...(model && { model }),
        ...(task ? { focused_task: task } : spec && { focused_spec: spec }),
      } }));
    } catch (e) {
      mine.sent = null;
      posting.delete(id);
      throw e;
    }
    if (!talks.holds(id, mine)) return;
    posting.delete(id);
    keep(id, { spec });
    title(id, message);
    if (status === 'waits') {
      await ask();
    } else {
      begin(id);
      await showAsked(id);
      if (mine.history.error.value) return;
    }
    mine.sent = null;
  }

  /**
   * Sends a message and gives the chat it is in. Fails when the server refuses
   * it; then it becomes the unsent text of the chat.
   */
  async function send(key: string, message: Message): Promise<string> {
    let id = key;
    try {
      if (isNew(key)) id = await create(key, message);
      await post(id, message);
    } catch (e) {
      giveBack(id, message);
      throw e;
    }
    return id;
  }

  /** Puts a message before what is in the field, which says what both are about if there is something. */
  function giveBack(id: string, message: Pick<Message, 'text' | 'files'> & { spec?: string }) {
    const { text, files, writtenFor } = kept(id);
    keep(id, { text: [message.text, text].filter(Boolean).join('\n\n'), files: [...message.files ?? [], ...files], writtenFor: writtenFor ?? message.spec ?? null });
  }

  // --- The messages that wait ---------------------------------------------------------

  /** Takes a message back before the agent has it; with `edit` into the field. */
  async function takeBack(id: string, { id: item, text, files = [], focused_spec: spec = '' }: WaitingChatMessage, edit: boolean) {
    try {
      await call('DELETE /agent/sessions/{id}/messages/{message}', { id, message: item });
    } finally {
      await ask();
    }
    // Without its first message the chat would be left with nothing.
    const { history } = talk(id);
    const only = !history.data.value?.length && !waiting(id).some((m) => m.id !== item) && !kept(id).text;
    if (edit || only) giveBack(id, { text, files, spec });
  }

  function reset() {
    for (const unfollow of followed.values()) unfollow();
    followed.clear();
    posting.clear();
    endedAt.clear();
  }
  onScopeDispose(reset);

  return { running, ended, isAnswering, waiting, learn, catchUp, send, giveBack, stop, takeBack, reset };
}
