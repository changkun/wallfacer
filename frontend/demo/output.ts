// What agents write while they work, which a page can follow from its beginning.
import type { AgentEvent } from '../src/api/types.gen';
import type { Sink } from './transport';

/** What stands in front of each turn of a task. */
const TURN = /^\{"kind":"turn","turn":(\d+)\}$/;

export class Output {
  private readonly sinks = new Map<Sink, number>();

  constructor(private text = '', private live = false) {}

  begin() { this.live = true; }

  /** The next turn of a task, which has a line of its own. */
  turn(number: number) {
    this.begin();
    this.write(`${this.text && !this.text.endsWith('\n') ? '\n' : ''}${JSON.stringify({ kind: 'turn', turn: number })}\n`);
  }

  say(event: AgentEvent) { this.write(`${JSON.stringify({ ...event, at: Date.now() })}\n`); }

  end() {
    this.live = false;
    for (const sink of this.sinks.keys()) sink.end();
    this.sinks.clear();
  }

  /** Begins with nothing, as the answer to the next message does. */
  clear() { this.text = ''; }

  read = () => this.text;

  /** Sends what there is of the turns after this one, and then what comes. */
  follow(sink: Sink, after = 0): () => void {
    sink.begin(200);
    const there = this.since(after);
    if (there) sink.text(there);
    if (!this.live) { sink.end(); return () => {}; }
    this.sinks.set(sink, after);
    return () => { this.sinks.delete(sink); };
  }

  private since(after: number): string {
    if (!after) return this.text;
    const lines = this.text.split('\n');
    const from = lines.findIndex((line) => Number(TURN.exec(line)?.[1] ?? 0) > after);
    return from < 0 ? '' : lines.slice(from).join('\n');
  }

  private write(text: string) {
    this.text += text;
    for (const sink of this.sinks.keys()) sink.text(text);
  }
}
