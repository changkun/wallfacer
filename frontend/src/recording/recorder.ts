// The recording that goes on in this tab. It belongs to the console and not to the page
// of its note, so it goes on when the person goes to another page or workspace.
import { defineStore } from 'pinia';
import { computed, reactive, ref, shallowRef } from 'vue';
import { t } from '../i18n';
import { sentences } from '../lib/format';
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
  away: t('Wallfacer is not responding. Keep this window open: the recording is uploaded when the connection is back.'),
  noMicrophone: t('The microphone was disconnected. Only the call is recorded.'),
  muted: t('The microphone is muted.'),
  silent: t('No sound from the microphone. Check that the right one is selected.'),
  notShared: t('The call is no longer shared. Only the microphone is recorded.'),
  silentCall: t('No sound from the call. Check that the right tab or screen is shared, with audio.'),
};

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
    if (state.value !== 'idle') throw new Error(t('A recording is already running. Stop it first.'));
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
    if (is.noMicrophone && (!is.call || is.notShared)) void end(t('The microphone was disconnected. The recording so far is saved.'));
    else sending!.send().catch((e) => end(whyOf(e)));
  }

  function lost(side: keyof Taken) {
    if (side === 'me') is.noMicrophone = true;
    else is.notShared = true;
  }

  const whyOf = (e: unknown) => (isOver(e) ? t('It was stopped in another window, or the computer went to sleep.') : reason(e));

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
    if (why) toasts.push(sentences(t('The recording of “{0}” has ended.', title), why), { kind: 'error', timeout: 0 });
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
