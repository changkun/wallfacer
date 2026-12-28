// What was recorded goes to the server every few seconds. While it does not answer, the
// sound stays here and is sent when it does.
import { ApiError } from '../api/client';
import { RATE } from './resample';
import { beginRecording, endRecording, sendSound, type Note, type NoteAt, type Side } from './server';

const EVERY = 5 * RATE;
/** The most that one request has, below the limit of the server. */
const MOST = 30 * RATE;
/** How long nothing is tried after a request that failed. */
const PAUSE_MS = 3000;
/** With this much here the server has waited so long that it ended the recording by itself. */
const LEFT_ALONE = 90 * RATE;

/** The samples of one side that are not on the server yet. */
class Outbox {
  private parts: Int16Array[] = [];
  waiting = 0;
  /** Which sample of all that was recorded the first one is. */
  at = 0;

  add(samples: Int16Array) {
    this.parts.push(samples);
    this.waiting += samples.length;
  }

  first(): Int16Array<ArrayBuffer> {
    const all = new Int16Array(Math.min(this.waiting, MOST));
    let at = 0;
    for (const part of this.parts) {
      if (at === all.length) break;
      all.set(part.subarray(0, all.length - at), at);
      at += Math.min(part.length, all.length - at);
    }
    return all;
  }

  sent(n: number) {
    this.waiting -= n;
    this.at += n;
    while (n > 0) {
      const part = this.parts[0];
      if (part.length > n) this.parts[0] = part.subarray(n);
      else this.parts.shift();
      n -= part.length;
    }
  }
}

/** The server did not take it now, and may later. */
const mayPass = (e: unknown) => (e instanceof ApiError ? e.code === 'unreachable' || (e.status >= 500 && e.status !== 507) : e instanceof DOMException); // the last is a time limit
export const isOver = (e: unknown) => e instanceof ApiError && e.code === 'note_not_recorded';

export class Sending {
  private boxes = new Map<Side, Outbox>();
  private recording = '';
  /** Where in all that was recorded the recording of the server begins. */
  private from = 0;
  private busy: Promise<void> | null = null;
  private notBefore = 0;
  /** The server has ended the recording, and nobody has asked it to. */
  private alone = false;

  constructor(private readonly note: NoteAt, private readonly call: boolean, private readonly reached: (is: boolean) => void) {
    this.boxes.set('me', new Outbox());
    if (call) this.boxes.set('others', new Outbox());
  }

  async begin() {
    const { recording } = await beginRecording(this.note, this.call);
    this.recording = recording;
    this.from = Math.min(...[...this.boxes.values()].map((box) => box.at));
    this.alone = false;
  }

  add(side: Side, samples: Int16Array) { this.boxes.get(side)?.add(samples); }

  /** Sends what there is, once that is worth a request. Throws when the server takes no more. */
  send(atLeast = EVERY): Promise<void> {
    if (!this.recording || Date.now() < this.notBefore) return this.busy ?? Promise.resolve();
    this.busy ??= this.empty(atLeast).finally(() => { this.busy = null; });
    return this.busy;
  }

  /**
   * Sends all that is left, however long the server is away, and ends the recording. When
   * the server takes no more, it ends with what is there, and this throws. The answer is
   * the note, unless it had ended already.
   */
  async finish(): Promise<Note | null> {
    let note: Note | null = null;
    try {
      await this.busy;
      while (this.left()) {
        await this.rest();
        await this.send(1);
      }
    } finally {
      note = await this.end();
    }
    return note;
  }

  private async end(): Promise<Note | null> {
    for (;;) {
      try {
        return await endRecording(this.note, this.recording);
      } catch (e) {
        if (isOver(e)) return null;
        if (!mayPass(e)) throw e;
        this.failed();
        await this.rest();
      }
    }
  }

  private left = () => Math.max(...[...this.boxes.values()].map((box) => box.waiting));
  private rest = () => new Promise((r) => { setTimeout(r, Math.max(0, this.notBefore - Date.now())); });
  private failed() {
    this.notBefore = Date.now() + PAUSE_MS;
    this.reached(false);
  }

  private async empty(atLeast: number) {
    try {
      // What came meanwhile is a recording of its own, which the note puts behind the first.
      if (this.alone) await this.begin();
      for (const [side, box] of this.boxes) {
        while (box.waiting >= atLeast) {
          const part = box.first();
          await sendSound(this.note, this.recording, side, box.at - this.from, part);
          box.sent(part.length);
          this.reached(true);
        }
      }
    } catch (e) {
      if (mayPass(e)) this.failed();
      else if (isOver(e) && this.left() >= LEFT_ALONE) this.alone = true;
      else throw e;
    }
  }
}
