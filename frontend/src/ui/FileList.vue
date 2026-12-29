<script lang="ts">
export interface ListedFile {
  id: string;
  name: string;
  size: number;
  /** Where the server has it, if it does. */
  href?: string;
  picture: boolean;
  /** What is unusual about it, in place of its size, and the reason. */
  note?: { text: string; title: string };
}
</script>

<script setup lang="ts">
// Files beside a text, each with its name and size, and a picture with a small view
// of itself. A press on one opens it beside the console.
import { reactive } from 'vue';
import { bytes } from '../lib/format';
import AppIcon from './AppIcon.vue';

defineProps<{
  files: ListedFile[];
  label: string;
  /** Each of them can be taken away. */
  removable?: boolean;
  /** The names of those that are on their way to the server. */
  coming?: string[];
}>();
const emit = defineEmits<{ remove: [id: string] }>();

// A picture that the browser cannot draw is a file like any other.
const undrawn = reactive(new Set<string>());
</script>

<template>
  <ul v-if="files.length || coming?.length" class="files" :aria-label="label">
    <li v-for="file in files" :key="file.id">
      <component :is="file.href ? 'a' : 'span'" class="files__open" v-bind="file.href ? { href: file.href, target: '_blank', rel: 'noopener', title: `Open ${file.name}` } : {}">
        <img v-if="file.href && file.picture && !undrawn.has(file.id)" :src="file.href" alt="" loading="lazy" @error="undrawn.add(file.id)">
        <AppIcon v-else name="file" :size="14" />
        <span class="files__name">{{ file.name }}</span>
        <span class="files__size" :title="file.note?.title">{{ file.note?.text ?? bytes(file.size) }}</span>
      </component>
      <button v-if="removable" type="button" class="icon-btn sm" :aria-label="`Remove ${file.name}`" title="Remove" @click="emit('remove', file.id)"><AppIcon name="close" :size="12" /></button>
    </li>
    <li v-for="(name, i) in coming" :key="`${i}:${name}`">
      <span class="files__open"><AppIcon name="spinner" :size="14" /><span class="files__name">{{ name }}</span></span>
    </li>
  </ul>
</template>

<style scoped>
.files {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
  margin: 0;
  padding: 0;
  list-style: none;
}
.files > li {
  display: flex;
  align-items: center;
  min-width: 0;
  max-width: 100%;
  height: max(32px, var(--touch) + 2px);
  overflow: hidden;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  font-size: var(--fs-sm);
}
.files__open {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  height: 100%;
  padding: 0 9px 0 4px;
  color: var(--ink-2);
  text-decoration: none;
}
.files__open > .app-icon {
  flex: none;
  margin-left: 4px;
}
a.files__open:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.files > li > .icon-btn {
  margin-right: 3px;
}
.files > li > .files__open:has(+ .icon-btn) {
  padding-right: 5px;
}
.files__open > img {
  flex: none;
  width: 24px;
  height: 24px;
  border-radius: var(--r-xs);
  object-fit: cover;
}
.files__name {
  min-width: 0;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.files__size {
  flex: none;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
</style>
