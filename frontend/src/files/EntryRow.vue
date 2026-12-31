<script setup lang="ts">
// A file or a folder in a list: its name, and one thing about it. All of the row opens it.
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { fileIcon } from './fileIcon';

defineProps<{
  name: string;
  fact?: string;
  /** Where the page of a folder is. A file is opened by the press. */
  to?: RouteLocationRaw;
  /** What was written in it is not saved. */
  edited?: boolean;
}>();
</script>

<template>
  <component :is="to ? RouterLink : 'button'" class="entry-row" v-bind="to ? { to } : { type: 'button' }">
    <AppIcon :name="to ? 'folder' : fileIcon(name)" :size="14" />
    <span class="entry-row__name">{{ name }}</span>
    <span v-if="edited" class="entry-row__edited">Not saved</span>
    <span v-else-if="fact" class="entry-row__fact">{{ fact }}</span>
    <AppIcon v-if="to" class="entry-row__on" name="chevron-right" :size="14" />
  </component>
</template>

<style scoped>
/* Its ground reaches past the text, which stands at the edge of what is around it. --out is how far. */
.entry-row {
  display: flex;
  align-items: center;
  gap: var(--out, 10px);
  box-sizing: border-box;
  width: calc(100% + 2 * var(--out, 10px));
  height: var(--h-control);
  margin: 0 calc(-1 * var(--out, 10px));
  padding: 0 var(--out, 10px);
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  text-decoration: none;
  cursor: pointer;
  transition: background-color var(--dur-hover);
}
.entry-row:hover {
  background: var(--bg-hover);
}
.entry-row:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.entry-row > svg {
  flex: none;
  color: var(--ink-3);
}
.entry-row__name {
  flex: 0 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* What it is called matters more than where it is. */
.entry-row__fact {
  flex: 0 1000 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.entry-row__edited {
  flex: none;
  margin-left: auto;
  color: var(--warn-ink);
}
.entry-row__on {
  margin-left: auto;
}
</style>
