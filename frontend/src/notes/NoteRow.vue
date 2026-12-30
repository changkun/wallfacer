<script setup lang="ts">
// A note in the list: when it was, its name, what is left to do, its people and its first
// sentence.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { time } from '../lib/format';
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
    <RouterLink class="list-row note-row" :to="noteLink(note.id)">
      <span class="note-row__time">{{ time(note.at) }}</span>
      <span class="list-row__name">{{ note.name }}</span>
      <span v-if="note.state === 'writing'" class="note-row__state"><AppIcon name="spinner" :size="14" /> Summarizing</span>
      <span v-else-if="note.state === 'failed'" class="note-row__state note-row__state--failed">Not summarized</span>
      <span v-else-if="note.open" class="note-row__state">{{ tn(note.open, '{0} proposal', '{0} proposals') }}</span>
      <span v-if="about" class="list-row__beside note-row__about">{{ about }}</span>
    </RouterLink>
  </li>
</template>

<style scoped>
.note-row__time {
  flex: none;
  width: 72px;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.note-row__state {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-3);
}
.note-row__state--failed {
  color: var(--warn-ink);
}
/* A name has all lines it needs, with the time beside the first one. */
@media (max-width: 860px) {
  .note-row {
    align-items: flex-start;
    padding-block: 10px;
    line-height: 24px;
  }
  .note-row > .list-row__name {
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .note-row__state {
    font-size: var(--fs-sm);
  }
  .note-row__about {
    display: none;
  }
}
</style>
