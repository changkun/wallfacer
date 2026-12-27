<script setup lang="ts">
// An open note: its title and its text, which a person writes, the brief for its event
// and the transcript in tabs, and beside them what comes of it.
import { computed, toRef } from 'vue';
import { useRouter } from 'vue-router';
import { dateTime } from '../lib/format';
import { NOTES } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageTabs from '../ui/PageTabs.vue';
import { titleOf } from './facts';
import NoteBrief from './NoteBrief.vue';
import NoteConflict from './NoteConflict.vue';
import NoteSide from './NoteSide.vue';
import NoteSound from './NoteSound.vue';
import { useNoteText } from './noteText';
import NoteTranscript from './NoteTranscript.vue';
import RecordButton from './RecordButton.vue';
import { deleteNote, writeUp, type Note } from './server';
import WriteUpLine from './WriteUpLine.vue';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const router = useRouter();
const now = useNow();

const typed = useNoteText(toRef(props, 'note'), (note) => emit('change', note));
const { title, text, other, error } = typed;
const something = computed(() => !!text.value.trim() || props.note.transcript);

const tabs = computed(() => [
  { id: 'text', label: 'Note' }, ...(props.note.event ? [{ id: 'brief', label: 'Brief' } as const] : []), { id: 'transcript', label: 'Transcript' },
] as const);

const writing = useAction(async () => {
  // What was typed is saved first, so that the agent reads it.
  await typed.save();
  emit('change', await writeUp(props.note.id));
}, { failed: 'The note is not written up.', inline: true });

const dialog = useDialogStore();
const deleting = useAction(async () => {
  await deleteNote(props.note.id);
  typed.drop();
  await router.push(NOTES);
}, { failed: 'The note was not deleted.', done: 'The note was deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: `Delete “${titleOf(props.note)}”?`, message: 'Its text, its transcript and its recording are deleted for good. Tasks and specs that came of it stay.',
    confirmLabel: 'Delete the note', danger: true,
  });
  if (sure) void deleting.run();
}
</script>

<template>
  <header class="note__head">
    <input v-model="title" class="note__title" type="text" aria-label="Title" placeholder="Title" autocomplete="off">
    <button v-if="!note.write_up.state" type="button" class="btn ghost" title="An agent sums it up and proposes what to do" :disabled="!something || writing.busy()" @click="writing.run()"><AppIcon name="text-style" :size="14" /> Write up</button>
    <RecordButton :note="note" />
    <AppMenu :items="[{ id: 'delete', label: 'Delete note', icon: 'trash', danger: true }]" label="More for this note" button-class="icon-btn" :disabled="deleting.busy()" @select="remove" />
  </header>
  <p class="note__when">
    {{ dateTime(note.at, now) }}
    <span class="note__saved" role="status">{{ error || other ? '' : typed.changed.value ? 'Saving…' : 'Saved' }}</span>
  </p>
  <p v-if="error" class="note__error" role="alert">{{ error }} <button type="button" class="btn quiet" @click="typed.save()">Try again</button></p>
  <p v-if="note.broken" class="note__error" role="alert">The file note.json of this note cannot be read, so its time, its people and what there is to do are missing. The text is complete.</p>
  <NoteConflict v-if="other" :mine="{ title, text }" :other="other" @mine="typed.keepMine()" @other="typed.keepOther()" />
  <NoteSound :note="note" @change="emit('change', $event)" />
  <WriteUpLine :note="note" :busy="!something || writing.busy()" :error="writing.error.value" @again="writing.run()" />

  <div class="note__columns">
    <div class="note__main">
      <PageTabs v-slot="{ tab }" label="The note and what belongs to it" :tabs="tabs">
        <MarkdownField v-if="tab === 'text'" v-model="text" label="Text" placeholder="Type here…" :rows="10" />
        <NoteBrief v-else-if="tab === 'brief'" :note="note" @change="emit('change', $event)" />
        <NoteTranscript v-else :note="note" @change="emit('change', $event)" />
      </PageTabs>
    </div>
    <NoteSide :note="note" @change="emit('change', $event)" />
  </div>
</template>

<style scoped>
.note__head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.note__title {
  flex: 1;
  min-width: 0;
  margin-left: -7px;
  padding: 2px 6px;
  border: 1px solid transparent;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
}
.note__title:hover {
  border-color: var(--rule-2);
}
.note__title:focus {
  border-color: var(--ink-4);
  outline: none;
}
.note__title::placeholder {
  color: var(--ink-4);
}
.note__when,
.note__error {
  margin: 2px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.note__error {
  margin-top: 8px;
  color: var(--err-ink);
  font-size: var(--fs-base);
}
.note__saved {
  margin-left: 8px;
}
.note__main {
  --md-max: none; /* The page scrolls, and not the text in it. */
  min-width: 0;
}
.note__columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  gap: 28px;
  margin-top: 14px;
}
@media (max-width: 960px) {
  .note__columns {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
