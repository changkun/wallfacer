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
import type { MenuItem } from '../ui/AppMenu.vue';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import SendButton from '../ui/SendButton.vue';
import { hint } from '../ui/shortcuts';
import RecordButton from './RecordButton.vue';
import { createNote, type Note } from './server';

const emit = defineEmits<{ saved: []; transcript: [] }>();
const ADDS: MenuItem[] = [{ id: 'transcript', label: 'Transcript…', icon: 'file' }];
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
  <AtFoot v-slot="{ there }">
    <section class="new-note" aria-label="New note">
      <p v-if="saving.error.value" class="new-note__error" role="alert">{{ saving.error.value }}</p>
      <MarkdownField v-model="text" label="New note" placeholder="Write a note…" :rows="2" :adds="there ? ADDS : []" @add="emit('transcript')" @keydown="onKeydown">
        <template #rest><RecordButton icon :make="make" @begun="begun" /></template>
        <template #default>
          <template v-if="!there">
            <RecordButton quiet :make="make" @begun="begun" />
            <button type="button" class="btn quiet" title="Create a note from a transcript" @click="emit('transcript')"><AppIcon name="add" :size="14" /> Transcript</button>
          </template>
          <SendButton class="new-note__save" label="Save" :title="`Save (${hint('submit')})`" :disabled="!text.trim()" :busy="saving.busy()" @click="saving.run()" />
        </template>
      </MarkdownField>
    </section>
  </AtFoot>
</template>

<style scoped>
.new-note__save {
  margin-left: auto;
}
.new-note__error {
  margin: 0 0 8px;
  color: var(--err-ink);
}
</style>
