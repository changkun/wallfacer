import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { effectScope, nextTick, ref } from 'vue';
import { aTask } from '../../../tests/task';
import type { Task } from '../../api/types';
import { useTranscript, type View } from './transcript';

interface Stream { url: string; onChunk: (c: string) => void; onDone: () => void; onError: (e: unknown) => void; ended: boolean }
let streams: Stream[] = [];
vi.mock('../../lib/useStreamingFetch', () => ({
  startStreamingFetch: (options: Omit<Stream, 'ended'>) => {
    const stream: Stream = { ...options, ended: false };
    streams.push(stream);
    return { abort: () => { stream.ended = true; } };
  },
}));
const last = () => streams.at(-1)!;

const tool = (n: number) => `${JSON.stringify({ type: 'assistant', message: { content: [{ type: 'tool_use', name: `tool-${n}`, input: { path: `f${n}` } }] } })}\n`;

let scope = effectScope();
function open(over: Partial<Task> = {}, view = ref<View>('steps')) {
  const task = ref(aTask({ status: 'waiting', turns: 1, ...over }));
  return { task, view, ...scope.run(() => useTranscript(() => task.value, view))! };
}
const names = (t: ReturnType<typeof open>) => t.rows.value.map((r) => r.label);

beforeEach(() => { vi.useFakeTimers(); streams = []; scope = effectScope(); });
afterEach(() => { scope.stop(); vi.useRealTimers(); });

describe('the output of the agents', () => {
  it('is read once while it arrives, and shown a few times a second', () => {
    const t = open({ status: 'in_progress' });
    expect(t.loading.value).toBe(true);
    const parse = vi.spyOn(JSON, 'parse');
    for (let i = 0; i < 40; i++) last().onChunk(tool(i));
    expect(names(t)).toEqual([]);
    vi.advanceTimersByTime(200);
    expect(names(t)).toHaveLength(40);
    expect(t.loading.value).toBe(false);
    expect(parse.mock.calls.length).toBe(40);
    parse.mockRestore();
  });

  it('starts again with another turn, and stays on the page until the new one has as much', async () => {
    const t = open();
    last().onChunk(tool(0) + tool(1));
    last().onDone();
    t.task.value = { ...t.task.value, status: 'in_progress' };
    await nextTick();
    expect(streams).toHaveLength(2);
    expect(streams[0].ended).toBe(true);
    last().onChunk(tool(0));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'tool-1']);
    last().onChunk(tool(1) + tool(2));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'tool-1', 'tool-2']);
  });

  it('is empty when the task begins again from nothing', async () => {
    const t = open({ turns: 3 });
    last().onChunk(tool(0));
    last().onDone();
    t.task.value = { ...t.task.value, status: 'in_progress', turns: 0 };
    await nextTick();
    expect(names(t)).toEqual([]);
  });

  it('is asked for again while an agent is about to begin, and not once the work is over', () => {
    open({ status: 'in_progress', turns: 0 });
    last().onDone();
    vi.advanceTimersByTime(2100);
    expect(streams).toHaveLength(2);
    scope.stop();
    scope = effectScope();
    streams = [];
    open();
    last().onDone();
    vi.advanceTimersByTime(60_000);
    expect(streams).toHaveLength(1);
  });

  it('says why it could not be read, and is read again on demand', () => {
    const t = open();
    last().onError(new Error('The connection to Wallfacer was lost.'));
    expect([t.loading.value, t.error.value]).toEqual([false, 'The connection to Wallfacer was lost.']);
    t.reload();
    last().onChunk(tool(0));
    last().onDone();
    expect([names(t), t.error.value]).toEqual([['tool-0'], '']);
  });

  it('comes from the server in one form for the other agents', () => {
    const t = open({ sandbox: 'codex' });
    expect(last().url).toBe('/api/tasks/t1/logs?format=normalized');
    last().onChunk(`${JSON.stringify({ kind: 'tool_end', tool: { name: 'shell', input: { command: 'ls' } } })}\n`);
    last().onDone();
    expect(names(t)).toEqual(['shell']);
  });

  it('can be read as it is, the end of it when it is long', async () => {
    const t = open({ sandbox: 'codex' });
    t.view.value = 'raw';
    await nextTick();
    expect(last().url).toBe('/api/tasks/t1/logs');
    last().onChunk('x'.repeat(500_000));
    last().onChunk('end');
    last().onDone();
    expect([t.raw.value.length, t.raw.value.endsWith('end'), t.shortened.value]).toEqual([400_000, true, true]);
  });

  it('says when the server has cut it off, also when the sign for it arrives in two parts', () => {
    const t = open();
    const sign = `${JSON.stringify({ type: 'system', subtype: 'truncation_notice' })}\n`;
    last().onChunk(tool(0) + sign.slice(0, 20));
    last().onChunk(sign.slice(20) + tool(1));
    last().onDone();
    expect(t.cut.value).toBe(true);
  });
});
