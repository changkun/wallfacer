import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { said } from '../../tests/chat';
import { serve, stores } from '../../tests/page';
import { followTurn } from './follow';
import type { Turn } from './turn';

const line = (text: string) => `${JSON.stringify(said(text))}\n`;

/** An answer that gives some output and then breaks off with the connection, or ends. */
function output(text: string, how: 'break' | 'end') {
  return new Response(new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(new TextEncoder().encode(text));
      setTimeout(() => (how === 'end' ? c.close() : c.error(new TypeError('lost'))), 200);
    },
  }));
}
const none = () => new Response(null, { status: 204 });
const shown = (turn: Turn) => [...turn.steps.map((s) => s.summary), turn.answer].join('|');

beforeEach(() => { vi.useFakeTimers(); stores(); });
afterEach(() => { vi.useRealTimers(); });

describe('following an answer', () => {
  it('goes on after the connection was lost, and never shows less than before', async () => {
    const answers = [output(line('One two'), 'break'), output(line('One two') + line('Three'), 'end')];
    serve({ 'GET /api/agent/messages/stream': () => answers.shift() });
    const turns: string[] = [];
    const ended = vi.fn();
    followTurn('a', { onTurn: (turn) => turns.push(shown(turn)), onEnd: ended });
    await vi.advanceTimersByTimeAsync(5000);
    expect(turns[0]).toBe('One two');
    expect(turns.at(-1)).toContain('Three');
    expect(turns.every((t) => t.length >= turns[0].length)).toBe(true);
    expect(ended).toHaveBeenCalledOnce();
  });

  it('ends when the agent is no longer at work after the connection was lost', async () => {
    const answers = [output('', 'break'), none()];
    const { calls } = serve({ 'GET /api/agent/messages/stream': () => answers.shift() });
    const ended = vi.fn();
    followTurn('a', { onTurn: () => {}, onEnd: ended });
    await vi.advanceTimersByTimeAsync(5000);
    expect(ended).toHaveBeenCalledOnce();
    expect(calls).toHaveLength(2);
  });

  it('asks no more once nobody follows', async () => {
    const { calls } = serve({ 'GET /api/agent/messages/stream': () => output('', 'break') });
    const ended = vi.fn();
    const stop = followTurn('a', { onTurn: () => {}, onEnd: ended });
    await vi.advanceTimersByTimeAsync(150);
    stop();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(ended).not.toHaveBeenCalled();
    expect(calls).toHaveLength(1);
  });
});
