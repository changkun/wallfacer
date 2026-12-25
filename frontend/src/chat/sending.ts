// Sends the messages and follows the answers. The agent answers one message at
// a time in a workspace. What is sent meanwhile waits here and goes out in
// order, the oldest of all chats first. One reader follows the answer for the
// whole console, whichever page shows the chat.
import { computed, onScopeDispose, ref } from 'vue';
import { api, ApiError } from '../api/client';
import type { ChatAcknowledgement, ChatSession } from '../api/types';
import { reason } from '../ui/action';
import { followTurn } from './follow';
import { readKept, type Waiting } from './kept';
import { isNew, messagesUrl, type Message, type Talks } from './talks';
import { nothingYet } from './turn';

interface Around {
  talks: Talks;
  /** The chats that are not archived. */
  chats: () => ChatSession[];
  /** Asks the server for the list again, and gives the chat that the agent answers in; undefined without an answer. */
  ask: () => Promise<string | undefined>;
  /** Makes the chat that a first message begins, and gives its ID. */
  create: (key: string, message: Message) => Promise<string>;
  isShown: (key: string) => boolean;
  /** The number of the next thing that happens. */
  tick: () => number;
  /** Tells the person that a message which had waited was refused. */
  refused: (id: string, why: string) => void;
}

/** The chat in which the agent is busy, when this is why a message was refused. */
const busyWith = (e: unknown) => (e instanceof ApiError && e.code === 'chat_busy' ? String(e.details.thread_id ?? '') : null);
const pause = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

