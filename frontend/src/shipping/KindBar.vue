<script setup lang="ts">
// The commits of one release as a bar, as long as there are many of them, in the colors of
// their kinds.
import { computed } from 'vue';
import type { CommitKind } from '../api/types.gen';
import { plural } from '../lib/format';
import { partsOf, type HueOfKind } from './kinds';

const props = defineProps<{ kinds: CommitKind[]; hueOf: HueOfKind; /** From 0 to 1, of the largest release. */ share: number }>();
const parts = computed(() => partsOf(props.kinds, props.hueOf).filter((p) => p.commits));
const says = computed(() => parts.value.map((p) => (p.name === 'Commits' ? plural(p.commits, 'commit') : `${p.name} ${p.commits}`)).join(', '));
</script>

<template>
  <span class="kind-bar" role="img" :aria-label="says" :title="says">
    <span :style="{ width: `${Math.max(4, share * 100)}%` }"><i v-for="part in parts" :key="part.name" :style="{ flexGrow: part.commits, background: part.hue }" /></span>
  </span>
</template>

<style scoped>
.kind-bar > span {
  display: flex;
  gap: 1px;
  overflow: hidden;
  height: 8px;
  border-radius: var(--r-pill);
}
.kind-bar i {
  flex-basis: 0;
  min-width: 2px;
}
</style>
