<script setup lang="ts">
// How far what was recorded is on its way into the transcript, or why it is not there.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { t, tn } from '../i18n';
import { percent, sentences } from '../lib/format';
import { SPEECH_PROBLEM } from '../lib/labels';
import { SETTINGS_RECORDING } from '../lib/links';
import { useRecorder } from '../recording/recorder';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import NoteLine from './NoteLine.vue';
import { stopRecording, writeDown, type Note } from './server';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const recorder = useRecorder();
const config = useConfigStore();

const sound = computed(() => props.note.sound);
const elsewhere = computed(() => sound.value?.state === 'recording' && recorder.note?.id !== props.note.id);
/** It is not written down, or not all of it, and nobody is at it. */
const rests = computed(() => sound.value?.state === 'failed' || (sound.value?.state === 'kept' && !!(sound.value.problem || sound.value.missing)));
const why = computed(() => {
  const { problem, missing } = sound.value!;
  if (problem === 'nobody') return config.server?.speech ? t('The recording is not transcribed yet.') : t('Transcription is not set up. The recording is kept.');
  if (problem === 'silent') return t('No speech in the recording. Check the microphone.');
  if (missing) return sentences(tn(missing, '{0} part of the recording could not be transcribed.', '{0} parts of the recording could not be transcribed.'), problem ? SPEECH_PROBLEM[problem] : '', t('The audio is kept.'));
  return sentences(t('The recording was not transcribed.'), SPEECH_PROBLEM[problem ?? 'failed'], t('The audio is kept.'));
});
/** What the person has to change in the settings first. Once transcription is set up, what is kept is transcribed by itself. */
const inSettings = computed(() => ['nobody', 'no_program', 'no_model', 'no_address', 'refused', 'not_there', 'unfit'].includes(sound.value?.problem ?? ''));

const writing = useAction(async () => emit('change', await writeDown(props.note.id)), { failed: t('The recording was not transcribed.') });
const stopping = useAction(async () => emit('change', await stopRecording(props.note.id)), { failed: t('The recording was not stopped.') });
</script>

<template>
  <NoteLine v-if="elsewhere">
    <p>This note is being recorded in another window.</p>
    <button type="button" class="btn sm" :disabled="stopping.busy()" @click="stopping.run()">Stop</button>
  </NoteLine>
  <NoteLine v-else-if="sound?.state === 'waiting' || sound?.state === 'listening'">
    <p role="status"><AppIcon name="spinner" :size="14" /> Transcribing{{ sound.done ? t(': {0}', percent(sound.done)) : '' }}. You can keep typing.</p>
  </NoteLine>
  <NoteLine v-else-if="rests">
    <p :role="sound!.problem === 'nobody' ? undefined : 'alert'">{{ why }}</p>
    <RouterLink v-if="sound!.problem === 'nobody' && !config.server?.speech" class="btn sm" :to="SETTINGS_RECORDING">Set up</RouterLink>
    <RouterLink v-else-if="inSettings" class="btn quiet" :to="SETTINGS_RECORDING">Settings</RouterLink>
    <button v-if="config.server?.speech" type="button" class="btn sm" :disabled="writing.busy()" @click="writing.run()">{{ sound!.problem === 'nobody' ? t('Transcribe') : t('Retry') }}</button>
  </NoteLine>
</template>
