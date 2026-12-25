// Runs in the thread of the browser that has the sound: gives the page what comes from
// each side, a quarter of a second at a time and both for the same moment.
import { RATE, Resampler } from './resample';

// The library of TypeScript does not know this thread.
declare const sampleRate: number;
declare function registerProcessor(name: string, processor: new () => AudioWorkletProcessor): void;
declare class AudioWorkletProcessor { readonly port: MessagePort }

const BLOCK = RATE / 4;
/** The browser calls with this many samples of each side. */
const FRAMES = 128;

class Side {
  private resampler = new Resampler(sampleRate);
  private parts: Int16Array[] = [];
  length = 0;

  push(channels: Float32Array[]) {
    const mono = new Float32Array(channels[0]?.length ?? FRAMES); // silence while the device gives nothing
    for (const channel of channels) channel.forEach((v, i) => { mono[i] += v / channels.length; });
    const part = this.resampler.push(mono);
    this.parts.push(part);
    this.length += part.length;
  }

  take(): Int16Array {
    const all = new Int16Array(this.length);
    let at = 0;
    for (const part of this.parts) { all.set(part, at); at += part.length; }
    this.parts = [];
    this.length = 0;
    return all;
  }
}

class Capture extends AudioWorkletProcessor {
  private sides: Side[] = [];
  private over = false;

  constructor() {
    super();
    this.port.onmessage = () => { this.over = true; };
  }

  process(inputs: Float32Array[][]): boolean {
    inputs.forEach((channels, i) => { (this.sides[i] ??= new Side()).push(channels); });
    if (this.over || this.sides[0].length >= BLOCK) {
      const taken = this.sides.map((side) => side.take());
      this.port.postMessage({ taken, last: this.over }, taken.map((t) => t.buffer));
    }
    return !this.over;
  }
}

registerProcessor('capture', Capture);
