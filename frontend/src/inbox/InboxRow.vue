<script setup lang="ts">
// One thing that waits for the person: its state, its name and why, where it is and since when,
// and its usual step. A press anywhere else opens it in its workspace.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { ago } from '../lib/format';
import { useIsOpenHere } from '../task/open/place';
import { useEntry, type Entry } from './entry';
import InboxMark from './InboxMark.vue';
import InboxPlace from './InboxPlace.vue';
import InboxStep from './InboxStep.vue';

const props = defineProps<Entry>();
defineEmits<{ changed: [] }>();
const { isHere, task, why, project, workspace, open } = useEntry(props);
const isOpen = useIsOpenHere(() => props.item.path);
const name = computed(() => ({ class: 'list-row__name inbox-row__name', title: [props.item.title, why.value.text, why.value.title].filter(Boolean).join('\n') }));
</script>

<template>
  <li class="list-row inbox-row" :class="{ 'inbox-row--open': isOpen }">
    <InboxMark :item="item" :task="task" />
    <span class="inbox-row__words">
      <RouterLink v-if="isHere" v-bind="name" :to="item.path" :aria-current="isOpen || undefined">{{ item.title }}</RouterLink>
      <button v-else type="button" v-bind="name" @click="open">{{ item.title }}</button>
      <span class="list-row__beside inbox-row__why" :class="`inbox-row__why--${why.tone}`">{{ why.text }}</span>
    </span>
    <InboxPlace class="inbox-row__where" :project="project" :workspace="workspace" :size="14" />
    <span class="inbox-row__at">{{ ago(item.at, now) }}</span>
    <span class="inbox-row__step"><InboxStep :item="item" :task="task" :here="isHere" @open="open" @changed="$emit('changed')" /></span>
  </li>
</template>

<style scoped>
.inbox-row {
  min-height: 40px; /* The buttons of two rows stand apart. */
  position: relative;
  display: grid;
  grid-column: 1 / -1;
  grid-template-columns: subgrid;
}
.inbox-row:hover {
  background: var(--bg-hover);
}
.inbox-row--open {
  background: var(--bg-active);
}
/* Beside an open task the names have the room. */
@container inbox (max-width: 600px) {
  .inbox-row__where {
    display: none;
  }
}
.inbox-row__words {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-width: 0;
}
.inbox-row__name {
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  text-decoration: none;
  outline: none;
  cursor: pointer;
}
/* A press beside the words is one on the name. */
.inbox-row__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.inbox-row__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.inbox-row__why--warn {
  color: var(--warn-ink);
}
.inbox-row__why--err {
  color: var(--err-ink);
}
.inbox-row__where > :deep(.inbox-place__of) {
  max-width: 140px;
}
.inbox-row__at {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}
.inbox-row__step {
  display: flex;
  justify-content: flex-end;
}
.inbox-row__step > * {
  position: relative;
}
</style>
