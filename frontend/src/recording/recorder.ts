// The recording that goes on in this tab. It belongs to the console and not to the page
// of its note, so it goes on when the person goes to another page or workspace.
import { defineStore } from 'pinia';
import { computed, reactive, ref, shallowRef } from 'vue';
import { here } from '../stores/openWorkspace';
import { reason } from '../ui/action';
import { useToastStore } from '../ui/toast';
import { RATE } from './resample';
import { isOver, Sending } from './sending';
import type { Note } from './server';
import { listen, type Listening, type Taken } from './sound';

export interface RecordedNote {
  id: string;
  title: string;
  workspace: string;
  /** The same, for the requests about the note. */
  within: string;
}

/** A microphone of a quiet room has more than this, of 32,768. One that is muted has not. */
const SOMETHING = 16;
/** After so many seconds without any sound the person is told. */
const SILENT_AFTER = { me: 30, others: 60 };

const WARNING = {
  away: 'Wallfacer does not answer. The recording goes on in this window, and is sent as soon as Wallfacer is back.',
  noMicrophone: 'The microphone is gone, so only the call is recorded.',
  muted: 'The microphone is muted.',
  silent: 'The microphone hears nothing. Check that it is the right one, and not muted.',
  notShared: 'The call is not shared any more, so only the microphone is recorded.',
  silentCall: 'Nothing has been heard from the call yet. Check that its tab or screen is the one that you share, with its sound.',
} as const;

const loudest = (samples: Int16Array) => samples.reduce((most, s) => Math.max(most, Math.abs(s)), 0);

export const useRecorder = defineStore('recorder', () => {
  const toasts = useToastStore();
  const note = shallowRef<RecordedNote | null>(null);
  /** The note of the last recording, as it was when that had ended. */
  const ended = shallowRef<{ within: string; note: Note } | null>(null);
  const state = ref<'idle' | 'starting' | 'recording' | 'ending'>('idle');
  const samples = ref(0);
  const seconds = computed(() => Math.floor(samples.value / RATE));
  const is = reactive({ away: false, muted: false, noMicrophone: false, notShared: false, heardMe: 0, heardOthers: 0, call: false });
  let listening: Listening | null = null;
  let sending: Sending | null = null;

  const warning = computed(() => {
    if (is.away) return WARNING.away;
    if (state.value !== 'recording') return '';
    if (is.noMicrophone) return WARNING.noMicrophone;
    if (is.muted) return WARNING.muted;
    if (seconds.value - is.heardMe >= SILENT_AFTER.me) return WARNING.silent;
    if (is.notShared) return WARNING.notShared;
    return is.call && !is.heardOthers && seconds.value >= SILENT_AFTER.others ? WARNING.silentCall : '';
  });

  const onUnload = (e: BeforeUnloadEvent) => e.preventDefault();

  /** Begins to record a note. The browser asks for the microphone, and with call for the sound to share. */
  async function start(of: RecordedNote, call: boolean) {
    if (state.value !== 'idle') throw new Error('This window records already. Stop that first.');
    state.value = 'starting';
    Object.assign(is, { away: false, muted: false, noMicrophone: false, notShared: false, heardMe: 0, heardOthers: 0, call });
    samples.value = 0;
    try {
      const mine = new Sending({ note: of.id, within: of.within }, call, (reached) => { is.away = !reached; });
      sending = mine;
      listening = await listen(call, { samples: take, ended: lost, muted: (now) => { is.muted = now; } });
      await mine.begin();
    } catch (e) {
      await listening?.stop();
      over();
      throw e;
    }
    note.value = of;
    state.value = 'recording';
    window.addEventListener('beforeunload', onUnload);
  }

  function take({ me, others }: Taken) {
    samples.value += me.length;
    if (loudest(me) >= SOMETHING) is.heardMe = seconds.value;
    if (others && loudest(others) >= SOMETHING) is.heardOthers = Math.max(1, seconds.value);
    sending!.add('me', me);
    if (others) sending!.add('others', others);
    if (state.value !== 'recording') return;
    if (is.noMicrophone && (!is.call || is.notShared)) void end('The microphone is gone. What was recorded until then is kept.');
    else sending!.send().catch((e) => end(whyOf(e)));
  }

  function lost(side: keyof Taken) {
    if (side === 'me') is.noMicrophone = true;
    else is.notShared = true;
  }

  const whyOf = (e: unknown) => (isOver(e) ? 'It was stopped in another window, or this computer was asleep.' : reason(e));

  /** Ends the recording. why is said when it was not the person who ended it. */
  async function end(why = '') {
    if (state.value !== 'recording') return;
    state.value = 'ending';
    const { title, within } = note.value!;
    try {
      await listening!.stop();
      const now = await sending!.finish();
      ended.value = now && { within, note: now };
    } catch (e) {
      why ||= whyOf(e);
    }
    over();
    if (why) toasts.push(`The recording of “${title}” has ended. ${why}`, { kind: 'error', timeout: 0 });
  }

  /** Tells what a note of the open workspace is called now. Many get their title while they are recorded. */
  function renamed(now: Note) {
    if (note.value?.id === now.id && note.value.within === here()) note.value = { ...note.value, title: now.name };
  }

  function over() {
    window.removeEventListener('beforeunload', onUnload);
    listening = sending = note.value = null;
    is.away = false;
    state.value = 'idle';
  }

  return { note, ended, state, seconds, warning, start, renamed, stop: () => end() };
});
