<script setup lang="ts">
// One note, as the server has it now.
import { watch } from 'vue';
import { t } from '../i18n';
import { useRecorder } from '../recording/recorder';
import { here } from '../stores/openWorkspace';
import { NOTES } from '../lib/links';
import { useOneThing } from '../ui/bar';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { useKeptUp } from './keptUp';
import OpenNote from './OpenNote.vue';
import { readNote, type Note } from './server';

const props = defineProps<{ id: string }>();
useOneThing(() => ({ label: t('All notes'), to: NOTES, over: true, afterName: true }));
const note = useResource((signal) => readNote(props.id, signal));
useKeptUp(note.reload, () => [note.data.value?.write_up, note.data.value?.brief].some((written) => written?.state === 'writing' || written?.state === 'planned')
  || ['waiting', 'listening'].includes(note.data.value?.sound?.state ?? ''));
const recorder = useRecorder();
watch(() => recorder.state, (is) => {
  const { ended } = recorder;
  if (is === 'idle' && ended?.note.id === props.id && ended.within === here()) put(ended.note);
  else void note.reload();
});
watch([() => recorder.note?.id, () => note.data.value?.name], () => {
  if (note.data.value) recorder.renamed(note.data.value);
});
/** Shows the note as an action left it. What was asked for before that is dropped. */
function put(now: Note) {
  note.data.value = now;
  void note.reload();
}
</script>

<template>
  <main class="note-page">
    <LoadState v-slot="{ value }" :of="note" failed="The note could not be loaded."><OpenNote :note="value" @change="put" /></LoadState>
  </main>
</template>

<style scoped>
/* At least as high as the window, for the text to have what is left of it. */
.note-page {
  --page-side: 28px;
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  width: 100%;
  max-width: calc(760px + 2 * var(--page-side)); /* a line of text that can be read */
  margin: 0 auto;
  padding: 20px var(--page-side) 28px;
}
@media (max-width: 720px) {
  .note-page {
    --page-side: var(--phone-side);
    padding-top: 12px;
  }
}
</style>
