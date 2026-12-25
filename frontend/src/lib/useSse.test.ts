// A live stream over a long time: what a page holds after the server was away.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { FakeEventSource, show, stores } from '../../tests/page';
import { useSse } from './useSse';

beforeEach(() => { vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] }); });
afterEach(() => { vi.useRealTimers(); });

it('is one stream, however long the server was away', async () => {
  const pinia = stores();
  void show({ setup() { useSse({ url: '/api/tasks/stream' }); return () => null; } }, { pinia });
  await vi.advanceTimersByTimeAsync(20);
  const held = () => FakeEventSource.all.filter((s) => s.readyState !== FakeEventSource.CLOSED);
  held()[0].onopen?.();
  held()[0].send('heartbeat', {});
  for (let seconds = 0; seconds < 600; seconds++) {
    for (const stream of held()) stream.onerror?.();
    await vi.advanceTimersByTimeAsync(1000);
  }
  await vi.advanceTimersByTimeAsync(60_000);
  expect(held()).toHaveLength(1);
});
