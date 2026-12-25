// Sound at the rate of a device, as the server and the speech models want it: 16,000
// samples a second of 16 bits. A browser could do this, but Firefox takes no microphone
// at a rate that is not its own.

export const RATE = 16_000;

/** How much around a sample counts for it, in zeros of the filter on either side. */
const ZEROS = 8;
/** What is above this part of the highest tone that the new rate can hold is taken out. It would come back as another tone. */
const PASS = 0.9;

export class Resampler {
  /** Of what came in, that which still counts. */
  private kept = new Float32Array(0);
  /** How much came in before it. */
  private before = 0;
  private given = 0;
  private readonly reach: number;
  private readonly cut: number;

  constructor(private readonly from: number) {
    this.cut = PASS * Math.min(1, RATE / from);
    this.reach = Math.ceil(ZEROS / this.cut);
  }

  /** Takes what comes next, and gives all samples that it is enough for. */
  push(input: Float32Array): Int16Array {
    const all = new Float32Array(this.kept.length + input.length);
    all.set(this.kept);
    all.set(input, this.kept.length);
    const out: number[] = [];
    for (;;) {
      const at = (this.given * this.from) / RATE - this.before;
      if (at + this.reach >= all.length) break;
      out.push(this.sampleAt(all, at));
      this.given++;
    }
    const first = Math.max(0, Math.floor((this.given * this.from) / RATE - this.before) - this.reach);
    this.kept = all.slice(first);
    this.before += first;
    return Int16Array.from(out);
  }

  private sampleAt(all: Float32Array, at: number): number {
    let sum = 0;
    const to = Math.floor(at) + this.reach;
    for (let i = Math.max(0, Math.ceil(at) - this.reach); i <= to; i++) {
      const x = i - at;
      const wave = x === 0 ? 1 : Math.sin(Math.PI * this.cut * x) / (Math.PI * this.cut * x);
      sum += all[i] * this.cut * wave * (0.5 + 0.5 * Math.cos((Math.PI * x) / (this.reach + 1)));
    }
    return Math.round(Math.max(-1, Math.min(1, sum)) * 32767);
  }
}
