// Stands in for the sound of a browser: devices that a person allows or refuses, and
// samples that come when the test says so. No test uses a real microphone.
import { vi } from 'vitest';
import { settle } from './page';

const RATE = 16_000;

class Track extends EventTarget {
  stopped = false;
  constructor(public kind: 'audio' | 'video') { super(); }
  stop() { this.stopped = true; }
}
class Stream {
  constructor(public tracks: Track[]) {}
  getTracks = () => this.tracks;
  getAudioTracks = () => this.tracks.filter((t) => t.kind === 'audio');
  getVideoTracks = () => this.tracks.filter((t) => t.kind === 'video');
}

export interface Devices {
  /** The name of the error with which the browser refuses the microphone, or the sharing. */
  refuses?: string;
  refusesCall?: string;
  /** Whether it is a browser that shares sound, and the person shares some. */
  shares?: boolean;
  sharesSound?: boolean;
}

export function aBrowserWithSound(devices: Devices = {}) {
  const asked: string[] = [];
  const streams: Stream[] = [];
  let port: { onmessage?: ((e: unknown) => void) | null } | undefined;
  let sides = 0;
  let contexts = 0;

  const open = (what: string, refusal: string | undefined, tracks: Track[]) => {
    asked.push(what);
    if (refusal) throw new DOMException('', refusal);
    const stream = new Stream(tracks);
    streams.push(stream);
    return stream;
  };
  const mediaDevices = {
    getUserMedia: async (wants: { audio: Record<string, unknown> }) => open(`microphone${wants.audio.echoCancellation ? ' without echoes' : ''}`, devices.refuses, [new Track('audio')]),
    getSupportedConstraints: () => (devices.shares ? { suppressLocalAudioPlayback: true } : {}),
    ...(devices.shares && { getDisplayMedia: async () => open('call', devices.refusesCall, [new Track('video'), ...(devices.sharesSound === false ? [] : [new Track('audio')])]) }),
  };
  Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: mediaDevices });
  vi.stubGlobal('MediaStream', Stream);
  vi.stubGlobal('AudioContext', class {
    state = 'running';
    destination = {};
    audioWorklet = { addModule: async () => {} };
    constructor() { contexts++; }
    createMediaStreamSource = () => ({ connect: (node: unknown) => node });
    async resume() {}
    async close() { contexts--; }
  });
  vi.stubGlobal('AudioWorkletNode', class {
    port = { postMessage: () => give(0, {}, true) } as { onmessage?: ((e: unknown) => void) | null; postMessage: () => void };
    constructor(_context: unknown, _name: string, { numberOfInputs }: { numberOfInputs: number }) {
      sides = numberOfInputs;
      port = this.port;
    }
    connect() {}
  });

  function give(samples: number, loud: { me?: number; others?: number }, last = false) {
    const side = (v = 0) => new Int16Array(samples).fill(v);
    port?.onmessage?.({ data: { taken: sides === 2 ? [side(loud.me), side(loud.others)] : [side(loud.me)], last } });
  }
  const track = (i: number) => streams[i].getAudioTracks()[0];
  return {
    asked,
    /** That many seconds pass. The numbers are how loud each side is. */
    async hears(seconds: number, loud: { me?: number; others?: number } = { me: 1000, others: 1000 }) {
      for (let i = 0; i < seconds; i++) {
        give(RATE, loud);
        await new Promise((r) => { setImmediate(r); }); // the page does its work between two parts
      }
      await settle();
    },
    async unplugs(side: 'me' | 'others') {
      track(side === 'others' ? 0 : streams.length - 1).dispatchEvent(new Event('ended'));
      await settle();
    },
    async mutes(on: boolean) {
      track(streams.length - 1).dispatchEvent(new Event(on ? 'mute' : 'unmute'));
      await settle();
    },
    /** What the browser still holds: devices, and contexts for sound. */
    held: () => ({ tracks: streams.flatMap((s) => s.tracks).filter((t) => !t.stopped).map((t) => t.kind), contexts }),
  };
}

/** A browser that gives a page no microphone, as at an address without https. */
export const aBrowserWithoutSound = () => Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: undefined });
