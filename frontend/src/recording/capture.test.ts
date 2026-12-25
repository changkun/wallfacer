import { beforeEach, describe, expect, it, vi } from 'vitest';
import { RATE, Resampler } from './resample';

/** A tone of so many seconds, a tenth as loud as it can be. */
const tone = (hz: number, rate: number, seconds: number) => Float32Array.from({ length: rate * seconds }, (_, i) => 0.1 * Math.sin((2 * Math.PI * hz * i) / rate));

/** How loud one tone is in samples, from 0 to 1. */
function loudness(samples: Int16Array, hz: number): number {
  let [re, im] = [0, 0];
  samples.forEach((s, i) => {
    re += s * Math.cos((2 * Math.PI * hz * i) / RATE);
    im += s * Math.sin((2 * Math.PI * hz * i) / RATE);
  });
  return (2 * Math.hypot(re, im)) / samples.length / 32767;
}

/** Sends a sound through in the small parts in which a browser has it. */
function resampled(sound: Float32Array, rate: number, part = 128): Int16Array {
  const resampler = new Resampler(rate);
  const out: number[] = [];
  for (let i = 0; i < sound.length; i += part) out.push(...resampler.push(sound.subarray(i, i + part)));
  return Int16Array.from(out);
}

describe.each([16_000, 44_100, 48_000, 96_000, 8000])('sound of a device with %i samples a second', (rate) => {
  it('has 16,000 a second afterwards, and is as loud and as high as before', () => {
    const got = resampled(tone(440, rate, 1), rate);
    expect(got.length).toBeGreaterThan(RATE - 40);
    expect(got.length).toBeLessThanOrEqual(RATE);
    expect(loudness(got, 440)).toBeCloseTo(0.1, 2);
  });

  it('is the same in whatever parts it comes', () => {
    const sound = tone(440, rate, 0.1);
    const [small, large] = [resampled(sound, rate, 128), resampled(sound, rate, 1000)];
    expect(small.length).toBeGreaterThan(1500);
    expect(small).toEqual(large);
  });
});

it('loses tones that are too high, and does not hear them as other ones', () => {
  const got = resampled(tone(10_000, 48_000, 1), 48_000);
  expect(loudness(got, 6000)).toBeLessThan(0.001);
});

describe('the thread that has the sound', () => {
  let Capture: new () => { process: (inputs: Float32Array[][]) => boolean; port: { onmessage?: (e: unknown) => void } };
  let given: { taken: Int16Array[]; last: boolean }[];
  beforeEach(async () => {
    given = [];
    vi.stubGlobal('sampleRate', 48_000);
    vi.stubGlobal('AudioWorkletProcessor', class { port = { postMessage: (m: (typeof given)[number]) => given.push(m) }; });
    vi.stubGlobal('registerProcessor', (_: string, processor: typeof Capture) => { Capture = processor; });
    vi.resetModules();
    await import('./capture.worklet');
  });

  it('gives both sides for the same moment, also when one gives nothing', () => {
    const capture = new Capture();
    const loud = new Float32Array(128).fill(0.5);
    for (let i = 0; i < 48_000 / 128; i++) expect(capture.process([[loud, loud], []])).toBe(true);
    expect(given.length).toBe(3); // the end of the fourth quarter of a second is not in yet
    for (const { taken: [me, others], last } of given) {
      expect(me.length).toBeGreaterThanOrEqual(RATE / 4);
      expect(others.length).toBe(me.length);
      expect(Math.max(...others)).toBe(0);
      expect(last).toBe(false);
    }
    expect(Math.abs(given[1].taken[0][100] - 16_384)).toBeLessThan(200);
  });

  it('gives what is left when it ends', () => {
    const capture = new Capture();
    capture.process([[new Float32Array(128)]]);
    capture.port.onmessage!({});
    expect(capture.process([[new Float32Array(128)]])).toBe(false);
    expect(given.map(({ taken, last }) => [taken.length, last])).toEqual([[1, true]]);
    expect(given[0].taken[0].length).toBeGreaterThan(50);
  });
});
