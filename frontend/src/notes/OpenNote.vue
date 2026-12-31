<script setup lang="ts">
// An open note: its title, where it is from, and its text, with the brief for its event and
// the transcript in tabs. It is a page to read and to write on, and what there is to do is a
// part of the text: each entry becomes a task where it stands.
import { computed, nextTick, onScopeDispose, toRef } from 'vue';
import { useRouter } from 'vue-router';
import { useSubject } from '../chat/subject';
import { t } from '../i18n';
import { sentences } from '../lib/format';
import { ANSWER_PROBLEM } from '../lib/labels';
import { here } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import InBar from '../ui/InBar.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import PageTabs from '../ui/PageTabs.vue';
import { aboutNote } from './draft';
import NoteBrief from './NoteBrief.vue';
import NoteConflict from './NoteConflict.vue';
import NoteFacts from './NoteFacts.vue';
import NoteLine from './NoteLine.vue';
import NoteMenu from './NoteMenu.vue';
import NoteSound from './NoteSound.vue';
import { useNoteText } from './noteText';
import NoteTranscript from './NoteTranscript.vue';
import RecordButton from './RecordButton.vue';
import { deleteIfEmpty, writeUp, type Note } from './server';
import { isCopy } from './shared';
import ToDoItem from './ToDoItem.vue';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();

const typed = useNoteText(toRef(props, 'note'), (note) => emit('change', note));
const { title, text, other, error } = typed;
const readable = computed(() => !!text.value.trim() || props.note.transcript);
const something = computed(() => readable.value || !!props.note.sound?.state);

useSubject(() => {
  const { id, name, empty } = props.note;
  return empty ? null : { kind: 'note', id, name, give: async () => ({ text: aboutNote(props.note) }) };
});

const copy = computed(() => isCopy(props.note));
const saved = computed(() => {
  if (error.value || other.value) return '';
  if (typed.changed.value) return t('Saving…');
  return props.note.shared && !props.note.sent ? t('Saved locally') : '';
});
// What nobody has put anything into is not kept. The next page waits for that, since it may
// be the list.
const within = here(); // Another workspace may be open when it is left.
const leaving = useAction(() => deleteIfEmpty(within, props.note.id), { failed: t('The empty note was not deleted.') });
const stop = useRouter().beforeEach(async (to, from) => {
  if (to.path === from.path) return;
  await nextTick(); // What was typed last has been saved before this, and is in the note then.
  if (props.note.empty && !typed.changed.value) await leaving.run();
});
onScopeDispose(stop);

const tabs = computed(() => [
  { id: 'text', label: t('Note') }, ...(props.note.event ? [{ id: 'brief', label: t('Brief') } as const] : []), { id: 'transcript', label: t('Transcript') },
] as const);

const writing = useAction(async () => {
  // What was typed is saved first, so that the agent reads it.
  await typed.save();
  emit('change', await writeUp(props.note.id));
}, { failed: t('The note was not summarized.'), inline: true });
const notSummarized = computed(() => {
  const { problem } = props.note.write_up;
  return writing.error.value || (problem ? sentences(t('The note was not summarized.'), ANSWER_PROBLEM[problem]) : '');
});
/** An agent reads the recording first, and then writes. */
const listening = computed(() => ['waiting', 'listening'].includes(props.note.sound?.state ?? ''));
/** One that is planned waits for the recording, which can take until somebody has set something up. */
const summarizing = computed(() => {
  const { write_up: { state }, sound } = props.note;
  return state === 'writing' || (state === 'planned' && (!sound?.state || (sound.state === 'kept' && !sound.problem)));
});
const isWritten = computed(() => props.note.write_up.state === 'done');

/** An entry has for whom it is in front, as the agent wrote it. */
const parts = computed(() => props.note.proposals.map((p) => ({ id: p.id, words: p.for ? `${p.for}: ${p.title}` : p.title })));
const proposal = (id: string) => props.note.proposals.find((p) => p.id === id);
</script>

<template>
  <InBar place="tools">
    <button v-if="!copy && readable && !isWritten && !listening && !summarizing && !notSummarized" type="button" class="btn quiet lead" title="Add a summary and propose tasks" :disabled="writing.busy()" @click="writing.run()"><AppIcon class="note__mark" name="text-style" :size="14" /> Summarize</button>
    <RecordButton v-if="!copy" :note="note" :look="something ? 'quiet' : 'main'" />
    <NoteMenu :note="note" :save="typed.save" @change="emit('change', $event)" @gone="typed.drop()" />
  </InBar>
  <input v-model="title" class="note__title" type="text" :placeholder="note.text ? t('Title') : note.name" aria-label="Title" autocomplete="off">
  <NoteFacts :note="note" :saved="saved" @change="emit('change', $event)" />
  <p v-if="error" class="note__error" role="alert">{{ error }} <button type="button" class="btn quiet" @click="typed.save()">Retry</button></p>
  <p v-if="note.broken" class="note__error" role="alert">The file note.json cannot be read. Time, people and proposals are missing; the text is complete.</p>
  <NoteConflict v-if="other" :mine="{ title, text }" :other="other" @mine="typed.keepMine()" @other="typed.keepOther()" />
  <NoteSound :note="note" @change="emit('change', $event)" />
  <NoteLine v-if="summarizing && !listening"><p role="status"><AppIcon name="spinner" :size="13" /> Summarizing…</p></NoteLine>
  <NoteLine v-else-if="notSummarized && !copy">
    <p role="alert">{{ notSummarized }}</p>
    <button type="button" class="btn sm" :disabled="!readable || writing.busy()" @click="writing.run()">Retry</button>
  </NoteLine>

  <div class="note__main">
    <MarkdownField v-if="copy" v-model="text" bare kind="note" label="Text" placeholder="Write a note…" :rows="10" />
    <PageTabs v-else v-slot="{ tab }" label="Note" :tabs="tabs">
      <template v-if="tab === 'text'">
        <LoadingLines v-if="listening || summarizing" :lines="3" />
        <MarkdownField v-model="text" bare kind="note" label="Text" placeholder="Write a note…" :rows="10" :parts="parts" parts-under="To do">
          <template #part="{ id }"><ToDoItem v-if="proposal(id)" :note="note" :proposal="proposal(id)!" @change="emit('change', $event)" /></template>
        </MarkdownField>
      </template>
      <NoteBrief v-else-if="tab === 'brief'" :note="note" @change="emit('change', $event)" />
      <NoteTranscript v-else :note="note" @change="emit('change', $event)" />
    </PageTabs>
  </div>
</template>

<style scoped>
.note__title {
  width: calc(100% + 14px);
  box-sizing: border-box;
  margin: 0 -7px;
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
  color: var(--ink-3);
}
.note__error {
  margin: 8px 0 0;
  color: var(--err-ink);
  font-size: var(--fs-base);
}
.note__main {
  --md-max: none; /* The page scrolls, and not the text in it. */
  min-width: 0;
  margin-top: 14px;
}
.note__main,
.note__main > :deep(.page-panel) {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
}
/* A button in a tab is as wide as its word. */
.note__main > :deep(.page-panel) > .btn {
  align-self: flex-start;
}
/* The bar of a phone has room for its words alone. */
@media (max-width: 720px) {
  .note__mark {
    display: none;
  }
  .note__title + :deep(.btn.quiet:not(.lead)) {
    margin-left: calc(-1 * var(--beside));
  }
}
</style>
