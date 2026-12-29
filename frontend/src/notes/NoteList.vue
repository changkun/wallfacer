<script setup lang="ts">
// Where a note begins, and below it all notes by day, the latest first. Their search is in
// the bar.
import { computed, onScopeDispose, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { startOfDay } from '../lib/days';
import { date, dayName, instant } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useProjectsStore } from '../projects/projects';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import BarSearch from '../ui/BarSearch.vue';
import SearchField from '../ui/SearchField.vue';
import { useResource } from '../ui/resource';
import { useKeptUp } from './keptUp';
import NewNote from './NewNote.vue';
import NoteRow from './NoteRow.vue';
import { listNotes, type Entry, type Note } from './server';
import TranscriptDialog from './TranscriptDialog.vue';

const search = defineModel<string>('search', { required: true });
const router = useRouter();
const now = useNow();
const projects = useProjectsStore();

const PAUSE_MS = 200;
const asked = ref(search.value.trim());
let timer: ReturnType<typeof setTimeout> | undefined;
watch(search, (text) => {
  clearTimeout(timer);
  timer = setTimeout(() => { asked.value = text.trim(); }, text.trim() ? PAUSE_MS : 0);
});
onScopeDispose(() => clearTimeout(timer));

const list = useResource((signal) => listNotes(asked.value, signal), { reloadOn: [asked] });
useKeptUp(list.reload, () => !!list.data.value?.some((n) => n.state === 'writing'));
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
    <template #actions><BarSearch label="Search notes" :width="240" :text="search" @clear="search = ''"><SearchField v-model="search" label="Search notes" title="Search titles, people and transcripts" /></BarSearch></template>
    <ProjectInBar class="notes__project" />
    <NewNote @saved="list.reload" @transcript="paste()" />
    <LoadState :of="list" failed="The notes could not be loaded." :is-empty="() => !days.length">
      <template #default>
        <section v-for="{ day, notes } in days" :key="day" class="notes__day" :aria-label="date(day, now)">
          <h2>{{ dayName(day, now) }} <span>{{ date(day, now) }}</span></h2>
          <ul><NoteRow v-for="note in notes" :key="note.id" :note="note" /></ul>
        </section>
      </template>
      <template #empty>
        <p v-if="asked" class="notes__none">No notes match “{{ asked }}”.</p>
        <p v-else class="notes__none">No notes yet. Agents can summarize a note and propose tasks from it.</p>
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
.notes__project {
  margin: 0 0 8px -8px;
}
.notes__day {
  margin-top: 20px;
}
h2 {
  margin: 0 0 2px;
  padding: 0 10px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
h2 > span {
  margin-left: 4px;
  color: var(--ink-3);
  font-weight: 400;
}
/* A phone has no pointer for which a row reaches beyond its text. */
@media (max-width: 860px) {
  .notes__day {
    margin-inline: -10px;
  }
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.notes__none {
  max-width: 62ch;
  margin: 20px 0 0;
  color: var(--ink-3);
  line-height: 1.55;
}
</style>
