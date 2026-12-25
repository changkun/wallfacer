// The one connection over which the server sends this page all that it follows.
//
// A browser opens six connections to a server at most, for all of its tabs
// together, and a stream holds one for as long as it is open. A few tabs would
// use them up, and then every request of every tab waits forever. A WebSocket is
// not counted, and one is enough for all streams of a page. What goes over it is
// described at OpenLive in internal/handler/live.go.
import { ref } from 'vue';
import { request, withAuthToken } from '../api/client';

/** 'closed' while the page needs none, 'reconnecting' while a connection is tried. */
export type ConnState = 'ok' | 'reconnecting' | 'closed';

export interface Follower {
  /** The answer begins, with this status. */
  onStart?: (status: number) => void;
  onText: (text: string) => void;
  /** The server has ended the answer. */
  onEnd?: () => void;
  /** The connection is lost, and the answer with it. What is followed from now on waits for the next one. */
  onLost?: () => void;
}

interface Stream extends Follower { path: string; decoder: TextDecoder }

/** What the server says beside the answers; see liveNote there. */
interface Note { stream?: number; status?: number; ended?: boolean }

const FIRST_RETRY_MS = 1000;
/** The server is most often on this computer, and somebody has just started it again. */
const LONGEST_RETRY_MS = 5000;
/** The server says something every 15 seconds. After this long the connection is dead. */
const SILENCE_MS = 35_000;

export const connState = ref<ConnState>('closed');

const streams = new Map<number, Stream>();
/** How many want the connection also while nothing is followed. */
let wanted = 0;
const needed = () => wanted > 0 || streams.size > 0;
let last = 0;
let socket: WebSocket | null = null;
let retry: ReturnType<typeof setTimeout> | undefined;
let asking: AbortController | undefined;
let retryMs = FIRST_RETRY_MS;
let silence: ReturnType<typeof setTimeout> | undefined;

const send = (message: { open: number; path: string } | { close: number }) => {
  if (connState.value === 'ok') socket?.send(JSON.stringify(message));
};

function hangUp() {
  clearTimeout(retry);
  clearTimeout(silence);
  asking?.abort();
  const mine = socket;
  socket = null;
  mine?.close();
}

/** Something has come. When nothing does for too long, the connection or the try is given up. */
function heard() {
  clearTimeout(silence);
  silence = setTimeout(lose, SILENCE_MS);
}

function lose() {
  hangUp();
  const lost = connState.value === 'ok' ? [...streams.values()] : [];
  connState.value = 'reconnecting';
  // Not all pages at once.
  retry = setTimeout(() => void ask(), retryMs * (0.5 + Math.random()));
  retryMs = Math.min(retryMs * 2, LONGEST_RETRY_MS);
  if (lost.length) streams.clear();
  for (const stream of lost) stream.onLost?.();
}

/**
 * Dials when a server is there. A browser holds a WebSocket back for up to a
 * minute after several others have failed, but not a plain request.
 */
async function ask() {
  if (!needed()) {
    connState.value = 'closed';
    return;
  }
  const mine = asking = new AbortController();
  heard();
  // A proxy in front of a server that is away answers in its place.
  const there = await request('GET', '/api/debug/health', { signal: mine.signal })
    .then(() => true, (e: { status?: number }) => !!e.status && e.status < 500);
  if (mine.signal.aborted) return;
  if (there) dial();
  else lose();
}

function dial() {
  connState.value = 'reconnecting';
  const dialed = new WebSocket(withAuthToken(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/api/live`));
  socket = dialed;
  dialed.binaryType = 'arraybuffer';
  heard();
  dialed.onopen = () => {
    if (socket !== dialed) return;
    retryMs = FIRST_RETRY_MS;
    connState.value = 'ok';
    for (const [number, { path }] of streams) send({ open: number, path });
  };
  dialed.onmessage = ({ data }) => {
    if (socket !== dialed) return;
    heard();
    if (typeof data === 'string') note(JSON.parse(data));
    else piece(data);
  };
  dialed.onclose = () => { if (socket === dialed) lose(); };
}

function note({ stream: number = 0, status, ended }: Note) {
  const stream = streams.get(number);
  if (status) stream?.onStart?.(status);
  if (!ended || !stream) return;
  streams.delete(number);
  const rest = stream.decoder.decode();
  if (rest) stream.onText(rest);
  stream.onEnd?.();
}

function piece(data: ArrayBuffer) {
  const stream = streams.get(new DataView(data).getUint32(0));
  // The end of a character may be in the next piece.
  const text = stream?.decoder.decode(new Uint8Array(data, 4), { stream: true });
  if (text) stream?.onText(text);
}

/**
 * Follows the answer to GET path until the function it returns is called.
 * Without a connection it begins as soon as there is one.
 */
export function follow(path: string, follower: Follower): () => void {
  const number = ++last;
  streams.set(number, { ...follower, path, decoder: new TextDecoder() });
  if (connState.value === 'closed') dial();
  else send({ open: number, path });
  return () => {
    if (streams.delete(number)) send({ close: number });
    leave();
  };
}

/** Holds the connection, which tells whether the server answers, until the function it returns is called. */
export function stayConnected(): () => void {
  wanted++;
  if (connState.value === 'closed') dial();
  return () => {
    wanted--;
    leave();
  };
}

function leave() {
  if (needed()) return;
  hangUp();
  connState.value = 'closed';
}