export function useSending({ talks, chats, ask, create, isShown, tick, refused }: Around) {
  const { talk, kept, keep, title } = talks;

  /** The chat that the agent answers in, or ''. */
  const running = ref('');
  /** The chat whose message is on its way to the server. */
  const posting = ref('');
  const busy = computed(() => running.value || posting.value);
  const isAnswering = (key: string) => busy.value === key;

  let unfollow: (() => void) | null = null;
  let changed = 0; // the last change of who is busy

  /** Takes what the server says about who is busy, unless it was asked before something changed here. */
  function learn(id: string, asked: number) {
    if (asked < changed) return;
    if (id) join(id);
    else if (!unfollow) running.value = '';
  }

  // --- The answer ---------------------------------------------------------------

  function begin(id: string, harness = '') {
    if (running.value === id) return;
    unfollow?.();
    const now = Date.now();
    running.value = id;
    changed = tick();
    const mine = talk(id);
    mine.answer = { turn: nothingYet(), since: now, stepSince: now, harness };
    unfollow = followTurn(id, {
      onTurn(turn) {
        const { answer } = mine;
        if (!answer) return;
        if (turn.steps.length !== answer.turn.steps.length || !turn.answer !== !answer.turn.answer) answer.stepSince = Date.now();
        answer.turn = turn;
      },
      onEnd: () => void end(id),
      stillRunning: async () => {
        const now = await ask();
        return now === undefined ? undefined : now === id;
      },
    });
  }

  /** Follows an answer that was asked for elsewhere, in another tab for instance. */
  function join(id: string) {
    if (running.value === id) return;
    const known = talks.known(id);
    begin(id);
    void known?.history.reload();
  }

  async function end(id: string) {
    const mine = talk(id);
    const there = await settled(id);
    if (!talks.holds(id, mine)) return; // another workspace is open
    // What has arrived stays on the page when the server has not stored it.
    if (there) mine.answer = null;
    mine.stopping = false;
    if (!isShown(id)) mine.unread = true;
    if (running.value !== id) return; // another answer has begun meanwhile
    unfollow = null;
    running.value = '';
    changed = tick();
    void ask();
    void drain();
  }

  /** Waits until the answer is among the messages. One that was stopped is stored a moment later. */
  async function settled(id: string): Promise<boolean> {
    const mine = talk(id);
    for (let tries = 1; ; tries++) {
      await mine.history.reload();
      const last = mine.history.data.value?.at(-1)?.role;
      const there = !mine.history.error.value && !!last && last !== 'user';
      if ((there && !(mine.stopping && last !== 'system')) || tries === 5) return there;
      await pause(300);
    }
  }

  async function stop(id: string) {
    const mine = talk(id);
    mine.stopping = true;
    try {
      await api<ChatAcknowledgement>('POST', messagesUrl(id, '/interrupt'));
    } catch (e) {
      mine.stopping = false;
      // Without a running answer there is nothing to stop: it was complete already.
      if (!(e instanceof ApiError && e.code === 'chat_not_running')) throw e;
    }
  }

  // --- Sending --------------------------------------------------------------------

  /** Hands a message to the server. The agent answers when this returns. */
  async function post(id: string, { text, harness, spec }: Message) {
    const mine = talk(id);
    const task = chats().find((c) => c.id === id)?.task_id;
    Object.assign(mine, { sent: { text, harness, spec }, answer: null });
    posting.value = id;
    try {
      await api<ChatAcknowledgement>('POST', '/api/agent/messages', {
        thread: id,
        message: text,
        ...(harness && { harness }),
        ...(task ? { focused_task: task } : spec && { focused_spec: spec }),
      });
    } catch (e) {
      mine.sent = null;
      posting.value = '';
      const other = busyWith(e);
      if (other) join(other);
      throw e;
    }
    if (!talks.holds(id, mine)) return;
    posting.value = '';
    keep(id, { spec });
    title(id, text);
    begin(id, harness);
    await mine.history.reload();
    if (!mine.history.error.value) mine.sent = null;
  }

  /**
   * Sends a message, or lets it wait while the agent answers another one, and
   * gives the chat it is in. Fails when the server refuses it; then it becomes
   * the unsent text of the chat.
   */
  async function send(key: string, message: Message): Promise<string> {
    let id = key;
    try {
      if (isNew(key)) id = await create(key, message);
      if (busy.value || kept(id).waiting.length) {
        queue(id, message);
        void drain();
      } else {
        await post(id, message);
      }
    } catch (e) {
      if (busyWith(e) === null) {
        const { text } = kept(id);
        keep(id, { text: text ? `${message.text}\n\n${text}` : message.text });
        throw e;
      }
      queue(id, message);
      if (!busy.value) void ask();
    }
    return id;
  }

  // --- The messages that wait ---------------------------------------------------------

  /** The message that a person is changing. It holds back its chat until they are done. */
  let held = '';
  let missed = false; // its turn came meanwhile
  function hold(item: string) {
    held = item;
    if (!item && missed) void drain();
    missed = false;
  }

  let queued = 0;
  function queue(id: string, message: Message) {
    title(id, message.text);
    queued = Math.max(Date.now(), queued + 1); // no two at the same time
    keep(id, { spec: message.spec, waiting: [...kept(id).waiting, { ...message, id: crypto.randomUUID(), at: queued }] });
  }

  function change(id: string, item: string, to: Partial<Waiting>) {
    keep(id, { waiting: kept(id).waiting.map((w) => (w.id === item ? { ...w, ...to } : w)) });
  }

  function drop(id: string, item: string) {
    keep(id, { waiting: kept(id).waiting.filter((w) => w.id !== item) });
  }

  /** Sends the message that has waited longest. One that was refused holds back its chat. */
  async function drain(): Promise<void> {
    if (busy.value) return;
    const [next] = chats().flatMap((c) => {
      const [first] = kept(c.id).waiting;
      if (first && first.id === held) missed = true;
      return first && !first.refused && first.id !== held ? [{ id: c.id, first }] : [];
    }).sort((a, b) => a.first.at - b.first.at);
    if (!next) return;
    // Another tab may have sent it. What is on its way is no longer kept, so
    // that no two of them send it.
    const { waiting } = readKept(next.id);
    const rest = waiting.filter((w) => w.id !== next.first.id);
    keep(next.id, { waiting: rest });
    if (rest.length === waiting.length) return drain();
    try {
      await post(next.id, next.first);
    } catch (e) {
      const why = busyWith(e) === null ? reason(e) : undefined;
      keep(next.id, { waiting: [{ ...next.first, refused: why }, ...kept(next.id).waiting] });
      if (!why) { if (!busy.value) void ask(); return; }
      refused(next.id, why);
      return drain();
    }
  }

  /** Sends what waits in a chat, although no answer has just ended. */
  function sendWaiting(id: string) {
    const [first] = kept(id).waiting;
    if (first) change(id, first.id, { refused: undefined, at: 0 });
    return drain();
  }

  function reset() {
    unfollow?.();
    unfollow = null;
    running.value = '';
    posting.value = '';
    changed = tick();
  }
  onScopeDispose(reset);

  return { running, busy, isAnswering, learn, send, stop, change, drop, hold, sendWaiting, reset };
}
