// What the agent of the demo says to comments that it was given.
import type { CommentThread } from '../src/api/types.gen';

const NOBODY = 'There is no agent behind the demo, so nobody has read your comment. In Wallfacer the agent changes the line, or says here why not.';

/** Answers those that were given and have no answer yet, by the words of the comment. */
export function answer(threads: CommentThread[], replies: Record<string, string> = {}) {
  for (const thread of threads) {
    if (thread.state !== 'given') continue;
    thread.state = 'answered';
    thread.said.push({ id: crypto.randomUUID(), agent: true, text: replies[thread.said.at(-1)?.text ?? ''] ?? NOBODY, at: new Date().toISOString() });
  }
}
