<script setup lang="ts">
// The programs of an app, to read: what is run, and where.
import type { AppProgram } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { placeOf } from './programs';

const props = defineProps<{
  programs: readonly AppProgram[];
  /** Where a suggestion was found: the file of each program. */
  files?: readonly string[];
  /** The folders of their workspace, when that need not be the one on screen. */
  folders?: readonly string[];
}>();
const workspace = useOpenWorkspaceStore();
/** With one folder and one program there, where it runs is clear. */
const placed = (p: AppProgram) => (props.folders ?? workspace.folders).length > 1 || props.programs.length > 1 || !!p.within;
</script>

<template>
  <ul class="programs">
    <li v-for="(p, i) in programs" :key="p.name">
      <strong v-if="programs.length > 1">{{ p.name }}</strong>
      <code>{{ p.start }}</code>
      <span v-if="placed(p)">in {{ placeOf(p) }}</span>
      <span v-if="files">from {{ files[i] }}</span>
      <span v-if="p.variables">with {{ p.variables }}</span>
    </li>
  </ul>
</template>

<style scoped>
.programs {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
  padding: 0;
  font-size: var(--fs-base);
  line-height: 1.6;
  list-style: none;
}
.programs li {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 6px;
}
.programs strong {
  font-weight: var(--fw-medium);
}
.programs code {
  overflow-wrap: anywhere;
  font: var(--fs-sm) / 1.6 var(--font-mono);
}
.programs span {
  color: var(--ink-3);
}
</style>
