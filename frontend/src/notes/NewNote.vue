<script setup lang="ts">
// Where a note begins: with what somebody writes, records, or has from another program. There
// is no note before one of these is there. What is not saved yet stays in this browser.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { keptDrafts } from '../lib/drafts';
import { noteLink } from '../lib/links';
import { inProject, useProjectsStore } from '../projects/projects';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';
import RecordButton from './RecordButton.vue';
import { createNote, type Note } from './server';

const emit = defineEmits<{ saved: []; transcript: [] }>();
const router = useRouter();
const projects = useProjectsStore();
const { id: workspace } = useOpenWorkspaceStore();

const drafts = keptDrafts('wallfacer-new-note', { text: '' }, (d) => !d.text.trim());
const text = computed({ get: () => drafts.of(workspace).text, set: (to) => drafts.keep(workspace, { text: to }) });
const make = () => createNote({ ...inProject(projects.forNew), ...(text.value.trim() && { text: text.value.trim() }) });

const saving = useAction(async () => {
  await make();
  text.value = '';
  emit('saved');
}, { failed: 'The note was not saved.', inline: true });
function begun(note: Note) {
  text.value = '';
  void router.push(noteLink(note.id));
}
function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey)) return;
  e.preventDefault();
  if (text.value.trim()) void saving.run();
}
</script>

<template>
  <section class="new-note" aria-label="New note">
    <MarkdownField v-model="text" label="New note" placeholder="Write down a thought…" :rows="2" @keydown="onKeydown">
      <RecordButton quiet :make="make" @begun="begun" />
      <button type="button" class="btn quiet" title="The text that another program wrote of a meeting" @click="emit('transcript')"><AppIcon name="add" :size="14" /> Transcript</button>
      <button type="button" class="btn sm new-note__save" :title="`Save the note (${hint('submit')})`" :disabled="!text.trim() || saving.busy()" @click="saving.run()">Save</button>
    </MarkdownField>
    <p v-if="saving.error.value" class="new-note__error" role="alert">{{ saving.error.value }}</p>
  </section>
</template>

<style scoped>
.new-note__save {
  margin-left: auto;
}
.new-note__error {
  margin: 8px 0 0;
  color: var(--err-ink);
}
</style>
