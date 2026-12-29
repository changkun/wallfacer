import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { stores } from '../../tests/page';
import { encode, useTerminalConnection } from './connection';

class FakeSocket {
  static OPEN = 1;
  static all: FakeSocket[] = [];
  readyState = 1;
  sent: Record<string, unknown>[] = [];
  onopen?: () => void;
  onmessage?: (e: { data: unknown }) => void;
  onclose?: (e: { code: number }) => void;
  constructor(public url: string) { FakeSocket.all.push(this); }
  send(text: string) { this.sent.push(JSON.parse(text)); }
  close() { this.readyState = 3; this.onclose?.({ code: 1005 }); }
  says(message: unknown) { this.onmessage?.({ data: JSON.stringify(message) }); }
  prints(text: string) { this.onmessage?.({ data: new TextEncoder().encode(text).buffer }); }
}

const decoder = new TextDecoder();
function start() {
  let drawn = '';
  const onEnd = vi.fn();
  const focus = vi.fn();
  const onWindows = vi.fn();
  const connection = useTerminalConnection({
    size: () => ({ cols: 80, rows: 24 }),
    write: (data) => { drawn += typeof data === 'string' ? data : decoder.decode(data); },
    clear: () => { drawn = ''; },
    focus,
    onWindows,
  }, onEnd);
  connection.connect();
  const socket = () => FakeSocket.all.at(-1)!;
  socket().onopen?.();
  return { connection, socket, onEnd, focus, onWindows, drawn: () => drawn };
}
const list = (...ids: string[]) => ({
  type: 'sessions', sessions: ids.map((id) => ({ id: id.replace('*', ''), cwd: '/srv/app', active: id.endsWith('*') })),
});

beforeEach(() => {
  stores();
  vi.useFakeTimers();
  FakeSocket.all = [];
  vi.stubGlobal('WebSocket', FakeSocket);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('the terminal connection', () => {
  it('sends every character as UTF-8', () => {
    expect(new TextDecoder().decode(Uint8Array.from(atob(encode('é 你好 🙂')), (c) => c.charCodeAt(0)))).toBe('é 你好 🙂');
  });

  it('draws what a shell wrote when its tab is chosen again', () => {
    const { socket, drawn, connection } = start();
    socket().says(list('a*'));
    socket().prints('in a');
    socket().says(list('a', 'b*'));
    socket().prints('in b');
    expect(drawn()).toBe('in b');
    socket().says(list('a*', 'b'));
    expect(drawn()).toBe('in a');
    expect(connection.tabs.value).toEqual([
      { id: 'a', label: 'Shell 1', cwd: '/srv/app', active: true }, { id: 'b', label: 'Shell 2', cwd: '/srv/app', active: false },
    ]);
  });

  it('tells the screen when the shells run on Windows', () => {
    const { socket, onWindows } = start();
    socket().says(list('a*'));
    expect(onWindows).not.toHaveBeenCalled();
    socket().says({ ...list('a*'), windows_build: 26100 });
    expect(onWindows).toHaveBeenCalledWith(26100);
  });

  it('shows the shell that takes over when another one ends', () => {
    const { socket, drawn, connection } = start();
    socket().says(list('a*'));
    socket().prints('in a');
    socket().says(list('a', 'b*'));
    socket().says({ type: 'session_exited', session: 'b' });
    socket().says(list('a*'));
    expect(drawn()).toBe('in a');
    expect(connection.tabs.value).toEqual([{ id: 'a', label: 'Shell 1', cwd: '/srv/app', active: true }]);
  });

  it('keeps the text when the connection is lost, and connects again', () => {
    const { socket, drawn, connection } = start();
    socket().says(list('a*'));
    socket().prints('work');
    socket().onclose?.({ code: 1006 });
    expect(drawn()).toContain('work');
    expect(drawn()).toContain('The connection was lost');
    vi.advanceTimersByTime(1000);
    expect(FakeSocket.all).toHaveLength(2);
    socket().onopen?.();
    socket().says(list('c*'));
    socket().prints('new');
    expect(drawn()).toMatch(/work[\s\S]*new/);
    expect(connection.tabs.value).toEqual([{ id: 'c', label: 'Shell 2', cwd: '/srv/app', active: true }]);
  });

  it('takes the focus when it is opened, and not when it comes back by itself', () => {
    const { socket, focus, connection } = start();
    socket().says(list('a*'));
    expect(focus).toHaveBeenCalled();
    socket().onclose?.({ code: 1006 });
    focus.mockClear();
    vi.advanceTimersByTime(1000);
    socket().onopen?.();
    socket().says(list('c*'));
    expect(focus).not.toHaveBeenCalled();
    connection.add();
    socket().says(list('c', 'd*'));
    expect(focus).toHaveBeenCalled();
  });

  it('ends with the last shell and does not connect again', () => {
    const { socket, onEnd } = start();
    socket().says(list('a*'));
    socket().onclose?.({ code: 1000 });
    expect(onEnd).toHaveBeenCalledOnce();
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(1);
  });

  it('does not come back after it was closed by the page', () => {
    const { connection } = start();
    connection.disconnect();
    vi.advanceTimersByTime(60_000);
    expect(FakeSocket.all).toHaveLength(1);
  });
});
