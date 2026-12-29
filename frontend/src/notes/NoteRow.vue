<script setup lang="ts">
// A note in the list: its name, its first sentence and its people, and what is left to do.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { plural, time } from '../lib/format';
import { noteLink } from '../lib/links';
import { plainText } from '../lib/plainText';
import { useProjectsStore } from '../projects/projects';
import { people } from '../shipping/facts';
import { useTeamStore } from '../team/team';
import AppIcon from '../ui/AppIcon.vue';
import type { Entry } from './server';
import { sharedBy } from './shared';

const props = defineProps<{ note: Entry }>();
const projects = useProjectsStore();
const team = useTeamStore();
const about = computed(() => [projects.nameBeside(props.note.project), sharedBy(props.note, team), people(props.note.people), plainText(props.note.about)].filter(Boolean).join(' · '));
</script>

<template>
  <li>
    <RouterLink class="note-row" :to="noteLink(note.id)">
      <span class="note-row__title">{{ note.name }}</span>
      <span class="note-row__state">
        <template v-if="note.state === 'writing'"><AppIcon name="spinner" :size="12" /> Summarizing</template>
        <span v-else-if="note.state === 'failed'" class="note-row__failed">Not summarized</span>
        <template v-else-if="note.open">{{ plural(note.open, 'proposal') }}</template>
      </span>
      <span class="note-row__time">{{ time(note.at) }}</span>
      <span v-if="about" class="note-row__about">{{ about }}</span>
    </RouterLink>
  </li>
</template>

<style scoped>
.note-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: 1px 12px;
  padding: 7px 10px;
  border-radius: var(--r-sm);
  color: inherit;
  font-size: var(--fs-base);
  line-height: 1.45;
  text-decoration: none;
}
.note-row:hover {
  background: var(--bg-hover);
}
.note-row__title,
.note-row__about {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.note-row__title {
  font-weight: var(--fw-medium);
}
.note-row__state,
.note-row__time,
.note-row__about {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.note-row__failed {
  color: var(--warn-ink);
}
.note-row__time {
  font-variant-numeric: tabular-nums;
}
.note-row__about {
  grid-column: 1 / -1;
}
/* One line on a phone. */
@media (max-width: 860px) {
  .note-row {
    align-items: center;
    min-height: 40px;
    padding-block: 0;
  }
  .note-row__about {
    display: none;
  }
}
</style>
