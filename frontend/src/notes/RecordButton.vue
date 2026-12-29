<script setup lang="ts">
// Begins to record a note, after the person was asked for what that needs. Without a note
// it makes one, which goes again when the recording does not begin.
import { computed, ref } from 'vue';
import { useRecorder } from '../recording/recorder';
import { canRecord, canShareSound } from '../recording/sound';
import { here, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import RecordDialog from './RecordDialog.vue';
import { deleteNote, type Note } from './server';

const LOOKS = { main: 'btn', quiet: 'btn quiet', field: 'btn sm', round: 'icon-btn solid record-round' } as const;
const props = withDefaults(defineProps<{
  note?: Note;
  /** Makes the note when there is none. */
  make?: () => Promise<Note>;
  /** The one thing to do here or one of several, or in a field: the one thing there, and on a phone the round button. */
  look?: keyof typeof LOOKS;
}>(), { note: undefined, make: undefined, look: 'quiet' });
const emit = defineEmits<{ begun: [Note] }>();
const recorder = useRecorder();
const workspace = useOpenWorkspaceStore();

/** Everybody has agreed when there is a recording already. */
const agreed = computed(() => !!props.note?.sound?.seconds);
const asking = ref(false);
const beginning = useAction(async (call: boolean) => {
  const note = props.note ?? await props.make!();
  try {
    await recorder.start({ id: note.id, title: note.name, workspace: workspace.id, within: here() }, call);
  } catch (e) {
    // Why nothing is recorded matters more than a note that is left over, which can be deleted by hand.
    if (!props.note) await deleteNote(note.id).catch(() => {});
    throw e;
  }
  asking.value = false;
  emit('begun', note);
}, { failed: 'The recording did not start.', inline: true });

async function press() {
  // Without anything to choose or to agree to, the press is enough.
  if (!agreed.value || canShareSound() || !(await beginning.run(false))) asking.value = true;
}
function close() {
  asking.value = false;
  beginning.clearError();
}
</script>

<template>
  <button
    v-if="canRecord() && !note?.broken && note?.sound?.state !== 'recording'" type="button" :class="LOOKS[look]"
    aria-label="Record" :disabled="recorder.state !== 'idle'"
    :title="recorder.note ? 'Another note is being recorded.' : undefined" @click="press"
  ><AppIcon name="record" :size="look === 'round' ? 20 : 14" /><span v-if="look !== 'round'" class="topbar__word">Record</span></button>
  <RecordDialog v-if="asking" :agreed="agreed" :busy="beginning.busy()" :error="beginning.error.value" @close="close" @record="beginning.run" />
</template>

<style scoped>
/* As the button that sends, which takes its place. */
.record-round {
  border-radius: 50%;
}
</style>
