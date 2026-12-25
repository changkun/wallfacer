// Reads what an agent prints during a chat while it arrives, each line once.

import { frameError } from './agentBubble';
import {
  parseFrameLine,
  accumulateFrame,
  frameModel,
  type ActivityRow,
  type TurnAccumulator,
} from '../harness/claudeOutput';

export interface NdjsonStreamState {
  /** Trailing assistant narration — the answer (narration before a step is
   *  folded into the activity rows instead). */
  text: string;
  /** Trajectory rows (steps + interleaved narration) in arrival order. */
  activity: ActivityRow[];
  /** Most recent error result, or '' if none. */
  errorText: string;
  /** True once any step (and thus any trajectory) exists. */
  hasActivity: boolean;
  /** Session-primary model from the system/init line, or '' until seen. */
  primaryModel: string;
  /** Per-turn model from the latest assistant frame, or '' until seen. */
  model: string;
}

export interface NdjsonStreamParser {
  /** Feed a network chunk; parses only newly completed lines. */
  push(chunk: string): void;
  /** Parse any buffered trailing line (call on stream end). */
  finalize(): void;
  /** Snapshot of the accumulated derived state. */
  state(): NdjsonStreamState;
}

export function createNdjsonStreamParser(): NdjsonStreamParser {
  let lineBuf = ''; // bytes after the last newline, not yet a complete line
  const acc: TurnAccumulator = { rows: [], pending: '' };
  let errorText = '';
  let primaryModel = '';
  let model = '';

  function consumeLine(line: string): void {
    const frame = parseFrameLine(line);
    if (!frame) return;
    accumulateFrame(frame, acc);
    const err = frameError(frame);
    if (err) errorText = err; // last error wins
    const m = frameModel(frame);
    if (m) {
      if (frame.type === 'system' && !primaryModel) primaryModel = m; // first init wins
      if (frame.type === 'assistant') model = m; // last assistant wins
    }
  }

  return {
    push(chunk: string) {
      lineBuf += chunk;
      let nl = lineBuf.indexOf('\n');
      while (nl !== -1) {
        consumeLine(lineBuf.slice(0, nl));
        lineBuf = lineBuf.slice(nl + 1);
        nl = lineBuf.indexOf('\n');
      }
    },
    finalize() {
      if (lineBuf.length > 0) {
        consumeLine(lineBuf);
        lineBuf = '';
      }
    },
    state(): NdjsonStreamState {
      return {
        text: acc.pending.trim(),
        activity: acc.rows,
        errorText,
        hasActivity: acc.rows.length > 0,
        primaryModel,
        model,
      };
    },
  };
}
