<script setup lang="ts">
// The programs of an app, to read: what is run, and where.
import type { AppProgram } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { placeOf } from './programs';

const props = defineProps<{
  programs: readonly AppProgram[];
  /** What says it, for a proposal: the file of each program. */
  files?: readonly string[];
}>();
const workspace = useOpenWorkspaceStore();
/** With one folder and one program there, where it runs is clear. */
const placed = (p: AppProgram) => workspace.folders.length > 1 || props.programs.length > 1 || !!p.within;
</script>

<template>
  <ul class="programs">
    <li v-for="(p, i) in programs" :key="p.name">
      <p v-if="placed(p) || files || p.variables" class="programs__where">
        <strong v-if="programs.length > 1">{{ p.name }}</strong>
        <span v-if="placed(p)">in {{ placeOf(p) }}</span>
        <span v-if="files">from {{ files[i] }}</span>
        <span v-if="p.variables">with the variables of {{ p.variables }}</span>
      </p>
      <p v-if="p.prepare" title="Once in each working copy"><span class="programs__first">First</span> <code>{{ p.prepare }}</code></p>
      <p><span v-if="p.prepare" class="programs__first">Then</span> <code>{{ p.start }}</code></p>
    </li>
  </ul>
</template>

<style scoped>
.programs {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 0;
  font-size: var(--fs-base);
  list-style: none;
}
.programs p {
  margin: 0;
  line-height: 1.6;
}
.programs__where {
  display: flex;
  flex-wrap: wrap;
  gap: 0 6px;
  color: var(--ink-3);
}
.programs__where > strong {
  color: var(--ink);
  font-weight: var(--fw-medium);
}
.programs__first {
  display: inline-block;
  width: 36px;
  color: var(--ink-3);
}
.programs code {
  overflow-wrap: anywhere;
  font: var(--fs-sm) / 1.6 var(--font-mono);
}
</style>
