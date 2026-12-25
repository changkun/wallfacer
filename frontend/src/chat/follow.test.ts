import { afterEach, describe, expect, it, vi } from 'vitest';
import { said } from '../../tests/chat';
import { serve } from '../../tests/page';
import { followTurn } from './follow';

const line = (text: string) => `${JSON.stringify(said(text))}\n`;
const wait = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

/** A connection that gives some output and then breaks, or ends. */
function connection(text: string, how: 'break' | 'end') {
  return new Response(new ReadableStream<Uint8Array>({
    start(c) {
      c.enqueue(new TextEncoder().encode(text));
      setTimeout(() => (how === 'end' ? c.close() : c.error(new TypeError('lost'))), 200);
    },
  }));
}

afterEach(() => { vi.useRealTimers(); });

describe('following an answer', () => {
  it('connects again after the connection was lost, and never shows less than before', async () => {
    const answers = [connection(line('One two'), 'break'), connection(line('One two') + line('Three'), 'end')];
    serve({ 'GET /api/agent/messages/stream': () => answers.shift() });
    const shown: string[] = [];
    const ended = vi.fn();
    followTurn('a', { onTurn: (t) => shown.push([...t.steps.map((s) => s.summary), t.answer].join('|')), onEnd: ended, stillRunning: async () => true });
    await wait(2200);
    expect(shown[0]).toBe('One two');
    expect(shown.at(-1)).toContain('Three');
    expect(shown.every((s) => s.length >= shown[0].length)).toBe(true);
    expect(ended).toHaveBeenCalledOnce();
  });

  it('ends when the agent is no longer at work after the connection was lost', async () => {
    const { calls } = serve({ 'GET /api/agent/messages/stream': () => connection('', 'break') });
    const ended = vi.fn();
    followTurn('a', { onTurn: () => {}, onEnd: ended, stillRunning: async () => false });
    await wait(1900);
    expect(ended).toHaveBeenCalledOnce();
    expect(calls).toHaveLength(1);
  });

  it('asks no more once nobody follows', async () => {
    const { calls } = serve({ 'GET /api/agent/messages/stream': () => connection('', 'break') });
    const asked = vi.fn(async () => true);
    const stop = followTurn('a', { onTurn: () => {}, onEnd: () => {}, stillRunning: asked });
    await wait(250);
    stop();
    await wait(1600);
    expect(asked).not.toHaveBeenCalled();
    expect(calls).toHaveLength(1);
  });
});
