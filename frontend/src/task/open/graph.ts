// The agents of a fleet that hand work to each other: who took part, how each
// stands, and what they said.
import type { TaskEvent, TaskTrace } from '../../api/types';
import type { Tone } from '../../lib/labels';

export interface Member {
  id: string;
  name: string;
  state: string;
  tone: Tone;
  /** Who it was given work by. */
  from: string[];
}

export interface Message {
  id: number;
  at: string;
  who: string;
  /** What the line is: something said, work handed on, or a tool that was used. */
  kind: 'said' | 'handed' | 'tool';
  text: string;
  result: string;
}

const STATE: Record<string, [string, Tone]> = {
  pending: ['Not started', 'neutral'], running: ['At work', 'run'], done: ['Finished', 'ok'], failed: ['Failed', 'err'],
};
const KIND: Record<string, Message['kind']> = { delegate: 'handed', tool: 'tool' };
const text = (v: unknown) => (typeof v === 'string' ? v : '');

export function messagesOf(events: TaskEvent[]): Message[] {
  return events.flatMap((e) => {
    const d = (e.data ?? {}) as Record<string, unknown>;
    if (d.source !== 'agentgraph') return [];
    return [{ id: e.id, at: e.created_at, who: text(d.agent), kind: KIND[text(d.kind)] ?? 'said', text: text(d.text), result: text(d.result) }];
  });
}

/** The server writes the graph when the run is over; until then those who have spoken are known. */
export function membersOf(trace: TaskTrace | null, messages: Message[], working: boolean): Member[] {
  if (!trace?.nodes?.length) {
    const [state, tone] = working ? STATE.running : ['Took part', 'neutral' as Tone];
    return [...new Set(messages.map((m) => m.who).filter(Boolean))].map((name) => ({ id: name, name, state, tone, from: [] }));
  }
  const nameOf = new Map(trace.nodes.map((n) => [n.id, n.name || n.id]));
  return trace.nodes.map((n) => {
    const [state, tone] = STATE[n.status] ?? ['Took part', 'neutral' as Tone];
    return {
      id: n.id, name: n.name || n.id, state, tone,
      from: [...new Set((trace.edges ?? []).filter((e) => e.to === n.id).map((e) => nameOf.get(e.from) ?? e.from))],
    };
  });
}
