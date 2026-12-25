// The chats with agents: their list, and which one is open.

import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api } from '../api/client';
import { useSpecStore } from '../stores/specs';

export interface AgentSession {
  id: string;
  name: string;
  archived: boolean;
  mode: 'spec' | 'task' | '';
  task_id: string;
  unread: boolean;
  scrollTop: number;
  queue: { id: number; text: string }[];
  enqueuedAt: number;
  lastViewedAt: number;
  // Server timestamps (epoch ms). `updated` tracks last activity (touched on
  // every message), so the session list buckets and sorts by it.
  created: number;
  updated: number;
  // True while the thread shows a client-side provisional title (the user's
  // first message, truncated) and is still waiting for the backend auto-titler
  // to land the real name. Decouples "what we display" from "are we still
  // awaiting a title?": a provisional name looks non-default, so the name regex
  // alone can no longer answer the latter. refreshBusy clears this once the
  // server name goes non-default; a manual rename clears it too.
  titlePending?: boolean;
}

// A still-default agent-session name ("Chat 1", "Chat 12", …). The backend seeds
// new threads this way and auto-titles them after the first message; the
// frontend uses this to tell an un-titled thread from one carrying a real (AI or
// user-provisional) title.
export function isDefaultThreadName(name: string): boolean {
  return /^Chat \d+$/.test(name);
}

// truncateTitle renders a single-line provisional thread title from a user's
// first message: whitespace collapsed, trimmed, and ellipsized past `max`.
export function truncateTitle(text: string, max = 48): string {
  const s = text.replace(/\s+/g, ' ').trim();
  return s.length > max ? s.slice(0, max - 1).trimEnd() + '…' : s;
}

export interface AgentMessage {
  role: 'user' | 'assistant' | 'system';
  content: string;
  timestamp?: string;
  raw_output?: string;
  plan_round?: number;
}

// parseTime turns an RFC3339 server timestamp into epoch ms, or 0 if absent or
// unparseable (so callers can fall back to a previous value).
function parseTime(s: string | undefined): number {
  if (!s) return 0;
  const ms = Date.parse(s);
  return Number.isNaN(ms) ? 0 : ms;
}

