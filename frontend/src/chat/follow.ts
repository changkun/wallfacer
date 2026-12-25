// Follows an answer while the agent writes it. The server sends the output of
// the turn from its beginning each time, so that a page that comes later, or
// has lost the connection, sees all of it.
import { followText } from '../lib/followText';
import { createTurnReader, type Turn } from './turn';
import { inWorkspace } from '../stores/openWorkspace';

interface Followed {
  /** What there is of the answer; at most every SHOW_MS. */
  onTurn: (turn: Turn) => void;
  /** The agent is no longer at work. */
  onEnd: () => void;
}

const SHOW_MS = 120;
const AGAIN_MS = 1500;

/** Returns a function that stops following; the agent goes on. */
export function followTurn(chat: string, { onTurn, onEnd }: Followed): () => void {
  let unfollow = () => {};
  let showing: ReturnType<typeof setTimeout> | undefined;
  let again: ReturnType<typeof setTimeout> | undefined;
  let seen = 0; // how much of the output is on the page

  function begin() {
    const reader = createTurnReader();
    let length = 0;
    const show = () => {
      showing = undefined;
      // Read again from the beginning, it says less for a moment than the page does.
      if (length < seen) return;
      seen = length;
      onTurn(reader.read());
    };
    const hold = () => {
      clearTimeout(showing);
      showing = undefined;
    };
    unfollow = followText(inWorkspace(`/agent/messages/stream?thread=${encodeURIComponent(chat)}`), {
      onText: (text) => {
        reader.push(text);
        length += text.length;
        showing ??= setTimeout(show, SHOW_MS);
      },
      // There is nothing when the agent had ended before it was asked.
      onEnd: (any) => {
        hold();
        reader.end();
        if (any) show();
        onEnd();
      },
      onLost: () => {
        hold();
        begin();
      },
      onRefused: () => { again = setTimeout(begin, AGAIN_MS); },
    });
  }

  begin();
  return () => {
    unfollow();
    clearTimeout(showing);
    clearTimeout(again);
  };
}
