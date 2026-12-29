<script setup lang="ts">
// Says that the code of a spec has changed since the spec was last updated. A press shows how.
import { ref } from 'vue';
import type { SpecStaleCandidate } from '../api/types';
import type { Spec } from '../stores/specs';
import SpecChanges from './SpecChanges.vue';

defineProps<{ spec: Spec; of: SpecStaleCandidate }>();
const open = ref(false);
</script>

<template>
  <button type="button" class="link changed-code" :title="of.files.join('\n')" @click="open = true">Code changed</button>
  <SpecChanges v-if="open" :spec="spec" @close="open = false" />
</template>

<style scoped>
.changed-code {
  min-height: var(--touch);
  padding: 0;
  border: none;
  background: none;
  font: inherit;
}
</style>
