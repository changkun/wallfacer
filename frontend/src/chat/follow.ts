// Follows an answer while the agent writes it. The server sends the output of
// the turn from its beginning each time, so that a page that comes later, or
// has lost the connection, sees all of it.
import { startStreamingFetch, type StreamingFetchHandle } from '../lib/useStreamingFetch';
import { createTurnReader, type Turn } from './turn';

interface Followed {
  /** What there is of the answer; at most every SHOW_MS. */
  onTurn: (turn: Turn) => void;
  onEnd: () => void;
  /** Asks the server after the connection was lost: undefined when it does not answer. */
  stillRunning: () => Promise<boolean | undefined>;
}

const SHOW_MS = 120;
const AGAIN_MS = 1500;

/** Returns a function that stops following; the agent goes on. */
export function followTurn(chat: string, { onTurn, onEnd, stillRunning }: Followed): () => void {
  let stream: StreamingFetchHandle | null = null;
  let showing: ReturnType<typeof setTimeout> | undefined;
  let again: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  let seen = 0; // how much of the output is on the page

  function connect() {
    const reader = createTurnReader();
    let length = 0;
    const show = () => {
      showing = undefined;
      // Read again from the beginning, it says less for a moment than the page does.
      if (length < seen) return;
      seen = length;
      onTurn(reader.read());
    };
    stream = startStreamingFetch({
      url: `/api/agent/messages/stream?thread=${encodeURIComponent(chat)}`,
      onChunk: (chunk) => {
        reader.push(chunk);
        length += chunk.length;
        showing ??= setTimeout(show, SHOW_MS);
      },
      onDone: (any) => {
        clearTimeout(showing);
        reader.end();
        if (any) show();
        if (!stopped) onEnd();
      },
      onError: () => {
        clearTimeout(showing);
        showing = undefined;
        again = setTimeout(() => void ask(), AGAIN_MS);
      },
    });
  }

  async function ask() {
    const running = await stillRunning();
    if (stopped) return;
    if (running) connect();
    else if (running === false) onEnd();
    else again = setTimeout(() => void ask(), AGAIN_MS);
  }

  connect();
  return () => {
    stopped = true;
    stream?.abort();
    clearTimeout(showing);
    clearTimeout(again);
  };
}
