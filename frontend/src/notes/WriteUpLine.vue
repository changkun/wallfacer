<script setup lang="ts">
// Whether an agent has written the note up: the button for it, that it is under way,
// or why it failed.
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { PROBLEM } from './facts';
import { writeUp, type Note } from './server';

const props = defineProps<{ note: Note; /** Whether there is something to write up. */ something: boolean; /** Saves what was typed, so that the agent reads it. */ before: () => Promise<void> }>();
const emit = defineEmits<{ change: [Note] }>();
const starting = useAction(async () => {
  await props.before();
  emit('change', await writeUp(props.note.id));
}, { failed: 'The note is not written up.', inline: true });
</script>

<template>
  <div v-if="note.write_up.state !== 'done'" class="write-up">
    <p v-if="note.write_up.state === 'writing'" role="status"><AppIcon name="spinner" :size="13" /> An agent writes this note up. You can go on typing.</p>
    <template v-else>
      <p v-if="note.write_up.problem" class="write-up__failed" role="alert">The note was not written up. {{ PROBLEM[note.write_up.problem] }}</p>
      <p v-else>An agent can sum this up and propose what to do. What you typed stays below it.</p>
      <button type="button" class="btn sm" :disabled="!something || starting.busy()" @click="starting.run()">{{ note.write_up.problem ? 'Try again' : 'Write up' }}</button>
    </template>
    <p v-if="starting.error.value" class="write-up__failed" role="alert">{{ starting.error.value }}</p>
  </div>
</template>

<style scoped>
.write-up {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-top: 12px;
  padding: 8px 8px 8px 12px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  color: var(--ink-2);
  font-size: var(--fs-base);
}
p {
  flex: 1 1 240px;
  min-width: 0;
  margin: 0;
  line-height: 1.5;
}
.write-up svg {
  vertical-align: -2px;
}
.write-up__failed {
  color: var(--err-ink);
}
</style>
