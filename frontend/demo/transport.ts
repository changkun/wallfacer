// Stands between the console and the network. Whatever the console sends goes to the
// stand-in for the server, and nothing leaves the window.
import { noteLeft } from './missing';

export interface Asked {
  method: string;
  /** The address without its query, from the first slash. */
  path: string;
  query: URLSearchParams;
  /** What was sent, read when it is JSON. */
  body: unknown;
}

export interface Given {
  status: number;
  headers?: Record<string, string>;
  body: string | Blob | null;
}

/** Where a stream goes: its status first, then its text piece by piece, then its end. */
export interface Sink {
  begin: (status: number) => void;
  text: (text: string) => void;
  end: () => void;
}

export interface StandIn {
  answer: (asked: Asked) => Promise<Given>;
  /** Sends what the server says at an address until the function it returns is called. */
  follow: (path: string, query: URLSearchParams, sink: Sink) => () => void;
}

/** What the server takes for itself. Everything else is a file of the demo. */
const OF_SERVER = /^\/(api|login|logout|callback|page)(\/|$)/;
export const isOfServer = (url: URL) => url.origin === location.origin && OF_SERVER.test(url.pathname);

/** The server says something at least this often, and the console gives up a connection that is silent. */
const BEAT_MS = 15_000;

const later = () => new Promise<void>((done) => { setTimeout(done); });

function bodyOf(body: unknown): unknown {
  if (typeof body !== 'string') return body ?? undefined;
  try { return JSON.parse(body); } catch { return body; }
}

const aborted = (signal: AbortSignal) => signal.reason ?? new DOMException('The request was canceled.', 'AbortError');

export function fetchFrom(standIn: StandIn, network: typeof fetch): typeof fetch {
  return async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, location.href);
    if (!isOfServer(url)) {
      if (/^(data|blob):$/.test(url.protocol) || url.href.startsWith(new URL('.', location.href).href)) return network(input, init);
      noteLeft(url.href);
      throw new TypeError('The demo has no network.');
    }
    const signal = init?.signal;
    await later();
    if (signal?.aborted) throw aborted(signal);
    const given = await standIn.answer({
      method: (init?.method ?? 'GET').toUpperCase(), path: url.pathname, query: url.searchParams, body: bodyOf(init?.body),
    });
    if (signal?.aborted) throw aborted(signal);
    return new Response(given.status === 204 ? null : given.body, { status: given.status, headers: given.headers });
  };
}

/** A stream of text as the server sends it: pieces with the number of the stream in front. */
function piece(stream: number, text: string): ArrayBuffer {
  const said = new TextEncoder().encode(text);
  const bytes = new Uint8Array(4 + said.length);
  new DataView(bytes.buffer).setUint32(0, stream);
  bytes.set(said, 4);
  return bytes.buffer;
}

/** The one connection of the console, with the stand-in at its other end. It has what src/lib/live.ts uses of a WebSocket. */
export function socketFrom(standIn: StandIn) {
  return class DemoSocket {
    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSING = 2;
    static readonly CLOSED = 3;

    readyState: number = DemoSocket.CONNECTING;
    binaryType: BinaryType = 'arraybuffer';
    onopen: ((e: Event) => void) | null = null;
    onmessage: ((e: MessageEvent) => void) | null = null;
    onclose: ((e: Event) => void) | null = null;
    onerror: ((e: Event) => void) | null = null;

    private readonly streams = new Map<number, () => void>();
    private readonly said: (string | ArrayBuffer)[] = [];
    private beat: ReturnType<typeof setInterval> | undefined;

    constructor(readonly url: string) {
      setTimeout(() => {
        if (this.readyState !== DemoSocket.CONNECTING) return;
        this.readyState = DemoSocket.OPEN;
        this.beat = setInterval(() => this.say('{}'), BEAT_MS);
        this.tell(new Event('open'));
      });
    }

    send(message: string) {
      if (this.readyState !== DemoSocket.OPEN) return;
      const { open, path, close } = JSON.parse(message) as { open?: number; path?: string; close?: number };
      if (close !== undefined) this.stop(close);
      if (open !== undefined && path) this.follow(open, new URL(path, location.origin));
    }

    close() {
      if (this.readyState === DemoSocket.CLOSED) return;
      clearInterval(this.beat);
      for (const stream of [...this.streams.keys()]) this.stop(stream);
      this.readyState = DemoSocket.CLOSED;
      this.tell(new Event('close'));
    }

    private follow(stream: number, { pathname, searchParams }: URL) {
      let over = false;
      let stop: (() => void) | undefined;
      const during = (say: () => void) => { if (!over) say(); };
      this.streams.set(stream, () => { over = true; stop?.(); });
      stop = standIn.follow(pathname, searchParams, {
        begin: (status) => during(() => this.say(JSON.stringify({ stream, status }))),
        text: (text) => during(() => this.say(piece(stream, text))),
        end: () => during(() => {
          this.stop(stream);
          this.say(JSON.stringify({ stream, ended: true }));
        }),
      });
      if (over) stop();
    }

    private stop(stream: number) {
      this.streams.get(stream)?.();
      this.streams.delete(stream);
    }

    /** Later, as from a network: who has just asked is not called back while it still asks. */
    private say(data: string | ArrayBuffer) {
      this.said.push(data);
      if (this.said.length > 1) return;
      setTimeout(() => {
        for (const one of this.said.splice(0)) if (this.readyState === DemoSocket.OPEN) this.tell(new MessageEvent('message', { data: one }));
      });
    }

    private tell(event: Event) {
      const on = { open: this.onopen, message: this.onmessage, close: this.onclose, error: this.onerror }[event.type];
      (on as ((e: Event) => void) | null | undefined)?.call(this, event);
    }
  };
}
