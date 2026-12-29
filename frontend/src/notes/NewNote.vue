<script setup lang="ts">
// Where a note begins: with what somebody records, writes, or has from another program. There
// is no note before one of these is there. What is not saved yet stays in this browser.
//
// Recording is the first of them, and the dark button until something is written. On a phone
// it is the round one in the middle, and the field beside it takes the whole foot while
// somebody writes.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { keptDrafts } from '../lib/drafts';
import { noteLink } from '../lib/links';
import { inProject, useProjectsStore } from '../projects/projects';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import SendButton from '../ui/SendButton.vue';
import { hint } from '../ui/shortcuts';
import RecordButton from './RecordButton.vue';
import { createNote, type Note } from './server';

const emit = defineEmits<{ saved: []; transcript: [] }>();
const router = useRouter();
const projects = useProjectsStore();
const { id: workspace } = useOpenWorkspaceStore();

const drafts = keptDrafts('wallfacer-new-note', { text: '' }, (d) => !d.text.trim());
const focused = ref(false);
const text = computed({ get: () => drafts.of(workspace).text, set: (to) => drafts.keep(workspace, { text: to }) });
const isWritten = computed(() => !!text.value.trim());
const make = () => createNote({ ...inProject(projects.forNew), ...(isWritten.value && { text: text.value.trim() }) });

const saving = useAction(async () => {
  await make();
  text.value = '';
  emit('saved');
}, { failed: 'The note was not saved.', inline: true });
function begun(note: Note) {
  text.value = '';
  void router.push(noteLink(note.id));
}
function onFocusout(e: FocusEvent) {
  focused.value = (e.currentTarget as Element).contains(e.relatedTarget as Node | null);
}
function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey)) return;
  e.preventDefault();
  if (isWritten.value) void saving.run();
}
</script>

<template>
  <AtFoot v-slot="{ there }">
    <section class="new-note" :class="{ 'new-note--foot': there }" aria-label="New note">
      <p v-if="saving.error.value" class="new-note__error" role="alert">{{ saving.error.value }}</p>
      <div v-if="!there" class="new-note__record"><RecordButton :look="isWritten ? 'quiet' : 'main'" :make="make" @begun="begun" /></div>
      <MarkdownField
        v-model="text" class="new-note__field" label="New note" :placeholder="there ? 'Write…' : 'Write a note…'" :rows="2" :line="!focused && !isWritten"
        @keydown="onKeydown" @focusin="focused = true" @focusout="onFocusout"
      >
        <template #rest />
        <template #default>
          <button v-if="!there && !isWritten" type="button" class="btn quiet new-note__end" title="Create a note from a transcript" @click="emit('transcript')"><AppIcon name="file" :size="14" /> Transcript</button>
          <SendButton v-if="isWritten" class="new-note__end" label="Save" :title="`Save (${hint('submit')})`" :busy="saving.busy()" @click="saving.run()" />
        </template>
      </MarkdownField>
      <template v-if="there">
        <div class="new-note__beside"><RecordButton look="round" :make="make" @begun="begun" /></div>
        <button type="button" class="btn ghost new-note__beside new-note__transcript" title="Create a note from a transcript" @click="emit('transcript')"><AppIcon name="file" :size="16" /> Transcript</button>
      </template>
    </section>
  </AtFoot>
</template>

<style scoped>
.new-note {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 8px;
}
.new-note__error {
  flex: 0 0 100%;
  margin: 0;
  color: var(--err-ink);
}
.new-note__record > :deep(.btn) {
  height: 40px;
  padding: 0 14px;
  border-radius: var(--r-lg);
  font-size: var(--fs-md);
}
.new-note__field {
  flex: 1 1 0;
  min-height: 40px;
}
.new-note__end {
  margin-left: auto;
}
.new-note--foot {
  align-items: center;
  gap: 12px;
}
.new-note__transcript {
  flex: 1 1 0;
  min-width: 0;
  height: 48px;
  border-radius: var(--r-float);
  background: var(--bg-card);
}
.new-note--foot:not(:has(.md-field--resting)) > .new-note__beside {
  display: none;
}
</style>
