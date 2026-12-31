<script setup lang="ts">
// Where a note begins: with what somebody records, writes, or has from another program. There
// is no note before one of these is there. What is not saved yet stays in this browser.
//
// One field has all three. Recording is the dark button in it until something is written, and
// then it is Save. At the foot of a phone only Save is there while somebody writes.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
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

const props = defineProps<{ /** The one whose page it is on. Without it the note goes where the page of the notes points. */ project?: string }>();
const emit = defineEmits<{ saved: []; transcript: [] }>();
const router = useRouter();
const projects = useProjectsStore();
const { id: workspace } = useOpenWorkspaceStore();

const drafts = keptDrafts('wallfacer-new-note', { text: '' }, (d) => !d.text.trim());
const place = computed(() => [workspace, props.project].filter(Boolean).join(':'));
const text = computed({ get: () => drafts.of(place.value).text, set: (to) => drafts.keep(place.value, { text: to }) });
const isWritten = computed(() => !!text.value.trim());
const make = () => createNote({ ...inProject(props.project ?? projects.forNew), ...(isWritten.value && { text: text.value.trim() }) });

const saving = useAction(async () => {
  await make();
  text.value = '';
  emit('saved');
}, { failed: t('The note was not saved.'), inline: true });
function begun(note: Note) {
  text.value = '';
  void router.push(noteLink(note.id));
}
const field = ref<InstanceType<typeof MarkdownField> | null>(null);
defineExpose({ focus: () => field.value?.focus() });
function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey)) return;
  e.preventDefault();
  if (isWritten.value) void saving.run();
}
</script>

<template>
  <AtFoot v-slot="{ there }">
    <section aria-label="New note">
      <p v-if="saving.error.value" class="new-note__error" role="alert">{{ saving.error.value }}</p>
      <MarkdownField
        ref="field" v-model="text" kind="new-note" label="New note" placeholder="Write a note…"
        @keydown="onKeydown"
      >
        <template #rest><button type="button" class="icon-btn sm" aria-label="Transcript" title="Create a note from a transcript" @click="emit('transcript')"><AppIcon name="file" :size="18" /></button></template>
        <template #default="{ resting }">
          <button v-if="!there && !isWritten" type="button" class="btn quiet" title="Create a note from a transcript" @click="emit('transcript')"><AppIcon name="file" :size="14" /> Transcript</button>
          <span v-if="!there || resting" class="new-note__record"><RecordButton :look="there ? 'icon' : isWritten ? 'quiet' : 'main'" :make="make" @begun="begun" /></span>
          <SendButton v-if="isWritten" label="Save" :title="t('Save ({0})', hint('submit'))" :busy="saving.busy()" @click="saving.run()" />
        </template>
      </MarkdownField>
    </section>
  </AtFoot>
</template>

<style scoped>
.new-note__error {
  margin: 0 0 8px;
  color: var(--err-ink);
}
/* In the corner of the field, with the corners that belong there. */
.new-note__record {
  display: flex;
  order: 2;
}
.new-note__record > :deep(.btn) {
  margin-left: 4px;
  border-radius: var(--corner);
}
</style>
