<script setup lang="ts">
// Where a note is from, in one line under its title: when it was, who was there, its project
// and who shares it. The time of an event takes the place of that of the note.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { dateTime } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ProjectOf from '../projects/ProjectOf.vue';
import { useProjectsStore } from '../projects/projects';
import { eventTitle, eventWhen } from '../schedule/entries';
import { useTeamStore } from '../team/team';
import PersonMark from '../ui/PersonMark.vue';
import type { Note } from './server';
import { authorOf } from './shared';

const props = defineProps<{ note: Note; /** How far what is typed is saved, or ''. */ saved: string }>();
const emit = defineEmits<{ change: [Note] }>();
const now = useNow();
const projects = useProjectsStore();
const team = useTeamStore();
const author = computed(() => authorOf(props.note, team));
const when = computed(() => {
  const { event, name, at } = props.note;
  if (!event) return dateTime(at, now.value);
  // A note of an event has its name, until the person gives it another.
  return [eventTitle(event) === name ? '' : eventTitle(event), eventWhen(event, now.value), event.place === event.call ? '' : event.place].filter(Boolean).join(' · ');
});
</script>

<template>
  <div class="note-facts">
    <span class="note-facts__when">{{ when }}</span>
    <span v-for="name in note.people" :key="name" class="note-facts__person"><PersonMark :name="name" :size="16" /> {{ name }}</span>
    <ProjectOf v-if="projects.several" :project="note.project" :work="{ notes: [note.id] }" @moved="emit('change', { ...note, project: $event })" />
    <span v-if="author" class="note-facts__shared">
      {{ author }} shared this with {{ team.name }}<template v-if="note.shared?.kept">. Someone else edited it at the same time. Your version is in a <RouterLink class="link" :to="noteLink(note.shared.kept)">separate note</RouterLink>.</template>
    </span>
    <span class="note-facts__saved" role="status" :title="saved === 'Saved locally' ? 'Not sent to the team yet' : undefined">{{ saved }}</span>
  </div>
</template>

<style scoped>
.note-facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 14px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.note-facts__person {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
/* Its room is there before it, so that the text does not move under whoever writes. */
.note-facts__saved {
  min-width: 84px;
  min-height: 1lh;
  margin-left: auto;
  text-align: right;
}
@media (max-width: 720px) {
  .note-facts__when {
    order: -2;
  }
  .note-facts__saved {
    order: -1;
  }
}
</style>
