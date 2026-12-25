import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { effectScope, nextTick, ref } from 'vue';
import { stores } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import type { Task } from '../../api/types';
import { useTranscript, type View } from './transcript';

interface Stream { url: string; onText: (c: string) => void; onEnd: () => void; onRefused: (e: Error) => void; onLost: () => void; ended: boolean }
let streams: Stream[] = [];
vi.mock('../../lib/followText', () => ({
  followText: (url: string, follower: Omit<Stream, 'ended' | 'url'>) => {
    const stream: Stream = { ...follower, url, ended: false };
    streams.push(stream);
    return () => { stream.ended = true; };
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

beforeEach(() => { stores(); vi.useFakeTimers(); streams = []; scope = effectScope(); });
afterEach(() => { scope.stop(); vi.useRealTimers(); });

describe('the output of the agents', () => {
  it('is read once while it arrives, and shown a few times a second', () => {
    const t = open({ status: 'in_progress' });
    expect(t.loading.value).toBe(true);
    const parse = vi.spyOn(JSON, 'parse');
    for (let i = 0; i < 40; i++) last().onText(tool(i));
    expect(names(t)).toEqual([]);
    vi.advanceTimersByTime(200);
    expect(names(t)).toHaveLength(40);
    expect(t.loading.value).toBe(false);
    expect(parse.mock.calls.length).toBe(40);
    parse.mockRestore();
  });

  it('starts again with another turn, and stays on the page until the new one has as much', async () => {
    const t = open();
    last().onText(tool(0) + tool(1));
    last().onEnd();
    t.task.value = { ...t.task.value, status: 'in_progress' };
    await nextTick();
    expect(streams).toHaveLength(2);
    expect(streams[0].ended).toBe(true);
    last().onText(tool(0));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'tool-1']);
    last().onText(tool(1) + tool(2));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'tool-1', 'tool-2']);
  });

  it('is empty when the task begins again from nothing', async () => {
    const t = open({ turns: 3 });
    last().onText(tool(0));
    last().onEnd();
    t.task.value = { ...t.task.value, status: 'in_progress', turns: 0 };
    await nextTick();
    expect(names(t)).toEqual([]);
  });

  it('is asked for again while an agent is about to begin, and not once the work is over', () => {
    open({ status: 'in_progress', turns: 0 });
    last().onEnd();
    vi.advanceTimersByTime(2100);
    expect(streams).toHaveLength(2);
    scope.stop();
    scope = effectScope();
    streams = [];
    open();
    last().onEnd();
    vi.advanceTimersByTime(60_000);
    expect(streams).toHaveLength(1);
  });

  it('says why it could not be read, and is read again on demand', () => {
    const t = open();
    last().onRefused(new Error('There is no such task.'));
    expect([t.loading.value, t.error.value]).toEqual([false, 'There is no such task.']);
    t.reload();
    last().onText(tool(0));
    last().onEnd();
    expect([names(t), t.error.value]).toEqual([['tool-0'], '']);
  });

  it('is read again by itself after the connection was lost, and stays on the page meanwhile', () => {
    const t = open({ status: 'in_progress' });
    last().onText(tool(0) + tool(1));
    vi.advanceTimersByTime(200);
    last().onLost();
    expect(streams).toHaveLength(2);
    last().onText(tool(0));
    vi.advanceTimersByTime(200);
    expect([names(t), t.error.value]).toEqual([['tool-0', 'tool-1'], '']);
  });

  it('comes from the server in one form for the other agents', () => {
    const t = open({ sandbox: 'codex' });
    expect(last().url).toBe('/api/o/local/w/one/tasks/t1/logs?format=normalized');
    last().onText(`${JSON.stringify({ kind: 'tool_end', tool: { name: 'shell', input: { command: 'ls' } } })}\n`);
    last().onEnd();
    expect(names(t)).toEqual(['shell']);
  });

  it('can be read as it is, the end of it when it is long', async () => {
    const t = open({ sandbox: 'codex' });
    t.view.value = 'raw';
    await nextTick();
    expect(last().url).toBe('/api/o/local/w/one/tasks/t1/logs');
    last().onText('x'.repeat(500_000));
    last().onText('end');
    last().onEnd();
    expect([t.raw.value.length, t.raw.value.endsWith('end'), t.shortened.value]).toEqual([400_000, true, true]);
  });

  it('says when the server has cut it off, also when the sign for it arrives in two parts', () => {
    const t = open();
    const sign = `${JSON.stringify({ type: 'system', subtype: 'truncation_notice' })}\n`;
    last().onText(tool(0) + sign.slice(0, 20));
    last().onText(sign.slice(20) + tool(1));
    last().onEnd();
    expect(t.cut.value).toBe(true);
  });
});
