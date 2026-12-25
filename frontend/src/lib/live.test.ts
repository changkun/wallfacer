// The one connection of a page: what goes over it, and what a page holds after
// the server was away.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeSocket, FakeStream, serve, stores } from '../../tests/page';
import { followText } from './followText';
import { openEvents } from './useSse';

const leave: (() => void)[] = [];
const events = (url: string, listeners: Record<string, (data: unknown) => void> = {}, onOpen?: () => void) => {
  const close = openEvents(url, { listeners, onOpen });
  leave.push(close);
  return close;
};
function text(path: string) {
  const got = { text: '', any: undefined as boolean | undefined, refused: '', lost: 0 };
  leave.push(followText(path, {
    onText: (piece) => { got.text += piece; }, onEnd: (any) => { got.any = any; },
    onRefused: (why) => { got.refused = why.message; }, onLost: () => { got.lost++; },
  }));
  return got;
}

beforeEach(() => { vi.useFakeTimers(); stores(); serve({}); });
afterEach(() => {
  for (const close of leave.splice(0)) close();
  vi.useRealTimers();
});

describe('the connection of a page', () => {
  it('is one for everything that is followed, and goes with the last of it', async () => {
    const closes = ['/api/tasks/stream', '/api/git/stream', '/api/specs/stream'].map((url) => events(url));
    text('/api/tasks/t1/logs');
    await vi.advanceTimersByTimeAsync(1);
    expect(FakeStream.held()).toHaveLength(4);
    expect(FakeSocket.held()).toHaveLength(1);
    closes[1]();
    expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/tasks/stream', '/api/specs/stream', '/api/tasks/t1/logs']);
    for (const close of leave) close();
    expect(FakeSocket.held()).toHaveLength(0);
  });

  it('is one, with one of each stream, however long the server was away', async () => {
    events('/api/tasks/stream');
    events('/api/git/stream');
    await vi.advanceTimersByTimeAsync(1);
    FakeSocket.there = false;
    FakeSocket.held()[0].close();
    await vi.advanceTimersByTimeAsync(600_000);
    // A browser holds the next one back for longer with each that fails.
    expect(FakeSocket.all).toHaveLength(1);
    FakeSocket.there = true;
    // It comes back within seconds, not after a pause that has grown for minutes.
    await vi.advanceTimersByTimeAsync(8000);
    expect(FakeSocket.held()).toHaveLength(1);
    expect(FakeStream.held().map((s) => s.url)).toEqual(['/api/tasks/stream', '/api/git/stream']);
  });

  it('is replaced when nothing has come over it for too long', async () => {
    const opened = vi.fn();
    events('/api/tasks/stream', {}, opened);
    await vi.advanceTimersByTimeAsync(30_000);
    FakeSocket.held()[0].says('{}');
    await vi.advanceTimersByTimeAsync(30_000);
    expect(FakeSocket.all).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(FakeSocket.all).toHaveLength(2);
    expect(FakeSocket.held()).toHaveLength(1);
    expect(opened).toHaveBeenCalledTimes(2);
  });
});

describe('the first connection of a page', () => {
  it('is made when the server comes, if it was away when the page was opened', async () => {
    FakeSocket.there = false;
    const got: unknown[] = [];
    events('/api/tasks/stream', { message: (d) => got.push(d) });
    await vi.advanceTimersByTimeAsync(20_000);
    expect(FakeStream.all).toHaveLength(0);
    FakeSocket.there = true;
    await vi.advanceTimersByTimeAsync(8000);
    FakeStream.held()[0].send('message', 1);
    expect(got).toEqual([1]);
  });
});

describe('the events of the server', () => {
  it('are read from pieces that are cut anywhere', async () => {
    const got: unknown[] = [];
    events('/api/tasks/stream', { message: (d) => got.push(d), changed: (d) => got.push(d) });
    await vi.advanceTimersByTimeAsync(1);
    const bytes = new TextEncoder().encode('data: ["é"]\n\nevent: other\ndata: 1\n\nid: 7\nevent: changed\ndata: {"to":\ndata: "你好"}\n\n');
    for (const byte of bytes) FakeStream.of('/api/tasks/stream').print(Uint8Array.of(byte));
    expect(got).toEqual([['é'], { to: '你好' }]);
  });

  it('are asked for again when the server has ended them, less and less often', async () => {
    events('/api/specs/stream');
    let tries = 0;
    for (let seconds = 0; seconds < 300; seconds++) {
      await vi.advanceTimersByTimeAsync(1000);
      const stream = FakeStream.held()[0];
      if (!stream) continue;
      stream.end();
      tries++;
    }
    expect(tries).toBeGreaterThan(8);
    expect(tries).toBeLessThan(20);
  });
});

describe('a text of the server', () => {
  it('ends, is refused with the sentence of the server, or is lost with the connection', async () => {
    const [whole, refused, lost] = [text('/api/a'), text('/api/b'), text('/api/c')];
    await vi.advanceTimersByTimeAsync(1);
    FakeStream.of('/api/a').print('one');
    FakeStream.of('/api/a').end();
    expect(whole).toMatchObject({ text: 'one', any: true });
    FakeStream.of('/api/b').begin(404);
    FakeStream.of('/api/b').print('{"error":{"code":"x","message":"There is no such task."}}');
    FakeStream.of('/api/b').end();
    expect(refused).toMatchObject({ text: '', refused: 'There is no such task.' });
    FakeSocket.held()[0].close();
    await vi.advanceTimersByTimeAsync(1);
    expect(lost.lost).toBe(1);
  });
});
