<script setup lang="ts">
// The notes on a task, each with a dot in the colour of its tone. The slot
// takes more of them, as li elements.
import type { Note } from './notes';

defineProps<{ notes: Note[] }>();
</script>

<template>
  <ul class="task-notes">
    <li v-for="note in notes" :key="note.text" :data-tone="note.tone" :title="note.title">{{ note.text }}</li>
    <slot />
  </ul>
</template>

<style scoped>
.task-notes {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
.task-notes > li,
.task-notes > :slotted(li) {
  position: relative;
  padding-left: 12px;
}
.task-notes > li::before,
.task-notes > :slotted(li)::before {
  content: "";
  position: absolute;
  top: 0.55em;
  left: 1px;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--tone, var(--ink-4));
}
.task-notes > [data-tone="run"] { --tone: var(--run); }
.task-notes > [data-tone="warn"],
.task-notes > :slotted([data-tone="warn"]) { --tone: var(--warn); }
.task-notes > [data-tone="ok"],
.task-notes > :slotted([data-tone="ok"]) { --tone: var(--ok); }
.task-notes > [data-tone="err"] { --tone: var(--err); }
.task-notes > [data-tone="pub"] { --tone: var(--purple); }
</style>
