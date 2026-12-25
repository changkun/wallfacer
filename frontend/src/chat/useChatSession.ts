// useChatSession — the agent-session chat lifecycle, extracted from
// AgentChatPanel so multiple surfaces (the dedicated Chat view, the spec-mode
// floating popup, the legacy docked panel) drive identical behavior from one
// implementation. Owns the rendered message list, streaming, the per-thread send
// queue, thread switching/rename/archive, and per-round undo. Reads and writes
// the agent store; introduces no new persistent state.
//
// A host component calls useChatSession() once in setup and passes the returned
// object to <ChatMessageList :session> and wires <ChatComposer @send @interrupt>
// to its sendMessage/onInterrupt. Session-navigator chrome (tabs, sub-sidebar,
// dropdown) calls the same returned thread actions.

import { ref, computed, onMounted, onUnmounted, nextTick, watch, type Ref, type ComputedRef } from 'vue';
import { storeToRefs } from 'pinia';
import { api, authHeaders } from '../api/client';
import { renderMarkdown } from '../lib/markdown';
import { startStreamingFetch, type StreamingFetchHandle } from '../lib/useStreamingFetch';
import { createNdjsonStreamParser } from './ndjsonStream';
import { parseTurnUsage } from './agentUsage';
import { enhanceMermaid } from '../lib/mermaidRender';
import { useAgentStore, isDefaultThreadName, truncateTitle } from './agentSession';
import { useSpecStore } from '../stores/specs';
import { useConfigStore } from '../stores/config';
import { useDialogStore } from '../ui/dialog';
import type { AgentMessage, AgentSession } from './agentSession';
import {
  type RenderedBubble,
  bubbleFromMessage,
  applyStreamingUpdate,
  extractPrimaryModel,
} from './agentBubble';

export interface QueueItem { id: number; text: string }

export interface ChatSession {
  // ── Conversation state ──
  renderedMessages: Ref<RenderedBubble[]>;
  streaming: Ref<boolean>;
  interruptedAt: Ref<number>;
  messagesEl: Ref<HTMLElement | null>;
  userScrolledUp: Ref<boolean>;
  latestRound: ComputedRef<number>;
  // Session-primary model observed from the harness's init line (e.g.
  // "claude-opus-4-8[1m]"), surfaced as the chat header badge. Empty until a
  // turn has reported one.
  primaryModel: Ref<string>;

  // ── Actions ──
  loadHistory: () => Promise<void>;
  sendMessage: (text: string, opts?: { threadID?: string; harness?: string }) => Promise<void>;
  onInterrupt: () => Promise<void>;
  clearHistory: () => Promise<void>;
  appendSystem: (text: string) => void;
  onScroll: () => void;
  undoRound: (bubble: RenderedBubble) => Promise<void>;

  // ── Queue ──
  currentQueue: ComputedRef<QueueItem[]>;
  editingQueueId: Ref<number | null>;
  editQueueDraft: Ref<string>;
  removeFromQueue: (id: number) => void;
  startQueueEdit: (q: QueueItem) => void;
  commitQueueEdit: (id: number) => void;
  cancelQueueEdit: () => void;

  // ── Threads (sessions) ──
  // True while a "New chat" draft is open: no server thread exists yet, the
  // conversation shows blank, and the thread is created on the first send.
  draft: Ref<boolean>;
  createThread: () => Promise<void>;
  switchToThread: (id: string) => Promise<void>;
  archiveThread: (id: string) => Promise<void>;
  unarchiveThread: (id: string) => Promise<void>;
  deleteThread: (id: string) => Promise<void>;
  renamingId: Ref<string>;
  renameDraft: Ref<string>;
  startRename: (id: string) => void;
  commitRename: () => Promise<void>;
  cancelRename: () => void;
  archiveMenuOpen: Ref<boolean>;
}

