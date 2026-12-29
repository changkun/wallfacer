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
  <button type="button" class="btn quiet" :title="of.files.join('\n')" @click="open = true">Code changed</button>
  <SpecChanges v-if="open" :spec="spec" @close="open = false" />
</template>
