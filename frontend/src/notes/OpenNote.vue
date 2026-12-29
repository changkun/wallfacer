<script setup lang="ts">
// An open note: its title and its text, which a person writes, the brief for its event
// and the transcript in tabs, and beside them what comes of it.
import { computed, nextTick, onScopeDispose, toRef } from 'vue';
import { useRouter } from 'vue-router';
import { useSubject } from '../chat/subject';
import { dateTime } from '../lib/format';
import { ANSWER_PROBLEM } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { here } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageTabs from '../ui/PageTabs.vue';
import { aboutNote } from './draft';
import NoteBrief from './NoteBrief.vue';
import NoteConflict from './NoteConflict.vue';
import NoteMenu from './NoteMenu.vue';
import NoteSide from './NoteSide.vue';
import NoteSound from './NoteSound.vue';
import { useNoteText } from './noteText';
import NoteTranscript from './NoteTranscript.vue';
import RecordButton from './RecordButton.vue';
import { deleteIfEmpty, writeUp, type Note } from './server';
import { isCopy } from './shared';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const now = useNow();

const typed = useNoteText(toRef(props, 'note'), (note) => emit('change', note));
const { title, text, other, error } = typed;
const something = computed(() => !!text.value.trim() || props.note.transcript);

useSubject(() => {
  const { id, name, empty } = props.note;
  return empty ? null : { kind: 'note', id, name, give: async () => ({ text: aboutNote(props.note) }) };
});

const copy = computed(() => isCopy(props.note));
const saved = computed(() => {
  if (error.value || other.value) return '';
  if (typed.changed.value) return 'Saving…';
  if (!props.note.shared) return 'Saved';
  return props.note.sent ? 'Saved' : 'Saved locally';
});
// What nobody has put anything into is not kept. The next page waits for that, since it may
// be the list.
const within = here(); // Another workspace may be open when it is left.
const leaving = useAction(() => deleteIfEmpty(within, props.note.id), { failed: 'The empty note was not deleted.' });
const stop = useRouter().beforeEach(async (to, from) => {
  if (to.path === from.path) return;
  await nextTick(); // What was typed last has been saved before this, and is in the note then.
  if (props.note.empty && !typed.changed.value) await leaving.run();
});
onScopeDispose(stop);

const tabs = computed(() => [
  { id: 'text', label: 'Note' }, ...(props.note.event ? [{ id: 'brief', label: 'Brief' } as const] : []), { id: 'transcript', label: 'Transcript' },
] as const);

const writing = useAction(async () => {
  // What was typed is saved first, so that the agent reads it.
  await typed.save();
  emit('change', await writeUp(props.note.id));
}, { failed: 'The note was not summarized.', inline: true });
/** It is one of the facts under the title, where it moves nothing: it can come while the person types. */
const notSummarized = computed(() => {
  const { problem } = props.note.write_up;
  return writing.error.value || (problem ? `The note was not summarized. ${ANSWER_PROBLEM[problem]}` : '');
});
</script>

<template>
  <header class="note__head">
    <input v-model="title" class="note__title" type="text" :placeholder="note.text ? 'Title' : note.name" aria-label="Title" autocomplete="off">
    <template v-if="!copy">
      <span v-if="note.write_up.state === 'writing'" class="note__summary" role="status"><AppIcon name="spinner" :size="13" /> Summarizing…</span>
      <span v-else-if="note.write_up.state === 'planned'" class="note__summary" role="status">Summary after transcription</span>
      <button v-else-if="note.write_up.state !== 'done'" type="button" class="btn ghost" title="Add a summary and propose tasks" :disabled="!something || writing.busy()" @click="writing.run()"><AppIcon name="text-style" :size="14" /> Summarize</button>
    </template>
    <RecordButton v-if="!copy" :note="note" />
    <NoteMenu :note="note" :save="typed.save" @change="emit('change', $event)" @gone="typed.drop()" />
  </header>
  <p class="note__when">
    {{ dateTime(note.at, now) }}
    <span class="note__saved" role="status" :title="saved === 'Saved locally' ? 'Not sent to the team yet' : undefined">{{ saved }}</span>
    <span v-if="notSummarized" class="note__failed" role="alert">{{ notSummarized }}</span>
  </p>
  <p v-if="error" class="note__error" role="alert">{{ error }} <button type="button" class="btn quiet" @click="typed.save()">Try again</button></p>
  <p v-if="note.broken" class="note__error" role="alert">The file note.json cannot be read. Time, people and proposals are missing; the text is complete.</p>
  <NoteConflict v-if="other" :mine="{ title, text }" :other="other" @mine="typed.keepMine()" @other="typed.keepOther()" />
  <NoteSound :note="note" @change="emit('change', $event)" />

  <div class="note__columns">
    <div class="note__main">
      <MarkdownField v-if="copy" v-model="text" label="Text" placeholder="Write a note…" :rows="10" />
      <PageTabs v-else v-slot="{ tab }" label="Note" :tabs="tabs">
        <MarkdownField v-if="tab === 'text'" v-model="text" label="Text" placeholder="Write a note…" :rows="10" />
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
.note__saved,
.note__failed {
  margin-left: 8px;
}
.note__failed {
  color: var(--err-ink);
}
/* As much room as the button has that it stands for. */
.note__summary {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  min-height: var(--h-control);
  padding: 0 11px;
  color: var(--ink-3);
  font-size: var(--fs-base);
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
