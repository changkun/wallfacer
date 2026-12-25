<script setup lang="ts">
// How far what was recorded is on its way into the transcript, or why it is not there.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { percent, plural } from '../lib/format';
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
  if (problem === 'nobody') return config.server?.speech ? 'The recording is not written down yet.' : 'The recording is kept. Nothing is chosen that writes it down.';
  if (problem === 'silent') return 'Nobody was heard in the recording, so there is nothing to write down. Check the microphone.';
  if (missing) return `${plural(missing, 'part')} of the recording could not be written down. ${problem ? SPEECH_PROBLEM[problem] : ''} The sound is kept.`;
  return `The recording is not written down. ${SPEECH_PROBLEM[problem ?? 'failed']} The sound is kept.`;
});
/** What the person has to change in the settings first. */
const inSettings = computed(() => ['nobody', 'no_program', 'no_model', 'refused', 'not_there', 'unfit'].includes(sound.value?.problem ?? ''));

const writing = useAction(async () => emit('change', await writeDown(props.note.id)), { failed: 'The recording is not written down.' });
const stopping = useAction(async () => emit('change', await stopRecording(props.note.id)), { failed: 'The recording was not stopped.' });
</script>

<template>
  <NoteLine v-if="elsewhere">
    <p>This note is being recorded in another window.</p>
    <button type="button" class="btn sm" :disabled="stopping.busy()" @click="stopping.run()">Stop</button>
  </NoteLine>
  <NoteLine v-else-if="sound?.state === 'waiting' || sound?.state === 'listening'">
    <p role="status"><AppIcon name="spinner" :size="13" /> What was said is being written down{{ sound.done ? `: ${percent(sound.done)}` : '' }}. You can go on typing.</p>
  </NoteLine>
  <NoteLine v-else-if="rests">
    <p :role="sound!.problem === 'nobody' ? undefined : 'alert'">{{ why }}</p>
    <RouterLink v-if="inSettings" class="btn quiet" :to="SETTINGS_RECORDING">Settings</RouterLink>
    <button v-if="config.server?.speech" type="button" class="btn sm" :disabled="writing.busy()" @click="writing.run()">{{ sound!.problem === 'nobody' ? 'Write it down' : 'Try again' }}</button>
  </NoteLine>
</template>
