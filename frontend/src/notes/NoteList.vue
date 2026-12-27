<script setup lang="ts">
// All notes by day, the latest first, with a search and the ways to make one.
import { computed, onScopeDispose, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { startOfDay } from '../lib/days';
import { date, dayName, instant } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { inProject, useProjectsStore } from '../projects/projects';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import { useKeptUp } from './keptUp';
import NoteRow from './NoteRow.vue';
import { createNote, listNotes, type Entry, type Note } from './server';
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
const making = useAction(async () => open(await createNote(inProject(projects.forNew))), { failed: 'The note was not made.' });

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
    title="Notes" class="notes" :class="{ 'notes--over': over }"
    @dragover.prevent="over = true" @dragleave.self="over = false" @drop.prevent="drop"
  >
    <template #actions>
      <button type="button" class="btn ghost" @click="paste()">Paste a transcript</button>
      <button type="button" class="btn" :disabled="making.busy()" @click="making.run()"><AppIcon name="add" :size="14" /> New note</button>
    </template>
    <div class="field-wrap notes__search">
      <AppIcon name="search" :size="13" />
      <input v-model="search" type="search" class="field" aria-label="Search the notes" placeholder="Search titles, people and what was said" autocomplete="off">
    </div>
    <LoadState :of="list" failed="The notes could not be loaded." :is-empty="() => !days.length">
      <template #default>
        <section v-for="{ day, notes } in days" :key="day" class="notes__day" :aria-label="date(day, now)">
          <h2>{{ dayName(day, now) }} <span>{{ date(day, now) }}</span></h2>
          <ul><NoteRow v-for="note in notes" :key="note.id" :note="note" /></ul>
        </section>
      </template>
      <template #empty>
        <p v-if="asked" class="notes__none">No note has “{{ asked }}”.</p>
        <p v-else class="notes__none">
          Write down a thought, or paste the transcript of a meeting. An agent can write it up and propose what to do.
        </p>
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
.notes__search {
  max-width: 420px;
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
