<script setup lang="ts">
// One note, as the server has it now.
import { watch } from 'vue';
import { RouterLink } from 'vue-router';
import { NOTES } from '../lib/links';
import { useRecorder } from '../recording/recorder';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { titleOf } from './facts';
import { useKeptUp } from './keptUp';
import OpenNote from './OpenNote.vue';
import { addressOf, readNote, type Note } from './server';

const props = defineProps<{ id: string }>();
const note = useResource((signal) => readNote(props.id, signal));
useKeptUp(note.reload, () => [note.data.value?.write_up, note.data.value?.brief].some((written) => written?.state === 'writing' || written?.state === 'planned')
  || ['waiting', 'listening'].includes(note.data.value?.sound?.state ?? ''));
const recorder = useRecorder();
watch(() => recorder.state, (is) => {
  const { ended } = recorder;
  if (is === 'idle' && ended?.address === addressOf(props.id)) put(ended.note);
  else void note.reload();
});
watch([() => recorder.note?.address, () => note.data.value?.title], () => {
  if (note.data.value) recorder.renamed(addressOf(note.data.value.id), titleOf(note.data.value));
});
/** Shows the note as an action left it. What was asked for before that is dropped. */
function put(now: Note) {
  note.data.value = now;
  void note.reload();
}
</script>

<template>
  <main class="note-page">
    <RouterLink class="note-page__back" :to="NOTES"><AppIcon name="back" :size="13" /> All notes</RouterLink>
    <LoadState v-slot="{ value }" :of="note" failed="The note could not be loaded."><OpenNote :note="value" @change="put" /></LoadState>
  </main>
</template>

<style scoped>
.note-page {
  box-sizing: border-box;
  width: 100%;
  max-width: 1140px;
  margin: 0 auto;
  padding: 16px 28px 40px;
}
.note-page__back {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-bottom: 10px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-decoration: none;
}
.note-page__back:hover {
  color: var(--ink);
}
@media (max-width: 720px) {
  .note-page {
    padding: 12px 14px 32px;
  }
}
</style>
