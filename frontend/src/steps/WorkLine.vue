<script setup lang="ts">
// The last line of the steps while an agent works: what it is at, since when, and how much it
// has thought. It is there from the first second on, where the person looks.
import { computed } from 'vue';
import { elapsed, tokens } from '../lib/format';
import { inFolder, within } from '../lib/paths';
import { useNow } from '../lib/useNow';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import type { Now } from './events';

const props = defineProps<{ now: Now; /** The folders the agent works in. */ folders: string[] }>();
const workspace = useOpenWorkspaceStore();
const clock = useNow();
const time = computed(() => {
  const { since } = props.now;
  return since && clock.value - since >= 1000 ? elapsed(since, null, clock.value) : '';
});
/** Which command or file it is exactly, where the line says it in other words. */
const exactly = computed(() => {
  const { row } = props.now;
  if (!row?.path) return row?.preview;
  const file = (inFolder(row.path, workspace.pagesFolder) ?? within(row.path, props.folders))?.label ?? row.path;
  return file.includes('/') ? file : undefined;
});
</script>

<template>
  <p class="work-line">
    <AppIcon name="spinner" :size="14" />
    <span class="work-line__what" role="status">{{ now.what }}</span>
    <code v-if="exactly" :title="exactly">{{ exactly }}</code>
    <span class="work-line__end">
      <span v-if="now.row?.tokens">{{ tokens(now.row.tokens) }} tokens</span>
      <span v-if="time">{{ time }}</span>
    </span>
  </p>
</template>

<style scoped>
.work-line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  margin: 0;
  padding: 0 6px;
  font-size: var(--fs-base);
}
.work-line > svg {
  color: var(--run);
}
.work-line__what {
  min-width: 0;
  overflow: hidden;
  background: linear-gradient(100deg, var(--ink) 35%, var(--ink-4) 50%, var(--ink) 65%) 100% 0 / 250% 100%;
  background-clip: text;
  color: transparent;
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
  animation: shine 2.4s linear infinite;
}
code {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  font: 11px / 1.8 var(--font-mono);
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.work-line__end {
  flex: none;
  display: flex;
  gap: 8px;
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
</style>
