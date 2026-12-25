<script setup lang="ts">
// Begins to record a note, after the person was asked for what that needs.
import { computed, ref } from 'vue';
import { useRecorder } from '../recording/recorder';
import { canRecord, canShareSound } from '../recording/sound';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { titleOf } from './facts';
import RecordDialog from './RecordDialog.vue';
import { addressOf, type Note } from './server';

const props = defineProps<{ note: Note }>();
const recorder = useRecorder();
const workspace = useOpenWorkspaceStore();

/** Everybody has agreed when there is a recording already. */
const agreed = computed(() => !!props.note.sound?.seconds);
const asking = ref(false);
const beginning = useAction(async (call: boolean) => {
  await recorder.start({ id: props.note.id, title: titleOf(props.note), workspace: workspace.id, address: addressOf(props.note.id) }, call);
  asking.value = false;
}, { failed: 'The recording did not begin.', inline: true });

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
    v-if="canRecord() && !note.broken && note.sound?.state !== 'recording'" type="button" class="btn ghost" :disabled="recorder.state !== 'idle'"
    :title="recorder.note ? 'This window records another note.' : undefined" @click="press"
  ><AppIcon name="microphone" :size="14" /> Record</button>
  <RecordDialog v-if="asking" :agreed="agreed" :busy="beginning.busy()" :error="beginning.error.value" @close="close" @record="beginning.run" />
</template>
