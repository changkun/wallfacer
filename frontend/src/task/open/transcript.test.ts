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

/** The line before a turn; the one that is under way has no number. */
const turn = (n?: number) => `${JSON.stringify({ kind: 'turn', turn: n })}\n`;
const says = (text: string) => `${JSON.stringify({ kind: 'assistant', text })}\n`;
/** What an agent begins with, each time that it is asked. */
const begins = (session: string) => `${JSON.stringify({ kind: 'system_init', session_id: session })}\n`;
const tool = (n: number) => `${JSON.stringify({ kind: 'tool_start', tool: { name: `tool-${n}`, input: { path: `f${n}` } } })}\n`;

let scope = effectScope();
function open(over: Partial<Task> = {}, view = ref<View>('steps')) {
  const task = ref(aTask({ status: 'waiting', turns: 1, ...over }));
  return { task, view, ...scope.run(() => useTranscript(() => task.value, view))! };
}
/** The steps, with the number of each turn after the first one, and "note" for what was said at the end of an earlier one. */
const names = (t: ReturnType<typeof open>) => t.turns.value.flatMap((x, i, all) => [
  ...(i ? [`Turn ${x.number}`] : []), ...x.rows.map((r) => r.label), ...(x.answer && i < all.length - 1 ? ['note'] : []),
]);
const answer = (t: ReturnType<typeof open>) => t.turns.value.at(-1)?.answer ?? '';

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

  it('is asked for from the last turn on that is there, when another one begins', async () => {
    const t = open({ turns: 2 });
    expect(last().url).toBe('/api/o/local/w/one/tasks/t1/logs?format=events&after=0');
    last().onText(turn(1) + tool(0) + says('Half.') + turn(2) + tool(1) + says('Done.'));
    last().onEnd();
    expect([names(t), answer(t)]).toEqual([['tool-0', 'note', 'Turn 2', 'tool-1'], 'Done.']);
    t.task.value = { ...t.task.value, status: 'in_progress' };
    await nextTick();
    expect(streams).toHaveLength(2);
    expect(streams[0].ended).toBe(true);
    expect(last().url).toContain('&after=2');
    last().onText(turn());
    vi.advanceTimersByTime(200);
    expect(answer(t)).toBe('Done.');
    last().onText(tool(2));
    vi.advanceTimersByTime(200);
    expect([names(t), answer(t)]).toEqual([['tool-0', 'note', 'Turn 2', 'tool-1', 'note', 'Turn 3', 'tool-2'], '']);
  });

  it('has the steps of the present turn once, when it is over', async () => {
    const t = open({ status: 'in_progress', turns: 1 });
    last().onText(turn(1) + tool(0) + turn() + tool(1));
    vi.advanceTimersByTime(200);
    t.task.value = { ...t.task.value, status: 'waiting', turns: 2 };
    await nextTick();
    expect(last().url).toContain('&after=1');
    last().onText(turn(2) + tool(1) + says('Done.'));
    last().onEnd();
    expect([names(t), answer(t)]).toEqual([['tool-0', 'Turn 2', 'tool-1'], 'Done.']);
  });

  it('is empty when the task begins again from nothing', async () => {
    const t = open({ turns: 3 });
    last().onText(turn(1) + tool(0) + turn(2) + tool(1) + turn(3) + tool(2));
    last().onEnd();
    t.task.value = { ...t.task.value, status: 'in_progress', turns: 0, execution_attempt: 2 };
    await nextTick();
    expect(names(t)).toEqual([]);
    expect(last().url).toContain('&after=0');
    last().onText(turn() + tool(7));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-7']);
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

  it('is not asked for again while only the parts of the task are at work, and is once its agent goes on', async () => {
    const done = { agent: 'impl', name: 'Implementation', turn: 1, outcome: 'done' as const };
    const t = open({ status: 'in_progress', turns: 1, parts: { all: 2, going: 1 }, steps: [done] });
    last().onEnd();
    vi.advanceTimersByTime(60_000);
    expect(streams).toHaveLength(1);
    t.task.value = { ...t.task.value, parts: { all: 2, done: 2 } };
    await nextTick();
    expect(streams).toHaveLength(2);
    last().onEnd();
    vi.advanceTimersByTime(2100);
    expect(streams).toHaveLength(3);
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
    const t = open({ status: 'in_progress', turns: 1 });
    last().onText(turn(1) + tool(0) + turn(2) + tool(1) + tool(2) + JSON.stringify({ kind: 'tool_start' }).slice(0, 9));
    vi.advanceTimersByTime(200);
    last().onLost();
    expect(streams).toHaveLength(2);
    expect(last().url).toContain('&after=1');
    last().onText(turn(2) + tool(1));
    vi.advanceTimersByTime(200);
    expect([names(t), t.error.value]).toEqual([['tool-0', 'Turn 2', 'tool-1', 'tool-2'], '']);
    last().onText(tool(2) + turn() + tool(3));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'Turn 2', 'tool-1', 'tool-2', 'Turn 3', 'tool-3']);
  });

  it('has the steps of agents who work at the same time in a turn for each', () => {
    const t = open({ status: 'in_progress', turns: 1 });
    last().onText(turn(1) + tool(0) + turn() + turn(3) + begins('b') + tool(1) + turn(2) + begins('a') + tool(2) + turn(3) + tool(3) + turn(2) + tool(4));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'Turn 2', 'tool-2', 'tool-4', 'Turn 3', 'tool-1', 'tool-3']);
    expect(t.now.value.row?.label).toBe('tool-4');
  });

  it('has what one of them did once, when it has ended and the others still work', () => {
    const t = open({ status: 'in_progress', turns: 1 });
    last().onText(turn(1) + tool(0));
    last().onLost();
    // Of the third turn there is what is kept, and what was written while it went on.
    last().onText(turn(1) + tool(0) + turn(3) + begins('b') + tool(1) + turn() + turn(3) + begins('b') + turn(2) + begins('a') + tool(2) + turn(3) + tool(1) + turn(2) + tool(3));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'Turn 2', 'tool-2', 'tool-3', 'Turn 3', 'tool-1']);
    last().onLost();
    expect(last().url).toContain('&after=1'); // the second one is not kept yet
  });

  it('has all of an agent that is asked again in the same turn', () => {
    const t = open({ status: 'in_progress', turns: 2 });
    last().onText(turn(1) + tool(0) + turn(2) + begins('a') + tool(1) + turn() + turn(2) + begins('b') + tool(2));
    vi.advanceTimersByTime(200);
    expect(names(t)).toEqual(['tool-0', 'Turn 2', 'tool-1', 'tool-2']);
  });

  it('can be read as it is, the end of it when it is long', async () => {
    const t = open();
    last().onEnd();
    t.view.value = 'raw';
    await nextTick();
    expect(last().url).toBe('/api/o/local/w/one/tasks/t1/logs?last=400000');
    last().onText('all of it');
    last().onEnd();
    expect([t.raw.value, t.shortened.value]).toEqual(['all of it', false]);
    t.reload();
    last().onText(`${JSON.stringify({ type: 'system', subtype: 'earlier_left_out' })}\n`);
    last().onText('the end of it');
    last().onEnd();
    expect([t.raw.value, t.shortened.value]).toEqual(['the end of it', true]);
    // What a running agent prints is added to it.
    t.reload();
    last().onText('x'.repeat(500_000));
    last().onText('end');
    last().onEnd();
    expect([t.raw.value.length, t.raw.value.endsWith('end'), t.shortened.value]).toEqual([400_000, true, true]);
  });

  it('says when the server has cut it off, also when the sign for it arrives in two parts', () => {
    const t = open();
    const sign = `${JSON.stringify({ type: 'system', subtype: 'truncation_notice' })}\n`;
    last().onText(turn(1) + tool(0) + sign.slice(0, 20));
    last().onText(sign.slice(20) + turn(2) + tool(1));
    last().onEnd();
    expect(t.cut.value).toBe(true);
    t.reload(); // the first turn does not come again
    last().onEnd();
    expect(t.cut.value).toBe(true);
  });
});
