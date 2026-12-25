// The parts of the browser that a recording needs: the microphone, the sound of a call,
// and the thread that has their samples. All other code of the console gets it from here.
import worklet from './capture.worklet.ts?worker&url';

/** Samples of a quarter of a second or less, 16,000 a second, of both sides for the same moment. */
export interface Taken {
  me: Int16Array<ArrayBuffer>;
  others?: Int16Array<ArrayBuffer>;
}

export interface Listener {
  samples: (taken: Taken) => void;
  /** A device was unplugged, or the person does not share the sound of the call any more. */
  ended: (side: keyof Taken) => void;
  /** The system or the browser has muted the microphone, or not any more. */
  muted: (is: boolean) => void;
}

export interface Listening {
  /** Lets go of the devices, after it has given what is left. */
  stop: () => Promise<void>;
}

const WHY = {
  unsupported: 'This browser gives no microphone to this page. It does so only at an address with https, or on the computer that Wallfacer runs on.',
  refused: 'The microphone is not allowed for this page. Allow it in the settings of the browser, and in those of the system.',
  nothing: 'There is no microphone.',
  busy: 'The microphone cannot be used. Another program may have it.',
  not_shared: 'The sound of the call was not shared. Choose the tab or the screen with the call, or record the microphone only.',
  no_sound: 'What you chose was shared without its sound. Choose a tab, or the whole screen, and switch on its sound in the same window.',
  failed: 'The browser could not record.',
} as const;

export class SoundError extends Error {
  constructor(readonly why: keyof typeof WHY, cause?: unknown) {
    super(WHY[why], { cause });
  }
}

const REFUSED: Record<string, keyof typeof WHY> = {
  NotAllowedError: 'refused', SecurityError: 'refused', NotFoundError: 'nothing', OverconstrainedError: 'nothing', NotReadableError: 'busy', AbortError: 'busy',
};

export const canRecord = () => !!navigator.mediaDevices?.getUserMedia && typeof AudioWorkletNode === 'function';

/** Only Chrome and Edge share sound. They also know this property, which the others do not. */
export const canShareSound = () => canRecord() && 'getDisplayMedia' in navigator.mediaDevices
  && 'suppressLocalAudioPlayback' in navigator.mediaDevices.getSupportedConstraints();

/** Asks for the microphone, and with call for the sound of a tab or of the computer. */
export async function listen(call: boolean, on: Listener): Promise<Listening> {
  if (!canRecord()) throw new SoundError('unsupported');
  // The call first: the browser shares only a moment after the person has pressed something.
  const others = call ? await shareSound() : undefined;
  const streams = [others];
  try {
    const me = await microphone();
    streams.push(me);
    return await capture(others ? [me, others] : [me], on);
  } catch (e) {
    streams.forEach(letGo);
    throw e instanceof SoundError ? e : new SoundError('failed', e);
  }
}

const letGo = (stream?: MediaStream) => stream?.getTracks().forEach((t) => t.stop());

async function microphone(): Promise<MediaStream> {
  try {
    // Without echoes, or the loudspeaker would put the others on this side too. Noise is
    // left in, as taking it out costs words.
    return await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: false, autoGainControl: true } });
  } catch (e) {
    throw new SoundError(REFUSED[(e as Error).name] ?? 'failed', e);
  }
}

async function shareSound(): Promise<MediaStream> {
  // The options that TypeScript does not know are hints to the window in which one chooses.
  const options = {
    video: true, audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false },
    systemAudio: 'include', selfBrowserSurface: 'exclude', surfaceSwitching: 'exclude',
  };
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getDisplayMedia(options);
  } catch (e) {
    throw new SoundError((e as Error).name === 'NotAllowedError' ? 'not_shared' : 'failed', e);
  }
  // No browser shares sound without a picture, and nobody needs that here.
  stream.getVideoTracks().forEach((t) => t.stop());
  if (stream.getAudioTracks().length) return stream;
  letGo(stream);
  throw new SoundError('no_sound');
}

async function capture(streams: MediaStream[], on: Listener): Promise<Listening> {
  const context = new AudioContext();
  try {
    await context.audioWorklet.addModule(worklet);
    const node = new AudioWorkletNode(context, 'capture', { numberOfInputs: streams.length });
    streams.forEach((stream, i) => context.createMediaStreamSource(new MediaStream(stream.getAudioTracks())).connect(node, 0, i));
    // It stays silent. But only what leads to the loudspeaker is asked for sound.
    node.connect(context.destination);
    const last = new Promise<void>((done) => {
      node.port.onmessage = ({ data }: MessageEvent<{ taken: [Taken['me'], Taken['others']]; last: boolean }>) => {
        on.samples({ me: data.taken[0], others: data.taken[1] });
        if (data.last) done();
      };
    });
    watch(streams, on);
    // Safari stops the sound during a phone call.
    context.onstatechange = () => { if (context.state !== 'running' && context.state !== 'closed') void context.resume(); };
    await context.resume();
    return {
      async stop() {
        node.port.postMessage('stop');
        await Promise.race([last, new Promise((r) => { setTimeout(r, 500); })]); // a context that rests answers nothing
        node.port.onmessage = null;
        streams.forEach(letGo);
        await context.close();
      },
    };
  } catch (e) {
    await context.close();
    throw e;
  }
}

function watch([me, others]: MediaStream[], on: Listener) {
  const microphone = me.getAudioTracks()[0];
  microphone.addEventListener('mute', () => on.muted(true));
  microphone.addEventListener('unmute', () => on.muted(false));
  microphone.addEventListener('ended', () => on.ended('me'));
  others?.getAudioTracks()[0].addEventListener('ended', () => on.ended('others'));
}
