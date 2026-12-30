import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { follow } from '../src/lib/live';
import { fetchFrom, type Given, type Sink, socketFrom, type StandIn } from './transport';

const here = (path: string) => new URL(path, location.href).href;
const answer = vi.fn<StandIn['answer']>();
const stopped = vi.fn<() => void>();
let sink: Sink;
const standIn: StandIn = { answer, follow: (_path, _query, its) => { sink = its; return stopped; } };

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(console, 'error').mockImplementation(() => {});
  window.__WALLFACER_DEMO__!.left.length = 0;
  answer.mockReset().mockResolvedValue({ status: 200, headers: { 'Content-Type': 'application/json' }, body: '{"ok":true}' });
  stopped.mockReset();
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });

describe('a request', () => {
  const network = vi.fn<typeof fetch>();
  const ask = async (address: string, init?: RequestInit) => {
    const answered = fetchFrom(standIn, network)(address, init);
    answered.catch(() => {});
    await vi.runAllTimersAsync();
    return answered;
  };

  it('goes to the stand-in with what was sent', async () => {
    const response = await ask('/api/o/local/w/w1/tasks?limit=5', { method: 'post', body: '{"prompt":"Greet"}' });
    expect(await response.json()).toEqual({ ok: true });
    const [{ method, path, query, body }] = answer.mock.calls[0];
    expect([method, path, query.get('limit'), body]).toEqual(['POST', '/api/o/local/w/w1/tasks', '5', { prompt: 'Greet' }]);
    expect(network).not.toHaveBeenCalled();
  });

  it('has no body when there is nothing to say', async () => {
    answer.mockResolvedValue({ status: 204, body: null } satisfies Given);
    expect((await ask('/api/config', { method: 'PUT' })).status).toBe(204);
  });

  it('is given up when nobody waits for it any more', async () => {
    const control = new AbortController();
    control.abort();
    await expect(ask('/api/config', { signal: control.signal })).rejects.toThrow(/abort/i);
    expect(answer).not.toHaveBeenCalled();
  });

  it('never leaves the window, and says so', async () => {
    await expect(ask('https://example.com/x')).rejects.toThrow('no network');
    expect(network).not.toHaveBeenCalled();
    expect(window.__WALLFACER_DEMO__!.left).toEqual(['https://example.com/x']);
  });

  it('for a file of the demo gets the file', async () => {
    network.mockResolvedValue(new Response('file'));
    expect(await (await ask(here('a/picture.png'))).text()).toBe('file');
  });
});

describe('the connection of the console', () => {
  beforeEach(() => { vi.stubGlobal('WebSocket', socketFrom(standIn)); });

  it('brings what a stream says, in its order and to its end', async () => {
    const said: unknown[] = [];
    const leave = follow('/api/o/local/w/w1/tasks/stream', { onStart: (status) => said.push(status), onText: (text) => said.push(text), onEnd: () => said.push('end') });
    await vi.advanceTimersByTimeAsync(10);
    sink.begin(200);
    sink.text('Zürich ');
    sink.text('会议');
    sink.end();
    await vi.advanceTimersByTimeAsync(10);
    expect(said).toEqual([200, 'Zürich ', '会议', 'end']);
    leave();
  });

  it('stays while nothing happens, and ends a stream that nobody follows', async () => {
    const onLost = vi.fn<() => void>();
    const onText = vi.fn<(text: string) => void>();
    const leave = follow('/api/o/local/w/w1/tasks/stream', { onText, onLost });
    await vi.advanceTimersByTimeAsync(120_000);
    expect(onLost).not.toHaveBeenCalled();
    leave();
    expect(stopped).toHaveBeenCalledOnce();
    sink.text('too late');
    await vi.advanceTimersByTimeAsync(10);
    expect(onText).not.toHaveBeenCalled();
  });
});
