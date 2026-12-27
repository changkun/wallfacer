<script setup lang="ts">
// Whether an agent has written the note up: the button for it, that it is under way,
// why it failed, or that it waits for the recording.
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { ANSWER_PROBLEM } from '../lib/labels';
import NoteLine from './NoteLine.vue';
import { writeUp, type Note } from './server';

const props = defineProps<{ note: Note; /** Whether there is something to write up. */ something: boolean; /** Saves what was typed, so that the agent reads it. */ before: () => Promise<void> }>();
const emit = defineEmits<{ change: [Note] }>();
const starting = useAction(async () => {
  await props.before();
  emit('change', await writeUp(props.note.id));
}, { failed: 'The note is not written up.', inline: true });
</script>

<template>
  <NoteLine v-if="note.write_up.state !== 'done'">
    <p v-if="note.write_up.state === 'writing'" role="status"><AppIcon name="spinner" :size="13" /> An agent writes this note up. You can go on typing.</p>
    <template v-else>
      <p v-if="note.write_up.problem" role="alert">The note was not written up. {{ ANSWER_PROBLEM[note.write_up.problem] }}</p>
      <p v-else-if="note.write_up.state === 'planned'">An agent writes this note up as soon as the recording is written down.</p>
      <p v-else>An agent can sum this up and propose what to do. What you typed stays below it.</p>
      <button type="button" class="btn sm" :disabled="!something || starting.busy()" @click="starting.run()">{{ note.write_up.problem ? 'Try again' : 'Write up' }}</button>
    </template>
    <p v-if="starting.error.value" role="alert">{{ starting.error.value }}</p>
  </NoteLine>
</template>
