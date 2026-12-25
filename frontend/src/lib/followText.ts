// Plain text that the server sends as an agent writes it.
import { refusal } from '../api/client';
import { follow } from './live';

interface TextFollower {
  onText: (text: string) => void;
  /** All of it has come; any says whether there was something. */
  onEnd: (any: boolean) => void;
  /** The server has refused, with its sentence. */
  onRefused: (why: Error) => void;
  /** The connection is lost. The text begins anew when it is asked for again. */
  onLost: () => void;
}

/** Follows the text at path until the function it returns is called. */
export function followText(path: string, { onText, onEnd, onRefused, onLost }: TextFollower): () => void {
  let refused = 0;
  let why = '';
  let any = false;
  return follow(path, {
    onStart: (status) => { if (status >= 400) refused = status; },
    onText(text) {
      if (refused) { why += text; return; }
      any = true;
      onText(text);
    },
    onEnd: () => (refused ? onRefused(refusal(refused, why)) : onEnd(any)),
    onLost,
  });
}
