<script setup lang="ts">
// Where a note begins, and below it all notes by day, the latest first. Their search is in
// the bar.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { startOfDay } from '../lib/days';
import { date, dayName, instant } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useProjectsStore } from '../projects/projects';
import { barIsTight } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import ListHead from '../ui/ListHead.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import BarSearch from '../ui/BarSearch.vue';
import SearchField from '../ui/SearchField.vue';
import NewNote from './NewNote.vue';
import { useNoteList } from './noteList';
import NoteRow from './NoteRow.vue';
import type { Entry, Note } from './server';
import TranscriptDialog from './TranscriptDialog.vue';

const search = defineModel<string>('search', { required: true });
const router = useRouter();
const now = useNow();
const projects = useProjectsStore();

const { list, asked } = useNoteList(search);
const days = computed(() => {
  const all = new Map<number, Entry[]>();
  for (const note of (list.data.value ?? []).filter((n) => projects.shows(n.project))) {
    const day = startOfDay(instant(note.at));
    all.set(day, [...all.get(day) ?? [], note]);
  }
  return [...all].map(([day, notes]) => ({ day, notes }));
});

const open = (note: Note) => router.push(noteLink(note.id));

const pasting = ref(false);
const file = ref<File>();
function paste(dropped?: File) {
  file.value = dropped;
  pasting.value = true;
}
const over = ref(false);
function drop(e: DragEvent) {
  over.value = false;
  const dropped = e.dataTransfer?.files[0];
  if (dropped) paste(dropped);
}
</script>

<template>
  <PageFrame
    class="notes" :class="{ 'notes--over': over }"
    @dragover.prevent="over = true" @dragleave.self="over = false" @drop.prevent="drop"
  >
    <template #actions><BarSearch label="Search notes" :text="search" @clear="search = ''"><SearchField v-model="search" label="Search notes" title="Search titles, people and transcripts" /></BarSearch></template>
    <ProjectInBar :small="barIsTight" />
    <NewNote @saved="list.reload" @transcript="paste()" />
    <LoadState :of="list" failed="The notes could not be loaded." :is-empty="() => !days.length">
      <template #default>
        <section v-for="{ day, notes } in days" :key="day" class="notes__day" :aria-label="date(day, now)">
          <ListHead class="notes__head" :name="dayName(day, now)" :note="date(day, now)" />
          <ul class="list-rows"><NoteRow v-for="note in notes" :key="note.id" :note="note" /></ul>
        </section>
      </template>
      <template #empty>
        <p v-if="asked" class="notes__none">No notes match “{{ asked }}”.</p>
        <EmptyPage v-else line="No notes yet" />
      </template>
    </LoadState>
    <TranscriptDialog v-if="pasting" :file="file" @close="pasting = false" @done="open" />
  </PageFrame>
</template>

<style scoped>
.notes {
  min-height: 100%;
}
.notes--over {
  outline: 1.5px dashed var(--ink-4);
  outline-offset: -8px;
}
.notes__day {
  margin-top: 20px;
}
.notes__head {
  min-height: var(--h-control);
}
.notes__none {
  max-width: 62ch;
  margin: 20px 0 0;
  color: var(--ink-3);
  line-height: 1.55;
}
/* The field is at the foot there, and nothing is above the first day. */
@media (max-width: 860px) {
  .notes__day:first-of-type {
    margin-top: 0;
  }
}
</style>
