<script setup lang="ts">
// Takes the text that another program wrote of a meeting, pasted or from a file, for
// a new note or for one that is there.
import { computed, ref } from 'vue';
import { momentField } from '../lib/days';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import { addTranscript, createNote, type Note } from './server';

const props = defineProps<{ /** The note that gets it; without one, a new note is made. */ to?: string; /** One that was dropped on the page. */ file?: File }>();
const emit = defineEmits<{ close: []; done: [Note] }>();

const title = ref('');
const at = ref(momentField(Date.now()));
const text = ref('');
const field = ref<HTMLTextAreaElement | null>(null);

const reading = useAction(async (file: File) => {
  text.value = await file.text();
  if (!title.value) title.value = file.name.replace(/\.[^.]*$/, '').replaceAll('_', ' ');
}, { failed: 'The file was not read.', inline: true });
if (props.file) void reading.run(props.file);
const picker = ref<HTMLInputElement | null>(null);
function pick() {
  const file = picker.value!.files?.[0];
  picker.value!.value = ''; // The same one can be chosen again.
  if (file) void reading.run(file);
}
function drop(e: DragEvent) {
  const file = e.dataTransfer?.files[0];
  if (file) void reading.run(file);
}

const saving = useAction(async () => {
  const note = props.to
    ? await addTranscript(props.to, text.value)
    : await createNote({ title: title.value.trim(), transcript: text.value, ...(at.value && { at: new Date(at.value).toISOString() }) });
  emit('done', note);
  emit('close');
}, { failed: 'The transcript was not saved.', inline: true });

const dialog = useDialogStore();
const mayLeave = () => !text.value.trim() || dialog.confirm({
  title: 'Leave without saving?', message: 'The transcript is not kept.', confirmLabel: 'Leave', cancelLabel: 'Stay', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
const error = computed(() => reading.error.value || saving.error.value);
</script>

<template>
  <AppDialog
    open size="wide" :title="to ? 'Add a transcript' : 'Paste a transcript'" description="From Zoom, Google Meet, Teams or another program: plain text, .vtt or .srt."
    :before-close="mayLeave" :initial-focus="() => field" @close="emit('close')"
  >
    <div class="transcript" @dragover.prevent @drop.prevent.stop="drop">
      <div v-if="!to" class="transcript__facts">
        <label><span>Title</span><input v-model="title" type="text" class="field" placeholder="Such as Weekly planning" autocomplete="off"></label>
        <label><span>When it was</span><input v-model="at" type="datetime-local" class="field"></label>
      </div>
      <label><span>Transcript</span><textarea ref="field" v-model="text" class="field transcript__text" rows="12" placeholder="Anna: Good morning, everybody." spellcheck="false" /></label>
      <p v-if="error" class="transcript__error" role="alert">{{ error }}</p>
    </div>
    <template #foot>
      <input ref="picker" type="file" hidden accept=".txt,.md,.vtt,.srt,text/plain,text/vtt" @change="pick">
      <button type="button" class="btn ghost transcript__file" :disabled="reading.busy()" @click="picker!.click()">Choose a file…</button>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!text.trim() || saving.busy()" @click="saving.run()">{{ to ? 'Add the transcript' : 'Make a note' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.transcript,
.transcript label {
  display: flex;
  flex-direction: column;
}
.transcript {
  gap: 12px;
}
.transcript label {
  gap: 4px;
  min-width: 0;
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.transcript__facts {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 12px;
}
.transcript__text {
  min-height: 160px;
  resize: vertical;
}
.transcript__error {
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-base);
}
.transcript__file {
  margin-right: auto;
}
@media (max-width: 480px) {
  .transcript__facts {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