export function useChatSession(): ChatSession {
  const agentStore = useAgentStore();
  const specs = useSpecStore();
  const config = useConfigStore();
  const dialog = useDialogStore();
  const {
    threads, threadOrder, activeThreadId,
    streaming, streamingThreadId, busyThreadId,
  } = storeToRefs(agentStore);

  const messagesEl = ref<HTMLElement | null>(null);
  const userScrolledUp = ref(false);

  const renderedMessages = ref<RenderedBubble[]>([]);
  const interruptedAt = ref<number>(-1);
  const primaryModel = ref<string>('');

  let streamHandle: StreamingFetchHandle | null = null;
  // Pending reconnect timer scheduled by the streaming retry path. Tracked so
  // it can be cancelled on interrupt, thread-switch, or unmount; otherwise it
  // fires connect() for a thread the user already left, re-opening a stream
  // after teardown.
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  // Monotonic counter for stable streaming-bubble ids (see applyStreamingUpdate).
  let streamBubbleSeq = 0;
  // Id of the in-flight streaming bubble, if any. loadHistory uses it to carry
  // the live (not-yet-persisted) turn across a history reload.
  let activeStreamBubbleId: string | null = null;
  // Monotonic guard against stale history loads clobbering newer state.
  // loadHistory captures the token at call time and only commits if it is still
  // current; an optimistic user-bubble push bumps it. Without this, a
  // fire-and-forget loadHistory (e.g. the watcher's, or one triggered by
  // loadThreads during draft promotion) can resolve after the just-sent message
  // is pushed and wipe it — the active-thread id is the same, so the id check
  // alone does not catch it.
  let historyToken = 0;
  // Pending poll that refreshes the thread list until the backend auto-titler
  // replaces a freshly-created thread's "Chat N" name. Cancelled on unmount.
  let titleTimer: ReturnType<typeof setTimeout> | null = null;

  function clearRetryTimer() {
    if (retryTimer !== null) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
  }

  // Detach our local reader from the in-flight stream. The turn keeps running
  // server-side (tracked by busyThreadId), so this only stops us listening —
  // used when leaving a streaming thread for a draft or another thread.
  function detachStream() {
    if (!streaming.value) return;
    clearRetryTimer();
    if (streamHandle) {
      streamHandle.abort();
      streamHandle = null;
    }
    streaming.value = false;
  }

  function scrollToBottom(force = false) {
    void nextTick(() => {
      if (!messagesEl.value) return;
      if (force || !userScrolledUp.value) {
        messagesEl.value.scrollTop = messagesEl.value.scrollHeight;
      }
    });
  }

  function onScroll() {
    if (!messagesEl.value) return;
    userScrolledUp.value =
      messagesEl.value.scrollTop + messagesEl.value.clientHeight <
      messagesEl.value.scrollHeight - 40;
  }

  function appendSystem(text: string) {
    renderedMessages.value.push({
      role: 'system',
      contentHtml: '',
      rawText: text,
      planRound: 0,
      reverted: false,
      activity: [],
      hasActivity: false,
      isStreaming: false,
    });
    void scrollToBottom();
  }

  async function loadHistory() {
    const token = ++historyToken;
    if (!activeThreadId.value) {
      renderedMessages.value = [];
      return;
    }
    const fetched = activeThreadId.value;
    try {
      const msgs = await api<AgentMessage[]>(
        'GET',
        '/api/agent/messages?thread=' + encodeURIComponent(fetched),
      );
      // Bail if a newer load started or an optimistic push bumped the token, or
      // the active thread changed under us; committing a stale list would wipe
      // the live bubble (e.g. a freshly promoted draft's just-sent message).
      if (token !== historyToken || fetched !== activeThreadId.value) return;
      const next = (msgs ?? []).map(bubbleFromMessage);
      // The session-primary model is the first init model reported across the
      // thread; every claude turn re-emits it, so the earliest raw_output that
      // carries one wins.
      primaryModel.value = '';
      for (const m of msgs ?? []) {
        if (m.raw_output) {
          const pm = extractPrimaryModel(m.raw_output);
          if (pm) { primaryModel.value = pm; break; }
        }
      }
      // An in-flight turn isn't persisted yet, so a reload would drop it. If we
      // are streaming this thread, carry the live bubble across the reload.
      if (streaming.value && streamingThreadId.value === fetched && activeStreamBubbleId) {
        const live = renderedMessages.value.find((b) => b.id === activeStreamBubbleId);
        if (live) next.push(live);
      }
      renderedMessages.value = next;
      interruptedAt.value = -1;
      void scrollToBottom(true);
    } catch {
      if (token === historyToken) renderedMessages.value = [];
    }
  }

  function startStreaming() {
    streaming.value = true;
    const bubbleId = 'stream-' + String(++streamBubbleSeq);
    const bubble: RenderedBubble = {
      id: bubbleId,
      role: 'assistant',
      contentHtml: '',
      rawText: '',
      rawOutput: '',
      planRound: 0,
      reverted: false,
      activity: [],
      hasActivity: false,
      isStreaming: true,
    };
    renderedMessages.value.push(bubble);
    activeStreamBubbleId = bubbleId;
    void scrollToBottom();

    let rawBuffer = '';
    let receivedContent = false;
    let retried = false;
    // Incremental parser: each NDJSON frame is parsed exactly once as it
    // arrives, instead of re-parsing the whole accumulated buffer on every
    // chunk (which was O(n^2) in frames). rawBuffer is still kept verbatim for
    // rawOutput and for the markdown render of the full assistant text.
    let parser = createNdjsonStreamParser();

    const connect = () => {
      // A reconnect replays the stream from the start, so reset the buffer and
      // parser to avoid double-counting frames from the aborted attempt.
      rawBuffer = '';
      receivedContent = false;
      parser = createNdjsonStreamParser();
      const url =
        '/api/agent/messages/stream' +
        (streamingThreadId.value
          ? '?thread=' + encodeURIComponent(streamingThreadId.value)
          : '');
      streamHandle = startStreamingFetch({
        url,
        onChunk: (chunk: string) => {
          rawBuffer += chunk;
          parser.push(chunk);
          const { text, activity, errorText, hasActivity: hasAct, primaryModel: pm, model } = parser.state();
          if (pm && !primaryModel.value) primaryModel.value = pm;
          if (!receivedContent && (text || hasAct)) receivedContent = true;
          if (receivedContent) {
            // Locate the bubble by id, not a cached index: if the active thread
            // changed mid-stream, loadHistory replaced renderedMessages and the
            // streaming bubble is gone — drop the update rather than corrupt an
            // unrelated message.
            applyStreamingUpdate(renderedMessages.value, bubbleId, {
              rawText: text,
              contentHtml: text ? renderMarkdown(text) : '',
              rawOutput: rawBuffer,
              activity,
              hasActivity: hasAct,
              errorText: errorText || undefined,
              model: model || undefined,
            });
          }
          void scrollToBottom();
        },
        onDone: (hadData: boolean) => {
          if (!hadData && !retried) {
            retried = true;
            retryTimer = setTimeout(connect, 500);
            return;
          }
          // Parse any buffered trailing line that never got a newline.
          parser.finalize();
          const { text, activity, errorText, primaryModel: pm, model } = parser.state();
          if (pm && !primaryModel.value) primaryModel.value = pm;
          applyStreamingUpdate(renderedMessages.value, bubbleId, {
            rawText: text,
            contentHtml: text ? renderMarkdown(text) : '',
            rawOutput: rawBuffer,
            activity,
            hasActivity: activity.length > 0,
            errorText: errorText || undefined,
            isStreaming: false,
            usage: parseTurnUsage(rawBuffer),
            model: model || undefined,
          });
          finishStreaming(false);
        },
        onError: () => {
          if (!retried) {
            retried = true;
            retryTimer = setTimeout(connect, 500);
            return;
          }
          finishStreaming(false);
        },
      });
    };
    connect();
  }

  function finishStreaming(interrupted: boolean) {
    clearRetryTimer();
    if (streamHandle) {
      streamHandle.abort();
      streamHandle = null;
    }
    streaming.value = false;
    activeStreamBubbleId = null;
    // Enhance mermaid once now that the turn has settled (the watcher skips
    // while streaming was true).
    runMermaid();
    const finishedThread = streamingThreadId.value;
    streamingThreadId.value = '';
    // The turn is done; drop the local busy marker. A queued message drained
    // below re-sets it via sendMessage.
    busyThreadId.value = '';
    if (interrupted) {
      interruptedAt.value = renderedMessages.value.length - 1;
    }
    if (!interrupted) {
      if (finishedThread && finishedThread !== activeThreadId.value) {
        const t = threads.value[finishedThread];
        if (t) t.unread = true;
      } else {
        // Refetch so the streaming bubble picks up its server-attributed
        // plan_round (per-message undo button).
        void loadHistory();
      }
      if (finishedThread) refreshTitleSoon(finishedThread);
    }
    // Drain AFTER kicking off the reload above. A drained message targeting the
    // active thread pushes an optimistic bubble and bumps historyToken, which
    // invalidates that still-in-flight reload so it cannot resolve later and
    // wipe the freshly queued message. Draining first would let the reload
    // capture a fresh token and clobber the optimistic bubble.
    drainNextQueued();
  }

  // After a thread's first turn the backend auto-titles it, replacing the
  // default "Chat N" name. Title generation runs async server-side and may land
  // after the turn finishes, so poll a few times until the name changes (or give
  // up). Uses refreshBusy, which picks up in-place renames without reassigning
  // activeThreadId or reloading history (loadThreads would yank the active
  // selection). No-op once the thread already has a non-default name. The Chat
  // view's session list polls refreshBusy on its own; this also covers the tab
  // surface, which does not.
  function refreshTitleSoon(threadID: string) {
    const t = threads.value[threadID];
    // Poll while the thread still awaits its real title: either it carries a
    // client-side provisional (titlePending) or it still shows the default
    // "Chat N". A thread already bearing a real title needs no poll.
    if (t && !t.titlePending && !isDefaultThreadName(t.name)) return;
    if (titleTimer !== null) clearTimeout(titleTimer);
    let tries = 0;
    const tick = async () => {
      tries++;
      await agentStore.refreshBusy();
      const cur = threads.value[threadID];
      if (!cur || (!cur.titlePending && !isDefaultThreadName(cur.name)) || tries >= 10) {
        titleTimer = null;
        return;
      }
      titleTimer = setTimeout(() => void tick(), 3000);
    };
    titleTimer = setTimeout(() => void tick(), 1500);
  }

  async function sendMessage(text: string, opts?: { threadID?: string; harness?: string }): Promise<void> {
    let targetId = opts?.threadID ?? activeThreadId.value;
    // First message of a "New chat" draft: create the server thread now and
    // send to it. The backend auto-titles it from this message. Queue drains
    // pass an explicit threadID, so they never hit this path.
    if (draft.value && !opts?.threadID) {
      const id = await promoteDraft(text);
      if (!id) return;
      targetId = id;
    }
    if (!targetId) {
      appendSystem('No active thread — create one first.');
      return;
    }
    if (streaming.value) {
      enqueue(text, targetId);
      return;
    }

    if (targetId === activeThreadId.value) {
      // Invalidate any in-flight loadHistory so it cannot land after and wipe
      // this optimistic bubble (notably right after draft promotion).
      historyToken++;
      renderedMessages.value.push(bubbleFromMessage({
        role: 'user',
        content: text,
        timestamp: new Date().toISOString(),
      }));
      userScrolledUp.value = false;
      void scrollToBottom(true);
    }

    const thread = threads.value[targetId];
    const body: Record<string, string> = { message: text, thread: targetId };
    if (opts?.harness) body.harness = opts.harness; // per-turn harness override
    if (thread?.mode === 'task') {
      if (thread.task_id) body.focused_task = thread.task_id;
    } else {
      body.focused_spec = specs.focusedSpecPath || '';
    }

    try {
      const res = await fetch('/api/agent/messages', {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders(),
        },
        body: JSON.stringify(body),
      });

      if (res.status === 409) {
        let conflictText = 'Agent is busy — try again shortly.';
        try {
          const j = await res.json();
          if (j?.error) conflictText = j.error;
        } catch { /* ignore */ }
        appendSystem(conflictText);
        return;
      }
      if (!res.ok) {
        appendSystem('Error: ' + (await res.text()));
        return;
      }
      streamingThreadId.value = targetId;
      // Mark the thread busy locally the moment we start a turn. busyThreadId is
      // otherwise only set by the server poll, which the docked tab surface does
      // not run — so without this a thread-switch (or tab/route switch) away and
      // back could not tell the turn was still running and would fail to
      // re-attach. finishStreaming clears it when we read the turn to completion;
      // if we instead switch away first (detaching the reader without finishing),
      // re-attaching on switch-back replays to EOF and clears it then.
      busyThreadId.value = targetId;
      startStreaming();
    } catch (e) {
      appendSystem('Error: ' + (e instanceof Error ? e.message : String(e)));
    }
  }

  async function onInterrupt() {
    if (!streaming.value) return;
    const url =
      '/api/agent/messages/interrupt' +
      (streamingThreadId.value
        ? '?thread=' + encodeURIComponent(streamingThreadId.value)
        : '');
    try {
      await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders(),
        },
      });
    } catch { /* swallow */ }
    finishStreaming(true);
  }

  async function clearHistory() {
    const url =
      '/api/agent/messages' +
      (activeThreadId.value
        ? '?thread=' + encodeURIComponent(activeThreadId.value)
        : '');
    try {
      await fetch(url, {
        method: 'DELETE',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders(),
        },
      });
    } catch { /* swallow */ }
    renderedMessages.value = [];
  }

  // ── Queue ──────────────────────────────────────────────────────────

  let queueSeq = 0;

  function enqueue(text: string, threadID: string) {
    const t = threads.value[threadID];
    if (!t) return;
    if (t.queue.length === 0) t.enqueuedAt = Date.now();
    t.queue.push({ id: ++queueSeq, text });
  }

  const currentQueue = computed(() => {
    const t = activeThreadId.value ? threads.value[activeThreadId.value] : null;
    return t?.queue ?? [];
  });

  function removeFromQueue(id: number) {
    const t = activeThreadId.value ? threads.value[activeThreadId.value] : null;
    if (!t) return;
    t.queue = t.queue.filter(q => q.id !== id);
    if (t.queue.length === 0) t.enqueuedAt = 0;
  }

  // Inline-edit a queued message (double-click the chip). Enter/blur saves a
  // non-empty value; Escape cancels. Mirrors ui/js/planning-chat.js _editQueueItem.
  const editingQueueId = ref<number | null>(null);
  const editQueueDraft = ref('');
  function startQueueEdit(q: QueueItem) {
    editingQueueId.value = q.id;
    editQueueDraft.value = q.text;
    void nextTick(() => document.querySelector<HTMLInputElement>('.pcp-queue-edit')?.focus());
  }
  function commitQueueEdit(id: number) {
    if (editingQueueId.value !== id) return;
    const t = activeThreadId.value ? threads.value[activeThreadId.value] : null;
    const item = t?.queue.find(q => q.id === id);
    const next = editQueueDraft.value.trim();
    if (item && next) item.text = next;
    editingQueueId.value = null;
  }
  function cancelQueueEdit() {
    editingQueueId.value = null;
  }

  function drainNextQueued() {
    if (streaming.value) return;
    let bestId: string | null = null;
    let bestTs = Infinity;
    for (const id of Object.keys(threads.value)) {
      const t = threads.value[id];
      if (!t || t.queue.length === 0) continue;
      if (t.enqueuedAt < bestTs) {
        bestTs = t.enqueuedAt;
        bestId = id;
      }
    }
    if (!bestId) return;
    const t = threads.value[bestId];
    const next = t.queue.shift();
    if (!next) return;
    t.enqueuedAt = t.queue.length > 0 ? Date.now() : 0;
    void sendMessage(next.text, { threadID: bestId });
  }

  // ── Threads (sessions) ─────────────────────────────────────────────

  const renamingId = ref<string>('');
  const renameDraft = ref<string>('');
  const archiveMenuOpen = ref(false);
  const draft = ref(false);

  // "New chat" no longer persists a thread. It opens a blank draft: detach from
  // any in-flight stream, clear the active selection (the watcher blanks the
  // conversation), and wait for the first message. promoteDraft creates the
  // server thread on that first send, and the backend auto-titles it — so an
  // unused "New chat" never leaves a phantom "Chat N" behind.
  async function createThread() {
    detachStream();
    if (activeThreadId.value) {
      const outgoing = threads.value[activeThreadId.value];
      if (outgoing && messagesEl.value) outgoing.scrollTop = messagesEl.value.scrollTop;
    }
    draft.value = true;
    activeThreadId.value = '';
  }

  // promoteDraft turns the open draft into a real server thread on first send.
  // Returns the new thread id, or null if creation failed (error surfaced).
  // `firstMessage` becomes the provisional title shown until the backend
  // auto-titler lands the real one.
  async function promoteDraft(firstMessage: string): Promise<string | null> {
    let created: AgentSession | null = null;
    try {
      created = await api<AgentSession>('POST', '/api/agent/sessions', {});
    } catch (e) {
      appendSystem('Failed to create thread: ' + (e instanceof Error ? e.message : String(e)));
      return null;
    }
    if (!created?.id) {
      appendSystem('Failed to create thread.');
      return null;
    }
    const id = created.id;
    draft.value = false;
    await agentStore.loadThreads();
    // Activate the new thread and load its (empty) history. Any racing load —
    // the watcher's, or one loadThreads above may have triggered — is made safe
    // by historyToken: the optimistic push in sendMessage bumps it, so a late
    // load bails instead of wiping the just-sent message.
    const t = threads.value[id];
    if (t) {
      t.unread = false;
      t.lastViewedAt = Date.now();
      // Show the user's first message as a provisional title immediately, instead
      // of the transient "Chat N". titlePending keeps refreshTitleSoon polling
      // (the name no longer matches the default regex) until the backend
      // auto-titler replaces it via refreshBusy.
      const provisional = truncateTitle(firstMessage);
      if (provisional) {
        t.name = provisional;
        t.titlePending = true;
      }
    }
    activeThreadId.value = id;
    api('PATCH', '/api/agent/sessions/' + encodeURIComponent(id), { state: 'active' }).catch(() => {});
    await loadHistory();
    return id;
  }

  async function switchToThread(id: string) {
    if (!id || id === activeThreadId.value) return;
    // Leaving any open draft for a real thread.
    draft.value = false;
    // Save scroll position of outgoing thread.
    const outgoing = activeThreadId.value ? threads.value[activeThreadId.value] : null;
    if (outgoing && messagesEl.value) outgoing.scrollTop = messagesEl.value.scrollTop;

    // Detach our local stream reader if leaving the in-flight thread.
    if (streaming.value && streamingThreadId.value !== id) {
      clearRetryTimer();
      if (streamHandle) {
        streamHandle.abort();
        streamHandle = null;
      }
      streaming.value = false;
    }

    activeThreadId.value = id;
    const t = threads.value[id];
    if (t) {
      t.unread = false;
      t.lastViewedAt = Date.now();
    }
    // Server-side activate (fire and forget).
    api('PATCH', '/api/agent/sessions/' + encodeURIComponent(id), { state: 'active' }).catch(() => {});
    await loadHistory();
  }

  function startRename(id: string) {
    const t = threads.value[id];
    if (!t) return;
    renamingId.value = id;
    renameDraft.value = t.name;
    void nextTick(() => {
      const inp = document.querySelector<HTMLInputElement>('.pcp-tab-rename, .chat-session-rename');
      inp?.focus();
      inp?.select();
    });
  }

  async function commitRename() {
    const id = renamingId.value;
    if (!id) return;
    const newName = renameDraft.value.trim();
    const current = threads.value[id]?.name ?? '';
    if (!newName || newName === current) {
      renamingId.value = '';
      return;
    }
    try {
      await api('PATCH', '/api/agent/sessions/' + encodeURIComponent(id), { name: newName });
      if (threads.value[id]) {
        threads.value[id].name = newName;
        // A deliberate name ends any provisional/auto-title wait so the poll and
        // refreshBusy won't overwrite the user's choice.
        threads.value[id].titlePending = false;
      }
    } catch { /* ignore */ }
    renamingId.value = '';
  }

  function cancelRename() {
    renamingId.value = '';
  }

  async function archiveThread(id: string) {
    const ok = await dialog.confirm({
      title: 'Archive thread',
      message: 'Archive this thread? You can restore it later.',
      confirmLabel: 'Archive',
    });
    if (!ok) return;
    try {
      const res = await fetch('/api/agent/sessions/' + encodeURIComponent(id), {
        method: 'PATCH',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders(),
        },
        body: JSON.stringify({ state: 'archived' }),
      });
      if (res.status === 409) {
        appendSystem('Thread is busy — interrupt it before archiving.');
        return;
      }
      if (!res.ok) {
        appendSystem('Archive failed: HTTP ' + res.status);
        return;
      }
      await agentStore.loadThreads();
      if (activeThreadId.value && activeThreadId.value !== id) await loadHistory();
      else if (threadOrder.value.length > 0) await switchToThread(threadOrder.value[0]);
      else renderedMessages.value = [];
    } catch (e) {
      appendSystem('Archive failed: ' + (e instanceof Error ? e.message : String(e)));
    }
  }

  async function unarchiveThread(id: string) {
    try {
      await api('PATCH', '/api/agent/sessions/' + encodeURIComponent(id), { state: 'visible' });
      await agentStore.loadThreads();
      await switchToThread(id);
      archiveMenuOpen.value = false;
    } catch (e) {
      appendSystem('Restore failed: ' + (e instanceof Error ? e.message : String(e)));
    }
  }

  async function deleteThread(id: string) {
    const ok = await dialog.confirm({
      title: 'Delete session',
      message: 'Permanently delete this archived session and its history? This cannot be undone.',
      confirmLabel: 'Delete',
      danger: true,
    });
    if (!ok) return;
    try {
      const res = await fetch('/api/agent/sessions/' + encodeURIComponent(id), {
        method: 'DELETE',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', ...authHeaders() },
      });
      if (res.status === 409) {
        appendSystem('Session is busy — interrupt it before deleting.');
        return;
      }
      if (!res.ok && res.status !== 204) {
        appendSystem('Delete failed: HTTP ' + res.status);
        return;
      }
      await agentStore.loadThreads();
    } catch (e) {
      appendSystem('Delete failed: ' + (e instanceof Error ? e.message : String(e)));
    }
  }

  // ── Per-bubble undo ────────────────────────────────────────────────

  const latestRound = computed(() => {
    let max = -1;
    for (const m of renderedMessages.value) {
      if (m.role === 'assistant' && !m.reverted && m.planRound > max) max = m.planRound;
    }
    return max;
  });

  async function undoRound(bubble: RenderedBubble) {
    if (bubble.planRound <= 0 || bubble.planRound !== latestRound.value) return;
    const url =
      '/api/agent/undo' +
      (activeThreadId.value
        ? '?thread=' + encodeURIComponent(activeThreadId.value)
        : '');
    try {
      const res = await fetch(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          ...authHeaders(),
        },
      });
      let body: { round?: number; summary?: string; files_reverted?: string[]; error?: string } = {};
      try { body = await res.json(); } catch { /* ignore */ }
      if (!res.ok) {
        let msg: string;
        const err = body.error ?? '';
        if (res.status === 409 && err.includes('revert conflict')) {
          msg = '⚠ Undo ran into a merge conflict — a concurrent thread edited the same spec. Resolve manually before retrying.';
        } else if (res.status === 409 && err.includes('stash pop conflict')) {
          msg = '⚠ Undo partially applied: your working-tree edits couldn\'t be reapplied cleanly.';
        } else if (res.status === 409) {
          msg = '⚠ Nothing to undo right now.';
        } else {
          msg = `Undo failed (HTTP ${res.status})${err ? ': ' + err : ''}`;
        }
        appendSystem(msg);
        return;
      }
      bubble.reverted = true;
      appendSystem(
        `↺ Undid round ${body.round ?? '?'}${body.summary ? ' — ' + body.summary : ''}`,
      );
      // Best-effort tree refresh.
      void specs.fetchTree();
    } catch (e) {
      appendSystem('Undo failed: ' + (e instanceof Error ? e.message : 'network error'));
    }
  }

  // ── Lifecycle ──────────────────────────────────────────────────────

  watch(activeThreadId, () => {
    void loadHistory();
  });

  // Re-attach to a thread's live stream when it's the one viewed and the server
  // (or our own optimistic marker) reports it as running. The in-flight turn
  // isn't persisted, so without this, returning to a session that's still working
  // shows it empty. StreamAgentMessages replays the in-flight turn from the start.
  //
  // Guard on the *local* streamHandle, not the shared `streaming` flag: that flag
  // lives in the store and survives this composable's unmount, so after a tab or
  // route switch a fresh instance sees it stale-true with no reader attached.
  // streamHandle is per-instance, so `!streamHandle` correctly means "this
  // instance isn't already reading the stream" and lets us re-attach despite the
  // stale flag, while staying idempotent during an active turn.
  function attachToBusyThread(): boolean {
    if (
      activeThreadId.value &&
      busyThreadId.value === activeThreadId.value &&
      !streamHandle
    ) {
      streamingThreadId.value = activeThreadId.value;
      startStreaming();
      return true;
    }
    return false;
  }

  // Fires both on thread switch and when the busy poll discovers the active
  // thread is busy.
  watch([activeThreadId, busyThreadId], () => {
    attachToBusyThread();
  });

  function runMermaid() {
    void nextTick(() => {
      if (messagesEl.value) void enhanceMermaid(messagesEl.value);
    });
  }

  // Run the mermaid enhancer over the chat scroller when the rendered list
  // changes. Skip while streaming: applyStreamingUpdate mutates the in-flight
  // bubble per NDJSON chunk, so enhancing on the hot path runs it per chunk
  // and may try to render incomplete diagram syntax mid-stream. finishStreaming
  // runs it once when the turn settles. No-op without `.mermaid-block`.
  watch(renderedMessages, () => {
    if (streaming.value) return;
    runMermaid();
  }, { deep: true });

  watch(messagesEl, (el) => {
    if (el) {
      el.addEventListener('scroll', onScroll);
    }
  });

  // Threads are scoped per workspace group on the server (the ThreadManager is
  // re-rooted on workspace switch). When the active workspace changes under a
  // mounted chat surface, reload so the session list reflects the new group
  // without a page refresh. Fires on change only — the initial load is handled
  // by onMounted below.
  watch(
    [() => config.workspaceId, () => config.foldersKey],
    () => {
      void (async () => {
        await agentStore.loadThreads();
        await loadHistory();
      })();
    },
  );

  onMounted(async () => {
    await agentStore.loadThreads();
    await loadHistory();
    // A prior chat surface (or this surface before a tab/route switch) may have
    // torn down its live reader while leaving the shared `streaming` flag set.
    // The re-attach watch won't fire here because the store values are unchanged
    // across the remount, so reconcile explicitly: re-attach if the server still
    // reports the active thread running, otherwise clear the stale flag so we
    // don't show a frozen spinner for a turn that finished while we were away.
    if (!attachToBusyThread() && !streamHandle) {
      streaming.value = false;
      streamingThreadId.value = '';
    }
  });

  onUnmounted(() => {
    clearRetryTimer();
    if (titleTimer !== null) clearTimeout(titleTimer);
    if (streamHandle) streamHandle.abort();
  });

  return {
    renderedMessages, streaming, interruptedAt, messagesEl, userScrolledUp, latestRound, primaryModel,
    loadHistory, sendMessage, onInterrupt, clearHistory, appendSystem, onScroll, undoRound,
    currentQueue, editingQueueId, editQueueDraft, removeFromQueue, startQueueEdit, commitQueueEdit, cancelQueueEdit,
    draft, createThread, switchToThread, archiveThread, unarchiveThread, deleteThread,
    renamingId, renameDraft, startRename, commitRename, cancelRename, archiveMenuOpen,
  };
}
