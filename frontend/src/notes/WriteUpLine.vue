<script setup lang="ts">
// How the writing up of a note goes: that it is under way, that it waits for the
// recording, or why it failed.
import AppIcon from '../ui/AppIcon.vue';
import { ANSWER_PROBLEM } from '../lib/labels';
import NoteLine from './NoteLine.vue';
import type { Note } from './server';

defineProps<{ note: Note; busy: boolean; /** Why it could not be started. */ error: string }>();
const emit = defineEmits<{ again: [] }>();
</script>

<template>
  <NoteLine v-if="note.write_up.state === 'writing'">
    <p role="status"><AppIcon name="spinner" :size="13" /> An agent writes this note up. You can go on typing.</p>
  </NoteLine>
  <NoteLine v-else-if="note.write_up.problem">
    <p role="alert">The note was not written up. {{ ANSWER_PROBLEM[note.write_up.problem] }}</p>
    <button type="button" class="btn quiet lead" :disabled="busy" @click="emit('again')">Try again</button>
  </NoteLine>
  <NoteLine v-else-if="note.write_up.state === 'planned'">
    <p>An agent writes this note up as soon as the recording is written down.</p>
  </NoteLine>
  <NoteLine v-if="error"><p role="alert">{{ error }}</p></NoteLine>
</template>