export const useAgentStore = defineStore('agentSession', () => {
  const threads = ref<Record<string, AgentSession>>({});
  const threadOrder = ref<string[]>([]);
  const archivedThreads = ref<AgentSession[]>([]);
  const activeThreadId = ref<string>('');

  const streaming = ref(false);
  const streamingThreadId = ref<string>('');
  // Thread the server reports as having an in-flight agent turn. Refreshed by a
  // light poll so the session list can show a spinner on a session that is
  // working in the background, even while the user views another one.
  const busyThreadId = ref<string>('');

  // openPlanForTask pins the Plan view to a specific task: focused-view
  // shows the task prompt, chat thread is activated (or created) for the
  // task. Mirrors ui/js/spec-mode.js openPlanForTask.
  async function openPlanForTask(taskId: string, title: string, prompt: string): Promise<void> {
    if (!taskId) return;
    useSpecStore().focusTask(taskId, title, prompt);

    // Reuse an existing non-archived task-mode thread for this task.
    let match: AgentSession | null = null;
    for (const id of threadOrder.value) {
      const t = threads.value[id];
      if (t && t.mode === 'task' && t.task_id === taskId) {
        match = t;
        break;
      }
    }
    if (match) {
      activeThreadId.value = match.id;
      api(
        'PATCH',
        '/api/agent/sessions/' + encodeURIComponent(match.id),
        { state: 'active' },
      ).catch(() => {});
      return;
    }

    // Create a new task-mode thread pinned to this task.
    try {
      const created = await api<AgentSession>('POST', '/api/agent/sessions', {
        name: 'Task prompt: ' + (title || taskId),
        focused_task: taskId,
      });
      if (created?.id) {
        await api(
          'PATCH',
          '/api/agent/sessions/' + encodeURIComponent(created.id),
          { state: 'active' },
        ).catch(() => {});
        await loadThreads();
        activeThreadId.value = created.id;
      }
    } catch (e) {
      console.error('openPlanForTask:', e);
    }
  }

  // ── Threads ────────────────────────────────────────────────────────

  interface ThreadListResponse {
    threads: Array<{
      id: string;
      name: string;
      archived: boolean;
      mode?: 'spec' | 'task';
      task_id?: string;
      created?: string;
      updated?: string;
    }>;
    active_id?: string;
    busy_thread_id?: string;
  }

  // refreshBusy updates busyThreadId and picks up in-place thread renames (e.g.
  // server-side auto-titling) from the threads endpoint, leaving the list order
  // and active selection untouched. Safe to poll on an interval (unlike
  // loadThreads, which reassigns activeThreadId and reloads history).
  async function refreshBusy() {
    try {
      const res = await api<ThreadListResponse>(
        'GET',
        '/api/agent/sessions?includeArchived=true',
      );
      busyThreadId.value = res.busy_thread_id ?? '';
      for (const t of res.threads ?? []) {
        const cur = threads.value[t.id];
        if (!cur) continue;
        // Adopt the server name only when it's a real (non-default) title: a
        // server "Chat N" must never clobber a local provisional or manual name.
        // Landing a real title also clears the pending flag, which is what stops
        // the refreshTitleSoon poll.
        if (!isDefaultThreadName(t.name) && cur.name !== t.name) {
          cur.name = t.name;
          cur.titlePending = false;
        }
        const updated = parseTime(t.updated);
        if (updated && updated !== cur.updated) cur.updated = updated;
      }
    } catch {
      /* ignore transient poll failures */
    }
  }

  async function loadThreads() {
    try {
      const res = await api<ThreadListResponse>(
        'GET',
        '/api/agent/sessions?includeArchived=true',
      );
      const all = res.threads ?? [];
      const next: Record<string, AgentSession> = {};
      const order: string[] = [];
      const archived: AgentSession[] = [];
      for (const t of all) {
        const prev = threads.value[t.id];
        // Preserve a client-side provisional title across a list rebuild: while
        // the server name is still default, keep the locally-shown prompt and
        // the pending flag, so a stray loadThreads during the brief
        // awaiting-AI-title window doesn't flash the name back to "Chat N".
        const keepProvisional = !!prev?.titlePending && isDefaultThreadName(t.name);
        const rec: AgentSession = {
          id: t.id,
          name: keepProvisional ? prev!.name : t.name,
          titlePending: keepProvisional,
          archived: !!t.archived,
          mode: (t.mode as AgentSession['mode']) ?? prev?.mode ?? '',
          task_id: t.task_id ?? prev?.task_id ?? '',
          unread: prev?.unread ?? false,
          scrollTop: prev?.scrollTop ?? 0,
          queue: prev?.queue ?? [],
          enqueuedAt: prev?.enqueuedAt ?? 0,
          lastViewedAt: prev?.lastViewedAt ?? 0,
          created: parseTime(t.created) || prev?.created || 0,
          updated: parseTime(t.updated) || prev?.updated || 0,
        };
        next[t.id] = rec;
        if (rec.archived) archived.push(rec);
        else order.push(rec.id);
      }
      threads.value = next;
      threadOrder.value = order;
      archivedThreads.value = archived;
      const wantActive = res.active_id ?? order[0] ?? '';
      activeThreadId.value = wantActive in next ? wantActive : (order[0] ?? '');
      busyThreadId.value = res.busy_thread_id ?? '';
    } catch (e) {
      console.error('agent sessions:', e);
    }
  }

  return {
    threads, threadOrder, archivedThreads, activeThreadId,
    streaming, streamingThreadId, busyThreadId,
    openPlanForTask,
    loadThreads, refreshBusy,
  };
});
